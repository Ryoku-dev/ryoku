package prowl

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The real `prowl status --json` shape, captured from the engine, so a field
// rename in prowl or a lost JSON tag here fails the test rather than silently
// zeroing the desktop's savings.
const sampleStatus = `{"counts":{"files":1,"symbols":2,"edges":0,"langs":{"go":1}},"last_index":"1796425216","ai_enabled":true,"savings":{"queries":1,"answer_tokens":32,"saved_tokens":1234},"semantic":{"chunks":1,"embedded":1,"remaining":0,"complete":true}}`

func TestStatusParsesSavingsAndSemantic(t *testing.T) {
	var s Status
	if err := json.Unmarshal([]byte(sampleStatus), &s); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if s.Savings.SavedTokens != 1234 || s.Savings.Queries != 1 || s.Savings.AnswerTokens != 32 {
		t.Errorf("savings parsed wrong: %+v", s.Savings)
	}
	if !s.Semantic.Complete || s.Semantic.Embedded != 1 {
		t.Errorf("semantic parsed wrong: %+v", s.Semantic)
	}
	if s.Counts.Files != 1 || s.Counts.Langs["go"] != 1 {
		t.Errorf("counts parsed wrong: %+v", s.Counts)
	}
}

func TestBinaryEnvOverride(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "prowl")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOKU_PROWL", fake)
	if got := Binary(); got != fake {
		t.Errorf("expected env binary %q, got %q", fake, got)
	}
	t.Setenv("RYOKU_PROWL", filepath.Join(dir, "missing"))
	if got := Binary(); got != "" {
		t.Errorf("nonexistent env path should yield empty, got %q", got)
	}
}

func TestBuildReportWithoutBinary(t *testing.T) {
	t.Setenv("RYOKU_PROWL", filepath.Join(t.TempDir(), "absent"))
	// PATH may still hold a prowl; force the env miss and check the miss path
	// only when nothing else resolves. If a real prowl is installed, skip.
	if Binary() != "" {
		t.Skip("prowl present on PATH; cannot exercise the not-installed path")
	}
	rep := BuildReport(context.Background(), []string{"/nope"})
	if rep.Available {
		t.Errorf("expected unavailable report")
	}
	if rep.Projects == nil {
		t.Errorf("projects should be an empty slice, not nil")
	}
}
