package assist

import (
	"encoding/json"
	"strconv"
	"strings"
)

// guideNone is the target of a step that names no control.
const guideNone = "none"

// guideStep is the answer the screen guide reads: one instruction and the
// id of the control it points at, or "none".
type guideStep struct {
	Instruction string `json:"instruction"`
	Target      string `json:"target"`
}

// guideFormat is what the guide prompt asks the model to reply with.
const guideFormat = `Reply with only one JSON object and nothing else, in this form: {"instruction": "<one short sentence telling the user what to do>", "target": "<the id of the control to use, or none>"}.`

// guideAnswer reads a model's reply as a guide step, tolerating code
// fences, words around the object and a target written as a label or with
// quotes. A target that is not one of the controls' ids becomes "none";
// a reply with no object at all becomes its own text as the instruction.
// The result is always the JSON the shell parses.
func guideAnswer(reply string, controls []oniActionControl) string {
	step := parseGuideStep(reply)
	step.Instruction = strings.Join(strings.Fields(step.Instruction), " ")
	if len(step.Instruction) > 400 {
		step.Instruction = strings.ToValidUTF8(step.Instruction[:400], "")
	}
	step.Target = matchTarget(step.Target, controls)
	if step.Instruction == "" {
		step.Instruction, step.Target = "Oni could not find a clear next step here.", guideNone
	}
	out, _ := json.Marshal(step)
	return string(out)
}

func parseGuideStep(reply string) guideStep {
	text := strings.TrimSpace(reply)
	for start := strings.IndexByte(text, '{'); start >= 0; {
		dec := json.NewDecoder(strings.NewReader(text[start:]))
		var raw map[string]any
		if dec.Decode(&raw) == nil {
			step := guideStep{}
			for k, v := range raw {
				s, _ := v.(string)
				if f, ok := v.(float64); ok {
					s = strconv.FormatFloat(f, 'f', -1, 64)
				}
				switch strings.ToLower(k) {
				case "instruction", "step", "text":
					if step.Instruction == "" {
						step.Instruction = s
					}
				case "target", "id", "control":
					if step.Target == "" {
						step.Target = s
					}
				}
			}
			if step.Instruction != "" {
				return step
			}
		}
		next := strings.IndexByte(text[start+1:], '{')
		if next < 0 {
			break
		}
		start += 1 + next
	}
	// no object: strip a code fence and take the words as the instruction
	text = strings.TrimPrefix(strings.TrimPrefix(text, "```json"), "```")
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), "```"))
	if json.Valid([]byte(text)) {
		// an object or value without an instruction says nothing
		return guideStep{Target: guideNone}
	}
	return guideStep{Instruction: text, Target: guideNone}
}

// matchTarget is the control id a written target names: the id itself, in
// any case, with or without quotes or a leading #, or the control's label.
func matchTarget(target string, controls []oniActionControl) string {
	t := strings.TrimSpace(strings.Trim(strings.TrimSpace(target), `"'#`))
	if t == "" || strings.EqualFold(t, guideNone) {
		return guideNone
	}
	for _, c := range controls {
		if strings.EqualFold(c.ID, t) {
			return c.ID
		}
	}
	// "3: Save" is the form the prompt lists the controls in
	if id, _, ok := strings.Cut(t, ":"); ok {
		for _, c := range controls {
			if strings.EqualFold(c.ID, strings.TrimSpace(id)) {
				return c.ID
			}
		}
	}
	for _, c := range controls {
		if strings.EqualFold(strings.TrimSpace(c.Label), t) {
			return c.ID
		}
	}
	return guideNone
}
