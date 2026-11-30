package doctor

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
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
