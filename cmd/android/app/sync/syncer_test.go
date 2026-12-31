package sync

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/cmd/android/app/service"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/storage"
	"github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testUserID = "local-user"

type harness struct {
	syncer *Syncer
	fake   *fakeDiary
	stg    types.Storage
	svc    service.Service
	srv    *httptest.Server
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "diary.sqlite")
	stg, err := storage.NewStorage(&config.ServerConfiguration{SqliteFile: dbPath})
	require.NoError(t, err)

	fake := newFakeDiary()
	fake.requiresAuth = true
	fake.authID = "key-id"
	fake.authSecret = "key-secret"
	srv := httptest.NewServer(fake.handler())
	t.Cleanup(srv.Close)

	s, err := New(stg, testUserID, nil)
	require.NoError(t, err)
	svc, err := service.NewWithStorage(stg)
	require.NoError(t, err)
	wrapped := NewOutboxService(svc, s.Outbox(), s.Kick, s.RequestBandReconcile)

	s.Configure(srv.URL, "key-id", "key-secret")
	return &harness{syncer: s, fake: fake, stg: stg, svc: wrapped, srv: srv}
}

func (h *harness) ctx() context.Context {
	return context.Background()
}

func bandFor(day time.Time) (time.Time, time.Time) {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 0, 1)
}

func (h *harness) reconcileBand(t *testing.T, day time.Time) bool {
	t.Helper()
	start, end := bandFor(day)
	changed, err := h.syncer.ReconcileBand(h.ctx(), start, end)
	require.NoError(t, err)
	return changed
}

func (h *harness) createLog(t *testing.T, name string, when time.Time, metrics map[string]float64) string {
	t.Helper()
	id, err := h.svc.CreateLog(h.ctx(), testUserID, service.UserFoodLog{
		Name:      name,
		Labels:    []string{},
		TimeStart: when,
		TimeEnd:   when.Add(time.Hour),
		Metrics:   metrics,
	})
	require.NoError(t, err)
	return id
}

func (h *harness) updateLog(t *testing.T, id string, name string) {
	t.Helper()
	require.NoError(t, h.svc.UpdateLog(h.ctx(), testUserID, id, service.UserFoodLogUpdate{
		Name: &name,
	}))
}

func (h *harness) deleteLog(t *testing.T, id string) {
	t.Helper()
	require.NoError(t, h.svc.DeleteLog(h.ctx(), testUserID, id))
}

func (h *harness) runOnce(t *testing.T) {
	t.Helper()
	require.NoError(t, h.syncer.RunOnce(h.ctx()))
}

func (h *harness) localRecord(t *testing.T, id string) *types.UserFoodlogentry {
	t.Helper()
	entryID, err := uuid.Parse(id)
	require.NoError(t, err)
	rec, err := h.stg.GetFoodLogEntry(h.ctx(), types.GetFoodLogEntryParams{UserID: testUserID, ID: entryID})
	require.NoError(t, err)
	return rec
}

func (h *harness) outboxCount(t *testing.T) int {
	t.Helper()
	n, err := h.syncer.Outbox().Count(h.ctx())
	require.NoError(t, err)
	return n
}

func (h *harness) isPushed(t *testing.T, id string) bool {
	t.Helper()
	pushed, err := h.syncer.Outbox().IsPushed(h.ctx(), id)
	require.NoError(t, err)
	return pushed
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func Test_Push_Create(t *testing.T) {
	h := newHarness(t)
	when := time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC)
	id := h.createLog(t, "Breakfast", when, map[string]float64{"calories": 400})

	h.runOnce(t)

	h.fake.mu.Lock()
	entry := h.fake.entries[id]
	h.fake.mu.Unlock()
	require.NotNil(t, entry, "record should have been pushed with its local id")
	assert.Equal(t, "Breakfast", entry.name)
	assert.Equal(t, float64(400), entry.metrics["calories"])
	assert.True(t, entry.start.Equal(when))

	assert.Zero(t, h.outboxCount(t))
	assert.True(t, h.isPushed(t, id))
	assert.False(t, h.syncer.Pending())

	posts, _, _, _, _, _, _ := h.fake.counts()
	assert.Equal(t, 1, posts)
}

func Test_Push_Update(t *testing.T) {
	h := newHarness(t)
	id := h.createLog(t, "Breakfast", time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC), map[string]float64{"calories": 400})
	h.runOnce(t)

	h.updateLog(t, id, "Big breakfast")
	h.runOnce(t)

	h.fake.mu.Lock()
	entry := h.fake.entries[id]
	h.fake.mu.Unlock()
	require.NotNil(t, entry)
	assert.Equal(t, "Big breakfast", entry.name)

	assert.Zero(t, h.outboxCount(t))
	_, puts, _, _, _, _, _ := h.fake.counts()
	assert.Equal(t, 1, puts)
}

func Test_Push_Delete(t *testing.T) {
	h := newHarness(t)
	id := h.createLog(t, "Breakfast", time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC), map[string]float64{"calories": 400})
	h.runOnce(t)

	h.deleteLog(t, id)
	h.runOnce(t)

	h.fake.mu.Lock()
	entry := h.fake.entries[id]
	h.fake.mu.Unlock()
	require.NotNil(t, entry)
	assert.NotNil(t, entry.deletedAt, "server-side record should be tombstoned")

	assert.Zero(t, h.outboxCount(t))
	_, _, deletes, _, _, _, _ := h.fake.counts()
	assert.Equal(t, 1, deletes)
}

func Test_Push_UpdateWhenServerLostIt_PushesCreateAgain(t *testing.T) {
	h := newHarness(t)
	id := h.createLog(t, "Breakfast", time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC), map[string]float64{"calories": 400})
	h.runOnce(t)

	h.fake.hardDelete(id)
	h.updateLog(t, id, "Big breakfast")
	h.runOnce(t)

	h.fake.mu.Lock()
	entry := h.fake.entries[id]
	h.fake.mu.Unlock()
	require.NotNil(t, entry, "404 on update should convert to a create push")
	assert.Equal(t, "Big breakfast", entry.name)

	assert.Zero(t, h.outboxCount(t))
	posts, puts, _, _, _, _, _ := h.fake.counts()
	assert.Equal(t, 2, posts)
	assert.Equal(t, 1, puts)
}

func Test_Push_UpdateWhenServerTombstoned_DeletesLocal(t *testing.T) {
	h := newHarness(t)
	id := h.createLog(t, "Breakfast", time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC), map[string]float64{"calories": 400})
	h.runOnce(t)

	h.fake.tombstone(id)
	h.updateLog(t, id, "Big breakfast")
	h.runOnce(t)

	rec := h.localRecord(t, id)
	assert.NotNil(t, rec.DeletedAt, "410 on update should delete the local copy immediately")
	assert.Zero(t, h.outboxCount(t))
}

func Test_DeleteNeverPushed_SendsNothing(t *testing.T) {
	h := newHarness(t)
	id := h.createLog(t, "Breakfast", time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC), map[string]float64{"calories": 400})
	h.deleteLog(t, id)

	h.runOnce(t)

	assert.Zero(t, h.outboxCount(t))
	posts, _, deletes, _, _, _, _ := h.fake.counts()
	assert.Zero(t, posts)
	assert.Zero(t, deletes)

	h.fake.mu.Lock()
	_, exists := h.fake.entries[id]
	h.fake.mu.Unlock()
	assert.False(t, exists)
}

func Test_BandReconcile_CreatesLocalCopyAndMarksPushed(t *testing.T) {
	h := newHarness(t)
	day := time.Date(2026, time.February, 1, 8, 0, 0, 0, time.UTC)
	serverID := uuid.NewString()
	h.fake.addServerEntry(serverID, "FromWeb", day)

	changed := h.reconcileBand(t, day)
	assert.True(t, changed)

	rec := h.localRecord(t, serverID)
	assert.Equal(t, "FromWeb", rec.Name)
	assert.Equal(t, testUserID, rec.UserID, "pulled records live under the local identity")
	assert.True(t, h.isPushed(t, serverID), "pulled records count as known to the server")

	h.deleteLog(t, serverID)
	h.runOnce(t)

	h.fake.mu.Lock()
	entry := h.fake.entries[serverID]
	h.fake.mu.Unlock()
	require.NotNil(t, entry)
	assert.NotNil(t, entry.deletedAt, "deleting a pulled record must push the delete")
}

func Test_BandReconcile_OnlyTouchesTheOpenedBand(t *testing.T) {
	h := newHarness(t)
	day1 := time.Date(2026, time.March, 1, 8, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, time.April, 1, 8, 0, 0, 0, time.UTC)
	id1 := uuid.NewString()
	id2 := uuid.NewString()
	h.fake.addServerEntry(id1, "First day", day1)
	h.fake.addServerEntry(id2, "Second day", day2)

	h.reconcileBand(t, day1)

	assert.Equal(t, "First day", h.localRecord(t, id1).Name)
	_, err := h.stg.GetFoodLogEntry(h.ctx(), types.GetFoodLogEntryParams{
		UserID: testUserID,
		ID:     uuid.MustParse(id2),
	})
	assert.ErrorIs(t, err, types.ErrNotFound, "records on other days must not be pulled until those days are opened")
}

func Test_BandReconcile_DoesNotClobberDirtyLocalRecords(t *testing.T) {
	h := newHarness(t)
	day := time.Date(2026, time.March, 15, 8, 0, 0, 0, time.UTC)
	localID := h.createLog(t, "Local edit", day, map[string]float64{"calories": 10})
	serverID := uuid.NewString()
	h.fake.addServerEntry(serverID, "FromWeb", day.Add(time.Hour))

	h.reconcileBand(t, day)
	h.runOnce(t)

	assert.Equal(t, "Local edit", h.localRecord(t, localID).Name)

	h.fake.mu.Lock()
	localSide := h.fake.entries[localID]
	serverSide := h.fake.entries[serverID]
	h.fake.mu.Unlock()
	require.NotNil(t, localSide)
	require.NotNil(t, serverSide)
	assert.Equal(t, "Local edit", localSide.name, "the dirty local record should have been pushed, not replaced")
	assert.Equal(t, "FromWeb", serverSide.name)
}

func Test_BandReconcile_LWWAppliesNewerServerVersion(t *testing.T) {
	h := newHarness(t)
	day := time.Date(2026, time.April, 1, 8, 0, 0, 0, time.UTC)
	id := h.createLog(t, "Local v1", day, map[string]float64{"calories": 1})
	h.runOnce(t)

	localRec := h.localRecord(t, id)
	h.fake.setEntry(id, func(e *fakeEntry) {
		e.name = "Server v2"
		e.updatedAt = localRec.UpdatedAt.Add(time.Minute)
	})

	h.reconcileBand(t, day)

	assert.Equal(t, "Server v2", h.localRecord(t, id).Name)
}

func Test_BandReconcile_LWWTieKeepsLocal(t *testing.T) {
	h := newHarness(t)
	day := time.Date(2026, time.April, 1, 8, 0, 0, 0, time.UTC)
	id := h.createLog(t, "Local v1", day, map[string]float64{"calories": 1})
	h.runOnce(t)

	localRec := h.localRecord(t, id)
	h.fake.setEntry(id, func(e *fakeEntry) {
		e.name = "Server tie"
		e.updatedAt = localRec.UpdatedAt
	})

	h.reconcileBand(t, day)

	assert.Equal(t, "Local v1", h.localRecord(t, id).Name, "ties favour local")
}

func Test_BandReconcile_LWWKeepsLocalWhenNewer(t *testing.T) {
	h := newHarness(t)
	day := time.Date(2026, time.April, 1, 8, 0, 0, 0, time.UTC)
	id := h.createLog(t, "Local v1", day, map[string]float64{"calories": 1})
	h.runOnce(t)

	localRec := h.localRecord(t, id)
	h.fake.setEntry(id, func(e *fakeEntry) {
		e.name = "Old server copy"
		e.updatedAt = localRec.UpdatedAt.Add(-time.Hour)
	})

	h.reconcileBand(t, day)

	assert.Equal(t, "Local v1", h.localRecord(t, id).Name)
}

func Test_BandReconcile_Probe410_RemovesLocal(t *testing.T) {
	h := newHarness(t)
	day := time.Date(2026, time.May, 1, 8, 0, 0, 0, time.UTC)
	id := h.createLog(t, "Breakfast", day, map[string]float64{"calories": 1})
	h.runOnce(t)

	h.fake.tombstone(id)
	h.reconcileBand(t, day)

	rec := h.localRecord(t, id)
	assert.NotNil(t, rec.DeletedAt, "server-tombstoned record missing from its band should be removed locally")
}

func Test_BandReconcile_Probe404_ReEnqueuesThenPushes(t *testing.T) {
	h := newHarness(t)
	day := time.Date(2026, time.June, 1, 8, 0, 0, 0, time.UTC)
	id := h.createLog(t, "Breakfast", day, map[string]float64{"calories": 1})
	h.runOnce(t)

	h.fake.hardDelete(id)
	h.reconcileBand(t, day)

	assert.Equal(t, 1, h.outboxCount(t), "404 probe should re-enqueue the record for pushing")

	h.runOnce(t)

	h.fake.mu.Lock()
	entry := h.fake.entries[id]
	h.fake.mu.Unlock()
	require.NotNil(t, entry, "second round should have pushed the re-enqueued record")
	assert.Zero(t, h.outboxCount(t))
}

func Test_ServerPurge_RePushesPerOpenedBand(t *testing.T) {
	h := newHarness(t)
	day1 := time.Date(2026, time.January, 2, 8, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, time.January, 3, 8, 0, 0, 0, time.UTC)
	day3 := time.Date(2026, time.January, 4, 8, 0, 0, 0, time.UTC)
	id1 := h.createLog(t, "One", day1, map[string]float64{"calories": 1})
	id2 := h.createLog(t, "Two", day2, map[string]float64{"calories": 2})
	id3 := h.createLog(t, "Three", day3, map[string]float64{"calories": 3})
	h.runOnce(t)

	h.fake.mu.Lock()
	h.fake.entries = map[string]*fakeEntry{}
	h.fake.mu.Unlock()

	h.reconcileBand(t, day1)
	assert.Equal(t, 1, h.outboxCount(t), "opening day 1 should re-enqueue only day 1's record")
	assert.Nil(t, h.localRecord(t, id1).DeletedAt)
	assert.Nil(t, h.localRecord(t, id2).DeletedAt)
	assert.Nil(t, h.localRecord(t, id3).DeletedAt, "an empty server band must re-enqueue local records, never delete them")
	h.runOnce(t)

	h.reconcileBand(t, day2)
	h.runOnce(t)

	h.fake.mu.Lock()
	defer h.fake.mu.Unlock()
	assert.NotNil(t, h.fake.entries[id1])
	assert.NotNil(t, h.fake.entries[id2])
	assert.Nil(t, h.fake.entries[id3], "day 3 stays unsynced until its band is opened")
}

func Test_BandReconcile_DoesNotWriteToServer(t *testing.T) {
	h := newHarness(t)
	day := time.Date(2026, time.February, 10, 8, 0, 0, 0, time.UTC)
	for i, name := range []string{"One", "Two", "Three"} {
		h.fake.addServerEntry(uuid.NewString(), name, day.Add(time.Duration(i)*time.Hour))
	}

	postsBefore, putsBefore, deletesBefore, _, _, _, _ := h.fake.counts()

	h.reconcileBand(t, day)

	postsAfter, putsAfter, deletesAfter, _, _, _, _ := h.fake.counts()
	assert.Equal(t, postsBefore, postsAfter, "pulling a band to the phone must not create anything server-side")
	assert.Equal(t, putsBefore, putsAfter, "pulling a band to the phone must not update anything server-side")
	assert.Equal(t, deletesBefore, deletesAfter, "pulling a band to the phone must not delete anything server-side")
}

func Test_BandReconcile_PropagatesStaleLocalDeletion(t *testing.T) {
	h := newHarness(t)
	day := time.Date(2026, time.March, 10, 8, 0, 0, 0, time.UTC)
	id := h.createLog(t, "Old deletion", day, map[string]float64{"calories": 1})
	h.runOnce(t)

	require.NoError(t, h.stg.DeleteFoodLogEntry(h.ctx(), types.DeleteFoodLogEntryParams{
		UserID: testUserID,
		ID:     uuid.MustParse(id),
	}))
	require.NoError(t, h.syncer.Outbox().Remove(h.ctx(), id), "simulates a deletion that predates sync tracking")

	h.reconcileBand(t, day)
	h.runOnce(t)

	h.fake.mu.Lock()
	entry := h.fake.entries[id]
	h.fake.mu.Unlock()
	require.NotNil(t, entry)
	assert.NotNil(t, entry.deletedAt, "a record deleted on the phone but alive on the server is tombstoned server-side when its day is opened")
}

func Test_BandReconcile_ServerUnreachable_Errors(t *testing.T) {
	h := newHarness(t)
	day := time.Date(2026, time.July, 1, 8, 0, 0, 0, time.UTC)
	id := h.createLog(t, "Breakfast", day, map[string]float64{"calories": 1})

	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := dead.URL
	dead.Close()
	h.syncer.Configure(deadURL, "key-id", "key-secret")

	start, end := bandFor(day)
	_, err := h.syncer.ReconcileBand(h.ctx(), start, end)
	require.Error(t, err)

	rec := h.localRecord(t, id)
	assert.NotNil(t, rec)
	assert.Nil(t, rec.DeletedAt, "a failed band pull must not delete or modify anything locally")
}

func Test_RunOnceServerUnreachable_KeepsDirtyThenRecovers(t *testing.T) {
	h := newHarness(t)
	id := h.createLog(t, "Breakfast", time.Date(2026, time.July, 1, 8, 0, 0, 0, time.UTC), map[string]float64{"calories": 1})

	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := dead.URL
	dead.Close()

	h.syncer.Configure(deadURL, "key-id", "key-secret")
	err := h.syncer.RunOnce(h.ctx())
	require.Error(t, err)
	assert.Equal(t, 1, h.outboxCount(t), "failed push must leave the record dirty")

	h.syncer.Configure(h.srv.URL, "key-id", "key-secret")
	h.runOnce(t)

	assert.Zero(t, h.outboxCount(t))
	h.fake.mu.Lock()
	_, exists := h.fake.entries[id]
	h.fake.mu.Unlock()
	assert.True(t, exists)
}

func Test_RunOnceWrongKey_FailsCleanly(t *testing.T) {
	h := newHarness(t)
	h.createLog(t, "Breakfast", time.Date(2026, time.July, 1, 8, 0, 0, 0, time.UTC), map[string]float64{"calories": 1})

	h.syncer.Configure(h.srv.URL, "wrong-id", "key-secret")
	err := h.syncer.RunOnce(h.ctx())
	require.Error(t, err, "303 redirect should surface as a failed round, not silent success")
	assert.Equal(t, 1, h.outboxCount(t))
}

func Test_DisabledSync_RoundIsNoop(t *testing.T) {
	h := newHarness(t)
	h.syncer.Configure("", "", "")
	h.createLog(t, "Breakfast", time.Date(2026, time.August, 1, 8, 0, 0, 0, time.UTC), map[string]float64{"calories": 1})

	require.NoError(t, h.syncer.RunOnce(h.ctx()))

	assert.Zero(t, h.fake.countsPosts())
	assert.Equal(t, 1, h.outboxCount(t))
	assert.True(t, h.syncer.Pending(), "unsynced edits without credentials should keep the dot lit")
}

func Test_DayReadTriggersBandReconcile(t *testing.T) {
	h := newHarness(t)
	h.syncer.Start(h.ctx())
	t.Cleanup(h.syncer.Stop)

	day := time.Date(2026, time.September, 10, 8, 0, 0, 0, time.UTC)
	serverID := uuid.NewString()
	h.fake.addServerEntry(serverID, "FromWeb", day)

	logs, err := h.svc.GetLogsForDate(h.ctx(), testUserID, day)
	require.NoError(t, err)
	require.Empty(t, logs, "the read itself must not block on the network")

	eventually(t, "the day read to trigger a band reconcile", func() bool {
		rec, err := h.stg.GetFoodLogEntry(h.ctx(), types.GetFoodLogEntryParams{
			UserID: testUserID,
			ID:     uuid.MustParse(serverID),
		})
		return err == nil && rec.Name == "FromWeb"
	})
}

func Test_BandRequestsCoalesceWhileBusy(t *testing.T) {
	h := newHarness(t)
	h.fake.block = make(chan struct{})
	h.fake.reached = make(chan struct{}, 1)
	h.syncer.Start(h.ctx())
	t.Cleanup(h.syncer.Stop)

	start, end := bandFor(time.Date(2026, time.October, 1, 8, 0, 0, 0, time.UTC))
	h.syncer.RequestBandReconcile(start, end)

	<-h.fake.reached

	h.syncer.RequestBandReconcile(start, end)
	close(h.fake.block)

	eventually(t, "the coalesced re-run after the busy round", func() bool {
		_, _, _, pulls, _, _, _ := h.fake.counts()
		return pulls >= 2
	})
}

func Test_SyncingFlagDuringBandReconcile(t *testing.T) {
	h := newHarness(t)
	h.fake.block = make(chan struct{})
	h.fake.reached = make(chan struct{}, 1)
	h.syncer.Start(h.ctx())
	t.Cleanup(h.syncer.Stop)

	start, end := bandFor(time.Date(2026, time.November, 1, 8, 0, 0, 0, time.UTC))
	h.syncer.RequestBandReconcile(start, end)

	<-h.fake.reached
	assert.True(t, h.syncer.Syncing())

	close(h.fake.block)
	eventually(t, "the band round to finish", func() bool {
		return !h.syncer.Syncing()
	})
}

func Test_SyncingFlagDuringRound(t *testing.T) {
	h := newHarness(t)
	h.fake.block = make(chan struct{})
	h.fake.reached = make(chan struct{}, 1)

	id := h.createLog(t, "Breakfast", time.Date(2026, time.December, 1, 8, 0, 0, 0, time.UTC), map[string]float64{"calories": 1})

	done := make(chan error, 1)
	go func() {
		done <- h.syncer.RunOnce(h.ctx())
	}()

	<-h.fake.reached
	assert.True(t, h.syncer.Syncing())

	close(h.fake.block)
	require.NoError(t, <-done)
	assert.False(t, h.syncer.Syncing())
	assert.True(t, h.isPushed(t, id))
}

func Test_PendingLifecycle(t *testing.T) {
	h := newHarness(t)
	assert.False(t, h.syncer.Pending())

	h.createLog(t, "Breakfast", time.Date(2026, time.December, 1, 8, 0, 0, 0, time.UTC), map[string]float64{"calories": 1})
	assert.True(t, h.syncer.Pending(), "a local edit should light the dot")

	h.runOnce(t)
	assert.False(t, h.syncer.Pending(), "a fully synced state should clear the dot")
}

func Test_DataChanged_FiresOncePerAppliedChange(t *testing.T) {
	h := newHarness(t)
	day := time.Date(2026, time.December, 2, 8, 0, 0, 0, time.UTC)
	serverID := uuid.NewString()
	h.fake.addServerEntry(serverID, "FromWeb", day)

	assert.False(t, h.syncer.DataChanged())

	h.reconcileBand(t, day)
	assert.True(t, h.syncer.DataChanged())
	assert.False(t, h.syncer.DataChanged(), "the event should be drained exactly once")

	h.reconcileBand(t, day)
	assert.False(t, h.syncer.DataChanged(), "a no-change round should not fire")
}

func Test_Repair_FirstRunEnqueuesHistory(t *testing.T) {
	h := newHarness(t)
	when := time.Date(2026, time.September, 1, 8, 0, 0, 0, time.UTC)
	recID, err := h.stg.CreateFoodLogEntry(h.ctx(), types.CreateFoodLogEntryParams{
		UserID:    testUserID,
		Name:      "Pre-sync history",
		Labels:    []string{},
		TimeStart: when,
		TimeEnd:   when.Add(time.Hour),
		Metrics:   map[string]float64{"calories": 5},
	})
	require.NoError(t, err)

	require.Zero(t, h.outboxCount(t))
	require.NoError(t, h.syncer.Repair(h.ctx()))
	assert.Equal(t, 1, h.outboxCount(t))

	h.runOnce(t)

	h.fake.mu.Lock()
	entry := h.fake.entries[recID.String()]
	h.fake.mu.Unlock()
	require.NotNil(t, entry, "first sync should push the whole local history")
	assert.Equal(t, "Pre-sync history", entry.name)
}

func Test_Repair_SkipsRecordsOlderThanWatermark(t *testing.T) {
	h := newHarness(t)
	when := time.Date(2026, time.October, 1, 8, 0, 0, 0, time.UTC)
	_, err := h.stg.CreateFoodLogEntry(h.ctx(), types.CreateFoodLogEntryParams{
		UserID:    testUserID,
		Name:      "Old record",
		Labels:    []string{},
		TimeStart: when,
		TimeEnd:   when.Add(time.Hour),
		Metrics:   map[string]float64{"calories": 5},
	})
	require.NoError(t, err)

	future := time.Now().UTC().Add(time.Hour)
	require.NoError(t, h.syncer.Outbox().SetState(h.ctx(), lastSyncStateKey, future.Format(time.RFC3339Nano)))
	require.NoError(t, h.syncer.Repair(h.ctx()))
	assert.Zero(t, h.outboxCount(t), "records synced before the watermark should not be re-enqueued")

	past := time.Now().UTC().Add(-time.Hour)
	require.NoError(t, h.syncer.Outbox().SetState(h.ctx(), lastSyncStateKey, past.Format(time.RFC3339Nano)))
	require.NoError(t, h.syncer.Repair(h.ctx()))
	assert.Equal(t, 1, h.outboxCount(t))
}

func Test_Repair_DoesNotDuplicateDirtyEntries(t *testing.T) {
	h := newHarness(t)
	h.createLog(t, "Breakfast", time.Date(2026, time.November, 1, 8, 0, 0, 0, time.UTC), map[string]float64{"calories": 1})

	require.NoError(t, h.syncer.Repair(h.ctx()))
	assert.Equal(t, 1, h.outboxCount(t))
}
