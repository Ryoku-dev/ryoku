package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

const (
	harnessUsage  = "harness list | register | unregister | select | connect | disconnect | refresh | test | run"
	registerUsage = "harness register <id> <command> [name] [--driver=D] [--acp | --acp-command=CMD] [--acp-args=ARGS] [--acp-env=NAME[=VALUE],...] [--run-acp] [--run-args=ARGS] [--model-args=ARGS] [--model-command=CMD]"
	runHarness    = "harness run <id> [--unshielded] [-- args...]"
)

// sessionCloseWait bounds closing a session after its harness exited, which
// must happen even when the person pressed Ctrl+C to leave it.
const sessionCloseWait = 10 * time.Second

func harnessVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return usagef(harnessUsage, "Name a harness verb.")
	}
	verb, rest := args[0], args[1:]
	switch verb {
	case "list":
		if err := noArgs(rest, "harness list"); err != nil {
			return err
		}
		return show[wire.HarnessListResult](c, wire.SideAdmin, wire.OpHarnessList, wire.Empty{})
	case "register":
		rec, err := parseRegister(rest)
		if err != nil {
			return err
		}
		return show[wire.Harness](c, wire.SideAdmin, wire.OpHarnessRegister, wire.HarnessRegisterArgs{Record: rec})
	case "unregister":
		return harnessID(c, verb, rest, wire.OpHarnessUnregister, true, show[wire.Empty])
	case "select":
		return harnessID(c, verb, rest, wire.OpHarnessSelect, true, show[wire.Harness])
	case "connect":
		return harnessID(c, verb, rest, wire.OpHarnessConnect, true, show[wire.Harness])
	case "disconnect":
		return harnessID(c, verb, rest, wire.OpHarnessDisconnect, true, show[wire.Harness])
	case "refresh":
		return harnessID(c, verb, rest, wire.OpHarnessRefresh, false, show[wire.HarnessRefreshResult])
	case "test":
		return harnessID(c, verb, rest, wire.OpHarnessTest, false, show[wire.HarnessTestResult])
	case "run":
		return harnessRun(c, rest)
	}
	return usagef(harnessUsage, "%q is not a harness verb.", verb)
}

// harnessID sends an op that takes one harness id, required or optional.
func harnessID(c *cli, verb string, args []string, op string, required bool, send func(*cli, wire.Side, string, any) error) error {
	usage := "harness " + verb + " <id>"
	if !required {
		usage = "harness " + verb + " [id]"
	}
	if len(args) > 1 || (required && (len(args) == 0 || strings.TrimSpace(args[0]) == "")) {
		return usagef(usage, "Name one harness.")
	}
	var id wire.IDArgs
	if len(args) == 1 {
		id.ID = args[0]
	}
	return send(c, wire.SideAdmin, op, id)
}

// parseRegister reads the record flags the old registry accepted, plus the
// driver that now decides how Oni treats the harness.
func parseRegister(args []string) (wire.HarnessRecord, error) {
	var rec wire.HarnessRecord
	var pos []string
	for _, a := range args {
		name, value, hasValue := strings.Cut(a, "=")
		switch {
		case a == "--acp":
			// the harness's own ACP server: <command> acp
			rec.AcpArgs = []string{"acp"}
		case hasValue && name == "--acp-command":
			rec.AcpCommand = value
		case hasValue && name == "--acp-args":
			rec.AcpArgs = strings.Fields(value)
		case hasValue && name == "--acp-env":
			for _, entry := range strings.Split(value, ",") {
				if entry = strings.TrimSpace(entry); entry != "" {
					rec.AcpEnv = append(rec.AcpEnv, entry)
				}
			}
		case a == "--run-acp":
			rec.RunACP = true
		case hasValue && name == "--driver":
			rec.Driver = value
		case hasValue && name == "--name":
			rec.Name = value
		case hasValue && name == "--run-args":
			rec.RunArgs = strings.Fields(value)
		case hasValue && name == "--model-args":
			rec.ModelArgs = strings.Fields(value)
		case hasValue && name == "--model-command":
			rec.ModelCommand = value
		case strings.HasPrefix(a, "-"):
			return rec, usagef(registerUsage, "%q is not a register option.", a)
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) < 2 || len(pos) > 3 {
		return rec, usagef(registerUsage, "Name the harness id and its command.")
	}
	rec.ID, rec.Command = pos[0], pos[1]
	if len(pos) == 3 && rec.Name == "" {
		rec.Name = pos[2]
	}
	return rec, nil
}

// harnessRun opens a session, runs the harness on this terminal with the
// command line and environment the session gives, and closes the session
// when the harness exits, keeping its exit status.
func harnessRun(c *cli, args []string) error {
	var open wire.SessionOpenArgs
	var extra []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			extra = args[i+1:]
			i = len(args)
		case a == "--unshielded":
			open.Unshielded = true
		case strings.HasPrefix(a, "-"):
			return usagef(runHarness, "%q is not a harness run option.", a)
		case open.Harness != "":
			return usagef(runHarness, "Put the harness's own arguments after --.")
		default:
			open.Harness = a
		}
	}
	if open.Harness == "" {
		return usagef(runHarness, "Name the harness to run.")
	}
	conn, err := c.dial(wire.SideAdmin, wire.Meta{})
	if err != nil {
		return err
	}
	defer conn.Close()
	if len(extra) > 0 {
		command, err := harnessCommand(c, conn, open.Harness)
		if err != nil {
			return err
		}
		open.Argv = append([]string{command}, extra...)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("Could not read the current directory: %w", err)
	}
	// The session's environment is built from this terminal's, so the
	// harness sees the TERM and project variables it was started with.
	conn.SetMeta(&wire.Meta{Cwd: cwd, Env: os.Environ()})
	var session wire.SessionOpenResult
	err = conn.Call(c.ctx, wire.OpSessionOpen, open, &session)
	conn.SetMeta(&wire.Meta{Cwd: cwd})
	if err != nil {
		return err
	}
	status, runErr := c.runSession(session)
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(c.ctx), sessionCloseWait)
	defer cancel()
	closeErr := conn.Call(closeCtx, wire.OpSessionClose, wire.SessionCloseArgs{Session: session.Session}, nil)
	switch {
	case runErr != nil:
		return errors.Join(runErr, closeErr)
	case closeErr != nil:
		fmt.Fprintln(c.stderr, "ryoni: The session could not be closed:", sentence(closeErr))
		if status == 0 {
			status = 1
		}
	}
	if status != 0 {
		return exitCode(status)
	}
	return nil
}

// harnessCommand is the registered program of a harness: session.open
// takes the whole command line, program first, once arguments are added.
func harnessCommand(c *cli, conn *client.Conn, id string) (string, error) {
	var list wire.HarnessListResult
	if err := conn.Call(c.ctx, wire.OpHarnessList, wire.Empty{}, &list); err != nil {
		return "", err
	}
	for _, h := range list.Harnesses {
		if h.ID == id && h.Command != "" {
			return h.Command, nil
		}
	}
	return "", wire.NewError(wire.CodeNotFound, fmt.Sprintf("There is no harness named %q.", id))
}

// runSession starts the session's command attached to this terminal. The
// terminal already sends Ctrl+C to the harness, so ryoni only stays alive
// for it and passes on the signals a terminal does not deliver.
func (c *cli) runSession(session wire.SessionOpenResult) (int, error) {
	if len(session.Argv) == 0 {
		return 0, errors.New("Oni opened the session without a command to run.")
	}
	cmd := exec.Command(session.Argv[0], session.Argv[1:]...)
	cmd.Env = session.Env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = c.stdin, c.stdout, c.stderr
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("Could not start %s: %w", session.Argv[0], err)
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	for {
		select {
		case sig := <-signals:
			if sig == syscall.SIGTERM || sig == syscall.SIGHUP {
				_ = cmd.Process.Signal(sig)
			}
		case err := <-waited:
			return exitStatus(err)
		}
	}
}

// exitStatus is a finished child's status as a shell reports it.
func exitStatus(err error) (int, error) {
	if err == nil {
		return 0, nil
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return 0, err
	}
	if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal()), nil
	}
	return exit.ExitCode(), nil
}
