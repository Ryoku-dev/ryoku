package speak

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

// Exec plays sound with the first player program the desktop has:
// PipeWire's pw-play or pw-cat, else PulseAudio's paplay, else ALSA's aplay.
// One runs for a reading and ends with it, so the sentences follow each
// other with no gap.
type Exec struct {
	// Lookup finds a program; nil is exec.LookPath.
	Lookup func(string) (string, error)
}

func (e Exec) find() (string, func(rate int) []string, error) {
	look := e.Lookup
	if look == nil {
		look = exec.LookPath
	}
	r := strconv.Itoa
	candidates := []struct {
		name string
		args func(int) []string
	}{
		{"pw-play", func(rate int) []string {
			return []string{"--raw", "--rate", r(rate), "--channels", "1", "--format", "s16", "--media-role", "Accessibility", "-"}
		}},
		{"pw-cat", func(rate int) []string {
			return []string{"--playback", "--raw", "--rate", r(rate), "--channels", "1", "--format", "s16", "--media-role", "Accessibility", "-"}
		}},
		{"paplay", func(rate int) []string {
			return []string{"--raw", "--format=s16le", "--rate=" + r(rate), "--channels=1", "--client-name=Oni Helper"}
		}},
		{"aplay", func(rate int) []string {
			return []string{"-q", "-t", "raw", "-f", "S16_LE", "-r", r(rate), "-c", "1", "-"}
		}},
	}
	for _, c := range candidates {
		if path, err := look(c.name); err == nil {
			return path, c.args, nil
		}
	}
	return "", nil, errNoPlayer
}

var errNoPlayer = errors.New("Oni found no program to play sound with: it needs pw-play from PipeWire, paplay or aplay.")

// Ready reports whether a player program is present.
func (e Exec) Ready() bool {
	_, _, err := e.find()
	return err == nil
}

// Open starts the player for sound at rate. Ending ctx stops it at once.
func (e Exec) Open(ctx context.Context, rate int) (Sink, error) {
	path, args, err := e.find()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, path, args(rate)...)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	s := &execSink{ctx: ctx, cmd: cmd, in: in, errs: &limited{max: 4 << 10}, exited: make(chan struct{})}
	cmd.Stderr = s.errs
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("The sound player could not start: %w", err)
	}
	go func() {
		s.err = cmd.Wait()
		close(s.exited)
	}()
	return s, nil
}

type execSink struct {
	ctx    context.Context
	cmd    *exec.Cmd
	in     io.WriteCloser
	errs   *limited
	exited chan struct{}
	err    error
	once   sync.Once
}

func (s *execSink) Write(p []byte) error {
	if _, err := s.in.Write(p); err != nil {
		return s.failure(err)
	}
	return nil
}

// Close ends the sound and returns once the player has played it.
func (s *execSink) Close() error {
	s.once.Do(func() { _ = s.in.Close() })
	<-s.exited
	if s.err != nil {
		return s.failure(s.err)
	}
	return nil
}

func (s *execSink) failure(err error) error {
	if s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	select {
	case <-s.exited:
		if s.err != nil {
			err = s.err
		}
	case <-time.After(time.Second):
	}
	return fmt.Errorf("The sound could not be played: %s", lastLine(s.errs.String(), err))
}
