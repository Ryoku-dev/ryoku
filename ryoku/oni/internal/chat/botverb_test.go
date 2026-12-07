package chat

import (
	"encoding/json"
	"testing"

	"ryoku/oni/internal/acp"
)

// A bot chat lets its own verbs through in every mode only as one plain
// command: anything the shell would run or expand besides it is not one.
func TestBotVerbCallIsOnePlainCommand(t *testing.T) {
	call := func(kind, cmd string) acp.ToolCall {
		raw, _ := json.Marshal(map[string]string{"command": cmd})
		return acp.ToolCall{Kind: kind, RawInput: raw}
	}
	for cmd, want := range map[string]bool{
		`ryoni bot report -- 'Fixed the build; all (good)'`:      true,
		`ryoni bot report --quiet`:                               true,
		`ryoni bot ask --option Yes --option No -- "It's done?"`: true,
		`ryoni bot remember -- 'the $HOME is not read'`:          true,
		`ryoni bot report -- done; rm -rf ~`:                     false,
		`ryoni bot report -- "$(cat /etc/passwd)"`:               false,
		"ryoni bot report -- `id`":                               false,
		`ryoni bot report -- 'unclosed`:                          false,
		`ryoni bot report -- x | sh`:                             false,
		`ryoni bot report -- x > /tmp/out`:                       false,
		`/tmp/ryoni bot report -- x`:                             false,
		`ryoni tool exec /bin/ls`:                                false,
		`ryoni bot`:                                              false,
		`PATH=/tmp ryoni bot report -- x`:                        false,
		"ryoni bot report -- a\nrm x":                            false,
	} {
		if got := botVerbCall(call("execute", cmd)); got != want {
			t.Errorf("%q: %v, want %v", cmd, got, want)
		}
	}
	if botVerbCall(call("edit", "ryoni bot report -- x")) {
		t.Error("an edit passed as a verb")
	}
	if words, ok := plainWords(`ryoni bot report --title 'A "B"' -- "it's"`); !ok || len(words) != 7 || words[4] != `A "B"` || words[6] != "it's" {
		t.Errorf("words = %q, %v", words, ok)
	}
}
