package main

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestOniHold(t *testing.T) {
	fired := make(chan struct{}, 4)
	h := &oniHold{delay: 40 * time.Millisecond, fire: func() { fired <- struct{}{} }}
	defer h.close()
	quiet := func() {
		t.Helper()
		select {
		case <-fired:
			t.Fatal("unexpected activation")
		case <-time.After(80 * time.Millisecond):
		}
	}
	activation := func() {
		t.Helper()
		select {
		case <-fired:
		case <-time.After(time.Second):
			t.Fatal("hold did not activate")
		}
	}
	// A short hold cannot open the assistant.
	h.update(1, 29, 1)
	h.update(1, 56, 1)
	h.update(1, 56, 0)
	quiet()
	h.update(1, 29, 0)
	// Another key cancels the chord even if it is later released.
	h.update(1, 56, 1)
	h.update(1, 29, 1)
	h.update(1, 30, 1)
	h.update(1, 30, 0)
	quiet()
	h.update(1, 56, 0)
	h.update(1, 29, 0)
	// Separate keyboards and either modifier order are supported.
	h.update(1, 100, 1)
	h.update(2, 97, 1)
	activation()
	quiet()
	h.update(1, 100, 0)
	h.update(2, 97, 0)
	// Disconnect cancels a pending hold; a later chord can re-arm.
	h.update(1, 29, 1)
	h.update(2, 56, 1)
	h.remove(2)
	quiet()
	h.update(1, 29, 0)
	h.update(1, 29, 1)
	h.update(1, 56, 1)
	activation()
}

func TestOniHoldOptIn(t *testing.T) {
	started := make(chan struct{}, 2)
	stopped := make(chan struct{}, 2)
	manager := &oniHoldManager{run: func(ctx context.Context) {
		started <- struct{}{}
		<-ctx.Done()
		stopped <- struct{}{}
	}}
	d := &daemon{oniHold: manager, quit: make(chan struct{})}
	defer close(d.quit)
	d.syncOniHold([]byte(`{}`))
	select {
	case <-started:
		t.Fatal("started without opt-in")
	default:
	}
	d.syncOniHold([]byte(`{"oni":{"on":true,"screenAssistant":true}}`))
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("did not start after opt-in")
	}
	d.syncOniHold([]byte(`{"oni":{"on":true,"screenAssistant":true}}`))
	select {
	case <-started:
		t.Fatal("started twice")
	default:
	}
	d.syncOniHold([]byte(`{"oni":{"on":false,"screenAssistant":true}}`))
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("did not stop after opt-out")
	}
}

func TestOniHoldDeviceReader(t *testing.T) {
	root := t.TempDir()
	sysRoot, devRoot := filepath.Join(root, "sys"), filepath.Join(root, "dev")
	caps := filepath.Join(sysRoot, "event0", "device", "capabilities")
	if err := os.MkdirAll(caps, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(devRoot, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(caps, "key"), []byte("200100050000000"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(devRoot, "event0")
	if err := unix.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	writer, err := os.OpenFile(path, os.O_RDWR|unix.O_NONBLOCK, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fired := make(chan struct{}, 1)
	released := make(chan struct{}, 1)
	go watchOniHold(ctx, sysRoot, devRoot, time.Second, func() { fired <- struct{}{} }, func() { released <- struct{}{} })
	time.Sleep(100 * time.Millisecond)
	for _, code := range []uint16{29, 56} {
		raw := make([]byte, linuxInputEventSize)
		binary.NativeEndian.PutUint16(raw[16:18], evKey)
		binary.NativeEndian.PutUint16(raw[18:20], code)
		binary.NativeEndian.PutUint32(raw[20:24], 1)
		if _, err := writer.Write(raw); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-fired:
		t.Fatal("activated before the one-second hold")
	case <-time.After(800 * time.Millisecond):
	}
	select {
	case <-fired:
	case <-time.After(time.Second):
		t.Fatal("device hold did not activate")
	}
	for _, code := range []uint16{29, 56} {
		raw := make([]byte, linuxInputEventSize)
		binary.NativeEndian.PutUint16(raw[16:18], evKey)
		binary.NativeEndian.PutUint16(raw[18:20], code)
		binary.NativeEndian.PutUint32(raw[20:24], 0)
		if _, err := writer.Write(raw); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("releasing the chord did not stop the hold")
	}
}
