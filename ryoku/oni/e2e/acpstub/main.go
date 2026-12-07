// Command acpstub is a scripted ACP agent for the end-to-end tests: what a
// prompt says decides what it does (see internal/acp/acptest). It keeps its
// sessions in $ACPSTUB_DIR, else ~/.acpstub, so a chat resumes after onid
// restarts. ACPSTUB_NO_RESUME=1 makes it offer session/load only. Asked for
// its version, as the harness registry does, it prints one and exits.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"ryoku/oni/internal/acp/acptest"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println("acpstub 1")
		return
	}
	dir := os.Getenv("ACPSTUB_DIR")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".acpstub")
	}
	a := &acptest.Agent{Dir: dir, NoResume: os.Getenv("ACPSTUB_NO_RESUME") == "1"}
	if err := a.Serve(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "acpstub:", err)
		os.Exit(1)
	}
}
