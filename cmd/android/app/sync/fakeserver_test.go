package sync

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/apikeys"
)

type fakeEntry struct {
	id        string
	name      string
	labels    []string
	metrics   map[string]float64
	start     time.Time
	end       time.Time
	createdAt time.Time
	updatedAt time.Time
	deletedAt *time.Time
}

type fakeDiary struct {
	mu sync.Mutex

	entries    map[string]*fakeEntry
	metricsCfg string

	authID       string
	authSecret   string
	requiresAuth bool

	now func() time.Time

	block   chan struct{}
	reached chan struct{}

	posts      int
	puts       int
	deletes    int
	pulls      int
	probes     int
	metricPuts int
	metricGets int
}

func newFakeDiary() *fakeDiary {
	return &fakeDiary{
		entries: map[string]*fakeEntry{},
		now:     func() time.Time { return time.Now().UTC() },
	}
}

func (f *fakeDiary) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/logs", f.handleLogsRoot)
	mux.HandleFunc("/logs/", f.handleLogByID)
	mux.HandleFunc("/config/metrics", f.handleMetrics)
	return mux
}

func (f *fakeDiary) authorized(r *http.Request) bool {
	f.mu.Lock()
	requires := f.requiresAuth
	id, secret := f.authID, f.authSecret
	f.mu.Unlock()
	if !requires {
		return true
	}
	return r.Header.Get(apikeys.ApiKeyIdHeader) == id && r.Header.Get(apikeys.ApiKeySecretHeader) == secret
}

func (f *fakeDiary) blockIfNeeded() {
	f.mu.Lock()
	block := f.block
	reached := f.reached
	f.mu.Unlock()
	if block == nil {
		return
	}
	if reached != nil {
		select {
		case reached <- struct{}{}:
		default:
		}
	}
	<-block
}

func (f *fakeDiary) handleLogsRoot(w http.ResponseWriter, r *http.Request) {
	f.blockIfNeeded()
	if !f.authorized(r) {
		http.Redirect(w, r, "/auth/login", http.StatusSeeOther)
		return
	}
	switch r.Method {
	case http.MethodPost:
		f.handleCreate(w, r)
	case http.MethodGet:
		f.handleList(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (f *fakeDiary) handleCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID      *string            `json:"id"`
		Name    string             `json:"name"`
		Labels  []string           `json:"labels"`
		Metrics map[string]float64 `json:"metrics"`
		Time    struct {
			Start time.Time `json:"start"`
			End   time.Time `json:"end"`
		} `json:"time"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeFakeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "bad body"})
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.posts++

	id := ""
	if body.ID != nil {
		id = *body.ID
	}
	if id == "" {
		id = uuid.NewString()
	}
	if _, exists := f.entries[id]; exists {
		writeFakeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "duplicate id"})
		return
	}
	now := f.now()
	f.entries[id] = &fakeEntry{
		id:        id,
		name:      body.Name,
		labels:    body.Labels,
		metrics:   body.Metrics,
		start:     body.Time.Start,
		end:       body.Time.End,
		createdAt: now,
		updatedAt: now,
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(id))
}

func (f *fakeDiary) handleList(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pulls++

	query := r.URL.Query()
	var sd, ed *time.Time
	if v := query.Get("startDate"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			sd = &t
		}
	}
	if v := query.Get("endDate"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			ed = &t
		}
	}

	now := f.now()
	out := []map[string]any{}
	for _, e := range f.entries {
		if e.deletedAt != nil {
			continue
		}
		if sd != nil && ed != nil {
			if e.start.Before(*sd) || e.end.After(*ed) {
				continue
			}
		} else if e.start.Year() != now.Year() || e.start.YearDay() != now.YearDay() {
			continue
		}
		out = append(out, f.entryJSON(e))
	}
	writeFakeJSON(w, http.StatusOK, out)
}

func (f *fakeDiary) handleLogByID(w http.ResponseWriter, r *http.Request) {
	f.blockIfNeeded()
	if !f.authorized(r) {
		http.Redirect(w, r, "/auth/login", http.StatusSeeOther)
		return
	}
	id := r.URL.Path[len("/logs/"):]
	f.mu.Lock()
	defer f.mu.Unlock()

	entry, exists := f.entries[id]

	switch r.Method {
	case http.MethodGet:
		f.probes++
		if !exists {
			writeFakeJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": "not found"})
			return
		}
		if entry.deletedAt != nil {
			writeFakeJSON(w, http.StatusGone, map[string]any{"code": 410, "message": "gone"})
			return
		}
		writeFakeJSON(w, http.StatusOK, f.entryJSON(entry))
	case http.MethodPut:
		f.puts++
		var body struct {
			Name    *string             `json:"name"`
			Labels  *[]string           `json:"labels"`
			Metrics *map[string]float64 `json:"metrics"`
			Time    *struct {
				Start time.Time `json:"start"`
				End   time.Time `json:"end"`
			} `json:"time"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeFakeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "bad body"})
			return
		}
		if !exists {
			writeFakeJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": "not found"})
			return
		}
		if entry.deletedAt != nil {
			writeFakeJSON(w, http.StatusGone, map[string]any{"code": 410, "message": "gone"})
			return
		}
		if body.Name != nil {
			entry.name = *body.Name
		}
		if body.Labels != nil {
			entry.labels = *body.Labels
		}
		if body.Metrics != nil {
			entry.metrics = *body.Metrics
		}
		if body.Time != nil {
			entry.start = body.Time.Start
			entry.end = body.Time.End
		}
		entry.updatedAt = f.now()
		writeFakeJSON(w, http.StatusOK, f.entryJSON(entry))
	case http.MethodDelete:
		f.deletes++
		if !exists {
			writeFakeJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": "not found"})
			return
		}
		if entry.deletedAt != nil {
			writeFakeJSON(w, http.StatusGone, map[string]any{"code": 410, "message": "gone"})
			return
		}
		now := f.now()
		entry.deletedAt = &now
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (f *fakeDiary) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if !f.authorized(r) {
		http.Redirect(w, r, "/auth/login", http.StatusSeeOther)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	switch r.Method {
	case http.MethodGet:
		f.metricGets++
		if f.metricsCfg == "" {
			writeFakeJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": "not found"})
			return
		}
		var value any
		if err := json.Unmarshal([]byte(f.metricsCfg), &value); err != nil {
			writeFakeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "corrupt config"})
			return
		}
		writeFakeJSON(w, http.StatusOK, map[string]any{"id": "metrics", "value": value})
	case http.MethodPut:
		f.metricPuts++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeFakeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "bad body"})
			return
		}
		raw, err := json.Marshal(body)
		if err != nil {
			writeFakeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "marshal"})
			return
		}
		f.metricsCfg = string(raw)
		w.WriteHeader(http.StatusOK)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (f *fakeDiary) entryJSON(e *fakeEntry) map[string]any {
	metrics := e.metrics
	if metrics == nil {
		metrics = map[string]float64{}
	}
	labels := e.labels
	if labels == nil {
		labels = []string{}
	}
	return map[string]any{
		"id":        e.id,
		"name":      e.name,
		"labels":    labels,
		"metrics":   metrics,
		"time":      map[string]any{"start": e.start, "end": e.end},
		"createdAt": e.createdAt,
		"updatedAt": e.updatedAt,
	}
}

func writeFakeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (f *fakeDiary) setEntry(id string, mutate func(*fakeEntry)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	mutate(f.entries[id])
}

func (f *fakeDiary) addServerEntry(id string, name string, updatedAt time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries[id] = &fakeEntry{
		id:        id,
		name:      name,
		createdAt: updatedAt.Add(-time.Hour),
		updatedAt: updatedAt,
		start:     updatedAt,
		end:       updatedAt.Add(time.Hour),
		metrics:   map[string]float64{"calories": 1},
		labels:    []string{},
	}
}

func (f *fakeDiary) hardDelete(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.entries, id)
}

func (f *fakeDiary) tombstone(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	f.entries[id].deletedAt = &now
}

func (f *fakeDiary) counts() (posts, puts, deletes, pulls, probes, metricPuts, metricGets int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.posts, f.puts, f.deletes, f.pulls, f.probes, f.metricPuts, f.metricGets
}

func (f *fakeDiary) countsPosts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.posts
}

func (f *fakeDiary) setMetricsConfig(cfg string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.metricsCfg = cfg
}

func (f *fakeDiary) metricsCfgString() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.metricsCfg
}
