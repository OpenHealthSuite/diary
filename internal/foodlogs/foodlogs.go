package foodlogs

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	storage "github.com/openhealthsuite/diary/internal/storage/types"
)

var (
	ErrNotFound = errors.New("food log entry not found")
	ErrDeleted  = errors.New("food log entry deleted")
)

type UserFoodLog struct {
	ID        string
	UserID    string
	Name      string
	Metrics   map[string]float64
	Labels    []string
	TimeStart time.Time
	TimeEnd   time.Time

	CreatedAt time.Time
	UpdatedAt time.Time
}

type UserFoodLogUpdate struct {
	Name      *string
	Metrics   *map[string]float64
	Labels    *[]string
	TimeStart *time.Time
	TimeEnd   *time.Time
}

func FromStorage(stg storage.UserFoodlogentry) UserFoodLog {
	return UserFoodLog{
		ID:        stg.ID.String(),
		UserID:    stg.UserID,
		Name:      stg.Name,
		Metrics:   stg.Metrics,
		Labels:    stg.Labels,
		TimeStart: stg.TimeStart,
		TimeEnd:   stg.TimeEnd,

		CreatedAt: stg.CreatedAt,
		UpdatedAt: stg.UpdatedAt,
	}
}

type FoodLogService interface {
	// Gets logs for a single day
	GetLogsForDate(c context.Context, userId string, date time.Time) ([]UserFoodLog, error)
	GetLogsBetweenDateTimes(c context.Context, userId string, sd, ed time.Time) ([]UserFoodLog, error)

	GetLog(c context.Context, userId string, id string) (*UserFoodLog, error)
	UpdateLog(c context.Context, userId string, id string, update UserFoodLogUpdate) error
	DeleteLog(c context.Context, userId string, id string) error
}

type internalFoodLogService struct {
	storage storage.Storage
}

func NewFoodLogService(strg storage.Storage) (FoodLogService, error) {
	return &internalFoodLogService{
		storage: strg,
	}, nil
}

func mapStorageError(err error) error {
	if errors.Is(err, storage.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

// GetLog implements [FoodLogService].
func (sts *internalFoodLogService) GetLog(c context.Context, userId string, id string) (*UserFoodLog, error) {
	uuid, err := uuid.Parse(id)
	if err != nil {
		return nil, err
	}
	entry, err := sts.storage.GetFoodLogEntry(c, storage.GetFoodLogEntryParams{
		UserID: userId,
		ID:     uuid,
	})
	if err != nil {
		return nil, mapStorageError(err)
	}

	if entry.DeletedAt != nil {
		return nil, ErrDeleted
	}

	ffl := FromStorage(*entry)

	return &ffl, nil
}

// UpdateLog implements [FoodLogService].
func (sts *internalFoodLogService) UpdateLog(c context.Context, userId string, id string, update UserFoodLogUpdate) error {
	uuid, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	entry, err := sts.storage.GetFoodLogEntry(c, storage.GetFoodLogEntryParams{
		UserID: userId,
		ID:     uuid,
	})
	if err != nil {
		return mapStorageError(err)
	}

	if entry.DeletedAt != nil {
		return ErrDeleted
	}

	name := entry.Name
	if update.Name != nil {
		name = *update.Name
	}
	labels := entry.Labels
	if update.Labels != nil {
		labels = *update.Labels
	}
	tsStart := entry.TimeStart
	if update.TimeStart != nil {
		tsStart = *update.TimeStart
	}
	tsEnd := entry.TimeEnd
	if update.TimeEnd != nil {
		tsEnd = *update.TimeEnd
	}

	metrics := entry.Metrics
	if update.Metrics != nil {
		metrics = *update.Metrics
	}

	if err := sts.storage.UpdateFoodLogEntry(c, storage.UpdateFoodLogEntryParams{
		UserID:    userId,
		ID:        uuid,
		Name:      name,
		Labels:    labels,
		TimeStart: tsStart,
		TimeEnd:   tsEnd,
		Metrics:   metrics,
	}); err != nil {
		return mapStorageError(err)
	}
	return nil
}

// DeleteLog implements [FoodLogService].
func (sts *internalFoodLogService) DeleteLog(c context.Context, userId string, id string) error {
	uuid, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	return sts.storage.DeleteFoodLogEntry(c, storage.DeleteFoodLogEntryParams{
		UserID: userId,
		ID:     uuid,
	})
}

func (sts *internalFoodLogService) GetLogsForDate(c context.Context, userId string, date time.Time) ([]UserFoodLog, error) {
	startDate := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	endDate := startDate.AddDate(0, 0, 1)

	entries, err := sts.storage.QueryFoodLogEntries(c, storage.QueryFoodLogEntriesParams{
		UserID:    userId,
		TimeStart: startDate,
		TimeEnd:   endDate,
	})
	if err != nil {
		return nil, err
	}

	var result []UserFoodLog
	for _, entry := range entries {
		result = append(result, FromStorage(entry))
	}

	// Sort by time
	sort.Slice(result, func(i, j int) bool {
		return result[i].TimeStart.Before(result[j].TimeStart)
	})

	return result, nil
}

// GetLogsBetweenDates implements [FoodLogService].
func (sts *internalFoodLogService) GetLogsBetweenDateTimes(c context.Context, userId string, sd time.Time, ed time.Time) ([]UserFoodLog, error) {

	entries, err := sts.storage.QueryFoodLogEntries(c, storage.QueryFoodLogEntriesParams{
		UserID:    userId,
		TimeStart: sd,
		TimeEnd:   ed,
	})
	if err != nil {
		return nil, err
	}

	var result []UserFoodLog
	for _, entry := range entries {
		result = append(result, FromStorage(entry))
	}

	// Sort by time
	sort.Slice(result, func(i, j int) bool {
		return result[i].TimeStart.Before(result[j].TimeStart)
	})

	return result, nil
}
