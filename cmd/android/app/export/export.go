package export

import (
	"context"
	"os"

	"github.com/openhealthsuite/diary/internal/foodlogs"
	sqlite "github.com/openhealthsuite/diary/internal/storage/sqlite3"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

const (
	CSVFileName      = "food_logs.csv"
	CSVFileMimeType  = "text/csv"
	DatabaseFileName = "diary.sqlite"
	DatabaseMimeType = "application/octet-stream"
)

type Sink interface {
	Save(srcPath, displayName, mimeType string) (location string, err error)
}

type Service struct {
	foodLogs foodlogs.FoodLogService
	dbPath   string
	userID   string
	sink     Sink
}

func New(stg types.Storage, dbPath, userID string, sink Sink) (*Service, error) {
	fl, err := foodlogs.NewFoodLogService(stg)
	if err != nil {
		return nil, err
	}
	return &Service{foodLogs: fl, dbPath: dbPath, userID: userID, sink: sink}, nil
}

func (s *Service) ExportCSV(ctx context.Context) (string, error) {
	file, err := s.foodLogs.ExportLogs(ctx, s.userID)
	if err != nil {
		return "", err
	}
	defer file.Close()
	defer os.Remove(file.Name())
	return s.sink.Save(file.Name(), CSVFileName, CSVFileMimeType)
}

func (s *Service) ExportDatabase(ctx context.Context) (string, error) {
	file, err := sqlite.SnapshotToTempFile(ctx, s.dbPath)
	if err != nil {
		return "", err
	}
	defer file.Close()
	defer os.Remove(file.Name())
	return s.sink.Save(file.Name(), DatabaseFileName, DatabaseMimeType)
}
