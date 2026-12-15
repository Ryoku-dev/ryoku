package agentdesktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Jev, TypeSafe's decision model, picks from fixed choices in well under a
// second. Voice asks it to match words the grammar missed to a command or a
// control on screen before a full model in Ryoni is woken. The owner's key
// lives in the Secret Service keyring, never in a file or on a command line.
const (
	jevEndpoint = "https://api.typesafe.ai/v1/systemone"
	jevSure     = 0.6
)

var jevAttrs = []string{"service", "ryoku-agent", "provider", "typesafe-jev"}

type jevQuestion struct {
	Type         string            `json:"type"`
	Instructions string            `json:"instructions"`
	Criteria     map[string]string `json:"criteria"`
}

type jevAnswer struct {
	Choice        string             `json:"choice"`
	Probabilities map[string]float64 `json:"probabilities"`
}

// sure is the chosen answer when Jev gives it enough weight, else "".
func (a jevAnswer) sure() string {
	if a.Choice == "" || a.Choice == "none" || a.Probabilities[a.Choice] < jevSure {
		return ""
	}
	return a.Choice
}

// jevCommands are grammar phrases Jev may map a paraphrase onto. Each one
// must still match a voice rule; TestJevCommandsMatchRules holds that.
var jevCommands = map[string]string{
	"volume up": "Make the sound louder", "volume down": "Make the sound quieter", "mute": "Silence all sound",
	"unmute": "Turn sound back on", "play": "Start or resume music or video", "pause": "Pause music or video",
	"next": "Skip to the next song", "previous": "Go back to the previous song",
	"brightness up": "Make the screen brighter", "brightness down": "Make the screen dimmer",
	"lock": "Lock the computer", "next wallpaper": "Change the desktop background",
	"close": "Close the current window or app", "fullscreen": "Make the current window fill the screen",
	"float": "Let the current window float freely", "tile": "Put the current window back in the tiling layout",
	"new tab": "Open a new tab", "close tab": "Close the current tab", "reopen tab": "Bring back the tab just closed",
	"next tab": "Go to the next tab", "previous tab": "Go to the previous tab", "go back": "Go back a page",
	"go forward": "Go forward a page", "reload": "Reload or refresh the page", "top": "Go to the top of the page",
	"bottom": "Go to the end of the page", "scroll up": "Scroll up a little", "scroll down": "Scroll down a little",
	"page up": "Scroll up a screen", "page down": "Scroll down a screen", "copy": "Copy the selection",
	"paste": "Paste what was copied", "cut": "Cut the selection", "undo": "Undo the last change",
	"redo": "Redo what was undone", "select all": "Select everything", "save": "Save the file or document",
	"new line": "Start a new line", "help": "Ask what voice commands exist",
	"show numbers": "Put a number on every button and field to click it by number",
	"show grid":    "Put a numbered grid over the screen to click any spot", "hide numbers": "Remove the numbers or grid",
	"bluetooth on": "Turn Bluetooth on", "bluetooth off": "Turn Bluetooth off",
	"do not disturb on": "Silence notifications", "do not disturb off": "Let notifications through again",
	"airplane mode on": "Turn off every radio", "airplane mode off": "Turn the radios back on",
	"wifi on": "Turn Wi-Fi on", "wifi off": "Turn Wi-Fi off", "very quiet": "Make the sound very quiet",
}

// The grammar takes any workspace number; Jev can only pick one it is given.
func init() {
	for n := 1; n <= 9; n++ {
		jevCommands[fmt.Sprintf("workspace %d", n)] = fmt.Sprintf("Go to desktop or workspace %d", n)
	}
}

// jevKey reads the key only when one was saved, so a locked keyring never
// prompts on an ordinary voice command.
func jevKey(ctx context.Context) (string, error) {
	if agentSetting("typesafe") != "true" {
		return "", os.ErrNotExist
	}
	cmd := exec.CommandContext(ctx, "secret-tool", append([]string{"lookup"}, jevAttrs...)...)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	key := strings.TrimSpace(string(out))
	clear(out)
	if err != nil || key == "" {
		return "", os.ErrNotExist
	}
	return key, nil
}

func storeJevKey(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 512 || strings.ContainsAny(key, " \t\r\n") {
		return errors.New("that does not look like an API key")
	}
	cmd := exec.CommandContext(ctx, "secret-tool", append([]string{"store", "--label=Ryoku voice: TypeSafe Jev key"}, jevAttrs...)...)
	cmd.WaitDelay = time.Second
	cmd.Stdin = strings.NewReader(key)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the keyring did not save the key; unlock it and try again (%s)", strings.TrimSpace(string(out)))
	}
	return setAgentSetting("typesafe", "true")
}

func clearJevKey(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "secret-tool", append([]string{"clear"}, jevAttrs...)...)
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return errors.New("the keyring did not remove the key; unlock it and try again")
		}
	}
	return setAgentSetting("typesafe", "false")
}

var jevURL = jevEndpoint

func jevDecide(ctx context.Context, key string, state any, questions map[string]jevQuestion) (map[string]jevAnswer, error) {
	body, err := json.Marshal(map[string]any{"model": "jev-latest", "state": state, "questions": questions})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, jevURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New("TypeSafe did not answer")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, errors.New("TypeSafe refused the key. Add a new one in Ryoku Settings › Voice and agents")
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("TypeSafe answered %d", resp.StatusCode)
	}
	var reply struct {
		Answers map[string]jevAnswer `json:"answers"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, errors.New("TypeSafe sent an answer Ryoku could not read")
	}
	return reply.Answers, nil
}

// decideCommand asks Jev which known command a phrase the grammar missed
// means, so "crank it up" runs "volume up". It returns "" when unsure.
func decideCommand(ctx context.Context, heard string) string {
	key, err := jevKey(ctx)
	if err != nil {
		return ""
	}
	commands := map[string]string{"none": "None of these, or the owner asked a question or something else"}
	for phrase, meaning := range jevCommands {
		commands[phrase] = meaning
	}
	answers, err := jevDecide(ctx, key, map[string]string{"said": heard}, map[string]jevQuestion{"command": {Type: "choice", Criteria: commands,
		Instructions: "The owner said this to their computer. Which desktop command means the same thing?"}})
	if err != nil {
		return ""
	}
	return answers["command"].sure()
}

// decideControl picks the control the owner asked to click when no label
// matched their words. It runs only after an explicit "click", "press" or
// "tap", so Jev chooses which control and never whether to press one.
func decideControl(ctx context.Context, named string, snap uiSnapshot) (ref, label string) {
	key, err := jevKey(ctx)
	if err != nil {
		return "", ""
	}
	controls, labels := controlCriteria(snap)
	if len(controls) == 1 {
		return "", ""
	}
	answers, err := jevDecide(ctx, key, map[string]string{"click": named, "app": snap.App, "window": snap.Window},
		map[string]jevQuestion{"control": {Type: "choice", Criteria: controls,
			Instructions: "The owner asked to click the control they described. Which one is it?"}})
	if err != nil {
		return "", ""
	}
	ref = answers["control"].sure()
	return ref, labels[ref]
}

// controlCriteria words each named control for Jev. Two options that read
// the same only split its vote, so a repeated label also says where it sits
// and what shares its row, as typesafe-computer-use found:
// `push button "Delete" (top-right; in the row of "June 2")`.
func controlCriteria(snap uiSnapshot) (controls, labels map[string]string) {
	controls = map[string]string{"none": "None of these controls"}
	labels = map[string]string{}
	seen := map[string]int{}
	var named []uiElement
	for _, el := range snap.Elements {
		if el.Name != "" && len(named) < 199 {
			named = append(named, el)
			seen[el.Name]++
		}
	}
	x0, y0, x1, y1 := extent(snap, named)
	for _, el := range named {
		labels[el.Ref] = el.Name
		controls[el.Ref] = fmt.Sprintf("%s %q", el.Role, el.Name)
		a := snap.Refs[el.Ref].Area
		if seen[el.Name] < 2 || len(a) != 4 || x1 <= x0 || y1 <= y0 {
			continue
		}
		where := [3]string{"top", "middle", "bottom"}[min(2, 3*(a[1]+a[3]/2-y0)/(y1-y0))] + "-" +
			[3]string{"left", "middle", "right"}[min(2, 3*(a[0]+a[2]/2-x0)/(x1-x0))]
		var row []string
		for _, o := range named {
			b := snap.Refs[o.Ref].Area
			if len(row) < 2 && o.Name != el.Name && len(b) == 4 && b[3] <= 2*a[3] && b[1]+b[3]/2 >= a[1] && b[1]+b[3]/2 <= a[1]+a[3] {
				row = append(row, strconv.Quote(o.Name))
			}
		}
		if len(row) > 0 {
			where += "; in the row of " + strings.Join(row, ", ")
		}
		controls[el.Ref] += " (" + where + ")"
	}
	return controls, labels
}

// extent is the box around every control that has an area.
func extent(snap uiSnapshot, els []uiElement) (x0, y0, x1, y1 int) {
	x0, y0 = math.MaxInt, math.MaxInt
	for _, el := range els {
		if a := snap.Refs[el.Ref].Area; len(a) == 4 {
			x0, y0, x1, y1 = min(x0, a[0]), min(y0, a[1]), max(x1, a[0]+a[2]), max(y1, a[1]+a[3])
		}
	}
	return x0, y0, x1, y1
}

// runAgentKey is `ryoku agent key set|clear|status typesafe`. set reads the key
// from stdin, or asks for it in a dialog with --ask, so it never sits in argv.
func runAgentKey(args []string, in io.Reader, out io.Writer) error {
	if len(args) < 1 || len(args) > 3 || (len(args) > 1 && args[1] != "typesafe") {
		return errors.New("usage: ryoku agent key set|clear|status [typesafe] [--ask]")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	switch args[0] {
	case "status":
		_, err := jevKey(ctx)
		return json.NewEncoder(out).Encode(err == nil)
	case "clear":
		if err := clearJevKey(ctx); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Removed the TypeSafe key.")
		return err
	case "set":
		var key []byte
		var err error
		if len(args) == 3 && args[2] == "--ask" {
			cmd := exec.CommandContext(ctx, "zenity", "--entry", "--hide-text", "--title=TypeSafe key",
				"--text=Paste your TypeSafe API key. Ryoku keeps it in your keyring and sends\nwhat you say, with the names of the focused window's controls, to TypeSafe.")
			key, err = cmd.Output()
			if err != nil {
				return errors.New("no key was entered")
			}
		} else if key, err = io.ReadAll(io.LimitReader(in, 4096)); err != nil {
			return err
		}
		defer clear(key)
		if err := storeJevKey(ctx, string(key)); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, "Saved the TypeSafe key in your keyring.")
		return err
	}
	return errors.New("usage: ryoku agent key set|clear|status [typesafe] [--ask]")
}
