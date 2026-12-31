package sync

// Metrics configuration sync is a deliberate starting point, not a finished
// design. The server stores the metrics config as one opaque JSON blob
// (user_config id "metrics") with no timestamps of its own, so there is no
// field-level merge and no true last-write-wins clock: two devices editing
// different metrics at the same time will converge on whichever blob the
// syncer pushes first in the round, and the other side's edit is lost.
//
// The rule implemented here is arrival-order convergence against a local
// watermark of the last-synced blob:
//
//   - if the local blob differs from the watermark, push it and move the
//     watermark to it (the push happens before the pull, so local wins the
//     first round after a divergence);
//   - then fetch the server blob and, if it differs from the watermark,
//     store it locally and move the watermark to it.
//
// Blobs are compared byte-for-byte; both sides write them with
// encoding/json (sorted map keys, no insignificant whitespace), which makes
// the comparison stable. If this ever needs to be stronger, the upgrade path
// is per-key merging or a versioned config record - both need server changes.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/openhealthsuite/diary/pkg/client"
)

const metricsConfigID = "metrics"

const metricsStateKey = "metrics_synced"

func (s *Syncer) syncMetrics(ctx context.Context, cl *client.ClientWithResponses) (bool, error) {
	changed := false

	localBlob, err := s.localMetricsBlob(ctx)
	if err != nil {
		return false, err
	}
	watermark, err := s.outbox.GetState(ctx, metricsStateKey)
	if err != nil {
		return false, err
	}

	if localBlob != "" && localBlob != watermark {
		if err := s.pushMetrics(ctx, cl, localBlob); err != nil {
			return changed, err
		}
		if err := s.outbox.SetState(ctx, metricsStateKey, localBlob); err != nil {
			return changed, err
		}
		watermark = localBlob
	}

	serverBlob, found, err := s.fetchMetrics(ctx, cl)
	if err != nil {
		return changed, err
	}
	if found && serverBlob != watermark {
		if err := s.stg.StoreUserConfig(ctx, types.StoreUserConfigParams{
			UserID:      s.userID,
			ID:          metricsConfigID,
			ConfigValue: []byte(serverBlob),
		}); err != nil {
			return changed, err
		}
		if err := s.outbox.SetState(ctx, metricsStateKey, serverBlob); err != nil {
			return changed, err
		}
		changed = true
	}

	return changed, nil
}

func (s *Syncer) localMetricsBlob(ctx context.Context) (string, error) {
	cfg, err := s.stg.GetUserConfig(ctx, types.GetUserConfigParams{
		UserID: s.userID,
		ID:     metricsConfigID,
	})
	if err != nil {
		if errors.Is(err, types.ErrNotFound) {
			return "", nil
		}
		return "", err
	}
	return string(cfg.ConfigValue), nil
}

func (s *Syncer) pushMetrics(ctx context.Context, cl *client.ClientWithResponses, blob string) error {
	var mc client.MetricsConfiguration
	if err := json.Unmarshal([]byte(blob), &mc); err != nil {
		return fmt.Errorf("metrics: local blob is not a metrics configuration: %w", err)
	}
	var value client.ConfigurationValue
	if err := value.FromMetricsConfiguration(mc); err != nil {
		return err
	}

	resp, err := cl.StoreUserConfigWithResponse(ctx, metricsConfigID, &client.StoreUserConfigParams{}, value)
	if err != nil {
		return fmt.Errorf("metrics push: %w", err)
	}
	defer resp.HTTPResponse.Body.Close()

	if resp.HTTPResponse.StatusCode != http.StatusOK {
		return fmt.Errorf("metrics push: server answered %d", resp.HTTPResponse.StatusCode)
	}
	return nil
}

func (s *Syncer) fetchMetrics(ctx context.Context, cl *client.ClientWithResponses) (string, bool, error) {
	resp, err := cl.GetUserConfigWithResponse(ctx, metricsConfigID)
	if err != nil {
		return "", false, fmt.Errorf("metrics pull: %w", err)
	}
	defer resp.HTTPResponse.Body.Close()

	switch resp.HTTPResponse.StatusCode {
	case http.StatusOK:
		if resp.JSON200 == nil {
			return "", false, fmt.Errorf("metrics pull: empty response")
		}
		mc, err := resp.JSON200.Value.AsMetricsConfiguration()
		if err != nil {
			return "", false, fmt.Errorf("metrics pull: server config is not a metrics configuration: %w", err)
		}
		raw, err := json.Marshal(mc)
		if err != nil {
			return "", false, err
		}
		return string(raw), true, nil
	case http.StatusNotFound:
		return "", false, nil
	default:
		return "", false, fmt.Errorf("metrics pull: server answered %d", resp.HTTPResponse.StatusCode)
	}
}

func (s *Syncer) metricsConverged(ctx context.Context) (bool, error) {
	localBlob, err := s.localMetricsBlob(ctx)
	if err != nil {
		return false, err
	}
	watermark, err := s.outbox.GetState(ctx, metricsStateKey)
	if err != nil {
		return false, err
	}
	return localBlob == watermark, nil
}
