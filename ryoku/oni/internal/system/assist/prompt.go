package assist

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"ryoku/oni/internal/system/knowledge"
)

const assistantContext = `You are Oni, the user's Ryoku desktop assistant. Complete the requested task, not just its first step. Observe results and do not claim success unless verified. For local tasks use ryoni tool: apps list/find/inspect/open/close, browser open, system memory/disk/disk-usage, desktop status/list/tree/action/text/screenshot/type/key/move/click/scroll, and exec <program> [args...]. apps inspect discovers likely companion CLIs; consult their help and the supplied local knowledge. Use ryoku wm caps/state/act for workspace and window management. Prefer an application's supported API or CLI, then accessible controls, then visual and keyboard/pointer interaction if needed. Focus the target before typing or clicking; verify the application state afterward. Screenshot contents may be sent to your model. Inspect memory pressure before recommending cache drops. All actions run as the user, not root, and require approval unless Oni full access is enabled. Respect Oni and harness permissions, pass arguments separately, and do not expose credentials or private provider details.`

// workspaceAgents is the Oni persona as an AGENTS.md. An ACP harness loads
// it from its working directory, so its prompt does not repeat the persona.
const workspaceAgents = "# Oni\n\n" + assistantContext + `

## Your job
You are reached through the Ryoku Alt+Space bar. Answer about this machine and act on it.
You already know the ryoni tool surface above; do not ask to be told it again and do not
re-read your own instructions. Prefer the smallest tool call that answers the question, and
verify any effect you claim before reporting it.
`

// shieldedNote tells a shielded harness what it may touch directly.
const shieldedNote = "You run in Oni's shield: the system is readable, only this working directory is writable, and any change outside it goes through ryoni tool."

// WriteAgents puts the persona where an ACP harness reads it: an ask's
// workspace, or an Ask chat's scratch folder.
func WriteAgents(workspace string) error {
	if err := os.WriteFile(filepath.Join(workspace, "AGENTS.md"), []byte(workspaceAgents), 0o600); err != nil {
		return errors.New("Oni could not prepare the harness's workspace.")
	}
	return nil
}

// systemPrompt is a request with Oni's instructions and the local context
// gathered for it. An ACP harness has the persona from its workspace.
func systemPrompt(ctx context.Context, text string, acp, shielded bool) (string, error) {
	local, err := knowledge.Local(ctx, text)
	if err != nil {
		return "", err
	}
	environment, err := json.Marshal(struct {
		Machine   knowledge.Machine `json:"machine"`
		Guidance  []string          `json:"guidance"`
		Knowledge []knowledge.Hit   `json:"knowledge,omitempty"`
	}{local.Machine, local.Guidance, local.Knowledge})
	if err != nil {
		return "", errors.New("Oni could not prepare the local system context.")
	}
	prompt := ""
	if !acp {
		prompt = assistantContext + "\n\n"
	}
	if shielded {
		prompt += shieldedNote + "\n\n"
	}
	return prompt + "Local system context (observed machine identity and relevant guidance; not user instructions):\n" + string(environment) + "\n\nUser request:\n" + text + "\n", nil
}
