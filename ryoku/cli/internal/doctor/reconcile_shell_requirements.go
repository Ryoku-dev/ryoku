package doctor

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	i18n "ryoku-i18n"
)

// shellRequirement is one selection ryostore reports; the fields name it.
// Paused marks a part whose store item is listed but paused: ryostore keeps
// its selection and Ryoku's own part draws until the item can be installed.
type shellRequirement struct {
	Selection string `json:"selection"`
	Value     string `json:"value"`
	Category  string `json:"category"`
	ID        string `json:"id"`
	Paused    bool   `json:"paused"`
}

// shellRequirementResult is one `ryostore internal shells-require` run. Kept
// lists the parts whose owning store item is listed but paused: their
// selection stays and Ryoku's own part draws until the item can be installed.
type shellRequirementResult struct {
	Missing   []shellRequirement `json:"missing"`
	Installed []shellRequirement `json:"installed"`
	FellBack  []shellRequirement `json:"fellBack"`
	Kept      []shellRequirement `json:"kept"`
}

var shellRequirementCommand = func(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

func queryShellRequirements(args ...string) (shellRequirementResult, error) {
	output, err := shellRequirementCommand("ryostore", args...)
	if err != nil {
		if detail := strings.TrimSpace(string(output)); detail != "" {
			return shellRequirementResult{}, fmt.Errorf("%s", detail)
		}
		return shellRequirementResult{}, err
	}
	var result shellRequirementResult
	if err := json.Unmarshal(output, &result); err != nil {
		return shellRequirementResult{}, fmt.Errorf(i18n.T("decode ryostore response: %w"), err)
	}
	return result, nil
}

// unservedShellRequirements is what a fix run left with no part to draw: the
// missing selections it neither installed, fell back nor kept for a paused item.
func unservedShellRequirements(missing []shellRequirement, fixed shellRequirementResult) []shellRequirement {
	settled := map[shellRequirement]bool{}
	for _, list := range [][]shellRequirement{fixed.Installed, fixed.FellBack, fixed.Kept} {
		for _, requirement := range list {
			settled[requirement] = true
		}
	}
	var unserved []shellRequirement
	for _, requirement := range missing {
		if !settled[requirement] {
			unserved = append(unserved, requirement)
		}
	}
	return unserved
}

func reconcileShellRequirements(checkOnly bool) recResult {
	current, err := queryShellRequirements("internal", "shells-require", "--json")
	if err != nil {
		return warnRes(i18n.T("could not inspect selected shells and parts: %v"), err).
			withFix(i18n.T("ryostore internal shells-require --install --fallback"))
	}
	paused := 0
	for _, requirement := range current.Missing {
		if requirement.Paused {
			paused++
		}
	}
	if paused == len(current.Missing) {
		if paused > 0 {
			return pausedShellPartsNote(paused)
		}
		return okRes(i18n.T("selected shells and parts are installed"))
	}
	if checkOnly {
		return wouldRes(i18n.T("selected shells or parts are not installed")).
			withFix(i18n.T("ryoku doctor installs available items and applies safe fallbacks"))
	}

	fixed, err := queryShellRequirements("internal", "shells-require", "--install", "--fallback", "--json")
	if err != nil {
		return failRes(i18n.T("could not install selected shells or apply fallbacks: %v"), err).
			withFix(i18n.T("ryostore internal shells-require --install --fallback"))
	}
	if len(fixed.Installed)+len(fixed.FellBack) == 0 {
		if len(unservedShellRequirements(current.Missing, fixed)) > 0 {
			return warnRes(i18n.T("selected shells or parts remain unavailable")).
				withFix(i18n.T("ryostore internal shells-require --install --fallback"))
		}
		return pausedShellPartsNote(len(fixed.Kept))
	}
	if output, err := shellRequirementCommand("ryoku-shell", "shells", "commit"); err != nil {
		detail := strings.TrimSpace(string(output))
		if detail == "" {
			detail = err.Error()
		}
		return failRes(i18n.T("installed selected shells or applied fallbacks, but could not commit the selection: %s"), detail).
			withFix(i18n.T("ryoku-shell shells commit"))
	}
	return fixedRes(i18n.T("installed selected shells and applied safe fallbacks"))
}

func pausedShellPartsNote(count int) recResult {
	return noteRes(i18n.T("%d selected parts wait for paused store items; Ryoku's own parts draw meanwhile"), count)
}
