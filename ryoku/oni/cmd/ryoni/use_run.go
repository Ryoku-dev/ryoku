package main

import (
	"errors"
	"io"
	"os"
	"os/signal"
	"strings"

	"golang.org/x/sys/unix"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

const runUsage = "run [--env NAME[=ITEM]]... [--env-set SET] [--env-file FILE] [--tty] -- program [args...]"

func parseRun(args []string) (wire.UseRunArgs, error) {
	var run wire.UseRunArgs
	value := func(i int, flag string) (string, error) {
		if i+1 >= len(args) || args[i+1] == "" {
			return "", usagef(runUsage, "%s needs a value.", flag)
		}
		return args[i+1], nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--":
			run.Argv = args[i+1:]
		case "--tty":
			run.TTY = true
			continue
		case "--env", "--env-set", "--env-file":
			v, err := value(i, a)
			if err != nil {
				return run, err
			}
			i++
			switch a {
			case "--env":
				name, item, found := strings.Cut(v, "=")
				if !found {
					item = name
				}
				if name == "" || item == "" {
					return run, usagef(runUsage, "--env %q names no variable or no item.", v)
				}
				run.Env = append(run.Env, wire.EnvRef{Name: name, Item: item})
			case "--env-set":
				run.Set = v
			default:
				text, err := readEnvFile(v)
				if err != nil {
					return run, err
				}
				run.EnvText = text
			}
			continue
		default:
			if strings.HasPrefix(a, "-") {
				return run, usagef(runUsage, "%q is not a run option.", a)
			}
			run.Argv = args[i:]
		}
		break
	}
	if len(run.Argv) == 0 || run.Argv[0] == "" {
		return run, usagef(runUsage, "Name the program to run.")
	}
	return run, nil
}

// maxEnvFile bounds a file of references; a real one is a few lines.
const maxEnvFile = 256 << 10

// readEnvFile reads a file of NAME=oni://... references here, with this
// process's own view of the files, so Kura never opens a path a caller
// names.
func readEnvFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", errors.New("The env file " + path + " cannot be read.")
	}
	defer f.Close()
	text, err := io.ReadAll(io.LimitReader(f, maxEnvFile+1))
	if err != nil || len(text) > maxEnvFile {
		return "", errors.New("The env file " + path + " cannot be read or is too large.")
	}
	return string(text), nil
}

// runVerb runs a bound program with stored variables in its environment.
// The values never pass through ryoni: Kura starts the program, and this
// process only relays its terminal, its streams and its exit status.
func runVerb(c *cli, args []string) error {
	run, err := parseRun(args)
	if err != nil {
		return err
	}
	meta := wire.Meta{Env: os.Environ()}
	size := sizeSource(c.stdout, c.stdin)
	if run.TTY && size != nil {
		meta.TTY = sizeOf(size)
	}
	conn, err := c.dial(wire.SideAgent, meta)
	if err != nil {
		return err
	}
	defer conn.Close()
	if run.TTY {
		if in, ok := terminalOf(c.stdin); ok {
			if restore, err := makeRaw(in); err == nil {
				defer restore()
			}
		}
	}
	s := conn.Stream(c.ctx, wire.OpUseRun, run)
	defer s.Close()
	if run.TTY && size != nil {
		defer followSize(s, size)()
	}
	if c.stdin != nil {
		go func() {
			in := s.Input()
			_, _ = io.Copy(in, c.stdin)
			_ = in.Close()
		}()
	}
	if err := relay(c, s); err != nil {
		return err
	}
	var result wire.UseRunResult
	if err := s.Result(&result); err != nil {
		return err
	}
	if result.Exit != 0 {
		return exitCode(result.Exit)
	}
	return nil
}

// relay copies a stream's output to stdout and stderr until it ends.
func relay(c *cli, s *client.Stream) error {
	for {
		part, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if part.Stdout != nil {
			if _, err := c.stdout.Write(part.Stdout); err != nil {
				return err
			}
		}
		if part.Stderr != nil {
			if _, err := c.stderr.Write(part.Stderr); err != nil {
				return err
			}
		}
	}
}

// followSize sends the terminal's new size each time it changes.
func followSize(s *client.Stream, term *os.File) (stop func()) {
	changed := make(chan os.Signal, 1)
	signal.Notify(changed, unix.SIGWINCH)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-changed:
				if size := sizeOf(term); size != nil {
					_ = s.Send(wire.EventResize, size)
				}
			}
		}
	}()
	return func() {
		signal.Stop(changed)
		close(done)
	}
}
