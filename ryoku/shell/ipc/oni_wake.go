package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Oni's bots need onid at the moments their schedules fire, and onid exits
// when it has nothing to do. The shell holds the clock: onid tells it, over
// the supervisor link, the earliest moment a bot needs onid again, and the
// shell keeps exactly one timer for it. When it comes the shell starts onid
// as the start socket would and sends it the fire. Nothing polls: the timer
// is a wall-clock timer the kernel cancels when the clock jumps (a resume
// from suspend, a clock step), and the shell then arms it again. The last
// moment onid sent is kept in a small file, so a shell that restarts arms
// it again before onid next runs.

// oniWakeClock is the wall clock the wake timer runs on.
type oniWakeClock interface {
	Now() time.Time
	// Arm returns a channel that delivers true once at comes, or false
	// when the wall clock jumped first; stop releases the timer.
	Arm(at time.Time) (fired <-chan bool, stop func())
}

// oniWake is the shell's one timer for onid's bots.
type oniWake struct {
	clock oniWakeClock
	// fire starts onid and sends it the fire; a non-zero wait asks to try
	// again after it.
	fire func() time.Duration
	path string

	mu      sync.Mutex
	at      time.Time
	retry   time.Time
	paused  bool
	gen     uint64
	stopArm func()
}

// oniWakeFile is where the shell keeps the last moment onid asked for.
func oniWakeFile() string { return filepath.Join(stateDir(), "ryoku", "oni-wake.json") }

func newOniWake(clock oniWakeClock, path string, fire func() time.Duration) *oniWake {
	w := &oniWake{clock: clock, path: path, fire: fire, paused: true}
	var saved struct {
		At int64 `json:"at"`
	}
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &saved) == nil && saved.At > 0 {
		w.at = time.UnixMilli(saved.At)
	}
	return w
}

// set is onid naming the next moment; zero means none.
func (w *oniWake) set(at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.at, w.retry = at, time.Time{}
	w.saveLocked()
	w.armLocked()
}

// resume arms the timer for an enabled Oni; pause disarms it, keeping the
// moment for the next resume.
func (w *oniWake) resume() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.paused = false
	w.armLocked()
}

func (w *oniWake) pause() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.paused = true
	w.armLocked()
}

// next is the moment the timer is armed for, zero when it is not.
func (w *oniWake) next() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.paused {
		return time.Time{}
	}
	if !w.retry.IsZero() {
		return w.retry
	}
	return w.at
}

func (w *oniWake) saveLocked() {
	if w.path == "" {
		return
	}
	var ms int64
	if !w.at.IsZero() {
		ms = w.at.UnixMilli()
	}
	data, _ := json.Marshal(struct {
		At int64 `json:"at"`
	}{ms})
	if err := os.MkdirAll(filepath.Dir(w.path), 0o700); err != nil {
		return
	}
	tmp := w.path + ".tmp"
	if os.WriteFile(tmp, data, 0o600) == nil {
		_ = os.Rename(tmp, w.path)
	}
}

// armLocked replaces the timer with one for the current moment.
func (w *oniWake) armLocked() {
	w.gen++
	if w.stopArm != nil {
		w.stopArm()
		w.stopArm = nil
	}
	at := w.at
	if !w.retry.IsZero() {
		at = w.retry
	}
	if w.paused || at.IsZero() {
		return
	}
	fired, stop := w.clock.Arm(at)
	w.stopArm = stop
	gen := w.gen
	go func() {
		due, ok := <-fired
		if !ok {
			return
		}
		w.mu.Lock()
		if w.gen != gen {
			w.mu.Unlock()
			return
		}
		if !due {
			// the wall clock jumped: arm again for the same moment, which
			// fires at once when it has passed
			w.armLocked()
			w.mu.Unlock()
			return
		}
		w.stopArm()
		w.stopArm = nil
		// onid answers the fire with its next moment
		w.at, w.retry = time.Time{}, time.Time{}
		w.saveLocked()
		w.mu.Unlock()
		if wait := w.fire(); wait > 0 {
			w.mu.Lock()
			if w.gen == gen && w.at.IsZero() {
				w.at = at
				w.retry = w.clock.Now().Add(wait)
				w.saveLocked()
				w.armLocked()
			}
			w.mu.Unlock()
		}
	}()
}

// oniRealClock is the wall clock: a CLOCK_REALTIME timerfd armed at an
// absolute time that the kernel cancels when the clock is set.
type oniRealClock struct{}

func (oniRealClock) Now() time.Time { return time.Now() }

func (oniRealClock) Arm(at time.Time) (<-chan bool, func()) {
	ch := make(chan bool, 1)
	fd, err := unix.TimerfdCreate(unix.CLOCK_REALTIME, unix.TFD_NONBLOCK|unix.TFD_CLOEXEC)
	if err != nil {
		// without a timerfd the monotonic timer is the best there is
		t := time.AfterFunc(max(time.Until(at), 0), func() { ch <- true })
		return ch, func() { t.Stop() }
	}
	spec := unix.ItimerSpec{Value: unix.NsecToTimespec(max(at.UnixNano(), 1))}
	if err := unix.TimerfdSettime(fd, unix.TFD_TIMER_ABSTIME|unix.TFD_TIMER_CANCEL_ON_SET, &spec, nil); err != nil {
		_ = unix.Close(fd)
		t := time.AfterFunc(max(time.Until(at), 0), func() { ch <- true })
		return ch, func() { t.Stop() }
	}
	f := os.NewFile(uintptr(fd), "oni-wake")
	var once sync.Once
	stop := func() { once.Do(func() { _ = f.Close() }) }
	go func() {
		var buf [8]byte
		_, err := f.Read(buf[:])
		switch {
		case err == nil:
			ch <- true
		case errors.Is(err, syscall.ECANCELED):
			ch <- false
		default:
			// closed by stop
			close(ch)
		}
		stop()
	}()
	return ch, stop
}
