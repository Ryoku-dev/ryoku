package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestReconcileShellRequirements(t *testing.T) {
	original := shellRequirementCommand
	t.Cleanup(func() { shellRequirementCommand = original })

	var calls []string
	responses := [][]byte{
		[]byte(`{"missing":[{"selection":"barStyle","id":"python"}]}`),
	}
	shellRequirementCommand = func(name string, args ...string) ([]byte, error) {
		calls = append(calls, strings.Join(append([]string{name}, args...), " "))
		if len(responses) == 0 {
			return nil, fmt.Errorf("unexpected command")
		}
		output := responses[0]
		responses = responses[1:]
		return output, nil
	}
	if result := reconcileShellRequirements(true); result.status != recWouldFix {
		t.Fatalf("check status = %v: %s", result.status, result.detail)
	}
	if want := []string{"ryostore internal shells-require --json"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("check calls = %#v, want %#v", calls, want)
	}

	calls = nil
	responses = [][]byte{
		[]byte(`{"missing":[{"selection":"barStyle","id":"python"}]}`),
		[]byte(`{"installed":[{"category":"subshells","id":"python"}],"fellBack":[]}`),
		{},
	}
	if result := reconcileShellRequirements(false); result.status != recFixed {
		t.Fatalf("repair status = %v: %s", result.status, result.detail)
	}
	want := []string{
		"ryostore internal shells-require --json",
		"ryostore internal shells-require --install --fallback --json",
		"ryoku-shell shells commit",
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("repair calls = %#v, want %#v", calls, want)
	}
}

func TestReconcileShellRequirementsHealthy(t *testing.T) {
	original := shellRequirementCommand
	t.Cleanup(func() { shellRequirementCommand = original })

	calls := 0
	shellRequirementCommand = func(name string, args ...string) ([]byte, error) {
		calls++
		return []byte(`{"missing":[]}`), nil
	}
	if result := reconcileShellRequirements(false); result.status != recOK {
		t.Fatalf("status = %v: %s", result.status, result.detail)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

// A part whose store item is paused stays selected: the fix run keeps it, and
// doctor only notes it, without committing or counting it as a finding.
func TestReconcileShellRequirementsKeptForPausedItem(t *testing.T) {
	original := shellRequirementCommand
	t.Cleanup(func() { shellRequirementCommand = original })

	paused := `{"selection":"desktopWidgets","value":"ii-p3drovfx-widgets","category":"subshells","id":"ii-p3drovfx"}`
	var calls []string
	responses := [][]byte{
		[]byte(`{"missing":[` + paused[:len(paused)-1] + `,"available":false}]}`),
		[]byte(`{"missing":[` + paused + `],"installed":[],"fellBack":[],"kept":[` + paused + `]}`),
	}
	shellRequirementCommand = func(name string, args ...string) ([]byte, error) {
		calls = append(calls, strings.Join(append([]string{name}, args...), " "))
		if len(responses) == 0 {
			return nil, fmt.Errorf("unexpected command")
		}
		output := responses[0]
		responses = responses[1:]
		return output, nil
	}
	result := reconcileShellRequirements(false)
	if result.status != recNote {
		t.Fatalf("status = %v: %s", result.status, result.detail)
	}
	if len(calls) != 2 {
		t.Fatalf("calls = %#v, want the check and the fix run only", calls)
	}
}

// A kept part does not hide one nothing can serve: that still warns.
func TestReconcileShellRequirementsWarnsBesideKept(t *testing.T) {
	original := shellRequirementCommand
	t.Cleanup(func() { shellRequirementCommand = original })

	paused := `{"selection":"desktopWidgets","value":"ii-p3drovfx-widgets","category":"subshells","id":"ii-p3drovfx"}`
	gone := `{"selection":"dock","value":"retired","category":"","id":""}`
	responses := [][]byte{
		[]byte(`{"missing":[` + paused + `,` + gone + `]}`),
		[]byte(`{"missing":[` + paused + `,` + gone + `],"installed":[],"fellBack":[],"kept":[` + paused + `]}`),
	}
	shellRequirementCommand = func(name string, args ...string) ([]byte, error) {
		if len(responses) == 0 {
			return nil, fmt.Errorf("unexpected command")
		}
		output := responses[0]
		responses = responses[1:]
		return output, nil
	}
	if result := reconcileShellRequirements(false); result.status != recWarn {
		t.Fatalf("status = %v: %s", result.status, result.detail)
	}
}

// A check-only run notes parts that wait for a paused store item instead of
// reporting a todo; anything else still counts.
func TestReconcileShellRequirementsCheckSkipsPaused(t *testing.T) {
	original := shellRequirementCommand
	t.Cleanup(func() { shellRequirementCommand = original })

	paused := `{"selection":"desktopWidgets","value":"ii-p3drovfx-widgets","category":"subshells","id":"ii-p3drovfx","paused":true}`
	gone := `{"selection":"dock.design","value":"retired","category":"","id":""}`
	var calls int
	output := ""
	shellRequirementCommand = func(name string, args ...string) ([]byte, error) {
		calls++
		return []byte(output), nil
	}
	output = `{"missing":[` + paused + `]}`
	for _, checkOnly := range []bool{true, false} {
		calls = 0
		if result := reconcileShellRequirements(checkOnly); result.status != recNote {
			t.Fatalf("checkOnly=%v paused-only status = %v: %s", checkOnly, result.status, result.detail)
		}
		if calls != 1 {
			t.Fatalf("checkOnly=%v paused-only calls = %d, want the listing only", checkOnly, calls)
		}
	}
	output = `{"missing":[` + paused + `,` + gone + `]}`
	if result := reconcileShellRequirements(true); result.status != recWouldFix {
		t.Fatalf("mixed check status = %v: %s", result.status, result.detail)
	}
}

// An install that outlives its deadline is killed and ends as a warning, so
// the update moves on instead of sitting at "Healing the system" for good.
func TestReconcileShellRequirementsInstallDeadline(t *testing.T) {
	originalTimeout := shellRequirementTimeout
	t.Cleanup(func() { shellRequirementTimeout = originalTimeout })
	shellRequirementTimeout = 300 * time.Millisecond

	bin := t.TempDir()
	script := `#!/bin/sh
case " $* " in
*" --install "*) exec sleep 30 ;;
esac
echo '{"missing":[{"selection":"desktopWidgets","id":"ii-p3drovfx"}]}'
`
	if err := os.WriteFile(filepath.Join(bin, "ryostore"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	start := time.Now()
	result := reconcileShellRequirements(false)
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("took %s, want the deadline to stop it", elapsed)
	}
	if result.status != recWarn {
		t.Fatalf("status = %v: %s", result.status, result.detail)
	}
}

func TestInstallingShellItems(t *testing.T) {
	missing := []shellRequirement{
		{Selection: "desktopWidgets", ID: "ii-p3drovfx"},
		{Selection: "bar", ID: "ii-p3drovfx"},
		{Selection: "dock", ID: "held", Paused: true},
		{Selection: "lock"},
	}
	if got, want := installingShellItems(missing), []string{"ii-p3drovfx", "lock"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("items = %#v, want %#v", got, want)
	}
}

// A bar kept because the catalogue failed is not a paused part: the note
// names what stays selected instead of saying "wait for paused store items".
func TestReconcileShellRequirementsKeptBarIsNotPaused(t *testing.T) {
	original := shellRequirementCommand
	t.Cleanup(func() { shellRequirementCommand = original })

	kept := `{"selection":"barStyle","value":"qsbar"}`
	responses := [][]byte{
		[]byte(`{"missing":[` + kept + `]}`),
		[]byte(`{"missing":[` + kept + `],"installed":[],"fellBack":[],"kept":[` + kept + `]}`),
	}
	shellRequirementCommand = func(name string, args ...string) ([]byte, error) {
		if len(responses) == 0 {
			return nil, fmt.Errorf("unexpected command")
		}
		output := responses[0]
		responses = responses[1:]
		return output, nil
	}
	result := reconcileShellRequirements(false)
	if result.status != recNote {
		t.Fatalf("status = %v: %s", result.status, result.detail)
	}
	if !strings.Contains(result.detail, "barStyle qsbar") || strings.Contains(result.detail, "paused") {
		t.Fatalf("detail = %q, want the kept bar named, not a paused note", result.detail)
	}
}

// A paused bar keeps its selection like a paused part: doctor only notes it,
// and the note covers shells, not only parts.
func TestReconcileShellRequirementsPausedBarIsKept(t *testing.T) {
	original := shellRequirementCommand
	t.Cleanup(func() { shellRequirementCommand = original })

	paused := `{"selection":"barStyle","value":"qsbar","category":"subshells","id":"qsbar","paused":true}`
	var calls int
	shellRequirementCommand = func(name string, args ...string) ([]byte, error) {
		calls++
		return []byte(`{"missing":[` + paused + `]}`), nil
	}
	result := reconcileShellRequirements(false)
	if result.status != recNote {
		t.Fatalf("status = %v: %s", result.status, result.detail)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want the listing only", calls)
	}
	if !strings.Contains(result.detail, "shells or parts") {
		t.Fatalf("detail = %q, want the note to cover a kept bar", result.detail)
	}
}

// A real fallback names what it replaced and where the old shell.json was
// saved, so the user can find the choice the update overwrote.
func TestReconcileShellRequirementsNamesFallbackAndBackup(t *testing.T) {
	original := shellRequirementCommand
	t.Cleanup(func() { shellRequirementCommand = original })

	responses := [][]byte{
		[]byte(`{"missing":[{"selection":"barStyle","value":"vanished"}]}`),
		[]byte(`{"missing":[],"installed":[],"fellBack":[{"selection":"barStyle","value":"vanished"}],"kept":[],"backup":"/home/reader/.config/ryoku/shell.json.before-fallback-20261218T120000Z"}`),
		{},
	}
	shellRequirementCommand = func(name string, args ...string) ([]byte, error) {
		if len(responses) == 0 {
			return nil, fmt.Errorf("unexpected command")
		}
		output := responses[0]
		responses = responses[1:]
		return output, nil
	}
	result := reconcileShellRequirements(false)
	if result.status != recFixed {
		t.Fatalf("status = %v: %s", result.status, result.detail)
	}
	if !strings.Contains(result.detail, "barStyle vanished") || !strings.Contains(result.detail, "shell.json.before-fallback-20261218T120000Z") {
		t.Fatalf("detail = %q, want the fallen-back bar and its backup named", result.detail)
	}
}
