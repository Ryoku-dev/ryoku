package main

import (
	"bufio"
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestTrayWaitRequiresStableHost(t *testing.T) {
	tests := []struct {
		name    string
		samples []string
	}{
		{"late host", []string{"", "", ":1.1"}},
		{"vanished host", []string{":1.1", "", ":1.1"}},
		{"replaced owner", []string{":1.1", ":1.2", ":1.3"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			const settle = 35 * time.Millisecond
			n := 0
			var stableSince time.Time
			ok := waitForTray(ctx, 5*time.Millisecond, settle, func(context.Context) string {
				n++
				if n <= len(tt.samples) {
					if n == len(tt.samples) {
						stableSince = time.Now()
					}
					return tt.samples[n-1]
				}
				return tt.samples[len(tt.samples)-1]
			})
			if !ok || stableSince.IsZero() || time.Since(stableSince) < settle {
				t.Fatalf("returned %t after %d samples without a stable host", ok, n)
			}
		})
	}
}

func TestTrayWaitHonorsDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	called := false
	if ready := waitForTray(ctx, 10*time.Millisecond, 5*time.Millisecond, func(ctx context.Context) string {
		called = true
		<-ctx.Done()
		return ""
	}); ready || !called || ctx.Err() != context.DeadlineExceeded {
		t.Fatalf("ready: %t; probe ran: %t; deadline error: %v", ready, called, ctx.Err())
	}
}

func TestTrayReadyOwnerReadsPrivateBus(t *testing.T) {
	bin, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--session", "--nofork", "--print-address=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	connect := func() *dbus.Conn {
		t.Helper()
		c, err := dbus.Connect(strings.TrimSpace(line), dbus.WithContext(ctx))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	probe, watcher := connect(), connect()
	if got := trayReadyOwner(ctx, probe); got != "" {
		t.Fatalf("missing watcher returned %q", got)
	}
	tray := &trayState{}
	if err := watcher.Export(tray, dbus.ObjectPath(watcherPath), propsIface); err != nil {
		t.Fatal(err)
	}
	if reply, err := watcher.RequestName(watcherName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("claim watcher: %v %v", reply, err)
	}
	if got := trayReadyOwner(ctx, probe); got != "" {
		t.Fatalf("watcher without a host returned %q", got)
	}
	tray.mu.Lock()
	tray.hostReg = true
	tray.mu.Unlock()
	if got, want := trayReadyOwner(ctx, probe), watcher.Names()[0]; got != want {
		t.Fatalf("ready owner = %q, want %q", got, want)
	}
}
