// Package findings is the last `ryoku doctor` run as data. Doctor writes it, and
// the update, the Hub's System check page and Ryoni's Doctor read it, so nobody
// parses the terminal output or runs 170 checks again to learn what was found.
package findings

import (
	"encoding/json"
	"os"
	"path/filepath"

	"ryoku-cli/internal/sys"
)

// Finding is one check's verdict. ID is stable across languages and releases;
// Name is the translated label a person reads.
type Finding struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"` // ok | note | fixed | todo | warn | fail | dismissed
	Detail string `json:"detail"`
	Remedy string `json:"remedy,omitempty"`
}

// Open reports whether the finding still needs someone. "todo" is one doctor
// can repair itself; "warn" and "fail" are ones it could not.
func (f Finding) Open() bool {
	return f.Status == "todo" || f.Status == "warn" || f.Status == "fail"
}

// Run is one saved doctor run.
type Run struct {
	At       int64     `json:"at"`   // unix ms the run ended
	Took     int64     `json:"took"` // ms
	Findings []Finding `json:"findings"`
}

func (r Run) Open() []Finding {
	var open []Finding
	for _, f := range r.Findings {
		if f.Open() {
			open = append(open, f)
		}
	}
	return open
}

func Path() string { return filepath.Join(sys.StateDir(), "doctor.json") }

func Load() (Run, error) {
	var run Run
	body, err := os.ReadFile(Path())
	if err != nil {
		return run, err
	}
	return run, json.Unmarshal(body, &run)
}

func Save(run Run) error {
	body, err := json.Marshal(run)
	if err != nil {
		return err
	}
	return sys.WriteFileAtomic(Path(), string(body)+"\n", 0o600)
}

// Merge replaces the rechecked findings in the saved run and keeps the rest.
// Without a saved run there is nothing to merge into: a file naming two checks
// would read as a full, nearly clean one.
func Merge(changed []Finding) error {
	run, err := Load()
	if err != nil {
		return err
	}
	for _, f := range changed {
		for i := range run.Findings {
			if run.Findings[i].ID == f.ID {
				run.Findings[i] = f
			}
		}
	}
	return Save(run)
}
