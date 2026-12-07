package run

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestRunScrubsEveryFormOnBothStreams(t *testing.T) {
	secrets := []Secret{{Name: "TOKEN", Value: []byte("tok-9f8e7d")}, {Name: "OTHER", Value: []byte("second-value-42")}}
	var out, errOut bytes.Buffer
	exit, err := Run(context.Background(), Spec{
		Program: "/bin/sh",
		Args:    []string{"-c", `printf 'out:%s %s' "$TOKEN" "$OTHER"; printf '%s' "$TOKEN" | /usr/bin/base64 >&2`},
		Secrets: secrets,
	}, nil, &out, &errOut, nil)
	if err != nil || exit != 0 {
		t.Fatalf("Run = %d, %v", exit, err)
	}
	if out.String() != "out:[TOKEN] [OTHER]" || strings.TrimSpace(errOut.String()) != "[TOKEN]" {
		t.Fatalf("stdout %q, stderr %q", out.String(), errOut.String())
	}
}

// A prompt shorter than what the scrubber holds back must still reach the
// caller while the program waits for an answer.
func TestRunReleasesHeldOutputWhileProgramWaits(t *testing.T) {
	out := newWatch()
	in, feed := io.Pipe()
	done := make(chan error, 1)
	go func() {
		_, err := Run(context.Background(), Spec{
			Program: "/bin/sh",
			Args:    []string{"-c", `printf 'Password: '; read reply; echo "got:$reply"`},
			Secrets: []Secret{{Name: "TOKEN", Value: []byte("a-twenty-byte-value!")}},
		}, in, out, out, nil)
		done <- err
	}()
	out.waitFor(t, "Password: ")
	io.WriteString(feed, "yes\n")
	feed.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	out.waitFor(t, "got:yes")
}

func TestRunRelaysStdinAndItsEnd(t *testing.T) {
	var out bytes.Buffer
	exit, err := Run(context.Background(), Spec{
		Program: "/bin/sh",
		Args:    []string{"-c", "cat; echo end"},
	}, strings.NewReader("line one\nno newline"), &out, &out, nil)
	if err != nil || exit != 0 || out.String() != "line one\nno newlineend\n" {
		t.Fatalf("Run = %d, %v, %q", exit, err, out.String())
	}
}

func TestRunReportsExitStatus(t *testing.T) {
	for script, want := range map[string]int{"exit 0": 0, "exit 7": 7, "kill -TERM $$": 128 + 15, "kill -KILL $$": 128 + 9} {
		var out bytes.Buffer
		exit, err := Run(context.Background(), Spec{Program: "/bin/sh", Args: []string{"-c", script}}, nil, &out, &out, nil)
		if err != nil || exit != want {
			t.Errorf("%s: Run = %d, %v; want %d", script, exit, err, want)
		}
	}
}

func TestRunRefusesProgramsNotNamedByAbsolutePath(t *testing.T) {
	for _, program := range []string{"sh", "./sh", "/bin/../bin/sh", ""} {
		var out bytes.Buffer
		if _, err := Run(context.Background(), Spec{Program: program, Args: []string{"-c", "echo ran"}}, nil, &out, &out, nil); err == nil || out.Len() != 0 {
			t.Errorf("%q: ran with %q, %v", program, out.String(), err)
		}
	}
}

func TestCancelKillsProgramAndWhatItStarted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := newWatch()
	type result struct {
		exit int
		err  error
	}
	done := make(chan result, 1)
	go func() {
		exit, err := Run(ctx, Spec{
			Program: "/bin/sh",
			Args:    []string{"-c", "sleep 60 & echo child:$!; wait"},
		}, nil, out, out, nil)
		done <- result{exit, err}
	}()
	text := out.waitFor(t, "\n")
	pid, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(text, "child:")))
	if err != nil {
		t.Fatalf("no grandchild pid in %q", text)
	}
	cancel()
	select {
	case r := <-done:
		if !errors.Is(r.err, context.Canceled) {
			t.Fatalf("Run = %d, %v; want cancelled", r.exit, r.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if err := unix.Kill(pid, 0); errors.Is(err, unix.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			unix.Kill(pid, unix.SIGKILL)
			t.Fatalf("grandchild %d survived the cancel", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
