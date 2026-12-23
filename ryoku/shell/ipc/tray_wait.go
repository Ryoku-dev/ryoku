package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	trayStartupTimeout = 15 * time.Second
	trayStartupSettle  = 3 * time.Second
	trayStartupPoll    = 250 * time.Millisecond
)

func runTrayWait(args []string) int {
	if len(args) < 2 || args[0] != "--" {
		fmt.Fprintln(os.Stderr, "usage: ryoku-shell tray wait -- <program> [args...]")
		return 2
	}
	path, err := exec.LookPath(args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ryoku-shell:", err)
		return 1
	}

	// Do not activate a bus or a tray service on behalf of an autostart entry.
	address := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if address != "" && address != "autolaunch:" {
		ctx, cancel := context.WithTimeout(context.Background(), trayStartupTimeout)
		ready := waitForSessionTray(ctx, address)
		cancel()
		if !ready {
			fmt.Fprintln(os.Stderr, "ryoku-shell: tray not ready; starting the application anyway")
		}
	}

	// Preserve arguments and the application's own signals and exit status.
	if err := syscall.Exec(path, args[1:], os.Environ()); err != nil {
		fmt.Fprintln(os.Stderr, "ryoku-shell:", err)
		return 1
	}
	return 0
}

func waitForSessionTray(ctx context.Context, address string) bool {
	result := make(chan bool, 1)
	go func() {
		ready := false
		defer func() { result <- ready }()
		conn, err := dbus.Connect(address, dbus.WithContext(ctx))
		if err != nil {
			return
		}
		defer conn.Close()
		ready = waitForTray(ctx, trayStartupPoll, trayStartupSettle, func(ctx context.Context) string {
			return trayReadyOwner(ctx, conn)
		})
	}()
	select {
	case <-ctx.Done():
		return false
	case ready := <-result:
		return ready
	}
}

// A briefly ready host can disappear during login; a new owner or a missing
// host must start the settling window over.
func waitForTray(ctx context.Context, interval, settle time.Duration, probe func(context.Context) string) bool {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var owner string
	var since time.Time
	for ctx.Err() == nil {
		sampleCtx, cancel := context.WithTimeout(ctx, interval)
		current := probe(sampleCtx)
		cancel()
		now := time.Now()
		if current != owner {
			owner, since = current, now
		}
		if owner != "" && now.Sub(since) >= settle && ctx.Err() == nil {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
	return false
}

func trayReadyOwner(ctx context.Context, conn *dbus.Conn) string {
	getOwner := func() string {
		var owner string
		if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner",
			dbus.FlagNoAutoStart, watcherName).Store(&owner); err != nil {
			return ""
		}
		return owner
	}
	owner := getOwner()
	if owner == "" {
		return ""
	}
	var registered dbus.Variant
	if err := conn.Object(owner, dbus.ObjectPath(watcherPath)).CallWithContext(ctx, propsIface+".Get",
		dbus.FlagNoAutoStart, watcherIface, "IsStatusNotifierHostRegistered").Store(&registered); err != nil {
		return ""
	}
	if ready, ok := registered.Value().(bool); !ok || !ready || getOwner() != owner {
		return ""
	}
	return owner
}
