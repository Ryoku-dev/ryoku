package conn

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"ryoku-i18n"
	"ryoku/oni/wire"
)

// SetOn follows the master switch. Switching on runs while the daemon is
// down, so it goes through the ryoni command; switching off is a setting the
// running daemon takes, with the command as the way out when it is gone.
// done hears nil once the request was accepted.
func (s *Store) SetOn(on bool, done func(error)) {
	s.change(func(snap *Snapshot) { snap.Switching = true })
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
		defer cancel()
		var err error
		if on {
			err = s.turnOn(ctx)
		} else {
			err = s.turnOff(ctx)
		}
		if err != nil {
			s.change(func(snap *Snapshot) { snap.Switching = false })
		}
		s.nudge()
		s.post(func() {
			if done != nil {
				done(err)
			}
		})
	}()
}

func (s *Store) turnOn(ctx context.Context) error {
	if s.options.TurnOn != nil {
		return s.options.TurnOn(ctx)
	}
	return ryoni(ctx, "on")
}

func (s *Store) turnOff(ctx context.Context) error {
	err := s.call(ctx, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingOn, Value: []byte("false")}, nil)
	if err == nil || wire.CodeOf(err) != "" && wire.CodeOf(err) != wire.CodeUnavailable {
		return err
	}
	if s.options.TurnOff != nil {
		return s.options.TurnOff(ctx)
	}
	return ryoni(ctx, "off")
}

// ryoni runs one verb of the CLI that ships beside the app.
func ryoni(ctx context.Context, verb string) error {
	path := ""
	if self, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(self), "ryoni")
		if info, err := os.Stat(beside); err == nil && !info.IsDir() {
			path = beside
		}
	}
	if path == "" {
		found, err := exec.LookPath("ryoni")
		if err != nil {
			return errors.New(i18n.T("The ryoni command is not installed, so the switch could not be changed."))
		}
		path = found
	}
	out, err := exec.CommandContext(ctx, path, verb).CombinedOutput()
	if err != nil {
		if len(out) > 0 {
			return errors.New(string(out[:min(len(out), 400)]))
		}
		return errors.New(i18n.T("The ryoni command failed, so the switch could not be changed."))
	}
	return nil
}
