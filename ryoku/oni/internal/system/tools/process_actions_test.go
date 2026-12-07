package tools

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func processTestExecutable(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("/bin/sleep")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "oni-fixture-sleep")
	if err := os.WriteFile(path, data, 0755); err != nil {
		t.Fatal(err)
	}
	return path
}

// processTestStart runs executable with args, 60 when none are given.
func processTestStart(t *testing.T, executable, desktop string, args ...string) *exec.Cmd {
	t.Helper()
	if len(args) == 0 {
		args = []string{"60"}
	}
	cmd := exec.Command(executable, args...)
	for _, item := range os.Environ() {
		if !strings.HasPrefix(item, "GIO_LAUNCHED_DESKTOP_FILE=") && !strings.HasPrefix(item, "BAMF_DESKTOP_FILE_HINT=") {
			cmd.Env = append(cmd.Env, item)
		}
	}
	if desktop != "" {
		cmd.Env = append(cmd.Env, "GIO_LAUNCHED_DESKTOP_FILE="+desktop)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return cmd
}

func TestCloseAppExactIdentityAndGracefulSignal(t *testing.T) {
	user, _ := toolTestEnvironment(t)
	executable := processTestExecutable(t)
	desktop := filepath.Join(user, "applications", "fixture.desktop")
	toolTestFile(t, desktop, "[Desktop Entry]\nType=Application\nName=Fixture\nExec="+executable+"\n", 0644)
	first := processTestStart(t, executable, desktop)
	second := processTestStart(t, executable, "")
	unrelated := processTestStart(t, executable, filepath.Join(t.TempDir(), "other.desktop"))
	value, err := Execute(context.Background(), []string{"apps", "close", "Fixture"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	got := value.(map[string]any)["signaled_pids"].([]int)
	if len(got) != 2 {
		t.Fatalf("signaled %v", got)
	}
	if len(value.(map[string]any)["exited_pids"].([]int)) != 2 || len(value.(map[string]any)["still_running_pids"].([]int)) != 0 {
		t.Fatalf("close outcome: %#v", value)
	}
	for _, cmd := range []*exec.Cmd{first, second} {
		err := cmd.Wait()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGTERM {
			t.Fatalf("expected SIGTERM, got %v", err)
		}
	}
	if err := unrelated.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("unrelated process was signaled: %v", err)
	}
	if _, err := Execute(context.Background(), []string{"apps", "close", "fixture.desktop"}, allowAll); err == nil || !strings.Contains(err.Error(), "no running process") {
		t.Fatalf("expected no running process: %v", err)
	}
}

func TestCloseAppRejectsAmbiguity(t *testing.T) {
	user, _ := toolTestEnvironment(t)
	executable := processTestExecutable(t)
	for _, name := range []string{"one", "two"} {
		toolTestFile(t, filepath.Join(user, "applications", name+".desktop"), "[Desktop Entry]\nType=Application\nName=Fixture\nExec="+executable+"\n", 0644)
	}
	cmd := processTestStart(t, executable, filepath.Join(user, "applications", "one.desktop"))
	for _, name := range []string{"Fixture", "one.desktop"} {
		if _, err := Execute(context.Background(), []string{"apps", "close", name}, allowAll); err == nil || !strings.Contains(err.Error(), "ambiguous") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("ambiguous process was signaled: %v", err)
	}
}

// Two entries for one program, the second with one more fixed argument
// (thunar and thunar --bulk-rename), are told apart by that argument: each
// close signals only the processes that are its own.
func TestCloseAppTellsEntriesApartByTheirArguments(t *testing.T) {
	user, _ := toolTestEnvironment(t)
	executable := processTestExecutable(t)
	apps := filepath.Join(user, "applications")
	toolTestFile(t, filepath.Join(apps, "plain.desktop"), "[Desktop Entry]\nType=Application\nName=Plain\nExec="+executable+" %U\n", 0644)
	toolTestFile(t, filepath.Join(apps, "narrow.desktop"), "[Desktop Entry]\nType=Application\nName=Narrow\nExec="+executable+" 61 %F\n", 0644)
	for _, tc := range []struct{ close, keep string }{{"Plain", "61"}, {"Narrow", "60"}} {
		plain := processTestStart(t, executable, "", "60")
		narrow := processTestStart(t, executable, "", "61")
		closed, kept := plain, narrow
		if tc.close == "Narrow" {
			closed, kept = narrow, plain
		}
		value, err := Execute(context.Background(), []string{"apps", "close", tc.close}, allowAll)
		if err != nil {
			t.Fatalf("closing %s: %v", tc.close, err)
		}
		if got := value.(map[string]any)["signaled_pids"].([]int); !slices.Equal(got, []int{closed.Process.Pid}) {
			t.Fatalf("closing %s signaled %v, want only %d", tc.close, got, closed.Process.Pid)
		}
		if err := kept.Process.Signal(syscall.Signal(0)); err != nil {
			t.Fatalf("closing %s ended the process with argument %s: %v", tc.close, tc.keep, err)
		}
		_ = kept.Process.Kill()
	}
}

func TestToolExecPermissionOutputAndCancellation(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if _, err := Execute(context.Background(), []string{"exec", "/bin/true"}, Env{}); err == nil || !strings.Contains(err.Error(), "approval") {
		t.Fatalf("permission: %v", err)
	}
	value, err := Execute(context.Background(), []string{"exec", "/bin/sh", "-c", "printf out; printf err >&2; exit 7"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	result := value.(toolExecResult)
	if result.Stdout != "out" || result.Stderr != "err" || result.ExitCode != 7 {
		t.Fatalf("result: %+v", result)
	}
	if _, err := Execute(context.Background(), []string{"exec", filepath.Join(t.TempDir(), "missing")}, allowAll); err == nil {
		t.Fatal("missing executable accepted")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := Execute(ctx, []string{"exec", "/bin/sleep", "60"}, allowAll); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancellation: %v", err)
	}
	value, err = Execute(context.Background(), []string{"exec", "/bin/sh", "-c", "head -c 20000 /dev/zero"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	result = value.(toolExecResult)
	if len(result.Stdout) != toolOutputLimit || !result.StdoutTruncated {
		t.Fatalf("bounded output: %d, %v", len(result.Stdout), result.StdoutTruncated)
	}
}

func TestOniIgnoreTermHelper(t *testing.T) {
	ready := os.Getenv("ONI_TEST_IGNORE_TERM_READY")
	if ready == "" {
		return
	}
	signal.Ignore(syscall.SIGTERM)
	if err := os.WriteFile(ready, []byte("ready"), 0600); err != nil {
		t.Fatal(err)
	}
	for {
		time.Sleep(time.Hour)
	}
}

func TestCloseReportsProcessThatIgnoredTerm(t *testing.T) {
	user, _ := toolTestEnvironment(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(t.TempDir(), "ready")
	desktop := filepath.Join(user, "applications", "stubborn.desktop")
	toolTestFile(t, desktop, "[Desktop Entry]\nType=Application\nName=Stubborn\nExec="+executable+" -test.run=^TestOniIgnoreTermHelper$\n", 0644)
	cmd := exec.Command(executable, "-test.run=^TestOniIgnoreTermHelper$")
	cmd.Env = append(os.Environ(), "ONI_TEST_IGNORE_TERM_READY="+ready)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	toolTestWaitFile(t, ready, "ready")
	value, err := Execute(context.Background(), []string{"apps", "close", "stubborn"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	result := value.(map[string]any)
	if len(result["exited_pids"].([]int)) != 0 || len(result["still_running_pids"].([]int)) != 1 {
		t.Fatalf("close outcome: %#v", result)
	}
	if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("process should remain alive: %v", err)
	}
}
