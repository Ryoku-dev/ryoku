package client

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"time"

	"ryoku/oni/wire"
)

// startWait bounds how long Dial asks the shell to start onid.
var startWait = 4 * time.Second

const (
	dialTimeout  = 200 * time.Millisecond
	readyTimeout = 500 * time.Millisecond
	startTimeout = time.Second
	retryPause   = 100 * time.Millisecond
)

// Dial connects to side with the side's default admit check.
func Dial(ctx context.Context, side wire.Side) (*Conn, error) {
	return DialWith(ctx, side, DefaultAdmit(side))
}

// DialWith connects to side and calls admit on the raw connection before the
// ready byte is read; a refusal closes it and nothing is sent. For the agent
// and admin sides it asks the shell to start onid when nothing answers. For
// the Kura admin side it first asks control for Kura's state, which starts
// the keeper, and admits only the keeper pid control reports, before admit.
// A nil admit means the side's default.
func DialWith(ctx context.Context, side wire.Side, admit func(*net.UnixConn) error) (*Conn, error) {
	if admit == nil {
		admit = DefaultAdmit(side)
	}
	switch side {
	case wire.SideAgent, wire.SideAdmin:
		return dialStarting(ctx, side, admit)
	case wire.SideKuraAdmin:
		admin, err := dialStarting(ctx, wire.SideAdmin, DefaultAdmit(wire.SideAdmin))
		if err != nil {
			return nil, err
		}
		var state wire.KuraState
		err = admin.Call(ctx, wire.OpKuraState, wire.Empty{}, &state)
		admin.Close()
		if err != nil {
			return nil, err
		}
		keeper := admitKeeper(state.Pid)
		return dialRetrying(ctx, side, func(uc *net.UnixConn) error {
			if err := keeper(uc); err != nil {
				return err
			}
			return admit(uc)
		})
	case wire.SideLink:
		path, err := SocketPath(side)
		if err != nil {
			return nil, err
		}
		wc, err := dialReady(ctx, path, admit)
		if err != nil {
			return nil, unwrapRefusal(err)
		}
		return newConn(wc, side), nil
	}
	return nil, fmt.Errorf("the %s side has no socket", side)
}

// refusal marks an admit failure: the listener is alive but not trusted, so
// starting or retrying would only reach it again.
type refusal struct{ err error }

func (r *refusal) Error() string { return r.err.Error() }

func unwrapRefusal(err error) error {
	var r *refusal
	if errors.As(err, &r) {
		return r.err
	}
	return err
}

// dialStarting keeps the old property that nothing is retried once a
// request byte was sent: every retry happens before the ready byte, and the
// ready byte proves a live server checked us.
func dialStarting(ctx context.Context, side wire.Side, admit func(*net.UnixConn) error) (*Conn, error) {
	dir, err := RuntimeDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, socketName(side))
	deadline := time.Now().Add(startWait)
	var startErr error
	for {
		wc, err := dialReady(ctx, path, admit)
		if err == nil {
			return newConn(wc, side), nil
		}
		var r *refusal
		if errors.As(err, &r) {
			return nil, r.err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if time.Now().After(deadline) {
			if startErr != nil {
				return nil, wire.NewError(wire.CodeUnavailable, fmt.Sprintf("could not start Oni through the Ryoku shell: %v", startErr))
			}
			return nil, wire.NewError(wire.CodeUnavailable, "Oni did not start in time")
		}
		status, err := requestStart(ctx, dir)
		switch {
		case err != nil:
			startErr = err
		case status == "disabled":
			return nil, wire.NewError(wire.CodeDisabled, "Oni is turned off")
		case status == "error":
			return nil, wire.NewError(wire.CodeUnavailable, "the Ryoku shell could not start Oni")
		default:
			startErr = nil
		}
		if err := pause(ctx, retryPause); err != nil {
			return nil, err
		}
	}
}

// dialRetrying waits for a socket another process is bringing up.
func dialRetrying(ctx context.Context, side wire.Side, admit func(*net.UnixConn) error) (*Conn, error) {
	path, err := SocketPath(side)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(startWait)
	for {
		wc, err := dialReady(ctx, path, admit)
		if err == nil {
			return newConn(wc, side), nil
		}
		var r *refusal
		if errors.As(err, &r) {
			return nil, r.err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if time.Now().After(deadline) {
			return nil, wire.NewError(wire.CodeUnavailable, fmt.Sprintf("Kura is not answering: %v", err))
		}
		if err := pause(ctx, retryPause); err != nil {
			return nil, err
		}
	}
}

// dialReady connects to path, checks the listener and waits for its ready
// byte. The process stays revealed from before the connect, since the
// server may check it as soon as the connection is queued, until the
// server has answered.
func dialReady(ctx context.Context, path string, admit func(*net.UnixConn) error) (*wire.Conn, error) {
	hide := Reveal()
	defer hide()
	d := net.Dialer{Timeout: dialTimeout}
	nc, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	uc, ok := nc.(*net.UnixConn)
	if !ok {
		nc.Close()
		return nil, fmt.Errorf("%s is not a unix socket", path)
	}
	if err := admit(uc); err != nil {
		nc.Close()
		return nil, &refusal{err}
	}
	wc := wire.NewConn(nc)
	_ = wc.SetReadDeadline(time.Now().Add(readyTimeout))
	if err := wc.ReadReady(); err != nil {
		wc.Close()
		var refused *wire.Refusal
		if errors.As(err, &refused) {
			return nil, &refusal{refused.Err}
		}
		return nil, err
	}
	_ = wc.SetReadDeadline(time.Time{})
	return wc, nil
}

func requestStart(ctx context.Context, dir string) (string, error) {
	d := net.Dialer{Timeout: startTimeout}
	conn, err := d.DialContext(ctx, "unix", filepath.Join(dir, "start.sock"))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(startTimeout))
	if _, err := io.WriteString(conn, "start\n"); err != nil {
		return "", err
	}
	line, err := bufio.NewReaderSize(conn, 64).ReadSlice('\n')
	if err != nil {
		return "", err
	}
	switch s := string(line); s {
	case "ok\n", "wait\n", "disabled\n", "error\n":
		return s[:len(s)-1], nil
	}
	return "", errors.New("the Ryoku shell sent an invalid startup response")
}

func pause(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
