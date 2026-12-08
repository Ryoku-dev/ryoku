package main

import (
	"context"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// Reading a selection or field through AT-SPI needs accessibility on for the
// session, and turning it on makes every Chromium and Electron app build its
// whole accessibility tree. When the daemon is the one that turned it on, it
// turns it back off once no AT-SPI read has come for oniA11yIdle; a read in
// that window extends it, so a Replace soon after the read still finds its
// field. If it was on already (a screen reader, the person's own setting) the
// daemon never touches it.

var oniA11yIdle = 3 * time.Minute

// oniA11yRevert turns session accessibility back off, unless a screen reader
// came up meanwhile. Tests replace it.
var oniA11yRevert = func() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	session, err := dbus.ConnectSessionBus()
	if err != nil {
		return
	}
	defer session.Close()
	status := session.Object("org.a11y.Bus", "/org/a11y/bus")
	var reader dbus.Variant
	if status.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, "org.a11y.Status", "ScreenReaderEnabled").Store(&reader) == nil {
		if on, _ := reader.Value().(bool); on {
			return
		}
	}
	_ = status.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Set", 0, "org.a11y.Status", "IsEnabled", dbus.MakeVariant(false)).Err
}

type oniA11yLease struct {
	mu    sync.Mutex
	owned bool
	timer *time.Timer
}

var oniA11y = &oniA11yLease{}

// took records that the daemon turned accessibility on.
func (l *oniA11yLease) took() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.owned = true
	l.arm()
}

// used extends the lease when the daemon holds it.
func (l *oniA11yLease) used() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.owned {
		l.arm()
	}
}

func (l *oniA11yLease) arm() {
	if l.timer != nil {
		l.timer.Stop()
	}
	l.timer = time.AfterFunc(oniA11yIdle, l.expire)
}

func (l *oniA11yLease) expire() {
	l.mu.Lock()
	if !l.owned {
		l.mu.Unlock()
		return
	}
	l.owned = false
	l.timer = nil
	l.mu.Unlock()
	oniA11yRevert()
}
