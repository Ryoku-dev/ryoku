package agentdesktop

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Jev, TypeSafe's decision model, picks from fixed choices in well under a
// second. Voice asks it to match words the grammar missed to a command or a
// control on screen before a full model in Ryoni is woken. The owner's key
// lives in the Secret Service keyring, never in a file or on a command line.
const (
	jevEndpoint = "https://api.typesafe.ai/v1/systemone"
	jevSure     = 0.6
)

type jevQuestion struct {
	Type         string            `json:"type"`
	Instructions string            `json:"instructions"`
	Criteria     map[string]string `json:"criteria,omitempty"`
}

type jevAnswer struct {
	Choice        string             `json:"choice"`
	Probabilities map[string]float64 `json:"probabilities"`
	// a Noul's yes, 0 to 1, and a Box's edges as fractions of the image
	Noul       float64  `json:"noul"`
	Box        *jevEdge `json:"box"`
	Confidence float64  `json:"confidence"`
}

type jevEdge struct {
	Top, Bottom, Left, Right float64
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

// providerKey reads a key only when one was saved, so a locked keyring never
// prompts on an ordinary voice command.
func providerKey(ctx context.Context, provider string) (string, error) {
	if _, ok := keyProviders[provider]; !ok || agentSetting(provider) != "true" {
		return "", os.ErrNotExist
	}
	cmd := exec.CommandContext(ctx, "secret-tool", append([]string{"lookup"}, keyAttrs(provider)...)...)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	key := strings.TrimSpace(string(out))
	clear(out)
	if err != nil || key == "" {
		return "", os.ErrNotExist
	}
	return key, nil
}

func jevKey(ctx context.Context) (string, error) { return providerKey(ctx, "typesafe") }

// emberDecideURL answers Jev questions on Ryoku's TypeSafe key for a Ryoku
// Ember account, taking their cost from the plan's month.
var emberDecideURL = "https://ai.ryoku.dev/v1/ember/decide"

// emberKey is this computer's Ryoku Ember key, from the Ryoku Account sign-in.
var emberKey = func(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ryoku-hub", "account", "ember").Output()
	var reply struct{ Key string }
	if err != nil || json.Unmarshal(out, &reply) != nil || !strings.HasPrefix(reply.Key, "emb_") {
		return "", errors.New("add a TypeSafe key, or sign in to Ryoku Ember, in Ryoku Settings")
	}
	return reply.Key, nil
}

var errEmberOff = errors.New("Ryoku Ember is off in Ryoni, so nothing was sent to it. Turn it on in Ryoni under Settings › Models, or add a TypeSafe key in Ryoku Settings › Voice and agents")

// emberTurnedOff tells whether the person turned Ryoku Ember off. That is done in Ryoni, under
// Settings › Models, and Ryoni writes it down in ember.json. Until they turn it on there, nothing
// from the desktop goes to Ember either: no words, no names of buttons, no picture of the screen.
func emberTurnedOff() bool {
	engine := os.Getenv("RYONI_ENGINE_HOME")
	if engine == "" {
		state := os.Getenv("XDG_STATE_HOME")
		if state == "" {
			home, _ := os.UserHomeDir()
			state = filepath.Join(home, ".local", "state")
		}
		engine = filepath.Join(state, "ryoku", "ryoni-engine")
	}
	dir := filepath.Join(engine, "harness", "ryoni")
	body, err := os.ReadFile(filepath.Join(dir, "ember.json"))
	if errors.Is(err, os.ErrNotExist) {
		// a Ryoni from before that file: a list emptied again was most likely Ember's, as Ryoni reads it too
		list, err := os.ReadFile(filepath.Join(dir, "providers.json"))
		return err == nil && strings.TrimSpace(string(list)) == "{}"
	}
	// one that cannot be read counts as a no
	var said struct{ Off *bool }
	return err != nil || json.Unmarshal(body, &said) != nil || said.Off == nil || *said.Off
}

// ownJevKey is the person's own TypeSafe key, all that is left while Ember is off.
func ownJevKey(ctx context.Context) (string, error) {
	if own, err := jevKey(ctx); err == nil && !strings.HasPrefix(own, "emb_") {
		return own, nil
	}
	return "", errEmberOff
}

// decidingModel is what answers voice now, for Settings to show: never Ember once it is turned off.
func decidingModel() string {
	choice, off := cmp.Or(agentSetting("decide"), "ember"), emberTurnedOff()
	switch {
	case choice == "ember" && off:
		if _, err := ownJevKey(context.Background()); err == nil {
			return "jev"
		}
		return "off"
	case choice == "off" && !off:
		return "ember"
	}
	return choice
}

// jevAccess is the key Jev questions go out with: Ryoku Ember's by default,
// the owner's own TypeSafe key first when decide=jev, each the other's fallback.
// Someone who turned Ember off is left with their own key.
func jevAccess(ctx context.Context) (string, error) {
	if emberTurnedOff() {
		return ownJevKey(ctx)
	}
	first, second := emberKey, jevKey
	if agentSetting("decide") == "jev" {
		first, second = jevKey, emberKey
	}
	for _, key := range []func(context.Context) (string, error){first, second} {
		if k, err := key(ctx); err == nil {
			return k, nil
		}
	}
	return "", errors.New("sign in to Ryoku Ember, or add a TypeSafe key, in Ryoku Settings")
}

func storeProviderKey(ctx context.Context, provider, key string) error {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 512 || strings.ContainsAny(key, " \t\r\n") {
		return errors.New("that does not look like an API key")
	}
	label := "--label=Ryoku voice: " + keyProviders[provider].name + " key"
	cmd := exec.CommandContext(ctx, "secret-tool", append([]string{"store", label}, keyAttrs(provider)...)...)
	cmd.WaitDelay = time.Second
	cmd.Stdin = strings.NewReader(key)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the keyring did not save the key; unlock it and try again (%s)", strings.TrimSpace(string(out)))
	}
	return setAgentSetting(provider, "true")
}

func clearProviderKey(ctx context.Context, provider string) error {
	cmd := exec.CommandContext(ctx, "secret-tool", append([]string{"clear"}, keyAttrs(provider)...)...)
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return errors.New("the keyring did not remove the key; unlock it and try again")
		}
	}
	return setAgentSetting(provider, "false")
}

var jevURL = jevEndpoint

func jevDecide(ctx context.Context, key string, state any, questions map[string]jevQuestion) (map[string]jevAnswer, error) {
	return jevAsk(ctx, key, map[string]any{"model": "jev-latest", "state": state, "questions": questions}, 5*time.Second)
}

// jevAsk sends one System One request. A body with images carries the
// header TypeSafe asks for while images are in preview. A question Ember
// refuses goes to TypeSafe when the owner keeps a key of their own.
func jevAsk(ctx context.Context, key string, request map[string]any, wait time.Duration) (map[string]jevAnswer, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	began := time.Now()
	url, who := jevURL, "TypeSafe"
	if strings.HasPrefix(key, "emb_") {
		// the no may have come since the key was read, while the picture was taken
		if emberTurnedOff() {
			return nil, errEmberOff
		}
		url, who = emberDecideURL, "Ryoku Ember"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	if _, images := request["assets"]; images {
		req.Header.Set("TypeSafe-Danger-Zone-Images", "true")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New(who + " did not answer")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case who == "Ryoku Ember" && resp.StatusCode != http.StatusOK:
		// the account server says why: no plan, new terms, the month used up
		var refusal struct {
			Error struct{ Message, Reason string }
		}
		if json.Unmarshal(raw, &refusal) == nil && refusal.Error.Message != "" {
			if refusal.Error.Reason != "" && refusal.Error.Reason != "busy" {
				// an Ember key pasted as the own key would only be refused again, without end
				if own, err := jevKey(parent); err == nil && !strings.HasPrefix(own, "emb_") {
					return jevAsk(parent, own, request, wait)
				}
			}
			return nil, errors.New(strings.TrimSuffix(refusal.Error.Message, "."))
		}
		return nil, fmt.Errorf("Ryoku Ember answered %d", resp.StatusCode)
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, errors.New("TypeSafe refused the key. Add a new one in Ryoku Settings › Voice and agents")
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("TypeSafe answered %d", resp.StatusCode)
	}
	var reply struct {
		Answers map[string]jevAnswer `json:"answers"`
		Usage   struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, errors.New(who + " sent an answer Ryoku could not read")
	}
	logJevUsage(reply.Usage.InputTokens, reply.Usage.OutputTokens, time.Since(began), len(reply.Answers))
	return reply.Answers, nil
}

// logJevUsage keeps one line per Jev call in the runtime directory, so a
// task can say how much it spent on Jev; it never holds what was asked.
func logJevUsage(input, output int, took time.Duration, answers int) {
	dir, err := agentRuntime()
	if err != nil {
		return
	}
	line, _ := json.Marshal(map[string]any{"at": time.Now().Unix(), "ms": took.Milliseconds(), "input_tokens": input, "output_tokens": output, "answers": answers})
	if f, err := os.OpenFile(filepath.Join(dir, "jev-usage.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		_, _ = f.Write(append(line, '\n'))
		_ = f.Close()
	}
}

// screenSpot is where Jev found something in a screenshot, in its pixels.
type screenSpot struct {
	X          int     `json:"x"`
	Y          int     `json:"y"`
	Box        [4]int  `json:"box"` // left, top, right, bottom
	Confidence float64 `json:"confidence"`
	Seen       float64 `json:"seen"`
	// the words on screen it was moved onto, when the description named them
	Label       string `json:"label,omitempty"`
	Path        string `json:"path,omitempty"`
	ImageWidth  int    `json:"imageWidth,omitempty"`
	ImageHeight int    `json:"imageHeight,omitempty"`
}

// jevLocate asks Jev to box a described thing in a PNG screenshot. A Box
// always answers, so a "can you see it" Noul in the same call refuses a
// thing that is not there instead of clicking wherever the box fell.
func jevLocate(ctx context.Context, key string, shot []byte, width, height int, what string) (screenSpot, error) {
	label := labelOf(what)
	answers, err := jevAsk(ctx, key, jevBoxRequest(shot, what, label), 20*time.Second)
	if err != nil {
		return screenSpot{}, err
	}
	box := answers["where"].Box
	if box == nil || answers["seen"].Noul < jevSure {
		return screenSpot{Seen: answers["seen"].Noul}, fmt.Errorf("Jev does not see %s; it is not on screen", what)
	}
	full := image.Rect(0, 0, width, height)
	spot := boxSpot(*box, full)
	spot.Confidence, spot.Seen = answers["where"].Confidence, answers["seen"].Noul
	// Live, Jev boxed "the blue Post button" around Cancel and Post together,
	// but the words "Post" alone tightly: a named label inside the box wins.
	if l := answers["label"].Box; label != "" && l != nil {
		named := boxSpot(*l, full)
		if image.Pt(named.X, named.Y).In(image.Rect(spot.Box[0], spot.Box[1], spot.Box[2], spot.Box[3]).Inset(-4)) {
			named.Confidence, named.Seen, named.Label = spot.Confidence, spot.Seen, label
			return named, nil
		}
	}
	return spot, nil
}

func jevBoxRequest(shot []byte, what, label string) map[string]any {
	questions := map[string]jevQuestion{
		"seen":  {Type: "noul", Instructions: "Is this visible in `screen`: " + what + "?"},
		"where": {Type: "box", Instructions: what + " in `screen`"},
	}
	if label != "" {
		questions["label"] = jevQuestion{Type: "box", Instructions: "the text " + strconv.Quote(label) + " in `screen`"}
	}
	return map[string]any{
		"model":     "jev-latest",
		"state":     map[string]string{"screen": "ryoku-screen"},
		"assets":    map[string]any{"ryoku-screen": map[string]string{"type": "image", "format": "png", "data_base64": base64.StdEncoding.EncodeToString(shot)}},
		"questions": questions,
	}
}

var quotedLabel = regexp.MustCompile(`["“'‘]([^"”'’]+)["”'’]`)

// labelOf is the text a description says is written on the thing: quoted,
// or its capitalised words and numbers ("the blue Post button" names "Post",
// "1991 in the History section" names "1991").
func labelOf(what string) string {
	if m := quotedLabel.FindStringSubmatch(what); m != nil {
		return strings.TrimSpace(m[1])
	}
	var named []string
	for _, word := range strings.Fields(what) {
		if r := []rune(word); unicode.IsUpper(r[0]) || unicode.IsDigit(r[0]) {
			named = append(named, strings.Trim(word, ".,:;!?"))
		} else if len(named) > 0 {
			break
		}
	}
	return strings.Join(named, " ")
}

// boxSpot turns a Box's fractions of an area into pixels of the whole image.
func boxSpot(box jevEdge, area image.Rectangle) screenSpot {
	at := func(f float64, from, size int) int { return from + int(math.Round(f*float64(size))) }
	left, top := at(box.Left, area.Min.X, area.Dx()), at(box.Top, area.Min.Y, area.Dy())
	right, bottom := at(box.Right, area.Min.X, area.Dx()), at(box.Bottom, area.Min.Y, area.Dy())
	return screenSpot{X: (left + right) / 2, Y: (top + bottom) / 2, Box: [4]int{left, top, right, bottom}}
}

// decideCommand asks Jev which known command a phrase the grammar missed
// means, so "crank it up" runs "volume up". It returns "" when unsure.
func decideCommand(ctx context.Context, heard string) string {
	commands := map[string]string{"none": "None of these, or the owner asked a question or something else"}
	for phrase, meaning := range jevCommands {
		commands[phrase] = meaning
	}
	answers, err := decide(ctx, map[string]string{"said": heard}, map[string]jevQuestion{"command": {Type: "choice", Criteria: commands,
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
	controls, labels := controlCriteria(snap)
	if len(controls) == 1 {
		return "", ""
	}
	answers, err := decide(ctx, map[string]string{"click": named, "app": snap.App, "window": snap.Window},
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
	usage := errors.New("usage: ryoku agent key set|clear|status [typesafe|openai|groq|xai|elevenlabs] [--ask]")
	provider := "typesafe"
	if len(args) > 1 {
		provider = args[1]
	}
	who, ok := keyProviders[provider]
	if len(args) == 2 && args[0] == "clear" && provider == "all" {
		for name := range keyProviders {
			if err := clearProviderKey(context.Background(), name); err != nil {
				return err
			}
		}
		_, err := fmt.Fprintln(out, "Removed every API key Ryoku kept.")
		return err
	}
	if len(args) < 1 || len(args) > 3 || !ok {
		return usage
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	switch args[0] {
	case "status":
		_, err := providerKey(ctx, provider)
		return json.NewEncoder(out).Encode(err == nil)
	case "clear":
		if err := clearProviderKey(ctx, provider); err != nil {
			return err
		}
		_, err := fmt.Fprintf(out, "Removed the %s key.\n", who.name)
		return err
	case "set":
		var key []byte
		var err error
		if len(args) == 3 && args[2] == "--ask" {
			cmd := exec.CommandContext(ctx, "zenity", "--entry", "--hide-text", "--title="+who.name+" key",
				"--text=Paste your "+who.name+" API key. Ryoku keeps it in your keyring and sends\n"+who.sends+".")
			key, err = cmd.Output()
			if err != nil {
				return errors.New("no key was entered")
			}
		} else if key, err = io.ReadAll(io.LimitReader(in, 4096)); err != nil {
			return err
		}
		defer clear(key)
		if err := storeProviderKey(ctx, provider, string(key)); err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "Saved the %s key in your keyring.\n", who.name)
		return err
	}
	return usage
}
