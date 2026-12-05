package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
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

func processTestStart(t *testing.T, executable, desktop string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(executable, "60")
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
	value, err := executeTool(context.Background(), []string{"apps", "close", "Fixture"})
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
	if _, err := executeTool(context.Background(), []string{"apps", "close", "fixture.desktop"}); err == nil || !strings.Contains(err.Error(), "no running process") {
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
		if _, err := executeTool(context.Background(), []string{"apps", "close", name}); err == nil || !strings.Contains(err.Error(), "ambiguous") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("ambiguous process was signaled: %v", err)
	}
}

func TestToolExecPermissionOutputAndCancellation(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", config)
	if _, err := executeTool(context.Background(), []string{"exec", "/bin/true"}); err == nil || !strings.Contains(err.Error(), "approval") {
		t.Fatalf("permission: %v", err)
	}
	toolTestFile(t, filepath.Join(config, "ryoku", "shell.json"), `{"oni":{"fullAccess":true}}`, 0600)
	value, err := executeTool(context.Background(), []string{"exec", "/bin/sh", "-c", "printf out; printf err >&2; exit 7"})
	if err != nil {
		t.Fatal(err)
	}
	result := value.(toolExecResult)
	if result.Stdout != "out" || result.Stderr != "err" || result.ExitCode != 7 {
		t.Fatalf("result: %+v", result)
	}
	if _, err := executeTool(context.Background(), []string{"exec", filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Fatal("missing executable accepted")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := executeTool(ctx, []string{"exec", "/bin/sleep", "60"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancellation: %v", err)
	}
	value, err = executeTool(context.Background(), []string{"exec", "/bin/sh", "-c", "head -c 20000 /dev/zero"})
	if err != nil {
		t.Fatal(err)
	}
	result = value.(toolExecResult)
	if len(result.Stdout) != toolOutputLimit || !result.StdoutTruncated {
		t.Fatalf("bounded output: %d, %v", len(result.Stdout), result.StdoutTruncated)
	}
}

func TestToolExecApprovalBus(t *testing.T) {
	for _, mode := range []string{"allow", "deny", "cancel", "disconnect"} {
		t.Run(mode, func(t *testing.T) {
			runtime := t.TempDir()
			t.Setenv("XDG_RUNTIME_DIR", runtime)
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			listener, err := net.Listen("unix", filepath.Join(runtime, "ryoku-shell.sock"))
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			marker := filepath.Join(t.TempDir(), "executed")
			argv := []string{"/bin/sh", "-c", `printf ran > "$1"`, "sh", marker}
			seen := make(chan []string, 1)
			respond := make(chan struct{})
			serverErr := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					serverErr <- err
					return
				}
				defer conn.Close()
				reader := bufio.NewReader(conn)
				line, err := reader.ReadString('\n')
				if err != nil || !strings.HasPrefix(line, "bus ") {
					serverErr <- errors.New("missing bus handshake")
					return
				}
				if _, err := conn.Write([]byte("{\"op\":\"hello\",\"v\":1}\n")); err != nil {
					serverErr <- err
					return
				}
				var req struct {
					Op     string `json:"op"`
					ID     int    `json:"id"`
					Method string `json:"method"`
					Args   struct {
						Argv []string `json:"argv"`
					} `json:"args"`
				}
				if err := json.NewDecoder(reader).Decode(&req); err != nil {
					serverErr <- err
					return
				}
				if req.Op != "call" || req.ID != 1 || req.Method != "oni.machine.authorize" {
					serverErr <- errors.New("unexpected authorization request")
					return
				}
				seen <- req.Args.Argv
				<-respond
				switch mode {
				case "allow":
					_, err = conn.Write([]byte("{\"op\":\"reply\",\"id\":1,\"ok\":true,\"result\":{\"allowed\":true}}\n"))
				case "deny":
					_, err = conn.Write([]byte("{\"op\":\"reply\",\"id\":1,\"ok\":false,\"error\":\"denied\"}\n"))
				case "cancel":
					_ = conn.SetReadDeadline(time.Now().Add(time.Second))
					_, err = reader.ReadByte()
					if err == nil || !errors.Is(err, io.EOF) {
						serverErr <- errors.New("cancel did not close bus connection")
						return
					}
					err = nil
				}
				serverErr <- err
			}()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := executeTool(ctx, append([]string{"exec"}, argv...)); done <- err }()
			select {
			case got := <-seen:
				if len(got) != len(argv) {
					t.Fatalf("argv: %q", got)
				}
				for i := range argv {
					if got[i] != argv[i] {
						t.Fatalf("argv: %q", got)
					}
				}
			case err := <-serverErr:
				t.Fatalf("bus: %v", err)
			case <-time.After(2 * time.Second):
				t.Fatal("authorization request not received")
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("command ran before approval: %v", err)
			}
			if mode == "cancel" {
				cancel()
			}
			close(respond)
			select {
			case err := <-done:
				if mode == "allow" && err != nil {
					t.Fatalf("approved: %v", err)
				}
				if mode != "allow" && err == nil {
					t.Fatal("unapproved command succeeded")
				}
				if mode == "cancel" && !errors.Is(err, context.Canceled) {
					t.Fatalf("cancel: %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("execution did not finish")
			}
			if err := <-serverErr; err != nil {
				t.Fatal(err)
			}
			_, err = os.Stat(marker)
			if mode == "allow" && err != nil {
				t.Fatalf("approved command did not run: %v", err)
			}
			if mode != "allow" && !os.IsNotExist(err) {
				t.Fatalf("unapproved command ran: %v", err)
			}
		})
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
	value, err := executeTool(context.Background(), []string{"apps", "close", "stubborn"})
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
