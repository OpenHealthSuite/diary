package sync

import (
	"context"
	"log"
	"time"

	"github.com/openhealthsuite/diary/cmd/android/app/service"
)

type OutboxService struct {
	inner      service.Service
	outbox     *Outbox
	kick       func()
	onBandRead func(start time.Time, end time.Time)
}

func NewOutboxService(inner service.Service, outbox *Outbox, kick func(), onBandRead func(start, end time.Time)) *OutboxService {
	return &OutboxService{inner: inner, outbox: outbox, kick: kick, onBandRead: onBandRead}
}

func (o *OutboxService) CreateLog(ctx context.Context, userID string, entry service.UserFoodLog) (string, error) {
	id, err := o.inner.CreateLog(ctx, userID, entry)
	if err != nil {
		return "", err
	}
	o.markDirty(ctx, id)
	return id, nil
}

func (o *OutboxService) UpdateLog(ctx context.Context, userID string, id string, update service.UserFoodLogUpdate) error {
	if err := o.inner.UpdateLog(ctx, userID, id, update); err != nil {
		return err
	}
	o.markDirty(ctx, id)
	return nil
}

func (o *OutboxService) DeleteLog(ctx context.Context, userID string, id string) error {
	if err := o.inner.DeleteLog(ctx, userID, id); err != nil {
		return err
	}
	o.markDeleted(ctx, id)
	return nil
}

func (o *OutboxService) CreateMetric(ctx context.Context, userID string, label string) error {
	if err := o.inner.CreateMetric(ctx, userID, label); err != nil {
		return err
	}
	o.kick()
	return nil
}

func (o *OutboxService) UpdateMetricLabel(ctx context.Context, userID string, key string, label string) error {
	if err := o.inner.UpdateMetricLabel(ctx, userID, key, label); err != nil {
		return err
	}
	o.kick()
	return nil
}

func (o *OutboxService) DeleteMetric(ctx context.Context, userID string, key string) error {
	if err := o.inner.DeleteMetric(ctx, userID, key); err != nil {
		return err
	}
	o.kick()
	return nil
}

func (o *OutboxService) GetLogsForDate(ctx context.Context, userID string, date time.Time) ([]service.UserFoodLog, error) {
	logs, err := o.inner.GetLogsForDate(ctx, userID, date)
	if err != nil {
		return nil, err
	}
	if o.onBandRead != nil {
		start := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
		o.onBandRead(start, start.AddDate(0, 0, 1))
	}
	return logs, nil
}

func (o *OutboxService) GetLog(ctx context.Context, userID string, id string) (*service.UserFoodLog, error) {
	return o.inner.GetLog(ctx, userID, id)
}

func (o *OutboxService) GetUserMetrics(ctx context.Context, userID string) (*service.MetricsConfig, error) {
	return o.inner.GetUserMetrics(ctx, userID)
}

func (o *OutboxService) GetTopMetric(cfg service.MetricsConfig) *service.TopMetric {
	return o.inner.GetTopMetric(cfg)
}

func (o *OutboxService) markDirty(ctx context.Context, id string) {
	if err := o.outbox.Enqueue(ctx, id, KindUpsert); err != nil {
		log.Printf("sync: failed to queue %s: %v", id, err)
	}
	o.kick()
}

func (o *OutboxService) markDeleted(ctx context.Context, id string) {
	if err := o.outbox.EnqueueDelete(ctx, id); err != nil {
		log.Printf("sync: failed to queue delete of %s: %v", id, err)
	}
	o.kick()
}
