package app

import "time"

const (
	apiPanelTapTarget = 12
	apiPanelTapWindow = 5 * time.Second
)

func (s *State) TapConfigButton(now time.Time) {
	if s.ApiPanelUnlocked {
		return
	}
	recent := s.configTaps[:0]
	for _, t := range s.configTaps {
		if now.Sub(t) <= apiPanelTapWindow {
			recent = append(recent, t)
		}
	}
	recent = append(recent, now)
	if len(recent) >= apiPanelTapTarget {
		s.ApiPanelUnlocked = true
		s.configTaps = nil
		return
	}
	s.configTaps = recent
}
