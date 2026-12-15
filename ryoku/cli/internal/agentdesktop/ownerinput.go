package agentdesktop

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// The owner's hands win. Physical keyboards, mice and touchpads are evdev
// devices; the virtual pointer and keyboard an agent drives are not, so any
// event read here is the owner and agent input waits until they stop.
// ponytail: needs read access to /dev/input (the input group); without it
// the check is skipped and Super+Ctrl+Escape remains the way to stop.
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
			go readOwnerInput(file)
		}
	}
}

// readOwnerInput reads 64-bit struct input_event records: a 16 byte time,
// then type, code and value. Keys, motion and touch mark the owner present.
func readOwnerInput(file *os.File) {
	defer file.Close()
	buf := make([]byte, 24*32)
	for {
		n, err := file.Read(buf)
		if err != nil {
			return
		}
		for i := 0; i+24 <= n; i += 24 {
			if kind := binary.NativeEndian.Uint16(buf[i+16:]); kind >= 1 && kind <= 3 {
				ownerInputAt.Store(time.Now().UnixNano())
				break
			}
		}
	}
}
