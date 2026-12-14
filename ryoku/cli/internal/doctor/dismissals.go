package doctor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ryoku-cli/internal/sys"

	i18n "ryoku-i18n"
)

type dismissedFinding struct {
	Status string `json:"status"`
	Detail string `json:"detail"`
	Remedy string `json:"remedy,omitempty"`
}

type dismissals map[string]dismissedFinding

func dismissalPath() string {
	return filepath.Join(sys.StateDir(), "dismissed-findings.json")
}

func loadDismissals() (dismissals, error) {
	out := dismissals{}
	body, err := os.ReadFile(dismissalPath())
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = dismissals{}
	}
	return out, nil
}

func saveDismissals(saved dismissals) error {
	body, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return err
	}
	return sys.WriteFileAtomic(dismissalPath(), string(body)+"\n", 0o600)
}

func dismissalFor(result recResult) dismissedFinding {
	return dismissedFinding{
		Status: result.status.label(),
		Detail: strings.Join(strings.Fields(result.detail), " "),
		Remedy: strings.Join(strings.Fields(result.remedy), " "),
	}
}

func (saved dismissals) matches(name string, result recResult) bool {
	return (result.status == recWarn || result.status == recWouldFix) && saved[name] == dismissalFor(result)
}

// key is how this check was dismissed: by id, or by the translated label that
// older releases saved.
func (saved dismissals) key(r reconciler) string {
	if _, exists := saved[r.name]; exists {
		return r.name
	}
	return r.id()
}

func runWithDismissals(r reconciler, checkOnly bool, saved dismissals) recResult {
	key := saved.key(r)
	if _, exists := saved[key]; exists {
		result := r.run(true)
		if saved.matches(key, result) {
			result.status = recDismissed
			return result
		}
		if checkOnly {
			return result
		}
	}
	return r.run(checkOnly)
}

func manageDismissals(action, name string, checks []reconciler, wantJSON bool) error {
	saved, err := loadDismissals()
	if err != nil {
		return fmt.Errorf("read doctor dismissals: %w", err)
	}
	var check *reconciler
	for i := range checks {
		if checks[i].id() == name || checks[i].name == name {
			check = &checks[i]
			break
		}
	}
	switch action {
	case "list":
		names := make([]string, 0, len(saved))
		for name := range saved {
			names = append(names, name)
		}
		sort.Strings(names)
		findings := make([]finding, 0, len(names))
		labels := map[string]reconciler{}
		for _, r := range checks {
			labels[saved.key(r)] = r
		}
		for _, key := range names {
			f := finding{id: key, name: key, res: recResult{status: recDismissed, detail: saved[key].Detail}}
			if r, ok := labels[key]; ok {
				f.id, f.name = r.id(), r.name
			}
			findings = append(findings, f)
		}
		if wantJSON {
			return emitFindingsJSON(findings)
		}
		if len(findings) == 0 {
			fmt.Println(i18n.T("No dismissed findings"))
			return nil
		}
		printFindings(findings, true)
		return nil
	case "restore":
		if _, exists := saved[name]; !exists && check != nil {
			name = saved.key(*check)
		}
		if _, exists := saved[name]; !exists {
			return fmt.Errorf(i18n.T("no dismissal saved for %q"), name)
		}
		delete(saved, name)
	case "dismiss":
		if check == nil {
			return fmt.Errorf(i18n.T("unknown check %q; use ryoku doctor --check to list check names"), name)
		}
		result := check.run(true)
		if result.status != recWarn && result.status != recWouldFix {
			return fmt.Errorf(i18n.T("%q is %s; only warn and todo findings can be dismissed"), name, result.status.label())
		}
		delete(saved, check.name)
		saved[check.id()] = dismissalFor(result)
	}
	if err := saveDismissals(saved); err != nil {
		return fmt.Errorf("save doctor dismissals: %w", err)
	}
	if check != nil {
		saveFindings([]finding{{id: check.id(), name: check.name, res: runWithDismissals(*check, true, saved)}}, time.Now(), true)
	}
	fmt.Printf("%s: %s\n", action, name)
	return nil
}
