package main

import (
	"fmt"
	"io"

	wm "ryoku-wm"
)

// runServe keeps the provider warm for the shell daemon, so a keybind costs a
// pipe write instead of a provider start. Only act and caps are served; watch
// streams and apply writes config, so both keep their own process.
func runServe(in io.Reader, out io.Writer) error {
	return wm.Serve(in, out, stdout, func(argv []string) error {
		switch argv[0] {
		case "caps":
			return runCaps()
		case "act":
			return runAct(argv[1:])
		}
		return fmt.Errorf("unknown verb %q", argv[0])
	})
}
