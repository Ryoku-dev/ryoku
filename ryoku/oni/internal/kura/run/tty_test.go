package run

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestTerminalRunSeesTerminalSizeAndScrubbedOutput(t *testing.T) {
	secret := Secret{Name: "TOKEN", Value: []byte("tty-c0ffee")}
	var out, errOut bytes.Buffer
	exit, err := Run(context.Background(), Spec{
		Program: "/bin/sh",
		Args:    []string{"-c", `[ -t 0 ] && [ -t 1 ] && [ -t 2 ] && echo terminal; stty size; printf 'secret:%s\n' "$TOKEN" >&2`},
		Secrets: []Secret{secret},
		TTY:     &TTY{Cols: 91, Rows: 33},
	}, nil, &out, &errOut, nil)
	if err != nil || exit != 0 {
		t.Fatalf("Run = %d, %v, %q", exit, err, out.String())
	}
	text := out.String()
	for _, want := range []string{"terminal", "33 91", "secret:[TOKEN]"} {
		if !strings.Contains(text, want) {
			t.Errorf("output %q lacks %q", text, want)
		}
	}
	if strings.Contains(text, string(secret.Value)) || errOut.Len() != 0 {
		t.Errorf("unscrubbed or split output: %q, %q", text, errOut.String())
	}
}

func TestTerminalRunRelaysInputAndEnd(t *testing.T) {
	var out bytes.Buffer
	exit, err := Run(context.Background(), Spec{
		Program: "/bin/sh",
		Args:    []string{"-c", `read first; echo "got:$first"; cat >/dev/null; echo "ended"`},
		TTY:     &TTY{Cols: 80, Rows: 24},
	}, strings.NewReader("hello\nunfinished"), &out, &out, nil)
	if err != nil || exit != 0 {
		t.Fatalf("Run = %d, %v, %q", exit, err, out.String())
	}
	if !strings.Contains(out.String(), "got:hello") || !strings.Contains(out.String(), "ended") {
		t.Fatalf("output %q", out.String())
	}
}

func TestTerminalResizeReachesProgram(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := newWatch()
	resize := make(chan TTY, 1)
	done := make(chan error, 1)
	go func() {
		_, err := Run(ctx, Spec{
			Program: "/bin/sh",
			Args:    []string{"-c", `trap 'echo "now:$(stty size)"' WINCH; echo "start:$(stty size)"; while :; do sleep 0.05; done`},
			TTY:     &TTY{Cols: 80, Rows: 24},
		}, nil, out, out, resize)
		done <- err
	}()
	out.waitFor(t, "start:24 80")
	resize <- TTY{Cols: 120, Rows: 40}
	out.waitFor(t, "now:40 120")
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}
