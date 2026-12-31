package foodlogs

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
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

	CreateLog(c context.Context, userId string, entry UserFoodLog) (string, error)
	GetLog(c context.Context, userId string, id string) (*UserFoodLog, error)
	UpdateLog(c context.Context, userId string, id string, update UserFoodLogUpdate) error
	DeleteLog(c context.Context, userId string, id string) error
	ExportLogs(c context.Context, userId string) (*os.File, error)
	PurgeLogs(c context.Context, userId string) error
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

// CreateLog implements [FoodLogService].
func (sts *internalFoodLogService) CreateLog(c context.Context, userId string, entry UserFoodLog) (string, error) {
	id, err := sts.storage.CreateFoodLogEntry(c, storage.CreateFoodLogEntryParams{
		UserID:    userId,
		ID:        entry.ID,
		Name:      entry.Name,
		Labels:    entry.Labels,
		TimeStart: entry.TimeStart,
		TimeEnd:   entry.TimeEnd,
		Metrics:   entry.Metrics,
	})
	if err != nil {
		return "", err
	}
	return id.String(), nil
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

// ExportLogs implements [FoodLogService].
func (sts *internalFoodLogService) ExportLogs(c context.Context, userId string) (*os.File, error) {
	entries, err := sts.storage.ExportFoodLogEntries(c, userId)
	if err != nil {
		return nil, err
	}

	file, err := os.CreateTemp("", "foodlogs-export-*.csv")
	if err != nil {
		return nil, err
	}

	if err := writeExportCSV(file, entries); err != nil {
		file.Close()
		os.Remove(file.Name())
		return nil, err
	}

	if _, err := file.Seek(0, 0); err != nil {
		file.Close()
		os.Remove(file.Name())
		return nil, err
	}
	return file, nil
}

func writeExportCSV(file *os.File, entries []storage.UserFoodlogentry) error {
	writer := csv.NewWriter(file)
	if err := writer.Write([]string{"id", "name", "timeStart", "timeEnd", "metrics", "labels"}); err != nil {
		return err
	}
	for _, entry := range entries {
		metricsJSON, _ := json.Marshal(entry.Metrics)
		labelsJSON, _ := json.Marshal(entry.Labels)
		if err := writer.Write([]string{
			entry.ID.String(),
			entry.Name,
			entry.TimeStart.Format("2006-01-02T15:04:05Z"),
			entry.TimeEnd.Format("2006-01-02T15:04:05Z"),
			string(metricsJSON),
			string(labelsJSON),
		}); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

// PurgeLogs implements [FoodLogService].
func (sts *internalFoodLogService) PurgeLogs(c context.Context, userId string) error {
	return sts.storage.PurgeFoodLogEntries(c, userId)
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
