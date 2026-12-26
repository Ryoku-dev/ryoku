package main

import (
	"bufio"
	"fmt"
	"os"
)

// Translate Umbriel's JSON-lines IPC into compositor-independent Ryoku frames.
var stdout = bufio.NewWriter(os.Stdout)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	defer stdout.Flush()

	var err error
	switch os.Args[1] {
	case "caps":
		err = runCaps()
	case "act":
		err = runAct(os.Args[2:])
	case "serve":
		err = runServe(os.Stdin, os.Stdout)
	case "watch":
		err = runWatch()
	case "state":
		err = runState()
	case "apply":
		err = runApply(os.Args[2:])
	case "outputs":
		err = runOutputs(os.Args[2:])
	case "defaults":
		err = runDefaults()
	case "session":
		err = runSession()
	case "schema":
		err = runSchema()
	case "plugins":
		err = runPlugins(os.Args[2:])
	case "binds":
		err = runBinds(os.Args[2:])
	case "environment":
		err = runEnvironment(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		err = fmt.Errorf("unknown verb %q", os.Args[1])
	}

	if flushErr := stdout.Flush(); err == nil {
		err = flushErr
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "ryoku-wm-umbriel: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `ryoku-wm-umbriel: Umbriel seam provider

  caps             capability manifest (JSON)
  act <id> [args]  perform a neutral action
  serve            act and caps as JSON lines on stdin, one reply line each
  state            one state snapshot (JSON)
  watch            stream state frames (newline-delimited JSON)
  apply <store>    writes settings.toml and rebinds.toml from the neutral store
  outputs <file>   writes monitors.toml from the neutral output layout
  defaults         the store leaves this provider owns (JSON)
  session          the wayland-session desktop entry
  schema           this provider's exclusive settings rows (JSON)
  plugins <verb>   effects: list, check, add, rebuild and remove (JSON)
  binds [store]    the shipped keybind legend (JSON)
  environment <pid> export UMBRIEL_SOCKET from a verified session process
`)
}
