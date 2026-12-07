// Package config holds Ryoni's settings rules: the defaults of a machine that
// never changed one, validation, and merge patches.
package config

import (
	"encoding/json"
	i18n "ryoku-i18n"
	"ryoku/oni/app/internal/protocol"
	"strings"
)

// Defaults are the settings of a machine that never changed one.
func Defaults() protocol.Settings {
	return protocol.Settings{
		Ask: protocol.AskSettings{Model: protocol.RouteAuto, Habits: true, Approvals: protocol.ApprovalsReadOnly},
		Agent: protocol.AgentSettings{
			Model:           protocol.RouteAuto,
			Approvals:       protocol.ApprovalsReadOnly,
			IdleStopMinutes: 10,
		},
		Daemon: protocol.DaemonSettings{IdleExitMinutes: 5},
		Index:  protocol.IndexSettings{System: true, Semantic: true},
		API:    protocol.APISettings{Port: protocol.DefaultAPIPort},
		Teams:  defaultTeams(),
		Providers: protocol.ProvidersSettings{
			Local:  protocol.DefaultLocalAddresses(),
			Models: protocol.LocalModelsSettings{IdleMinutes: protocol.DefaultLocalIdleMinutes},
		},
		Memory: defaultMemory(),
	}
}

// Validate normalises s in place: unknown enums fall back to the defaults and
// numbers are clamped to sane ranges.
func Validate(s *protocol.Settings) {
	d := Defaults()
	s.Ask.ResumeMinutes = max(0, min(s.Ask.ResumeMinutes, 120))
	for id := range s.Features {
		known := false
		for _, feature := range protocol.FeatureIDs {
			if id == feature {
				known = true
				break
			}
		}
		if !known {
			delete(s.Features, id)
		}
	}
	s.Ask.Model = strings.TrimSpace(s.Ask.Model)
	if !protocol.ValidModel(s.Ask.Model) {
		s.Ask.Model = d.Ask.Model
	}
	if !protocol.KnownApprovals(s.Ask.Approvals) {
		s.Ask.Approvals = d.Ask.Approvals
	}
	if !protocol.KnownApprovals(s.Agent.Approvals) {
		s.Agent.Approvals = d.Agent.Approvals
	}
	s.Agent.Model = strings.TrimSpace(s.Agent.Model)
	if !protocol.ValidModel(s.Agent.Model) {
		s.Agent.Model = d.Agent.Model
	}
	if !protocol.ValidEngineOptions(s.Agent.Options) {
		s.Agent.Options = nil
	}
	s.Agent.IdleStopMinutes = clamp(s.Agent.IdleStopMinutes, 1, 24*60, d.Agent.IdleStopMinutes)
	s.Daemon.IdleExitMinutes = clamp(s.Daemon.IdleExitMinutes, 1, 24*60, d.Daemon.IdleExitMinutes)
	if !validPort(s.API.Port) {
		s.API.Port = d.API.Port
	}
	validateTeams(&s.Teams, d.Teams)
	validateLocal(&s.Providers, d.Providers)
	validateMemory(&s.Memory, d.Memory)
	s.Skills.Off = cleanIDs(s.Skills.Off)
}

// below 1024 a user's daemon cannot listen
func validPort(port int) bool { return port >= 1024 && port <= 65535 }

// a patch that names the Ask or Agents model must name one the model router
// can route; a stored one that does not falls back on validation
func checkModels(s protocol.Settings) error {
	if !protocol.ValidModel(strings.TrimSpace(s.Ask.Model)) {
		return protocol.Errorf(protocol.CodeBadRequest, "%s", i18n.T("The Ask model is invalid."))
	}
	if !protocol.ValidModel(strings.TrimSpace(s.Agent.Model)) {
		return protocol.Errorf(protocol.CodeBadRequest, "%s", i18n.T("The Agents model is invalid."))
	}
	if !protocol.ValidEngineOptions(s.Agent.Options) {
		return protocol.Errorf(protocol.CodeBadRequest, "%s", i18n.Tf("The Agents model takes at most %d options, each with an id and a value.", protocol.EngineOptionsMax))
	}
	return nil
}

func clamp(v, lo, hi, def int) int {
	if v == 0 {
		return def
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Merge applies a JSON merge patch (RFC 7396) to cur and validates the result.
func Merge(cur protocol.Settings, patch json.RawMessage) (protocol.Settings, error) {
	base, err := json.Marshal(cur)
	if err != nil {
		return cur, err
	}
	var doc, p any
	if err := json.Unmarshal(base, &doc); err != nil {
		return cur, err
	}
	if err := json.Unmarshal(patch, &p); err != nil {
		return cur, protocol.Errorf(protocol.CodeBadRequest, "%s", i18n.Tf("The settings patch is not JSON: %v.", err))
	}
	merged, err := json.Marshal(mergePatch(doc, p))
	if err != nil {
		return cur, err
	}
	next := Defaults()
	if err := json.Unmarshal(merged, &next); err != nil {
		return cur, protocol.Errorf(protocol.CodeBadRequest, "%s", i18n.Tf("The settings patch has the wrong shape: %v.", err))
	}
	if err := validatePatch(next, cur); err != nil {
		return cur, err
	}
	Validate(&next)
	return next, nil
}

func validatePatch(s, cur protocol.Settings) error {
	if err := checkModels(s); err != nil {
		return err
	}
	if !validPort(s.API.Port) {
		return protocol.Errorf(protocol.CodeBadRequest, "%s", i18n.T("The API port must be between 1024 and 65535."))
	}
	if err := checkLocal(s.Providers, cur.Providers); err != nil {
		return err
	}
	if err := checkMemory(s.Memory); err != nil {
		return err
	}
	return checkTeams(s.Teams)
}

func mergePatch(target, patch any) any {
	pm, ok := patch.(map[string]any)
	if !ok {
		return patch
	}
	tm, ok := target.(map[string]any)
	if !ok {
		tm = map[string]any{}
	}
	for k, v := range pm {
		if v == nil {
			delete(tm, k)
			continue
		}
		tm[k] = mergePatch(tm[k], v)
	}
	return tm
}
