package metrics_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/metrics"
	"github.com/openhealthsuite/diary/internal/storage"
	"github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMetrics(xt *testing.T) {

	tsg, err := storage.NewStorage(&config.ServerConfiguration{
		SqliteFile: ":memory:",
	})
	require.NoError(xt, err)

	mcn, err := metrics.NewMetricsProvider(tsg)

	require.NoError(xt, err)

	xt.Run("Nothing stored - gets default", func(t *testing.T) {
		dlf, err := mcn.GetUserMetrics(t.Context(), uuid.NewString())
		require.NoError(t, err)
		assert.Equal(t, metrics.DefaultMetrics, *dlf)
	})

	xt.Run("Already stored - gets", func(t *testing.T) {
		userid := uuid.NewString()

		mtrcs := metrics.MetricsConfig{
			"watcher": metrics.MetricConfig{
				Label:    "WooHoo",
				Priority: 3,
			},
		}
		bts, err := json.Marshal(mtrcs)
		require.NoError(t, err)
		err = tsg.StoreUserConfig(t.Context(), types.StoreUserConfigParams{
			UserID:      userid,
			ID:          "metrics",
			ConfigValue: bts,
		})
		require.NoError(t, err)

		dlf, err := mcn.GetUserMetrics(t.Context(), userid)
		require.NoError(t, err)
		assert.Equal(t, mtrcs, *dlf)
	})

	xt.Run("CreateMetric derives the key and appends the priority", func(t *testing.T) {
		userid := uuid.NewString()

		require.NoError(t, mcn.CreateMetric(t.Context(), userid, "My New Metric"))

		mtrcs, err := mcn.GetUserMetrics(t.Context(), userid)
		require.NoError(t, err)
		assert.Equal(t, metrics.MetricConfig{
			Label:    "My New Metric",
			Priority: 1,
		}, (*mtrcs)["my_new_metric"])
		assert.Equal(t, metrics.MetricConfig{Label: "Calories", Priority: 0}, (*mtrcs)["calories"])
		assert.Len(t, *mtrcs, 2)
	})

	xt.Run("CreateMetric on an existing key overwrites the label and bumps the priority", func(t *testing.T) {
		userid := uuid.NewString()
		storeMetrics(t, tsg, userid, metrics.MetricsConfig{
			"calories": {Label: "Old Label", Priority: 5},
		})

		require.NoError(t, mcn.CreateMetric(t.Context(), userid, "Calories"))

		mtrcs, err := mcn.GetUserMetrics(t.Context(), userid)
		require.NoError(t, err)
		assert.Equal(t, metrics.MetricsConfig{
			"calories": {Label: "Calories", Priority: 6},
		}, *mtrcs)
	})

	xt.Run("UpdateMetricLabel updates an existing key and no-ops an absent one", func(t *testing.T) {
		userid := uuid.NewString()
		storeMetrics(t, tsg, userid, metrics.MetricsConfig{
			"watcher": {Label: "WooHoo", Priority: 3},
			"other":   {Label: "Other", Priority: 1},
		})

		require.NoError(t, mcn.UpdateMetricLabel(t.Context(), userid, "watcher", "Renamed"))
		require.NoError(t, mcn.UpdateMetricLabel(t.Context(), userid, "absent", "Whatever"))

		mtrcs, err := mcn.GetUserMetrics(t.Context(), userid)
		require.NoError(t, err)
		assert.Equal(t, metrics.MetricsConfig{
			"watcher": {Label: "Renamed", Priority: 3},
			"other":   {Label: "Other", Priority: 1},
		}, *mtrcs)
	})

	xt.Run("DeleteMetric removes an existing key and no-ops an absent one", func(t *testing.T) {
		userid := uuid.NewString()
		storeMetrics(t, tsg, userid, metrics.MetricsConfig{
			"watcher": {Label: "WooHoo", Priority: 3},
		})

		require.NoError(t, mcn.DeleteMetric(t.Context(), userid, "watcher"))
		require.NoError(t, mcn.DeleteMetric(t.Context(), userid, "absent"))

		mtrcs, err := mcn.GetUserMetrics(t.Context(), userid)
		require.NoError(t, err)
		assert.Equal(t, metrics.MetricsConfig{}, *mtrcs)
	})

	xt.Run("Mutations never touch the shared default config", func(t *testing.T) {
		assert.Equal(t, metrics.MetricsConfig{
			"calories": {Label: "Calories", Priority: 0},
		}, metrics.DefaultMetrics)
	})

	xt.Run("Top Metric", func(t *testing.T) {

		mtrcs := metrics.MetricsConfig{
			"two": metrics.MetricConfig{
				Label:    "Two",
				Priority: 2,
			},
			"zero": metrics.MetricConfig{
				Label:    "Zero",
				Priority: 0,
			},
			"three": metrics.MetricConfig{
				Label:    "Three",
				Priority: 3,
			},
			"one": metrics.MetricConfig{
				Label:    "One",
				Priority: 1,
			},
		}

		tp := mcn.GetTopMetric(mtrcs)

		assert.Equal(t, "zero", tp.Key)
		assert.Equal(t, "Zero", tp.Label)
	})
}

func storeMetrics(t *testing.T, strg types.Storage, userid string, mtrcs metrics.MetricsConfig) {
	t.Helper()
	bts, err := json.Marshal(mtrcs)
	require.NoError(t, err)
	err = strg.StoreUserConfig(t.Context(), types.StoreUserConfigParams{
		UserID:      userid,
		ID:          "metrics",
		ConfigValue: bts,
	})
	require.NoError(t, err)
}
