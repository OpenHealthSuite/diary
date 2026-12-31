package sync

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/apikeys"
	sqlitestorage "github.com/openhealthsuite/diary/internal/storage/sqlite3"
	"github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/openhealthsuite/diary/pkg/client"
)

const (
	syncTimeout    = 30 * time.Second
	retryBaseDelay = 2 * time.Second
	retryMaxDelay  = 5 * time.Minute
	repairSkew     = 2 * time.Second

	lastSyncStateKey = "last_sync"
)

type bandWindow struct {
	Start time.Time
	End   time.Time
}

type Syncer struct {
	userID string
	stg    types.Storage
	outbox *Outbox

	invalidate func()

	cfgMu   sync.Mutex
	baseURL string
	keyID   string
	secret  string

	events chan struct{}
	kicks  chan struct{}

	bandMu       sync.Mutex
	requested    map[bandWindow]bool
	bandRequests chan struct{}
	bandRetryCh  chan bandWindow
	bandAttempt  int

	metricsMu sync.Mutex

	pushBusy atomic.Bool
	bandBusy atomic.Bool
	pending  atomic.Bool

	stopOnce sync.Once
	stopped  chan struct{}
}

func New(stg types.Storage, userID string, invalidate func()) (*Syncer, error) {
	sqliteStg, ok := stg.(*sqlitestorage.Sqlite3Storage)
	if !ok {
		return nil, fmt.Errorf("sync needs sqlite-backed storage, got %T", stg)
	}
	outbox, err := OpenOutbox(sqliteStg.Db, userID)
	if err != nil {
		return nil, err
	}
	sqliteStg.Db.SetMaxOpenConns(1)
	return &Syncer{
		userID:       userID,
		stg:          stg,
		outbox:       outbox,
		invalidate:   invalidate,
		events:       make(chan struct{}, 1),
		kicks:        make(chan struct{}, 1),
		requested:    map[bandWindow]bool{},
		bandRequests: make(chan struct{}, 1),
		bandRetryCh:  make(chan bandWindow, 1),
		stopped:      make(chan struct{}),
	}, nil
}

func (s *Syncer) Outbox() *Outbox {
	return s.outbox
}

func (s *Syncer) Configure(url string, keyID string, secret string) {
	s.cfgMu.Lock()
	s.baseURL, s.keyID, s.secret = url, keyID, secret
	s.cfgMu.Unlock()
	s.wake()
}

func (s *Syncer) enabled() bool {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	return s.baseURL != "" && s.keyID != "" && s.secret != ""
}

func (s *Syncer) Kick() {
	s.pending.Store(true)
	s.wake()
}

func (s *Syncer) wake() {
	select {
	case s.kicks <- struct{}{}:
	default:
	}
	if s.invalidate != nil {
		s.invalidate()
	}
}

func (s *Syncer) Pending() bool {
	return s.pending.Load()
}

func (s *Syncer) Syncing() bool {
	return s.pushBusy.Load() || s.bandBusy.Load()
}

func (s *Syncer) DataChanged() bool {
	select {
	case <-s.events:
		return true
	default:
		return false
	}
}

func (s *Syncer) Start(ctx context.Context) {
	go s.loop(ctx)
	go s.bandWorker(ctx)
}

func (s *Syncer) Stop() {
	s.stopOnce.Do(func() { close(s.stopped) })
}

func (s *Syncer) loop(ctx context.Context) {
	var retryCh <-chan time.Time
	attempt := 0

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.stopped:
			return
		case <-s.kicks:
		case <-retryCh:
			retryCh = nil
		}

		if !s.enabled() {
			continue
		}

		err := s.RunOnce(ctx)
		if err == nil {
			attempt = 0
			retryCh = nil
			continue
		}

		attempt++
		delay := backoffDelay(attempt)
		retryCh = time.After(delay)
	}
}

func (s *Syncer) bandWorker(ctx context.Context) {
	for {
		s.bandMu.Lock()
		var job bandWindow
		have := false
		for w := range s.requested {
			job = w
			delete(s.requested, w)
			have = true
			break
		}
		s.bandMu.Unlock()

		if have {
			s.runBandJob(ctx, job)
			continue
		}

		select {
		case <-ctx.Done():
			return
		case <-s.stopped:
			return
		case <-s.bandRequests:
		case job := <-s.bandRetryCh:
			s.RequestBandReconcile(job.Start, job.End)
		}
	}
}

func (s *Syncer) runBandJob(ctx context.Context, job bandWindow) {
	if !s.enabled() {
		return
	}
	if !s.bandBusy.CompareAndSwap(false, true) {
		return
	}
	defer s.bandBusy.Store(false)

	_, err := s.ReconcileBand(ctx, job.Start, job.End)
	if err == nil {
		s.bandMu.Lock()
		s.bandAttempt = 0
		s.bandMu.Unlock()
		return
	}
	log.Printf("sync: band reconcile for %s failed: %v", job.Start.Format("2006-01-02"), err)
	s.scheduleBandRetry(job)
}

func (s *Syncer) scheduleBandRetry(job bandWindow) {
	s.bandMu.Lock()
	s.bandAttempt++
	delay := backoffDelay(s.bandAttempt)
	s.bandMu.Unlock()

	time.AfterFunc(delay, func() {
		select {
		case <-s.stopped:
		case s.bandRetryCh <- job:
		}
	})
}

func backoffDelay(attempt int) time.Duration {
	delay := retryBaseDelay
	for i := 1; i < attempt && delay < retryMaxDelay; i++ {
		delay *= 2
	}
	if delay > retryMaxDelay {
		delay = retryMaxDelay
	}
	return delay
}

func (s *Syncer) RequestBandReconcile(start time.Time, end time.Time) {
	w := bandWindow{Start: start.UTC(), End: end.UTC()}
	s.bandMu.Lock()
	s.requested[w] = true
	s.bandMu.Unlock()

	select {
	case s.bandRequests <- struct{}{}:
	default:
	}
}

func (s *Syncer) RunOnce(ctx context.Context) error {
	if !s.enabled() {
		return nil
	}
	if !s.pushBusy.CompareAndSwap(false, true) {
		return nil
	}
	defer s.pushBusy.Store(false)

	cl, err := s.newClient()
	if err != nil {
		return err
	}

	roundStart := time.Now().UTC()

	if err := s.pushDirty(ctx, cl); err != nil {
		return err
	}

	metricsChanged, err := s.syncMetricsGuarded(ctx, cl)
	if err != nil {
		return err
	}

	if err := s.outbox.SetState(ctx, lastSyncStateKey, roundStart.Format(time.RFC3339Nano)); err != nil {
		return err
	}

	s.refreshPending(ctx)
	if metricsChanged {
		s.notifyDataChanged()
	}
	return nil
}

func (s *Syncer) ReconcileBand(ctx context.Context, start time.Time, end time.Time) (bool, error) {
	if !s.enabled() {
		return false, nil
	}
	cl, err := s.newClient()
	if err != nil {
		return false, err
	}

	changed, err := s.reconcileBand(ctx, cl, bandWindow{Start: start.UTC(), End: end.UTC()})
	if err != nil {
		return changed, err
	}
	if changed {
		s.notifyDataChanged()
	}
	return changed, nil
}

func (s *Syncer) reconcileBand(ctx context.Context, cl *client.ClientWithResponses, w bandWindow) (bool, error) {
	serverEntries, err := s.fetchBand(ctx, cl, w)
	if err != nil {
		return false, err
	}

	localEntries, err := s.stg.QueryFoodLogEntries(ctx, types.QueryFoodLogEntriesParams{
		UserID:    s.userID,
		TimeStart: w.Start,
		TimeEnd:   w.End,
	})
	if err != nil {
		return false, err
	}
	localByID := make(map[string]types.UserFoodlogentry, len(localEntries))
	for _, e := range localEntries {
		localByID[e.ID.String()] = e
	}

	dirty, err := s.outbox.DirtyIDSet(ctx)
	if err != nil {
		return false, err
	}

	serverByID := make(map[string]client.FoodLogEntry, len(serverEntries))
	changed := false

	for _, se := range serverEntries {
		serverByID[se.Id] = se

		local, existsLocally := localByID[se.Id]
		if !existsLocally {
			tombstoned, err := s.localExistsTombstoned(ctx, se.Id)
			if err != nil {
				return changed, err
			}
			if tombstoned {
				if !dirty[se.Id] {
					if err := s.queueServerSideDelete(ctx, se.Id); err != nil {
						return changed, err
					}
				}
				continue
			}
			if err := s.createLocalFromServer(ctx, se); err != nil {
				return changed, err
			}
			changed = true
			continue
		}

		if dirty[se.Id] {
			continue
		}
		if se.UpdatedAt.After(local.UpdatedAt) {
			if err := s.applyServerVersion(ctx, se); err != nil {
				return changed, err
			}
			changed = true
		}
	}

	for id := range localByID {
		if _, onServer := serverByID[id]; onServer {
			continue
		}
		if dirty[id] {
			continue
		}
		verdict, err := s.probe(ctx, cl, id)
		if err != nil {
			return changed, err
		}
		switch verdict {
		case probeGone:
			if err := s.deleteLocal(ctx, id); err != nil {
				return changed, err
			}
			changed = true
		case probeMissing:
			if err := s.outbox.Enqueue(ctx, id, KindUpsert); err != nil {
				return changed, err
			}
			s.pending.Store(true)
		}
	}

	metricsChanged, err := s.syncMetricsGuarded(ctx, cl)
	if err != nil {
		return changed, err
	}
	return changed || metricsChanged, nil
}

func (s *Syncer) fetchBand(ctx context.Context, cl *client.ClientWithResponses, w bandWindow) ([]client.FoodLogEntry, error) {
	start, end := w.Start, w.End
	resp, err := cl.QueryFoodLogsWithResponse(ctx, &client.QueryFoodLogsParams{
		StartDate: &start,
		EndDate:   &end,
	})
	if err != nil {
		return nil, fmt.Errorf("band pull %s: %w", w.Start.Format("2006-01-02"), err)
	}
	defer resp.HTTPResponse.Body.Close()

	if resp.HTTPResponse.StatusCode != http.StatusOK || resp.JSON200 == nil {
		return nil, fmt.Errorf("band pull %s: server answered %d", w.Start.Format("2006-01-02"), resp.HTTPResponse.StatusCode)
	}
	return *resp.JSON200, nil
}

func (s *Syncer) syncMetricsGuarded(ctx context.Context, cl *client.ClientWithResponses) (bool, error) {
	s.metricsMu.Lock()
	defer s.metricsMu.Unlock()
	return s.syncMetrics(ctx, cl)
}

func (s *Syncer) Repair(ctx context.Context) error {
	watermark, err := s.lastSyncWatermark(ctx)
	if err != nil {
		return err
	}

	dirty, err := s.outbox.DirtyIDSet(ctx)
	if err != nil {
		return err
	}

	entries, err := s.stg.QueryAllFoodLogEntries(ctx, s.userID)
	if err != nil {
		return err
	}

	for _, e := range entries {
		id := e.ID.String()
		if dirty[id] {
			continue
		}
		if !watermark.IsZero() && e.UpdatedAt.Before(watermark) {
			continue
		}
		if err := s.outbox.Enqueue(ctx, id, KindUpsert); err != nil {
			return err
		}
		s.pending.Store(true)
	}
	return nil
}

func (s *Syncer) lastSyncWatermark(ctx context.Context) (time.Time, error) {
	stored, err := s.outbox.GetState(ctx, lastSyncStateKey)
	if err != nil {
		return time.Time{}, err
	}
	if stored == "" {
		return time.Time{}, nil
	}
	watermark, err := time.Parse(time.RFC3339Nano, stored)
	if err != nil {
		return time.Time{}, fmt.Errorf("corrupt sync watermark %q: %w", stored, err)
	}
	return watermark.Add(-repairSkew), nil
}

func (s *Syncer) newClient() (*client.ClientWithResponses, error) {
	s.cfgMu.Lock()
	base, keyID, secret := s.baseURL, s.keyID, s.secret
	s.cfgMu.Unlock()

	if base == "" || keyID == "" || secret == "" {
		return nil, errors.New("sync is not configured with server credentials")
	}

	httpClient := &http.Client{
		Timeout: syncTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return client.NewClientWithResponses(base,
		client.WithHTTPClient(httpClient),
		client.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			req.Header.Set(apikeys.ApiKeyIdHeader, keyID)
			req.Header.Set(apikeys.ApiKeySecretHeader, secret)
			req.Header.Set("Accept", "application/json")
			return nil
		}),
	)
}

func (s *Syncer) pushDirty(ctx context.Context, cl *client.ClientWithResponses) error {
	entries, err := s.outbox.List(ctx)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := s.pushEntry(ctx, cl, e); err != nil {
			return err
		}
	}
	return nil
}

func (s *Syncer) pushEntry(ctx context.Context, cl *client.ClientWithResponses, e DirtyEntry) error {
	if e.Kind == KindDelete {
		return s.pushDelete(ctx, cl, e.ID)
	}

	entryID, err := uuid.Parse(e.ID)
	if err != nil {
		return s.dropEntry(ctx, e.ID, fmt.Errorf("dirty entry has unparseable id"))
	}
	rec, err := s.stg.GetFoodLogEntry(ctx, types.GetFoodLogEntryParams{UserID: s.userID, ID: entryID})
	if err != nil {
		if errors.Is(err, types.ErrNotFound) {
			return s.outbox.Remove(ctx, e.ID)
		}
		return err
	}
	if rec.DeletedAt != nil {
		return s.pushDelete(ctx, cl, e.ID)
	}

	pushed, err := s.outbox.IsPushed(ctx, e.ID)
	if err != nil {
		return err
	}
	if pushed {
		return s.pushUpdate(ctx, cl, e.ID, *rec)
	}
	return s.pushCreate(ctx, cl, e.ID, *rec)
}

func (s *Syncer) pushCreate(ctx context.Context, cl *client.ClientWithResponses, id string, rec types.UserFoodlogentry) error {
	body := client.CreateFoodLogEntry{
		Id:      &id,
		Name:    rec.Name,
		Labels:  nonNilLabels(rec.Labels),
		Metrics: nonNilMetrics(rec.Metrics),
		Time:    client.TimeRange{Start: rec.TimeStart, End: rec.TimeEnd},
	}
	resp, err := cl.CreateFoodLogWithResponse(ctx, &client.CreateFoodLogParams{}, body)
	if err != nil {
		return fmt.Errorf("create %s: %w", id, err)
	}
	defer resp.HTTPResponse.Body.Close()

	switch status := resp.HTTPResponse.StatusCode; {
	case status == http.StatusOK:
		if err := s.outbox.MarkPushed(ctx, id); err != nil {
			return err
		}
		return s.outbox.Remove(ctx, id)
	case status >= http.StatusInternalServerError, authLost(status):
		return fmt.Errorf("create %s: server answered %d", id, status)
	default:
		return s.dropEntry(ctx, id, fmt.Errorf("server answered %d", status))
	}
}

func (s *Syncer) pushUpdate(ctx context.Context, cl *client.ClientWithResponses, id string, rec types.UserFoodlogentry) error {
	name := rec.Name
	labels := nonNilLabels(rec.Labels)
	metrics := nonNilMetrics(rec.Metrics)
	tr := client.TimeRange{Start: rec.TimeStart, End: rec.TimeEnd}
	body := client.EditFoodLogEntry{
		Id:      id,
		Name:    &name,
		Labels:  &labels,
		Metrics: &metrics,
		Time:    &tr,
	}
	resp, err := cl.UpdateFoodLogWithResponse(ctx, id, body)
	if err != nil {
		return fmt.Errorf("update %s: %w", id, err)
	}
	defer resp.HTTPResponse.Body.Close()

	switch status := resp.HTTPResponse.StatusCode; {
	case status == http.StatusOK:
		if err := s.outbox.MarkPushed(ctx, id); err != nil {
			return err
		}
		return s.outbox.Remove(ctx, id)
	case status == http.StatusNotFound:
		return s.pushCreate(ctx, cl, id, rec)
	case status == http.StatusGone:
		if err := s.outbox.Remove(ctx, id); err != nil {
			return err
		}
		return s.deleteLocal(ctx, id)
	case status >= http.StatusInternalServerError, authLost(status):
		return fmt.Errorf("update %s: server answered %d", id, status)
	default:
		return s.dropEntry(ctx, id, fmt.Errorf("server answered %d", status))
	}
}

func (s *Syncer) pushDelete(ctx context.Context, cl *client.ClientWithResponses, id string) error {
	resp, err := cl.DeleteFoodLogWithResponse(ctx, id)
	if err != nil {
		return fmt.Errorf("delete %s: %w", id, err)
	}
	defer resp.HTTPResponse.Body.Close()

	switch status := resp.HTTPResponse.StatusCode; {
	case status == http.StatusNoContent:
		return s.outbox.Remove(ctx, id)
	case status == http.StatusNotFound, status == http.StatusGone:
		return s.outbox.Remove(ctx, id)
	case status >= http.StatusInternalServerError, authLost(status):
		return fmt.Errorf("delete %s: server answered %d", id, status)
	default:
		return s.dropEntry(ctx, id, fmt.Errorf("server answered %d", status))
	}
}

func (s *Syncer) dropEntry(ctx context.Context, id string, cause error) error {
	log.Printf("sync: dropping unsyncable entry %s (%v)", id, cause)
	return s.outbox.Remove(ctx, id)
}

func (s *Syncer) queueServerSideDelete(ctx context.Context, id string) error {
	if err := s.outbox.MarkPushed(ctx, id); err != nil {
		return err
	}
	if err := s.outbox.Enqueue(ctx, id, KindDelete); err != nil {
		return err
	}
	s.pending.Store(true)
	return nil
}

func (s *Syncer) localExistsTombstoned(ctx context.Context, id string) (bool, error) {
	entryID, err := uuid.Parse(id)
	if err != nil {
		return false, nil
	}
	rec, err := s.stg.GetFoodLogEntry(ctx, types.GetFoodLogEntryParams{UserID: s.userID, ID: entryID})
	if err != nil {
		if errors.Is(err, types.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return rec.DeletedAt != nil, nil
}

func (s *Syncer) createLocalFromServer(ctx context.Context, se client.FoodLogEntry) error {
	entryID, err := uuid.Parse(se.Id)
	if err != nil {
		return fmt.Errorf("server returned non-uuid id %q", se.Id)
	}
	_, err = s.stg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
		UserID:    s.userID,
		ID:        se.Id,
		Name:      se.Name,
		Labels:    nonNilLabels(se.Labels),
		TimeStart: se.Time.Start,
		TimeEnd:   se.Time.End,
		Metrics:   nonNilMetrics(se.Metrics),
	})
	if err != nil {
		return err
	}
	return s.outbox.MarkPushed(ctx, entryID.String())
}

func (s *Syncer) applyServerVersion(ctx context.Context, se client.FoodLogEntry) error {
	entryID, err := uuid.Parse(se.Id)
	if err != nil {
		return fmt.Errorf("server returned non-uuid id %q", se.Id)
	}
	return s.stg.UpdateFoodLogEntry(ctx, types.UpdateFoodLogEntryParams{
		UserID:    s.userID,
		ID:        entryID,
		Name:      se.Name,
		Labels:    nonNilLabels(se.Labels),
		TimeStart: se.Time.Start,
		TimeEnd:   se.Time.End,
		Metrics:   nonNilMetrics(se.Metrics),
	})
}

type probeVerdict int

const (
	probeGone probeVerdict = iota
	probeMissing
	probePresent
)

func (s *Syncer) probe(ctx context.Context, cl *client.ClientWithResponses, id string) (probeVerdict, error) {
	resp, err := cl.GetFoodLogWithResponse(ctx, id)
	if err != nil {
		return probePresent, fmt.Errorf("probe %s: %w", id, err)
	}
	defer resp.HTTPResponse.Body.Close()

	switch resp.HTTPResponse.StatusCode {
	case http.StatusGone:
		return probeGone, nil
	case http.StatusNotFound:
		return probeMissing, nil
	case http.StatusOK:
		return probePresent, nil
	default:
		return probePresent, fmt.Errorf("probe %s: server answered %d", id, resp.HTTPResponse.StatusCode)
	}
}

func (s *Syncer) deleteLocal(ctx context.Context, id string) error {
	entryID, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	err = s.stg.DeleteFoodLogEntry(ctx, types.DeleteFoodLogEntryParams{
		UserID: s.userID,
		ID:     entryID,
	})
	if err != nil && !errors.Is(err, types.ErrNotFound) {
		return err
	}
	return nil
}

func (s *Syncer) refreshPending(ctx context.Context) {
	n, err := s.outbox.Count(ctx)
	if err != nil {
		return
	}
	if n > 0 {
		s.pending.Store(true)
		return
	}
	converged, err := s.metricsConverged(ctx)
	if err != nil || !converged {
		return
	}
	s.pending.Store(false)
}

func (s *Syncer) notifyDataChanged() {
	select {
	case s.events <- struct{}{}:
	default:
	}
	if s.invalidate != nil {
		s.invalidate()
	}
}

func authLost(status int) bool {
	return status >= 300 && status < 400
}

func nonNilLabels(labels []string) []string {
	if labels == nil {
		return []string{}
	}
	return labels
}

func nonNilMetrics(metrics map[string]float64) map[string]float64 {
	if metrics == nil {
		return map[string]float64{}
	}
	return metrics
}
