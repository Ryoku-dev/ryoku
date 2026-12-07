package assist

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/paths"
)

// composer builds the prompt once the session is open: what it says
// depends on whether the harness is shielded and reads its persona from
// the workspace, and a picture must be written where the harness can read
// it.
type composer func(ctx context.Context, workspace string, rec harness.Record, shielded bool) (string, error)

// run runs rec on one prompt in a fresh, empty workspace inside a session
// of its own and returns the final answer. The workspace and the session
// end with the run.
func (a *Assist) run(ctx context.Context, rec harness.Record, sel harness.Selection, compose composer) (string, error) {
	if err := harness.Connected(ctx, rec); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", err
	}
	workspace, err := newWorkspace()
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(workspace)
	var argv []string
	var launch harness.ACPLaunch
	if rec.RunACP {
		launch, err = harness.ACPCommand(rec)
		if err != nil {
			return "", err
		}
		argv = launch.Argv
		if err := WriteAgents(workspace); err != nil {
			return "", err
		}
	} else {
		args, err := harness.RunArgs(rec, sel)
		if err != nil {
			return "", err
		}
		argv = append([]string{rec.Command}, args...)
	}
	s, err := a.sessions.Open(rec.ID, OpenOptions{Argv: argv, Workspace: workspace, Env: launch.Env, EnvNames: launch.Names})
	if err != nil {
		return "", err
	}
	defer a.sessions.Close(s.ID)
	prompt, err := compose(ctx, workspace, rec, s.Shielded)
	if err != nil {
		return "", err
	}
	if rec.RunACP {
		return a.runACP(ctx, rec, s, prompt)
	}
	return runOnce(ctx, rec, s, prompt)
}

// newWorkspace is an empty private directory under the runtime directory.
// A fresh one keeps the harness from finding a repository to work in.
func newWorkspace() (string, error) {
	runtime, err := paths.Runtime()
	if err != nil {
		return "", errors.New("Oni could not prepare a workspace for the harness.")
	}
	dir, err := os.MkdirTemp(runtime, "ask-")
	if err != nil {
		return "", errors.New("Oni could not prepare a workspace for the harness.")
	}
	return dir, nil
}

// Cmd is the session's command line in its workspace with its
// environment, for a caller that owns the process's whole life (a chat's
// harness, which acp.Start runs in a process group of its own).
func (s Session) Cmd() *exec.Cmd {
	cmd := exec.Command(s.Argv[0], s.Argv[1:]...)
	cmd.Dir = s.Workspace
	cmd.Env = s.Env
	return cmd
}

// command starts the session's command line in its workspace, taking its
// whole process group down when ctx ends.
func command(ctx context.Context, s Session) *exec.Cmd {
	cmd := exec.CommandContext(ctx, s.Argv[0], s.Argv[1:]...)
	cmd.Dir = s.Workspace
	cmd.Env = s.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = time.Second
	return cmd
}

// runOnce runs a one-shot harness with the prompt on its standard input.
func runOnce(ctx context.Context, rec harness.Record, s Session, prompt string) (string, error) {
	cmd := command(ctx, s)
	cmd.Stdin = strings.NewReader(prompt)
	var stdout, stderr harness.OutputBuffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if len(detail) > 300 {
			detail = detail[len(detail)-300:]
		}
		if detail != "" {
			return "", fmt.Errorf("%s could not complete the request: %s", rec.Name, detail)
		}
		return "", fmt.Errorf("%s could not complete the request; check its sign-in, permissions and configuration.", rec.Name)
	}
	if stdout.Overflowed() || stderr.Overflowed() {
		return "", errors.New("The harness's output exceeded Oni's limit.")
	}
	return harness.Answer(rec, stdout.Bytes())
}
