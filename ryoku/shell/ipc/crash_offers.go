package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// Only these two public labels reach the local review helper. It owns the
// prompt and any subsequent sharing decision. Never pass a log or a path.
type crashOffer struct{ app, reason string }

func (d *daemon) startCrashOffers() func() {
	exe, err := os.Executable()
	uid := os.Getuid()
	if err != nil || uid <= 0 || uid != os.Geteuid() || os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return func() {}
	}
	helper := filepath.Join(filepath.Dir(exe), "ryostore-content")
	if info, err := os.Stat(helper); err != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return func() {}
	}
	d.crashes = make(chan crashOffer, 16)
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	workers.Go(func() { d.watchCrashJournal(ctx, strconv.Itoa(uid), "/usr/bin/journalctl") })
	workers.Go(func() { d.runCrashOffers(ctx, helper) })
	return func() {
		cancel()
		workers.Wait()
	}
}

func (d *daemon) offerCrash(offer crashOffer) {
	if offer.app == "" || offer.reason == "" {
		return
	}
	select {
	case d.crashes <- offer:
	default: // A disabled or busy prompt must never delay a shell restart.
	}
}

func (d *daemon) runCrashOffers(ctx context.Context, helper string) {
	last := make(map[string]time.Time)
	for {
		select {
		case <-ctx.Done():
			return
		case offer := <-d.crashes:
			if time.Since(last[offer.app]) < 10*time.Minute {
				continue
			}
			cmd := exec.CommandContext(ctx, helper, "telemetry", "offer", offer.app, offer.reason)
			// The local notification and review dialog can outlive the helper
			// if only its PID is stopped when the session ends.
			cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL, Setpgid: true}
			cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
			_ = cmd.Run()
			last[offer.app] = time.Now()
		}
	}
}

// Only the daemon knows when a generic qs is our own shell or Settings.
// Never guess from a qs, electron, or interpreter name in the journal.
func shellCrash(state *os.ProcessState, killedHolding uint64, age time.Duration) string {
	if killedHolding > 0 {
		return "out-of-memory"
	}
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return crashSignal(status.Signal())
	}
	if !state.Success() && age < 3*time.Second {
		return "failed-start"
	}
	return ""
}

func crashSignal(sig syscall.Signal) string {
	switch sig {
	case syscall.SIGSEGV:
		return "segfault"
	case syscall.SIGABRT:
		return "abort"
	case syscall.SIGILL:
		return "illegal-instruction"
	case syscall.SIGBUS:
		return "bus-error"
	case syscall.SIGFPE:
		return "arithmetic-error"
	case syscall.SIGTRAP, syscall.SIGSYS:
		return "crash"
	}
	return ""
}

// SD_MESSAGE_COREDUMP and SD_MESSAGE_UNIT_FAILURE_RESULT from sd-messages.h.
const (
	dumpMessage = "fc2e22bc6ee647b6b90729ab34a250b1"
	unitFailure = "d9b373ed55a64feb8242e02dbe79a49c"
	hubUnit     = "ryoku-hub-mobile.service"
)

var crashPrograms = map[string]string{
	"ryoku": "ryoku", "ryoku-shell": "ryoku", "ryoku-hub": "ryoku-hub",
	"ryoni": "ryoni", "ryoku-ryoni": "ryoni", "ryotunes": "ryotunes", "ryoport": "ryoport",
	"ryomanager": "ryomanager", "ryofiles": "ryofiles", "ryostore-app": "ryostore-app", "oni-helper": "oni-helper",
	"prowl": "prowl-engine", "prowl-engine": "prowl-engine", "ryoku-hyprdrive": "ryoku-hyprdrive",
	"ryoku-query": "ryoku-query", "mika-agent": "mika-agent",
}

func crashJournalArgs(uid string) []string {
	// The coredump writer is a system service. The crashed user's UID is
	// COREDUMP_UID, whereas a user unit failure comes from that user's manager.
	args := []string{"--quiet", "--no-pager", "--follow", "--lines=0", "--output=json",
		"--output-fields=MESSAGE_ID,COREDUMP_UID,COREDUMP_COMM,COREDUMP_SIGNAL,_UID,USER_UNIT,UNIT_RESULT",
		"MESSAGE_ID=" + dumpMessage, "SYSLOG_IDENTIFIER=systemd-coredump", "COREDUMP_UID=" + uid}
	for name := range crashPrograms {
		args = append(args, "COREDUMP_COMM="+name)
	}
	return append(args, "+", "MESSAGE_ID="+unitFailure, "_COMM=systemd", "_UID="+uid, "USER_UNIT="+hubUnit)
}

func (d *daemon) watchCrashJournal(ctx context.Context, uid, journal string) {
	cmd := exec.CommandContext(ctx, journal, crashJournalArgs(uid)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return // no journal on runit, supervised exits still work
	}
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		d.offerCrash(journalCrash(sc.Bytes(), uid))
	}
	if sc.Err() != nil {
		_ = cmd.Process.Kill()
	}
	_ = cmd.Wait()
}

func journalCrash(line []byte, uid string) crashOffer {
	var event struct {
		Message   string `json:"MESSAGE_ID"`
		DumpUID   string `json:"COREDUMP_UID"`
		Program   string `json:"COREDUMP_COMM"`
		Signal    string `json:"COREDUMP_SIGNAL"`
		WriterUID string `json:"_UID"`
		Unit      string `json:"USER_UNIT"`
		Result    string `json:"UNIT_RESULT"`
	}
	if uid == "" || uid == "0" || json.Unmarshal(line, &event) != nil {
		return crashOffer{}
	}
	switch event.Message {
	case dumpMessage:
		app := crashPrograms[event.Program]
		sig, err := strconv.Atoi(event.Signal)
		if event.DumpUID != uid || app == "" || err != nil {
			return crashOffer{}
		}
		if reason := crashSignal(syscall.Signal(sig)); reason != "" {
			return crashOffer{app, reason}
		}
	case unitFailure:
		if event.WriterUID != uid || event.Unit != hubUnit {
			return crashOffer{}
		}
		switch event.Result {
		case "oom-kill":
			return crashOffer{"ryoku-hub", "out-of-memory"}
		case "watchdog":
			return crashOffer{"ryoku-hub", "hang"}
		case "start-limit-hit":
			return crashOffer{"ryoku-hub", "failed-start"}
		case "core-dump":
			return crashOffer{"ryoku-hub", "crash"}
		}
	}
	return crashOffer{}
}
