package demo

import (
	"encoding/json"

	"ryoku/oni/app/internal/protocol"
)

// a page only moves when it hears the daemon say so, a silent demo shows switches that snap back
func (s *server) announce(out *outbox, method string) {
	events := make(map[string]any, 2)
	var teams []protocol.Event
	s.mu.Lock()
	switch method {
	case protocol.MSettingsSet:
		events[protocol.EvtSettingsChanged] = s.data.snapshot.Settings
		// a local provider's address lives in the settings and shows on its row
		events[protocol.EvtProvidersChanged] = protocol.ProvidersResult{Providers: append([]protocol.ProviderInfo(nil), s.data.snapshot.Providers...)}
	case protocol.MProjectsAdd, protocol.MProjectsRemove, protocol.MProjectsSettings:
		projects := append([]protocol.ProjectInfo(nil), s.data.snapshot.Projects...)
		events[protocol.EvtProjectsChanged] = protocol.ProjectsResult{Projects: projects}
	case protocol.MProvidersLimits:
		providers := append([]protocol.ProviderInfo(nil), s.data.snapshot.Providers...)
		events[protocol.EvtProvidersChanged] = protocol.ProvidersResult{Providers: providers}
	case protocol.MLocalStop:
		// stopping enqueues its own state in wire order
	case protocol.MLearningSkillDelete, protocol.MLearningDecisionDelete, protocol.MLearningRuleSave,
		protocol.MLearningRuleDelete, protocol.MLearningGrievancesClear:
		// Learning methods name the part they changed.
	}
	// memory writes and settings that moved memory are heard after the response
	teams = append(teams, s.takeMemoryEvents()...)
	queued := s.takeEvents()
	s.mu.Unlock()
	for name, value := range events {
		if wire, err := json.Marshal(value); err == nil {
			_ = out.send(protocol.Event{Event: name, Data: wire})
		}
	}
	for _, event := range teams {
		if out.send(event) != nil {
			return
		}
	}
	for _, event := range queued {
		if out.send(event) != nil {
			return
		}
	}
}

func (s *server) queueEvent(name string, value any) {
	if raw, err := json.Marshal(value); err == nil {
		s.events = append(s.events, protocol.Event{Event: name, Data: raw})
	}
}

func (s *server) takeEvents() []protocol.Event {
	events := s.events
	s.events = nil
	return events
}
