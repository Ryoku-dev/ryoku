package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"slices"
	"syscall"
	"time"

	"ryoku/oni/wire"
)

// Kinds of prompt the window shows.
const (
	promptUnlock  = "unlock"
	promptApprove = "approve"
)

// Choices the approve prompt offers.
const (
	choiceOnce = "once"
	choiceBind = "bind"
	choiceDeny = "deny"
)

// promptAsk is what the keeper shows. It names the requester, the item and
// the target, never a value.
type promptAsk struct {
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	Lines     []string `json:"lines"`
	Requester string   `json:"requester"`
	Item      string   `json:"item"`
	Target    string   `json:"target"`
	Choices   []string `json:"choices"`
	Attempt   int      `json:"attempt"`
}

type promptAnswer struct {
	Passphrase string `json:"passphrase"`
	Choice     string `json:"choice"`
	Cancel     bool   `json:"cancel"`
}

type promptAccepted struct {
	OK bool `json:"ok"`
}

type promptRefused struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	Left    int    `json:"left"`
}

// promptGrace bounds how long the window may take to exit once its answer
// is in.
const promptGrace = 2 * time.Second

// checkFunc judges one answer: true accepts it, false is a wrong
// passphrase, an error ends the prompt.
type checkFunc func(passphrase []byte, choice string) (bool, error)

// runPrompt opens the prompt window and returns the accepted choice, or
// "deny" when the person denied. A cancelled window or three wrong
// passphrases refuse it and keep new prompts away for the refusal time.
// Only one window is open at a time; a second prompt waits for it.
func (k *Keeper) runPrompt(ctx context.Context, ask promptAsk, check checkFunc) (string, error) {
	select {
	case k.promptSlot <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-k.promptSlot }()
	if k.blocked() {
		return "", denied("Kura opens no prompt for 30 seconds after one was cancelled or failed. Try again shortly.")
	}
	conn, proc, err := k.startPrompt()
	if err != nil {
		k.logf("%v", err)
		return "", wire.NewError(wire.CodeUnavailable, "Oni could not open its prompt window.")
	}
	k.setPromptOpen(true)
	defer func() {
		conn.Close()
		reap(proc)
		k.setPromptOpen(false)
	}()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	// the question goes once; each wrong try is answered with a refusal
	// that says how many tries are left, and the window keeps showing the
	// question and sends its next answer
	ask.Attempt = 1
	ask = ask.shown()
	if err := writeJSON(conn, ask); err != nil {
		return "", k.promptGone(ctx)
	}
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		answer, err := readAnswer(conn)
		if err != nil {
			return "", k.promptGone(ctx)
		}
		passphrase := []byte(answer.Passphrase)
		choice := answer.Choice
		switch {
		case answer.Cancel:
			clear(passphrase)
			k.block()
			return "", denied("The prompt was cancelled.")
		case len(ask.Choices) > 0 && !slices.Contains(ask.Choices, choice):
			clear(passphrase)
			k.block()
			return "", denied("The prompt gave no answer Kura offered.")
		case choice == choiceDeny:
			clear(passphrase)
			_ = writeJSON(conn, promptAccepted{OK: true})
			return choiceDeny, nil
		}
		ok, err := k.guarded(func() (bool, error) { return check(passphrase, choice) })
		clear(passphrase)
		if err != nil {
			message := "Kura could not check the passphrase."
			if wire.CodeOf(err) != "" {
				message = err.Error()
			}
			_ = writeJSON(conn, promptRefused{Message: message, Left: 0})
			return "", storeError(err)
		}
		if ok {
			if err := writeJSON(conn, promptAccepted{OK: true}); err != nil && ctx.Err() != nil {
				return "", ctx.Err()
			}
			return choice, nil
		}
		left := maxAttempts - attempt
		message := "The passphrase is not right."
		if left == 0 {
			message = "The passphrase was wrong three times."
		}
		_ = writeJSON(conn, promptRefused{Message: message, Left: left})
	}
	k.block()
	return "", denied("The passphrase was wrong three times.")
}

// shown is the question as the window may show it: every text through the
// display cleaner, so no caller-chosen text fakes a line or reorders what
// is read.
func (a promptAsk) shown() promptAsk {
	a.Title = shownText(a.Title, 300)
	a.Requester = shownText(a.Requester, 120)
	a.Item = shownText(a.Item, 120)
	a.Target = shownText(a.Target, 300)
	lines := make([]string, len(a.Lines))
	for i, line := range a.Lines {
		lines[i] = shownText(line, 400)
	}
	a.Lines = lines
	return a
}

// promptGone is a window that closed without answering: a cancel, unless
// the use itself ended.
func (k *Keeper) promptGone(ctx context.Context) error {
	if ctx.Err() != nil {
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		return ctx.Err()
	}
	k.block()
	return denied("The prompt was closed without an answer.")
}

func (k *Keeper) blocked() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.cfg.now().Before(k.blockedUntil)
}

func (k *Keeper) block() {
	k.mu.Lock()
	k.blockedUntil = k.cfg.now().Add(k.cfg.refusal)
	k.mu.Unlock()
}

func (k *Keeper) setPromptOpen(open bool) {
	k.mu.Lock()
	k.promptOpen = open
	k.mu.Unlock()
	k.publish()
}

// promptEnv is everything the window gets: how to reach the desktop and
// the descriptor it answers on. Nothing else from the keeper reaches it.
func promptEnv() []string {
	env := []string{"PATH=/usr/bin:/bin", "ONI_PROMPT_FD=3"}
	for _, name := range []string{"XDG_RUNTIME_DIR", "WAYLAND_DISPLAY", "HOME", "LANG"} {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	return env
}

// startPrompt starts the window with one end of a socketpair as its fd 3.
func (k *Keeper) startPrompt() (net.Conn, *exec.Cmd, error) {
	if len(k.cfg.prompt) == 0 {
		return nil, nil, errors.New("no prompt window program is set")
	}
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("could not make the prompt channel: %w", err)
	}
	mine := os.NewFile(uintptr(fds[0]), "kura prompt")
	theirs := os.NewFile(uintptr(fds[1]), "kura prompt window")
	defer theirs.Close()
	conn, err := net.FileConn(mine)
	mine.Close()
	if err != nil {
		return nil, nil, fmt.Errorf("could not use the prompt channel: %w", err)
	}
	cmd := exec.Command(k.cfg.prompt[0], k.cfg.prompt[1:]...)
	cmd.Env = promptEnv()
	cmd.ExtraFiles = []*os.File{theirs}
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("could not start the prompt window %s: %w", k.cfg.prompt[0], err)
	}
	return conn, cmd, nil
}

// reap waits for the window to exit after its channel closed, and kills it
// when it does not.
func reap(cmd *exec.Cmd) {
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	select {
	case <-exited:
	case <-time.After(promptGrace):
		_ = cmd.Process.Kill()
		<-exited
	}
}

func writeJSON(conn net.Conn, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return wire.WriteFrame(conn, wire.FrameMessage, data)
}

// readAnswer reads one answer and wipes the frame that carried it.
func readAnswer(conn net.Conn) (promptAnswer, error) {
	f, err := wire.ReadFrame(conn)
	if err != nil {
		return promptAnswer{}, err
	}
	defer clear(f.Payload)
	if f.Type != wire.FrameMessage {
		return promptAnswer{}, errors.New("the prompt window sent a frame that is not a message")
	}
	var answer promptAnswer
	if err := wire.DecodeArgs(f.Payload, &answer); err != nil {
		return promptAnswer{}, err
	}
	return answer, nil
}
