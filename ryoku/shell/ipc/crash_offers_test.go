package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestCrashJournalScope(t *testing.T) {
	args := crashJournalArgs("1234")
	for _, want := range []string{"--follow", "--lines=0", "--output=json",
		"--output-fields=MESSAGE_ID,COREDUMP_UID,COREDUMP_COMM,COREDUMP_SIGNAL,_UID,USER_UNIT,UNIT_RESULT",
		"COREDUMP_UID=1234", "_UID=1234", "USER_UNIT=ryoku-hub-mobile.service"} {
		if !slices.Contains(args, want) {
			t.Fatalf("missing %q in %v", want, args)
		}
	}
	const dump = `{"MESSAGE_ID":"fc2e22bc6ee647b6b90729ab34a250b1","COREDUMP_UID":"1234","COREDUMP_COMM":"ryotunes","COREDUMP_SIGNAL":"11"}`
	const unit = `{"MESSAGE_ID":"d9b373ed55a64feb8242e02dbe79a49c","_UID":"1234","USER_UNIT":"ryoku-hub-mobile.service","UNIT_RESULT":"oom-kill"}`
	for _, test := range []struct {
		event string
		want  crashOffer
	}{
		{dump, crashOffer{"ryotunes", "segfault"}},
		{strings.ReplaceAll(dump, "ryotunes", "prowl"), crashOffer{"prowl-engine", "segfault"}},
		{unit, crashOffer{"ryoku-hub", "out-of-memory"}},
		{strings.ReplaceAll(unit, "oom-kill", "watchdog"), crashOffer{"ryoku-hub", "hang"}},
		{strings.ReplaceAll(unit, "1234", "0"), crashOffer{}},
		{strings.ReplaceAll(unit, "ryoku-hub-mobile", "other"), crashOffer{}},
		{strings.ReplaceAll(unit, "oom-kill", "success"), crashOffer{}},
		{strings.ReplaceAll(dump, "1234", "12345"), crashOffer{}},
		{strings.ReplaceAll(dump, "COREDUMP_UID", "_UID"), crashOffer{}},
		{strings.ReplaceAll(dump, "ryotunes", "qs"), crashOffer{}},
		{strings.ReplaceAll(dump, "ryotunes", "/tmp/ryoni"), crashOffer{}},
		{strings.ReplaceAll(dump, "ryotunes", "ryostore-content"), crashOffer{}},
		{strings.ReplaceAll(dump, "ryotunes", "ryotunes --flag"), crashOffer{}},
		{strings.ReplaceAll(dump, "fc2e22bc", "00000000"), crashOffer{}},
		{strings.ReplaceAll(dump, `"11"`, `"15"`), crashOffer{}},
		{"malformed", crashOffer{}},
	} {
		if got := journalCrash([]byte(test.event), "1234"); got != test.want {
			t.Errorf("got %v, want %v", got, test.want)
		}
	}
}

func TestShellCrashSignals(t *testing.T) {
	for signal, reason := range map[syscall.Signal]string{
		syscall.SIGINT: "", syscall.SIGKILL: "", syscall.SIGTERM: "", 0: "",
		syscall.SIGSEGV: "segfault", syscall.SIGBUS: "bus-error", syscall.SIGABRT: "abort",
		syscall.SIGILL: "illegal-instruction", syscall.SIGFPE: "arithmetic-error",
	} {
		if got := crashSignal(signal); got != reason {
			t.Errorf("signal %d produced %q, want %q", signal, got, reason)
		}
	}
}

func TestShellCrashSkipsHealthyAndRoutineExits(t *testing.T) {
	for _, tc := range []struct {
		command string
		held    uint64
		age     time.Duration
		want    string
	}{
		{"true", 0, time.Second, ""},
		{"false", 0, time.Hour, ""},
		{"false", 0, time.Second, "failed-start"},
		{"false", 1024, time.Hour, "out-of-memory"},
	} {
		cmd := exec.Command(tc.command)
		_ = cmd.Run()
		if cmd.ProcessState == nil {
			t.Fatal("missing test process")
		}
		if got := shellCrash(cmd.ProcessState, tc.held, tc.age); got != tc.want {
			t.Errorf("shell exit produced %q, want %q", got, tc.want)
		}
	}
}

func TestCrashOfferShutdownReapsFollowerAndPrompt(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TEST_CRASH_DIR", dir)
	journal, helper := filepath.Join(dir, "journalctl"), filepath.Join(dir, "ryostore-content")
	for target, script := range map[string]string{
		journal: `echo $$ >"$TEST_CRASH_DIR/journal.pid"
echo '{"MESSAGE_ID":"fc2e22bc6ee647b6b90729ab34a250b1","COREDUMP_UID":"1234","COREDUMP_COMM":"ryotunes","COREDUMP_SIGNAL":"11"}'`,
		helper: `echo $$ >"$TEST_CRASH_DIR/helper.pid"`,
	} {
		if err := os.WriteFile(target, []byte("#!/bin/sh\n"+script+"\nexec sleep 10\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	d := &daemon{crashes: make(chan crashOffer, 1)}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var workers sync.WaitGroup
	workers.Go(func() { d.watchCrashJournal(ctx, "1234", journal) })
	workers.Go(func() { d.runCrashOffers(ctx, helper) })
	end := time.Now().Add(3 * time.Second)
	for time.Now().Before(end) {
		if info, err := os.Stat(filepath.Join(dir, "helper.pid")); err == nil && info.Size() > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	workers.Wait()
	for _, file := range []string{"journal.pid", "helper.pid"} {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil || pid < 1 || syscall.Kill(pid, 0) != syscall.ESRCH {
			t.Fatalf("%s not reaped", file)
		}
	}
}

func TestCrashOfferLocalHelper(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TEST_CRASH_OUTPUT", filepath.Join(dir, "offers"))
	helper := filepath.Join(dir, "ryostore-content")
	if err := os.WriteFile(helper, []byte(`#!/bin/sh
echo "$#" "$@" >>"$TEST_CRASH_OUTPUT"
`), 0700); err != nil {
		t.Fatal(err)
	}
	d := &daemon{crashes: make(chan crashOffer, 4)}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		d.runCrashOffers(ctx, helper)
		close(done)
	}()
	d.offerCrash(crashOffer{})
	d.offerCrash(crashOffer{"ryoku", "segfault"})
	d.offerCrash(crashOffer{"ryoku", "crash"})
	d.offerCrash(crashOffer{"ryoni", "abort"})
	end := time.Now().Add(3 * time.Second)
	var output []byte
	for time.Now().Before(end) {
		output, _ = os.ReadFile(os.Getenv("TEST_CRASH_OUTPUT"))
		if strings.Contains(string(output), "ryoni") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if got, want := string(output), "4 telemetry offer ryoku segfault\n4 telemetry offer ryoni abort\n"; got != want {
		t.Fatalf("local helper got %q, want %q", got, want)
	}
}
