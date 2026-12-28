package doctor

import (
	"errors"
	"strings"
	"testing"
)

func TestWmPluginsRuntimeMismatchSurvivesCurrentHeaders(t *testing.T) {
	state := parseWmPluginRoster([]byte(`{"toolchain":{"ok":true},"plugins":[
		{"id":"headers-ready","enabled":true,"installed":true,"current":true,"rebuildable":true,"status":"stale"},
		{"id":"no-source","enabled":true,"installed":true,"rebuildable":false,"status":"stale"},
		{"id":"off","enabled":false,"installed":true,"status":"stale"},
		{"id":"works","enabled":true,"installed":true,"current":true,"status":"running"}
	]}`))
	if got := strings.Join(state.mismatch, ","); got != "headers-ready,no-source" || len(state.stale) != 0 {
		t.Fatalf("unexpected mismatches: %+v", state)
	}
	for _, checkOnly := range []bool{true, false} {
		r := planWmPlugins(state, checkOnly, nil)
		if r.status != recWarn || !strings.Contains(r.detail, "headers-ready") || r.remedy == "" {
			t.Fatalf("incompatible plugins must be named: %+v", r)
		}
	}
	state.stale = []string{"rebuildable"}
	r := planWmPlugins(state, false, func(ids []string) (map[string]string, error) {
		if strings.Join(ids, ",") != "rebuildable" {
			t.Fatalf("unexpected rebuilds: %v", ids)
		}
		return nil, nil
	})
	if r.status != recWarn || !strings.Contains(r.detail, "rebuildable") || !strings.Contains(r.detail, "no-source") {
		t.Fatalf("partial repair hid the mismatch: %+v", r)
	}
}

func TestDoctorLeavesARepositoryUpdateAlone(t *testing.T) {
	state := parseWmPluginRoster([]byte(`{"kind":"effects","toolchain":{"ok":true},"plugins":[
		{"id":"border/beach-surf","enabled":true,"installed":true,"current":false,"rebuildable":true,"repair":false,"status":"stale"},
		{"id":"border/pulse","enabled":true,"installed":true,"current":false,"rebuildable":true,"repair":true,"status":"stale"}
	]}`))
	if got := strings.Join(state.stale, ","); got != "border/pulse" || len(state.mismatch) != 0 {
		t.Fatalf("doctor repair set = %+v", state)
	}
}

func TestDoctorDoesNotRebuildEffectsFromAnOlderProvider(t *testing.T) {
	state := parseWmPluginRoster([]byte(`{"kind":"effects","toolchain":{"ok":true},"plugins":[
		{"id":"border/beach-surf","enabled":true,"installed":true,"current":false,"rebuildable":true,"status":"stale"}
	]}`))
	if len(state.stale) != 0 {
		t.Fatalf("older effects provider offered automatic repair: %+v", state)
	}
}

func TestPlanWmPlugins(t *testing.T) {
	noRepair := func([]string) (map[string]string, error) { t.Fatal("repair must not run"); return nil, nil }
	stale := wmPluginState{capable: true, listed: true, enabled: 2, stale: []string{"dynamic-cursors"}, toolchain: true}

	t.Run("no plugin capability is not applicable", func(t *testing.T) {
		r := planWmPlugins(wmPluginState{}, false, noRepair)
		if r.status != recOK {
			t.Fatalf("status = %v, want ok", r.status)
		}
	})

	t.Run("unanswered provider is a note", func(t *testing.T) {
		r := planWmPlugins(wmPluginState{capable: true}, false, noRepair)
		if r.status != recNote {
			t.Fatalf("status = %v, want note", r.status)
		}
	})

	t.Run("nothing enabled passes", func(t *testing.T) {
		r := planWmPlugins(wmPluginState{capable: true, listed: true, toolchain: true}, true, noRepair)
		if r.status != recOK {
			t.Fatalf("status = %v, want ok", r.status)
		}
	})

	t.Run("enabled and current passes", func(t *testing.T) {
		r := planWmPlugins(wmPluginState{capable: true, listed: true, enabled: 3, toolchain: true}, true, noRepair)
		if r.status != recOK {
			t.Fatalf("status = %v, want ok", r.status)
		}
	})

	t.Run("stale reports in check mode", func(t *testing.T) {
		r := planWmPlugins(stale, true, noRepair)
		if r.status != recWouldFix || !strings.Contains(r.detail, "dynamic-cursors") {
			t.Fatalf("result = %v %q", r.status, r.detail)
		}
	})

	t.Run("stale rebuilds only the enabled stale ids in apply mode", func(t *testing.T) {
		var rebuilt []string
		r := planWmPlugins(stale, false, func(ids []string) (map[string]string, error) {
			rebuilt = append(rebuilt, ids...)
			return nil, nil
		})
		if strings.Join(rebuilt, ",") != "dynamic-cursors" || r.status != recFixed {
			t.Fatalf("rebuilt=%v status=%v", rebuilt, r.status)
		}
	})

	t.Run("a plugin the builder could not rebuild is named", func(t *testing.T) {
		r := planWmPlugins(stale, false, func([]string) (map[string]string, error) {
			return map[string]string{"dynamic-cursors": "build step failed: make all"}, nil
		})
		if r.status != recFailed || !strings.Contains(r.detail, "make all") {
			t.Fatalf("result = %v %q", r.status, r.detail)
		}
	})

	t.Run("a builder that cannot run fails", func(t *testing.T) {
		r := planWmPlugins(stale, false, func([]string) (map[string]string, error) {
			return nil, errors.New("no git")
		})
		if r.status != recFailed {
			t.Fatalf("status = %v, want failed", r.status)
		}
	})

	t.Run("no toolchain warns with what to install", func(t *testing.T) {
		oldHasPacman := hasPacman
		hasPacman = func() bool { return true }
		t.Cleanup(func() { hasPacman = oldHasPacman })
		s := stale
		s.toolchain, s.missing = false, []string{"cmake", "compositor headers"}
		r := planWmPlugins(s, false, noRepair)
		if r.status != recWarn || !strings.Contains(r.detail, "cmake") || !strings.Contains(r.remedy, "base-devel") {
			t.Fatalf("result = %v %q fix=%q", r.status, r.detail, r.remedy)
		}
	})
}
