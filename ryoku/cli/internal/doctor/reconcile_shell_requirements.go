package doctor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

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
// lists the parts whose owning store item is listed but paused, and the bar
// or subshell this run could not install: their selection stays and a later
// run installs it. Backup names the shell.json copy made before a fallback.
type shellRequirementResult struct {
	Missing   []shellRequirement `json:"missing"`
	Installed []shellRequirement `json:"installed"`
	FellBack  []shellRequirement `json:"fellBack"`
	Kept      []shellRequirement `json:"kept"`
	Backup    string             `json:"backup,omitempty"`
}

// shellRequirementTimeout bounds one ryostore run. An install can fetch
// thousands of files and used to hold the update at "Healing the system" with
// no end; ryostore resumes from its cache, so the next run picks up the rest.
var shellRequirementTimeout = 20 * time.Minute

// shellRequirementCommand returns stdout for the JSON. Stderr goes to the
// terminal as it comes, so a long install shows what it is doing, and joins
// the output on failure so the error still says why.
var shellRequirementCommand = func(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), shellRequirementTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = io.MultiWriter(os.Stderr, &stderr)
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return append(stdout.Bytes(), stderr.Bytes()...), err
	}
	return stdout.Bytes(), nil
}

func queryShellRequirements(args ...string) (shellRequirementResult, error) {
	output, err := shellRequirementCommand("ryostore", args...)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return shellRequirementResult{}, err
		}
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

	fmt.Fprintln(os.Stderr, i18n.Tf("Installing %s from RyoStore", strings.Join(installingShellItems(current.Missing), ", ")))
	fixed, err := queryShellRequirements("internal", "shells-require", "--install", "--fallback", "--json")
	if errors.Is(err, context.DeadlineExceeded) {
		return warnRes(i18n.T("installing selected shells or parts did not finish in %s; the next run resumes the download"), shellRequirementTimeout).
			withFix(i18n.T("ryostore internal shells-require --install --fallback"))
	}
	if err != nil {
		return failRes(i18n.T("could not install selected shells or apply fallbacks: %v"), err).
			withFix(i18n.T("ryostore internal shells-require --install --fallback"))
	}
	return reportShellRequirementFix(current, fixed)
}

// reportShellRequirementFix says what the install run settled: what it kept,
// what fell back and where the old choice was saved, or what still cannot be
// served. A selection change only counts once the shell commits it.
func reportShellRequirementFix(current, fixed shellRequirementResult) recResult {
	if len(fixed.Installed)+len(fixed.FellBack) == 0 {
		if len(unservedShellRequirements(current.Missing, fixed)) > 0 {
			return warnRes(i18n.T("selected shells or parts remain unavailable")).
				withFix(i18n.T("ryostore internal shells-require --install --fallback"))
		}
		// A kept bar or subshell is not a paused part: say what stays selected
		// so an unreachable catalogue does not read as "wait for paused items".
		var kept []shellRequirement
		for _, requirement := range fixed.Kept {
			if !requirement.Paused {
				kept = append(kept, requirement)
			}
		}
		if len(kept) > 0 {
			return noteRes(i18n.T("keeping %s selected until a later run can install it"), strings.Join(shellRequirementNames(kept), ", "))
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
	if len(fixed.FellBack) > 0 {
		names := strings.Join(shellRequirementNames(fixed.FellBack), ", ")
		if fixed.Backup != "" {
			return fixedRes(i18n.T("installed selected shells; %s fell back to the built-in choice, old shell.json saved as %s"), names, fixed.Backup)
		}
		return fixedRes(i18n.T("installed selected shells; %s fell back to the built-in choice"), names)
	}
	return fixedRes(i18n.T("installed selected shells and applied safe fallbacks"))
}

// shellRequirementNames names selections for a result line, like "barStyle qsbar".
func shellRequirementNames(requirements []shellRequirement) []string {
	names := make([]string, 0, len(requirements))
	for _, requirement := range requirements {
		name := requirement.Selection
		if requirement.Value != "" {
			name += " " + requirement.Value
		}
		names = append(names, name)
	}
	return names
}

// installingShellItems names what the install run fetches: each store item
// once, or the selection when nothing names an item.
func installingShellItems(missing []shellRequirement) []string {
	var names []string
	seen := map[string]bool{}
	for _, requirement := range missing {
		name := requirement.ID
		if name == "" {
			name = requirement.Selection
		}
		if requirement.Paused || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

func pausedShellPartsNote(count int) recResult {
	return noteRes(i18n.T("%d selected parts wait for paused store items; Ryoku's own parts draw meanwhile"), count)
}
