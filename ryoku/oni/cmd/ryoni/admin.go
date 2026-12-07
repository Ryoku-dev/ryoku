package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"ryoku/oni/internal/settings"
	"ryoku/oni/internal/system/prowl"
	"ryoku/oni/wire"
)

// The verbs here are the person's own and reach the admin side.

// maxActionInput keeps a screen capture inside the action op's limit.
const maxActionInput = 2_800_000

// statusVerb answers from the settings file when the daemon cannot run or is
// not running, because status is how a person finds that out.
func statusVerb(c *cli, args []string) error {
	if err := noArgs(args, "status"); err != nil {
		return err
	}
	type down struct {
		On      bool  `json:"on"`
		Running *bool `json:"running,omitempty"`
	}
	if !settings.Enabled() {
		return c.print(down{})
	}
	var st wire.Status
	err := c.call(wire.SideAdmin, wire.OpStatus, wire.Empty{}, &st)
	switch wire.CodeOf(err) {
	case "":
		if err != nil {
			return err
		}
		return c.print(st)
	case wire.CodeDisabled:
		return c.print(down{})
	case wire.CodeUnavailable:
		running := false
		return c.print(down{On: true, Running: &running})
	}
	return err
}

// switchVerb runs while Oni is off: the daemon cannot turn itself on, so the
// switch is written straight into the desktop settings.
func switchVerb(on bool) func(c *cli, args []string) error {
	return func(c *cli, args []string) error {
		name := "off"
		if on {
			name = "on"
		}
		if err := noArgs(args, name); err != nil {
			return err
		}
		if err := settings.Patch(wire.SettingOn, on); err != nil {
			return err
		}
		return c.print(map[string]bool{"on": on})
	}
}

// actionVerb forwards the action the shell sends on stdin. The two checks
// it makes itself keep the sentences the shell matches word for word.
func actionVerb(c *cli, args []string) error {
	if err := noArgs(args, "action < action.json"); err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(c.stdin, maxActionInput+1))
	if err != nil || len(raw) > maxActionInput {
		return errors.New("Selection is too large")
	}
	defer clear(raw)
	if trimmed := bytes.TrimSpace(raw); !json.Valid(trimmed) || len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("Could not read the action")
	}
	return show[wire.ActionResult](c, wire.SideAdmin, wire.OpAction, wire.ActionArgs{Action: bytes.TrimSpace(raw)})
}

func historyVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return show[wire.HistoryListResult](c, wire.SideAdmin, wire.OpHistoryList, wire.Empty{})
	}
	if args[0] != "clear" || len(args) != 1 {
		return usagef("history [clear]", "%q is not a history verb.", strings.Join(args, " "))
	}
	return show[wire.Empty](c, wire.SideAdmin, wire.OpHistoryClear, wire.Empty{})
}

func approvalsVerb(c *cli, args []string) error {
	if err := noArgs(args, "approvals"); err != nil {
		return err
	}
	return show[wire.ApprovalsListResult](c, wire.SideAdmin, wire.OpApprovalsList, wire.Empty{})
}

func logVerb(c *cli, args []string) error {
	var tail wire.LogTailArgs
	switch len(args) {
	case 0:
	case 1:
		n, err := strconv.Atoi(args[0])
		if err != nil || n <= 0 {
			return usagef("log [n]", "%q is not a number of lines.", args[0])
		}
		tail.N = n
	default:
		return usagef("log [n]", "Name at most one number of lines.")
	}
	return show[wire.LogTailResult](c, wire.SideAdmin, wire.OpLogTail, tail)
}

// prowlVerb prints Prowl's own report. With Oni off it reports disabled and
// does no work, as it always has.
func prowlVerb(c *cli, args []string) error {
	usage := "prowl [index <dir>]"
	var out wire.ProwlResult
	switch {
	case len(args) == 0:
		if !settings.Enabled() {
			return c.print(prowl.Report{Projects: []prowl.Project{}})
		}
		if err := c.call(wire.SideAdmin, wire.OpProwlStatus, wire.Empty{}, &out); err != nil {
			return err
		}
	case args[0] == "index" && len(args) <= 2:
		dir := "."
		if len(args) == 2 {
			dir = args[1]
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			return fmt.Errorf("Could not resolve %s: %w", dir, err)
		}
		if err := c.call(wire.SideAdmin, wire.OpProwlIndex, wire.ProwlIndexArgs{Dir: abs}, &out); err != nil {
			return err
		}
	default:
		return usagef(usage, "%q is not a prowl verb.", strings.Join(args, " "))
	}
	return c.print(out.Report)
}

func modelsVerb(c *cli, args []string) error {
	if len(args) > 1 {
		return usagef("models [harness]", "Name at most one harness.")
	}
	var id wire.IDArgs
	if len(args) == 1 {
		id.ID = args[0]
	}
	return show[wire.HarnessModelsResult](c, wire.SideAdmin, wire.OpHarnessModels, id)
}

// modelVerb reads or sets the model quick asks use, keeping the shapes the
// shell and harness skills read: {"model","harness"} and {"model"}.
func modelVerb(c *cli, args []string) error {
	usage := "model [set <id>]"
	var st wire.Status
	switch {
	case len(args) == 0:
		if err := c.call(wire.SideAdmin, wire.OpStatus, wire.Empty{}, &st); err != nil {
			return err
		}
		return c.print(struct {
			Model   string `json:"model"`
			Harness string `json:"harness"`
		}{st.Harness.Model, st.Harness.ID})
	case args[0] == "set" && len(args) == 2 && strings.TrimSpace(args[1]) != "":
	default:
		return usagef(usage, "%q is not a model verb.", strings.Join(args, " "))
	}
	model := strings.TrimSpace(args[1])
	if err := c.call(wire.SideAdmin, wire.OpStatus, wire.Empty{}, &st); err != nil {
		return err
	}
	if st.Harness.ID == "" {
		return errors.New("No harness is selected; choose one with ryoni harness select <id> first.")
	}
	set := wire.HarnessModelSetArgs{ID: st.Harness.ID, Model: model, Thinking: st.Thinking}
	if err := c.call(wire.SideAdmin, wire.OpHarnessModelSet, set, nil); err != nil {
		return err
	}
	return c.print(map[string]string{"model": model})
}

// setupPromptVerb prints the prompt as text, ready to paste.
func setupPromptVerb(c *cli, args []string) error {
	if len(args) > 1 {
		return usagef("setup-prompt [id]", "Name at most one harness.")
	}
	var id wire.IDArgs
	if len(args) == 1 {
		id.ID = args[0]
	}
	var out wire.Text
	if err := c.call(wire.SideAdmin, wire.OpHarnessSetupPrompt, id, &out); err != nil {
		return err
	}
	_, err := fmt.Fprint(c.stdout, out.Text)
	return err
}
