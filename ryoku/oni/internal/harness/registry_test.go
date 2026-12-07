package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/wire"
)

func shellJSON(home string) string { return filepath.Join(home, "config", "ryoku", "shell.json") }

func storedRecords(t *testing.T, home string) []Record {
	t.Helper()
	data, err := os.ReadFile(shellJSON(home))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Oni struct {
			Harnesses []Record `json:"harnesses"`
		} `json:"oni"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Oni.Harnesses
}

func TestReadsNeverWriteTheSettings(t *testing.T) {
	for name, oni := range map[string]map[string]any{
		"no file":      nil,
		"no harnesses": {"on": true, "harness": "omp", "model": "m"},
	} {
		t.Run(name, func(t *testing.T) {
			home := harnesstest.Home(t)
			if oni != nil {
				harnesstest.Settings(t, home, oni)
			}
			before, _ := os.ReadFile(shellJSON(home))
			old := time.Now().Add(-time.Hour)
			_ = os.Chtimes(shellJSON(home), old, old)
			list, err := List()
			if err != nil || len(list) != 5 {
				t.Fatalf("defaults: %d %v", len(list), err)
			}
			_, _ = Lookup("omp")
			_, _ = Selected()
			_ = ModelSettings()
			if _, err := Harnesses(); err != nil {
				t.Fatal(err)
			}
			if _, err := Status("pi"); err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(shellJSON(home))
			if oni == nil {
				if !os.IsNotExist(err) {
					t.Fatalf("a read created the settings file: %v", err)
				}
				return
			}
			info, _ := os.Stat(shellJSON(home))
			if !bytes.Equal(before, after) || !info.ModTime().Equal(old) {
				t.Fatalf("a read wrote the settings: %s", after)
			}
		})
	}
}

func TestOldRowsAreRead(t *testing.T) {
	home := harnesstest.Home(t)
	harnesstest.Settings(t, home, map[string]any{"harnesses": []any{
		map[string]any{"id": "omp", "name": "omp", "command": "omp", "acp": true, "modelArgs": "--model={model} --thinking={thinking}", "runArgs": "--print --mode json"},
		map[string]any{"id": "mine", "command": "mine", "runArgs": "go"},
	}})
	list, err := List()
	if err != nil || len(list) != 2 {
		t.Fatalf("%v %v", list, err)
	}
	omp, mine := list[0], list[1]
	if omp.Driver != DriverOmp || len(omp.RunArgs) != 3 || len(omp.ModelArgs) != 2 {
		t.Fatalf("omp row: %+v", omp)
	}
	if mine.Driver != DriverGeneric || mine.Name != "mine" {
		t.Fatalf("custom row: %+v", mine)
	}
}

func TestConcurrentChangesLoseNothing(t *testing.T) {
	home := harnesstest.Home(t)
	harnesstest.Settings(t, home, map[string]any{"on": true, "fullAccess": true})
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i := range 20 {
		wg.Go(func() {
			_, err := Add(Record{ID: fmt.Sprintf("tool-%d", i), Command: "tool"})
			errs <- err
		})
		wg.Go(func() { errs <- Select(t.Context(), "omp", Deps{}) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	list, err := List()
	if err != nil || len(list) != 25 {
		t.Fatalf("lost a registration: %d %v", len(list), err)
	}
	if sel, err := Selected(); err != nil || sel.ID != "omp" {
		t.Fatalf("selection lost: %v", err)
	}
	data, _ := os.ReadFile(shellJSON(home))
	var doc map[string]map[string]any
	if err := json.Unmarshal(data, &doc); err != nil || doc["oni"]["on"] != true || doc["oni"]["fullAccess"] != true {
		t.Fatalf("other settings lost: %s", data)
	}
}

func TestAddValidatesAndKeepsWired(t *testing.T) {
	home := harnesstest.Home(t)
	for _, bad := range []Record{
		{ID: "Bad ID", Command: "x"},
		{ID: "x"},
		{ID: "x", Command: "x", SkillDir: "../outside"},
		{ID: "x", Command: "x", HookFile: "/etc/hook.ts"},
		{ID: "x", Command: "x", StateDirs: []string{"relative"}},
		{ID: "x", Command: "x", Env: []string{"NOT-A-NAME"}},
	} {
		if _, err := Add(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if _, err := os.Stat(shellJSON(home)); !os.IsNotExist(err) {
		t.Fatal("a refused record was written")
	}
	if err := markWired("omp", true); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(Record{ID: "omp", Command: "omp", Driver: DriverOmp}); err != nil {
		t.Fatal(err)
	}
	if rec, _ := Lookup("omp"); !rec.Wired {
		t.Fatal("re-registering forgot the wiring")
	}
	if got := storedRecords(t, home); len(got) != 5 {
		t.Fatalf("stored %d records", len(got))
	}
}

func TestUpdateChangesOnlyNamedFields(t *testing.T) {
	harnesstest.Home(t)
	off := false
	dirs := []string{"~/.cache/omp"}
	if _, err := Update(wire.HarnessUpdateArgs{ID: "omp", Shield: &off, StateDirs: &dirs}); err != nil {
		t.Fatal(err)
	}
	rec, _ := Lookup("omp")
	if rec.Shield == nil || *rec.Shield || len(rec.StateDirs) != 1 || !rec.SpeaksACP() || len(rec.RunArgs) == 0 {
		t.Fatalf("update: %+v", rec)
	}
	if _, err := Update(wire.HarnessUpdateArgs{ID: "nobody"}); err == nil {
		t.Fatal("updated a missing harness")
	}
}

func TestUnregisterForgetsSelection(t *testing.T) {
	home := harnesstest.Home(t)
	harnesstest.Settings(t, home, map[string]any{"harness": "pi"})
	mustConnect(t, "pi")
	if err := Unregister("pi", Deps{}); err != nil {
		t.Fatal(err)
	}
	if _, err := Lookup("pi"); err == nil {
		t.Fatal("still registered")
	}
	if _, err := Selected(); err == nil {
		t.Fatal("still selected")
	}
	for _, f := range files(t, "pi", home) {
		if _, err := os.Lstat(f.Path); !os.IsNotExist(err) {
			t.Fatalf("integration left at %s", f.Path)
		}
	}
}
