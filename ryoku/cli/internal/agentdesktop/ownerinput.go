package agentdesktop

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The owner's hands win. Physical keyboards, mice and touchpads are evdev
// devices; the virtual pointer and keyboard an agent drives are not, so any
// event read here is the owner and agent input waits until they stop.
// ponytail: needs read access to /dev/input (the input group); without it
// the check is skipped and the stop button and Super+Ctrl+Escape remain the way to stop.
const ownerQuiet = 1500 * time.Millisecond

// ownerInputDir is where the owner's keyboards and mice are. Only a test
// build moves it (-ldflags -X), so a nested sandbox ignores the real
// keyboard; no setting or variable can, since an agent could set those.
var ownerInputDir = "/dev/input"

var (
	ownerInputAt  atomic.Int64
	ownerWatching sync.Once
	errOwnerBusy  = errors.New("the owner is using the mouse or keyboard. Wait until they stop, then look at the screen again before acting")
)

// escStops says the owner's keyboards can be read, so Esc twice works.
var escStops atomic.Bool

const (
	keyEscape = 1
	escTwice  = 500 * time.Millisecond
	// how long after its last action an agent still counts as working
	drivingFor = 20 * time.Second
)

// stopKeys watches one keyboard for Esc pressed twice in a row, the stop
// anyone finds without knowing a shortcut.
type stopKeys struct{ last time.Time }

func (s *stopKeys) press(code uint16, at time.Time) bool {
	if code != keyEscape {
		s.last = time.Time{}
		return false
	}
	twice := !s.last.IsZero() && at.Sub(s.last) <= escTwice
	s.last = at
	if twice {
		s.last = time.Time{}
	}
	return twice
}

// agentDriving says an agent acted moments ago. Otherwise Esc twice is the
// owner's own business.
func agentDriving() bool {
	dir, err := agentRuntime()
	if err != nil {
		return false
	}
	if readTask().State == "working" {
		return true
	}
	info, err := os.Stat(filepath.Join(dir, "driving"))
	return err == nil && time.Since(info.ModTime()) < drivingFor
}

// onEscTwice is swapped by tests.
var onEscTwice = func() { _ = ownerStop() }

func ownerBusy() bool {
	ownerWatching.Do(watchOwnerInput)
	at := ownerInputAt.Load()
	return at != 0 && time.Since(time.Unix(0, at)) < ownerQuiet
}

func watchOwnerInput() {
	seen := map[string]bool{}
	for _, pattern := range []string{"by-path/*-event-kbd", "by-path/*-event-mouse", "by-id/*-event-kbd", "by-id/*-event-mouse"} {
		links, _ := filepath.Glob(filepath.Join(ownerInputDir, pattern))
		for _, link := range links {
			device, err := filepath.EvalSymlinks(link)
			if err != nil || seen[device] {
				continue
			}
			seen[device] = true
			file, err := os.Open(device)
			if err != nil {
				continue
			}
			if strings.HasSuffix(link, "-kbd") {
				escStops.Store(true)
			}
			go readOwnerInput(file)
		}
	}
}

// readOwnerInput reads 64-bit struct input_event records: a 16 byte time,
// then type, code and value. Keys, motion and touch mark the owner present.
func readOwnerInput(file io.ReadCloser) {
	defer file.Close()
	var stop stopKeys
	buf := make([]byte, 24*32)
	for {
		n, err := file.Read(buf)
		if err != nil {
			return
		}
		for i := 0; i+24 <= n; i += 24 {
			kind, code, value := binary.NativeEndian.Uint16(buf[i+16:]), binary.NativeEndian.Uint16(buf[i+18:]), binary.NativeEndian.Uint32(buf[i+20:])
			if kind < 1 || kind > 3 {
				continue
			}
			ownerInputAt.Store(time.Now().UnixNano())
			if kind == 1 && value == 1 && stop.press(code, time.Now()) && agentDriving() {
				onEscTwice()
			}
		}
	}
}
