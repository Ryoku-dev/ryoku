// Command ryoni-app is Ryoni: the window where Ryoku's assistant is asked,
// set to work and watched, with Oni's own pages, and the small window Kura
// asks its passphrase in.
package main

import (
	"fmt"
	"os"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/entry"
	"ryoku/oni/app/internal/oni/harden"
)

func main() {
	// first of all, in the window and in the passphrase window alike: both show secrets
	if err := harden.NoDumps(); err != nil {
		fmt.Fprintln(os.Stderr, i18n.Tf("ryoni-app: %v", err))
	}
	code, err := entry.Run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, i18n.Tf("ryoni-app: %v", err))
	}
	if code != 0 {
		os.Exit(code)
	}
}
