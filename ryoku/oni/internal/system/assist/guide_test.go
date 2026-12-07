package assist

import (
	"encoding/json"
	"strings"
	"testing"
)

// The screen guide parses the answer as JSON {instruction, target}; any
// reply a model gives must come out in that shape with a target that is
// one of the controls or "none".
func TestGuideAnswerAlwaysGivesTheShellsShape(t *testing.T) {
	controls := []oniActionControl{{ID: "1", Label: "Open"}, {ID: "a2", Label: "Save as"}}
	cases := []struct {
		name, reply, instruction, target string
	}{
		{"exact", `{"instruction":"Press Open.","target":"1"}`, "Press Open.", "1"},
		{"fenced with words", "Sure!\n```json\n{\"instruction\": \"Use Save as.\", \"target\": \"A2\"}\n```", "Use Save as.", "a2"},
		{"label as target", `{"instruction":"Use Save as.","target":"Save as"}`, "Use Save as.", "a2"},
		{"listed form", `{"instruction":"Open it.","target":"1: Open"}`, "Open it.", "1"},
		{"numeric id", `{"instruction":"Open it.","target":1}`, "Open it.", "1"},
		{"unknown target", `{"instruction":"Click Delete.","target":"9"}`, "Click Delete.", "none"},
		{"no object", "Look for the File menu at the top.", "Look for the File menu at the top.", "none"},
		{"empty", "{}", "Oni could not find a clear next step here.", "none"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var step struct {
				Instruction *string `json:"instruction"`
				Target      *string `json:"target"`
			}
			out := guideAnswer(c.reply, controls)
			if err := json.Unmarshal([]byte(out), &step); err != nil || step.Instruction == nil || step.Target == nil {
				t.Fatalf("guideAnswer(%q) = %s, not {instruction, target}", c.reply, out)
			}
			if *step.Instruction != c.instruction || *step.Target != c.target {
				t.Errorf("guideAnswer(%q) = %q/%q, want %q/%q", c.reply, *step.Instruction, *step.Target, c.instruction, c.target)
			}
		})
	}
}

func TestGuidePromptAsksForTheJSONStep(t *testing.T) {
	prompt := imageTask("guide_screen", "save the file", []oniActionControl{{ID: "1", Label: "Save"}}, nil, "/tmp/x.png")
	if !strings.Contains(prompt, `"instruction"`) || !strings.Contains(prompt, `"target"`) || !strings.Contains(prompt, "1: Save") {
		t.Fatalf("the guide prompt does not ask for the JSON step: %s", prompt)
	}
}
