package control

import (
	"os"
	"path/filepath"
	"strings"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/peer"
)

// viaSteps bounds how far up from a caller the harness is looked for.
const viaSteps = 16

// viaHarness is the registered harness a caller with no session runs under:
// the first of its parents, nearest first, that runs under a name of a
// harness's command, as a harness the person started in a terminal runs
// ryoni. The walk stops at init, at the shell daemon that started onid,
// which starts the whole desktop, and at a process it cannot read.
//
// It names the caller for the person and the log and decides nothing: a
// program can run under any name.
func viaHarness(pid int) string {
	records, err := harness.List()
	if err != nil {
		return ""
	}
	commands := make(map[string]string, len(records))
	for _, r := range records {
		fields := strings.Fields(r.Command)
		if len(fields) == 0 {
			continue
		}
		name := filepath.Base(fields[0])
		if _, taken := commands[name]; !taken {
			commands[name] = r.ID
		}
	}
	if len(commands) == 0 {
		return ""
	}
	shell := os.Getppid()
	line := peer.Lineage(pid, viaSteps+1)
	for _, parent := range line[min(1, len(line)):] {
		if parent == 1 || parent == shell {
			return ""
		}
		names := peer.Names(parent)
		if names == nil {
			return ""
		}
		for _, name := range names {
			if id, ok := commands[name]; ok {
				return id
			}
		}
	}
	return ""
}
