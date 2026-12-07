package harness

import (
	"fmt"
	"strings"
)

// SetupPrompt is the copyable wizard a user pastes into whichever harness they
// prefer. Following it, that harness installs the Oni skill and hook for itself,
// registers itself in Oni's dynamic registry, and sets the default ask model,
// so Oni gains harnesses without Ryoku hardcoding them.
func SetupPrompt(harnessID string) string {
	who := "yourself (this harness)"
	if harnessID != "" {
		who = fmt.Sprintf("yourself (the %s harness)", harnessID)
	}
	var b strings.Builder
	b.WriteString("You are setting up Ryoku Oni integration for " + who + " on this Ryoku Linux machine.\n")
	b.WriteString("Oni is the Alt+Space desktop-assistant layer: it lets a harness answer questions about and act on this machine through the `ryoni` CLI. Work through these steps in order and report each result.\n\n")
	b.WriteString("1. Learn the Oni tool surface. Run `ryoni --help` and `ryoni context`. The tools are: apps list/find/inspect/open/close, browser open, system memory/disk/disk-usage, desktop status/list/tree/action/text/screenshot/type/key/move/click/scroll, exec <program> [args...], and wm caps/state/act for workspaces and windows.\n\n")
	b.WriteString("2. Install the Oni skill so you always know it. Print it with `ryoni skill`, then write it to your own skills directory as ryoku-oni/SKILL.md (Claude Code: ~/.claude/skills/, Codex: ~/.agents/skills/, omp: ~/.omp/agent/skills/, pi: ~/.pi/agent/skills/, Hermes: ~/.hermes/skills/, otherwise your harness's skills directory).\n\n")
	b.WriteString("3. Register yourself with Oni so the Alt+Space bar can use you:\n")
	b.WriteString("   ryoni harness register <your-id> <your-command> \"<Your Name>\" [--driver=<claude|codex|omp|pi|hermes>] [--acp] [--run-acp] [--run-args=\"<one-shot flags>\"] [--model-args=\"<flags with {model}>\"] [--model-command=\"<command printing your models>\"]\n")
	b.WriteString("   If you are Claude Code, Codex, omp, pi or Hermes under another name, pass --driver with that harness so Oni treats you exactly like it. Pass --acp if you implement the Agent Client Protocol (`<your-command> acp` works); Oni then reads your models and reasoning over ACP, and --run-acp also runs asks over ACP. Otherwise give --run-args as the flags of a one-shot run that reads the prompt on standard input, --model-args as the flag template that pins a model (for example \"--model {model}\" or \"--model={model}\"), and --model-command as a command that prints your models either as JSON {\"options\":[{\"id\",\"name\"}]} or a table whose first two columns are provider and model.\n\n")
	b.WriteString("4. Ask the user which model should be the default for quick Alt+Space asks (offer your own model list if you can produce one), then set it and make yourself the default harness:\n")
	b.WriteString("   ryoni model set <model-id>\n   ryoni harness select <your-id>\n\n")
	b.WriteString("5. Verify. Run `ryoni harness list` and confirm your row shows installed true and connected yes, then run `ryoni ask` with a trivial question and confirm a real answer comes back.\n\n")
	b.WriteString("Report what you installed, the registry row you created, and the default model you set. Do not send credentials or private provider details anywhere.\n")
	return b.String()
}
