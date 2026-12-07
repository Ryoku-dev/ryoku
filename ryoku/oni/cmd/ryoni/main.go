// Command ryoni is the Oni command line. It is a thin client of onid: it
// parses one verb, sends one request on the side that verb belongs to,
// relays the streams and prints the result. Only on, off, app,
// harness-hook, skill, help and version run without the daemon.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

// cli is one invocation: where it reads, where it writes and when it ends.
type cli struct {
	ctx    context.Context
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

// Kinds of verb: where each one may run.
const (
	// agentVerb reaches only the agent side, so it works inside a shield.
	agentVerb = iota
	// userVerb is the person's own: the admin side or their settings.
	userVerb
	// localVerb runs in this process alone.
	localVerb
)

// verb is one first word and the code that runs it.
type verb struct {
	name string
	kind int
	run  func(c *cli, args []string) error
}

// verbs is every verb in the order help and refusals name them.
var verbs []verb

func init() {
	verbs = []verb{
		{"context", agentVerb, contextVerb},
		{"ask", agentVerb, askVerb},
		{"tool", agentVerb, toolVerb},
		{"http", agentVerb, httpVerb},
		{"run", agentVerb, runVerb},
		{"fill", agentVerb, fillVerb},
		{"kura", agentVerb, kuraVerb},
		{"saved", agentVerb, savedVerb},
		{"bot", agentVerb, botVerb},
		{"status", userVerb, statusVerb},
		{"on", userVerb, switchVerb(true)},
		{"off", userVerb, switchVerb(false)},
		{"app", userVerb, appVerb},
		{"action", userVerb, actionVerb},
		{"helper", userVerb, helperVerb},
		{"history", userVerb, historyVerb},
		{"harness", userVerb, harnessVerb},
		{"chat", userVerb, chatVerb},
		{"work", userVerb, workVerb},
		{"models", userVerb, modelsVerb},
		{"model", userVerb, modelVerb},
		{"setup-prompt", userVerb, setupPromptVerb},
		{"gate", userVerb, gateVerb},
		{"approvals", userVerb, approvalsVerb},
		{"log", userVerb, logVerb},
		{"prowl", userVerb, prowlVerb},
		{"harness-hook", localVerb, hookVerb},
		{"skill", localVerb, skillVerb},
		{"version", localVerb, versionVerb},
		{"help", localVerb, helpVerb},
		{"--help", localVerb, helpVerb},
		{"-h", localVerb, helpVerb},
	}
}

func lookupVerb(name string) (verb, bool) {
	for _, v := range verbs {
		if v.name == name {
			return v, true
		}
	}
	return verb{}, false
}

// run executes one invocation and returns the process exit status.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c := &cli{ctx: ctx, stdin: stdin, stdout: stdout, stderr: stderr}
	if len(args) == 0 {
		return c.fail(usagef("help", "Name a verb."))
	}
	v, ok := lookupVerb(args[0])
	if !ok {
		return c.fail(usagef("help", "%q is not a ryoni verb.", args[0]))
	}
	if v.kind == userVerb {
		if err := adminReachable(); err != nil {
			return c.fail(err)
		}
	}
	return c.fail(v.run(c, args[1:]))
}

// fail turns a verb's error into the exit status, printing its sentence.
func (c *cli) fail(err error) int {
	if err == nil {
		return 0
	}
	if code, ok := err.(exitCode); ok {
		return int(code)
	}
	fmt.Fprintln(c.stderr, "ryoni:", sentence(err))
	return 1
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
