package app

import (
	"context"

	"github.com/openhealthsuite/diary/cmd/android/app/export"
)

type exportResult struct {
	location string
	err      error
}

func (s *State) SetExporter(exp *export.Service) {
	s.exporter = exp
}

func (s *State) SetInvalidate(invalidate func()) {
	s.invalidate = invalidate
}

func (s *State) ExportCSV() {
	s.startExport(func() (string, error) {
		return s.exporter.ExportCSV(context.Background())
	})
}

func (s *State) ExportDatabase() {
	s.startExport(func() (string, error) {
		return s.exporter.ExportDatabase(context.Background())
	})
}

func (s *State) startExport(run func() (string, error)) {
	if s.Exporting {
		return
	}
	if s.exporter == nil {
		s.ExportStatus = "export is not configured"
		return
	}
	s.Exporting = true
	s.ExportStatus = ""
	s.exportResults = make(chan exportResult, 1)
	go func() {
		location, err := run()
		s.exportResults <- exportResult{location: location, err: err}
		if s.invalidate != nil {
			s.invalidate()
		}
	}()
}

func (s *State) PollExport() {
	if s.exportResults == nil {
		return
	}
	select {
	case res := <-s.exportResults:
		s.Exporting = false
		s.exportResults = nil
		if res.err != nil {
			s.ExportStatus = res.err.Error()
			return
		}
		s.ExportStatus = "Saved to " + res.location
	default:
	}
}
