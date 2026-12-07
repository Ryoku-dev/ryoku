// Package hook builds the prompt hook output `ryoni harness-hook` prints for
// Codex and Claude Code. It never reads the harness prompt.
package hook

import (
	"errors"
	"os"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/system/prowl"
)

// Output returns the hook reply for args, the words after `harness-hook`.
// A nil value means print nothing. enabled is the Oni master switch.
func Output(args []string, enabled bool) (any, error) {
	if len(args) == 1 && args[0] == "claude" {
		if !enabled {
			return nil, nil
		}
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return nil, nil
		}
		skill, ok := harness.ClaudeHookSkill(home)
		if !ok {
			return nil, nil
		}
		return reply("This is Ryoku Linux. For desktop and system requests, use the Ryoku Oni skill at " + skill + " and `ryoni context` for fast local context. Respect the user's authorization and harness permissions; never send credentials or unrelated private data."), nil
	}
	if len(args) != 0 {
		return nil, errors.New("harness-hook takes no words, or only claude.")
	}
	if !enabled {
		return struct{}{}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return struct{}{}, nil
	}
	skill, ok := harness.CodexHookSkill(home)
	if !ok {
		return struct{}{}, nil
	}
	return reply("This is Ryoku Linux. For desktop and system requests, use the Ryoku Oni skill at " + skill + " and `ryoni context` for fast local context. Use `ryoni tool apps close <name-or-desktop-id>` to close an app; `ryoni tool exec <program> [args...]` runs as the user after approval or when full access is enabled. Respect the user's authorization and harness permissions; never send credentials or unrelated private data."), nil
}

// reply starts indexing the working directory's project and returns the
// UserPromptSubmit reply carrying text plus the prowl hint when prowl exists.
func reply(text string) any {
	if cwd, err := os.Getwd(); err == nil {
		prowl.StartIndex(cwd)
	}
	if prowl.Available() {
		text += prowl.Hint
	}
	return map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":     "UserPromptSubmit",
		"additionalContext": text,
	}}
}
