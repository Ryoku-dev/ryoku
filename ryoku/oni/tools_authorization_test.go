package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"
)

func TestNamedActionsRequireApproval(t *testing.T) {
	for _, action := range []string{"app-open", "app-close", "browser-open"} {
		for _, decision := range []string{"allow", "deny", "unavailable"} {
			t.Run(action+"/"+decision, func(t *testing.T) {
				user, _ := toolTestEnvironment(t)
				t.Setenv("XDG_CONFIG_HOME", t.TempDir())
				runtime := t.TempDir()
				t.Setenv("XDG_RUNTIME_DIR", runtime)
				executable := processTestExecutable(t)
				desktop := filepath.Join(user, "applications", "fixture.desktop")
				toolTestFile(t, desktop, "[Desktop Entry]\nType=Application\nName=Fixture\nExec="+executable+"\n", 0644)
				fixture := processTestStart(t, executable, "")
				marker := filepath.Join(t.TempDir(), "launched")
				bin := t.TempDir()
				t.Setenv("PATH", bin)
				t.Setenv("ONI_TEST_LAUNCH", marker)
				for _, name := range []string{"gio", "xdg-open"} {
					toolTestFile(t, filepath.Join(bin, name), "#!/bin/sh\nprintf launched > \"$ONI_TEST_LAUNCH\"\n", 0755)
				}
				var args []string
				switch action {
				case "app-open":
					args = []string{"apps", "open", "fixture"}
				case "app-close":
					args = []string{"apps", "close", "fixture"}
				case "browser-open":
					args = []string{"browser", "open", "https://example.org/"}
				}
				if decision == "unavailable" {
					if _, err := executeTool(context.Background(), args); err == nil {
						t.Fatal("action without assistant was accepted")
					}
				} else {
					listener, err := net.Listen("unix", filepath.Join(runtime, "ryoku-shell.sock"))
					if err != nil {
						t.Fatal(err)
					}
					defer listener.Close()
					seen := make(chan []string, 1)
					release := make(chan struct{})
					serverErr := make(chan error, 1)
					go func() {
						conn, err := listener.Accept()
						if err != nil {
							serverErr <- err
							return
						}
						defer conn.Close()
						reader := bufio.NewReader(conn)
						if _, err := reader.ReadString('\n'); err != nil {
							serverErr <- err
							return
						}
						if _, err := fmt.Fprintln(conn, `{"op":"hello","v":1}`); err != nil {
							serverErr <- err
							return
						}
						var request struct {
							Method string `json:"method"`
							Args   struct {
								Argv []string `json:"argv"`
							} `json:"args"`
						}
						if err := json.NewDecoder(reader).Decode(&request); err != nil {
							serverErr <- err
							return
						}
						if request.Method != "oni.machine.authorize" {
							serverErr <- fmt.Errorf("unexpected method %q", request.Method)
							return
						}
						seen <- request.Args.Argv
						<-release
						reply := `{"op":"reply","id":1,"ok":true,"result":{"allowed":true}}`
						if decision == "deny" {
							reply = `{"op":"reply","id":1,"ok":false,"error":"denied"}`
						}
						_, err = fmt.Fprintln(conn, reply)
						serverErr <- err
					}()
					done := make(chan error, 1)
					go func() { _, err := executeTool(context.Background(), args); done <- err }()
					select {
					case got := <-seen:
						want := append([]string{"ryoku-oni", "tool"}, args...)
						if !reflect.DeepEqual(got, want) {
							t.Fatalf("approval argv = %q, want %q", got, want)
						}
					case err := <-serverErr:
						t.Fatalf("bus: %v", err)
					case <-time.After(2 * time.Second):
						t.Fatal("no approval request")
					}
					if err := fixture.Process.Signal(syscall.Signal(0)); err != nil {
						t.Fatalf("process stopped before approval: %v", err)
					}
					if _, err := os.Stat(marker); !os.IsNotExist(err) {
						t.Fatalf("launched before approval: %v", err)
					}
					close(release)
					select {
					case err := <-done:
						if decision == "allow" && err != nil {
							t.Fatal(err)
						}
						if decision == "deny" && err == nil {
							t.Fatal("denied action succeeded")
						}
					case <-time.After(3 * time.Second):
						t.Fatal("action did not finish")
					}
					if err := <-serverErr; err != nil {
						t.Fatal(err)
					}
				}
				if decision == "allow" && action != "app-close" {
					toolTestWaitFile(t, marker, "launched")
				} else if _, err := os.Stat(marker); !os.IsNotExist(err) {
					t.Fatalf("unexpected launch: %v", err)
				}
				if decision == "allow" && action == "app-close" {
					if err := fixture.Wait(); err == nil {
						t.Fatal("expected SIGTERM")
					}
				} else if err := fixture.Process.Signal(syscall.Signal(0)); err != nil {
					t.Fatalf("unapproved process stopped: %v", err)
				}
			})
		}
	}
}

func TestReadOnlyToolsNeedNoApproval(t *testing.T) {
	toolTestEnvironment(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	for _, args := range [][]string{{"apps", "list"}, {"desktop", "status"}} {
		if _, err := executeTool(context.Background(), args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
}
