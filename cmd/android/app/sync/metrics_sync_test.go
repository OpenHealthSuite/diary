package sync

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testDay(day int) time.Time {
	return time.Date(2026, time.December, day, 8, 0, 0, 0, time.UTC)
}

func localMetricsBlob(t *testing.T, h *harness) string {
	t.Helper()
	cfg, err := h.stg.GetUserConfig(h.ctx(), types.GetUserConfigParams{UserID: testUserID, ID: "metrics"})
	if err != nil {
		require.ErrorIs(t, err, types.ErrNotFound)
		return ""
	}
	return string(cfg.ConfigValue)
}

func metricsMap(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &m))
	return m
}

func Test_Metrics_LocalChangeIsPushed(t *testing.T) {
	h := newHarness(t)

	require.NoError(t, h.svc.CreateMetric(h.ctx(), testUserID, "Sugar"))
	require.NotEmpty(t, localMetricsBlob(t, h))

	h.runOnce(t)

	require.NotEmpty(t, h.fake.metricsCfgString(), "local metric change should reach the server")
	parsed := metricsMap(t, h.fake.metricsCfgString())
	require.Contains(t, parsed, "sugar")
	assert.Equal(t, "Sugar", parsed["sugar"].(map[string]any)["label"])

	watermark, err := h.syncer.Outbox().GetState(h.ctx(), metricsStateKey)
	require.NoError(t, err)
	assert.NotEmpty(t, watermark)
	assert.False(t, h.syncer.Pending())
	assert.False(t, h.syncer.DataChanged(), "pushing metrics does not change local data")
}

func Test_Metrics_ServerBlobIsPulledLocally(t *testing.T) {
	h := newHarness(t)
	h.fake.setMetricsConfig(`{"protein":{"label":"Protein","priority":0}}`)

	h.runOnce(t)

	assert.JSONEq(t, `{"protein":{"label":"Protein","priority":0}}`, localMetricsBlob(t, h))
	assert.True(t, h.syncer.DataChanged(), "applying a server metric config is a local data change")
}

func Test_Metrics_ConvergedRoundsDoNotRePush(t *testing.T) {
	h := newHarness(t)
	require.NoError(t, h.svc.CreateMetric(h.ctx(), testUserID, "Sugar"))

	h.runOnce(t)
	_, _, _, _, _, puts1, gets1 := h.fake.counts()

	h.runOnce(t)
	_, _, _, _, _, puts2, _ := h.fake.counts()

	assert.Equal(t, puts1, puts2, "a converged blob should not be pushed again")
	assert.NotEqual(t, 0, gets1, "the first round should have fetched the server config")
	assert.False(t, h.syncer.DataChanged())
}

func Test_Metrics_DivergencePushesLocalFirst(t *testing.T) {
	h := newHarness(t)
	h.fake.setMetricsConfig(`{"protein":{"label":"Protein","priority":0}}`)
	require.NoError(t, h.svc.CreateMetric(h.ctx(), testUserID, "Sugar"))

	h.runOnce(t)

	local := metricsMap(t, localMetricsBlob(t, h))
	remote := metricsMap(t, h.fake.metricsCfgString())
	assert.Equal(t, local, remote, "arrival-order starting point: the local blob is pushed before the pull, so local wins the divergence")
	require.Contains(t, remote, "sugar")
	assert.NotContains(t, remote, "protein", "the server-side version is clobbered by the local push")
}

func Test_Metrics_CorruptServerBlobFailsRoundButRecovers(t *testing.T) {
	h := newHarness(t)
	h.fake.setMetricsConfig(`[1,2,3]`)
	h.createLog(t, "Breakfast", testDay(1), map[string]float64{"calories": 1})

	err := h.syncer.RunOnce(h.ctx())
	require.Error(t, err, "a server config that is not a metrics configuration should fail the round")

	h.fake.setMetricsConfig(`{"protein":{"label":"Protein","priority":0}}`)
	h.runOnce(t)
	assert.JSONEq(t, `{"protein":{"label":"Protein","priority":0}}`, localMetricsBlob(t, h))
}

func Test_Metrics_NoLocalConfigAndNoServerConfig_StaysConverged(t *testing.T) {
	h := newHarness(t)
	h.runOnce(t)
	assert.Empty(t, localMetricsBlob(t, h))
	assert.Empty(t, h.fake.metricsCfgString())
	assert.False(t, h.syncer.Pending())
	assert.False(t, h.syncer.DataChanged())
}
