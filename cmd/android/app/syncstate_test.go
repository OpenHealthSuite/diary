package app

import (
	"testing"
	"time"

	"github.com/openhealthsuite/diary/cmd/android/app/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSyncSource struct {
	dataChanged bool
	pending     bool
	syncing     bool
}

func (f *fakeSyncSource) DataChanged() bool {
	if f.dataChanged {
		f.dataChanged = false
		return true
	}
	return false
}

func (f *fakeSyncSource) Pending() bool { return f.pending }
func (f *fakeSyncSource) Syncing() bool { return f.syncing }

func Test_PollSync_NoSourceIsNoop(t *testing.T) {
	st := newTestState(t)
	st.PollSync()
	assert.False(t, st.SyncPending)
	assert.False(t, st.SyncInFlight)
}

func Test_PollSync_UpdatesStatusFlags(t *testing.T) {
	st := newTestState(t)
	src := &fakeSyncSource{pending: true, syncing: true}
	st.SetSyncSource(src)

	st.PollSync()
	assert.True(t, st.SyncPending)
	assert.True(t, st.SyncInFlight)

	src.pending = false
	src.syncing = false
	st.PollSync()
	assert.False(t, st.SyncPending)
	assert.False(t, st.SyncInFlight)
}

func Test_PollSync_RefreshesLocalStateWhenSyncChangedData(t *testing.T) {
	st := newTestState(t)
	src := &fakeSyncSource{}
	st.SetSyncSource(src)

	start := time.Date(st.CurrentDay.Year(), st.CurrentDay.Month(), st.CurrentDay.Day(), 8, 0, 0, 0, time.UTC)
	_, err := st.svc.CreateLog(t.Context(), "test-user", service.UserFoodLog{
		Name:      "Synced in from server",
		Labels:    []string{},
		TimeStart: start,
		TimeEnd:   start.Add(time.Hour),
		Metrics:   map[string]float64{"calories": 1},
	})
	require.NoError(t, err)
	assert.Empty(t, st.Logs, "the screen has not polled yet")

	src.dataChanged = true
	st.PollSync()

	require.Len(t, st.Logs, 1)
	assert.Equal(t, "Synced in from server", st.Logs[0].Name)
	assert.False(t, src.dataChanged)
}

func Test_OnServerConfigSaved_FiresWithSavedConfig(t *testing.T) {
	st, _ := newServerTestState(t)

	var fired int
	var got ServerConfig
	st.OnServerConfigSaved = func(cfg ServerConfig) {
		fired++
		got = cfg
	}

	srv := fakeDiaryServer(t, okLogs)
	st.TestServer(srv.URL+"/", "key-id", "key-secret")
	awaitServerTest(t, st)

	require.Equal(t, 1, fired)
	assert.Equal(t, ServerConfig{URL: srv.URL, KeyID: "key-id", Secret: "key-secret"}, got)
}

func Test_OnServerConfigSaved_DoesNotFireWithoutConnectedProbe(t *testing.T) {
	st, _ := newServerTestState(t)

	fired := 0
	st.OnServerConfigSaved = func(cfg ServerConfig) { fired++ }

	srv := fakeDiaryServer(t, redirectLogs)
	st.TestServer(srv.URL, "", "")
	awaitServerTest(t, st)

	assert.Zero(t, fired)
}
