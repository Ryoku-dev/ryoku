package agentdesktop

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	wm "ryoku-wm"

	"ryoku-cli/internal/host"
)

// Voice control: what the owner says after Super+` in voice control mode.
// Common commands run here at once, the way easyspeak's phrase tables do
// (GPL-3.0, github.com/ctsdownloads/easyspeak); anything else goes to Ryoni,
// which answers with the model the owner already chose for its bots.

type voiceResult struct {
	Heard     string `json:"heard"`
	Reply     string `json:"reply"`
	OK        bool   `json:"ok"`
	Operation string `json:"operation,omitempty"`
	// set while Ryoni answers: the conversation it lives in
	Thread string `json:"thread,omitempty"`
	// the owner ended the conversation: no listening again after the answer
	Done bool `json:"done,omitempty"`
}

type voiceRule struct {
	pattern *regexp.Regexp
	run     func(ctx context.Context, v *voiceRun, m []string) (string, error)
	// free rules capture names and text, so their words keep number words
	free bool
	// "cancel" and "that's all" end the conversation
	ends bool
	// the thing named keeps the capitals it was said with ("the Post button")
	asSaid bool
}

type voiceRun struct {
	client *wm.Client
	op     string
	// a browser this command opened, so its next step's page opens there
	browser string
}

var voiceExamples = []string{
	"open firefox", "switch to terminal", "click save", "show numbers", "show grid", "workspace 3",
	"volume 40", "mute", "next song", "scroll down", "do not disturb on", "bluetooth off",
	"close window", "full screen", "louder", "pause", "play daft punk", "brightness up",
	"page up", "copy", "paste", "undo", "new tab", "press control shift t", "airplane mode on",
	"type hello there", "lock the screen", "next wallpaper", "open downloads", "open wi-fi settings",
	"search for cats", "go to github.com", "drag 3 to 7", "middle click 4", "tab 2", "go to sleep",
	"ask ryoni what is using my memory",
}

var numberWords = map[string]string{
	"zero": "0", "one": "1", "two": "2", "three": "3", "four": "4", "five": "5", "six": "6", "seven": "7",
	"eight": "8", "nine": "9", "ten": "10", "eleven": "11", "twelve": "12", "thirteen": "13", "fourteen": "14",
	"fifteen": "15", "sixteen": "16", "seventeen": "17", "eighteen": "18", "nineteen": "19", "twenty": "20",
	"thirty": "30", "forty": "40", "fifty": "50", "sixty": "60", "seventy": "70", "eighty": "80", "ninety": "90",
	"hundred": "100",
}

// normalizeSpeech lowercases, drops punctuation and politeness, and spells
// numbers as digits: "Hey Ryoku, set the volume to forty, please." becomes
// "set volume to 40".
func normalizeSpeech(text string, numbers bool) string {
	text = strings.ToLower(text)
	text = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' || r == '-' || r == '+' {
			return r
		}
		return ' '
	}, text)
	words := strings.Fields(text)
	for i, word := range words {
		if !numbers {
			break
		}
		if digit, ok := numberWords[word]; ok {
			words[i] = digit
		}
	}
	// "forty five" is 45
	for i := 0; numbers && i+1 < len(words); i++ {
		tens, err1 := strconv.Atoi(words[i])
		ones, err2 := strconv.Atoi(words[i+1])
		if err1 == nil && err2 == nil && tens >= 20 && tens%10 == 0 && tens < 100 && ones > 0 && ones < 10 {
			words[i] = strconv.Itoa(tens + ones)
			words = slices.Delete(words, i+1, i+2)
		}
	}
	text = " " + strings.Join(words, " ") + " "
	for _, filler := range []string{" hey ryoku ", " ok ryoku ", " okay ryoku ", " please ", " could you ", " can you ", " would you ", " for me ", " the ", " a ", " an "} {
		for strings.Contains(text, filler) {
			text = strings.Replace(text, filler, " ", 1)
		}
	}
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "ryoku ")
	return strings.TrimSpace(text)
}

func (v *voiceRun) run(ctx context.Context, id string, args ...string) (string, error) {
	v.op = id
	var out strings.Builder
	encoder := json.NewEncoder(&out)
	err := runOperation(ctx, encoder, v.client, "run", append([]string{"--confirm", id}, args...))
	return out.String(), err
}

func say(format string, args ...any) func(context.Context, *voiceRun, []string) (string, error) {
	return func(context.Context, *voiceRun, []string) (string, error) { return fmt.Sprintf(format, args...), nil }
}

func keys(chord, reply string) func(context.Context, *voiceRun, []string) (string, error) {
	return func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		v.op = "keyboard.key"
		return reply, pressKey(ctx, chord, 1)
	}
}

func media(command, reply string) func(context.Context, *voiceRun, []string) (string, error) {
	return func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		v.op = "media." + command
		if out, err := exec.CommandContext(ctx, "ryoku-media", command).CombinedOutput(); err != nil {
			return "", fmt.Errorf("nothing is playing: %s", strings.TrimSpace(string(out)))
		}
		return reply, nil
	}
}

func wheel(axis uint32, notches int) error {
	c, err := openPointer()
	if err != nil {
		return err
	}
	defer c.close()
	if err := c.scroll(axis, int32(notches)); err != nil {
		return err
	}
	return c.roundtrip()
}

func currentVolume(ctx context.Context) (int, error) {
	out, err := exec.CommandContext(ctx, "wpctl", "get-volume", "@DEFAULT_AUDIO_SINK@").Output()
	if err != nil {
		return 0, errors.New("the sound output is not reachable")
	}
	fields := strings.Fields(string(out))
	if len(fields) < 2 {
		return 0, errors.New("the sound output gave no volume")
	}
	level, err := strconv.ParseFloat(fields[1], 64)
	return int(level*100 + 0.5), err
}

func setVolume(ctx context.Context, v *voiceRun, level int) (string, error) {
	level = min(max(level, 0), 100)
	if _, err := v.run(ctx, "audio.volume", strconv.Itoa(level)); err != nil {
		return "", err
	}
	return fmt.Sprintf("Volume %d%%", level), nil
}

func stepVolume(delta int) func(context.Context, *voiceRun, []string) (string, error) {
	return func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		level, err := currentVolume(ctx)
		if err != nil {
			return "", err
		}
		return setVolume(ctx, v, level+delta)
	}
}

// bestMatch scores labels against spoken words: whole label, start, every word.
// nearSpelling is a one-word name off by a letter or two, as heard
func nearSpelling(spoken, label string) bool {
	if strings.Contains(spoken, " ") || len(spoken) < 4 {
		return false
	}
	for _, word := range strings.Fields(label) {
		if limit := 1 + len(word)/6; editDistance(spoken, word) <= limit {
			return true
		}
	}
	return false
}

func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			above := row[j]
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			row[j] = min(row[j]+1, row[j-1]+1, diagonal+cost)
			diagonal = above
		}
	}
	return row[len(b)]
}

func bestMatch(spoken string, labels []string) int {
	best, bestScore := -1, 0
	words := strings.Fields(spoken)
	for i, label := range labels {
		label = strings.ToLower(label)
		score := 0
		switch {
		case label == spoken:
			score = 100
		case strings.HasPrefix(label, spoken):
			score = 80
		case strings.Contains(label, spoken):
			score = 60
		default:
			hits := 0
			for _, w := range words {
				if strings.Contains(label, w) {
					hits++
				}
			}
			if hits == len(words) && hits > 0 {
				score = 40
			} else if nearSpelling(spoken, label) {
				// "open firebox": a speech model's near miss of a name
				score = 20
			}
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

func defaultApp(ctx context.Context, kind string) string {
	var out []byte
	switch kind {
	case "browser", "web browser", "internet":
		out, _ = exec.CommandContext(ctx, "xdg-settings", "get", "default-web-browser").Output()
	case "files", "file manager", "file browser":
		out, _ = exec.CommandContext(ctx, "xdg-mime", "query", "default", "inode/directory").Output()
	}
	return strings.TrimSpace(string(out))
}

// an XDG user directory, a path under home, or the trash
var userFolders = map[string]string{
	"downloads": "DOWNLOAD", "documents": "DOCUMENTS", "pictures": "PICTURES", "photos": "PICTURES",
	"music": "MUSIC", "videos": "VIDEOS", "desktop": "DESKTOP", "home": "", "home folder": "",
	"projects": "~/Projects", "trash": "trash:///",
}

func openThing(ctx context.Context, v *voiceRun, m []string) (string, error) {
	target := strings.TrimSuffix(strings.TrimPrefix(m[2], "my "), " folder")
	if target == "settings" || target == "preferences" {
		_, err := v.run(ctx, "shell.settings", "home")
		return "Opening Settings", err
	}
	if page, ok := strings.CutSuffix(target, " settings"); ok {
		id := settingsPage(page)
		_, err := v.run(ctx, "shell.settings", id)
		return "Opening " + page + " settings", err
	}
	if folder, ok := userFolders[target]; ok {
		path, _ := os.UserHomeDir()
		switch {
		case strings.HasPrefix(folder, "trash:"):
			path = folder
		case strings.HasPrefix(folder, "~/"):
			path = filepath.Join(path, folder[2:])
		case folder != "":
			if out, err := exec.CommandContext(ctx, "xdg-user-dir", folder).Output(); err == nil {
				path = strings.TrimSpace(string(out))
			}
		}
		v.op = "folder.open"
		if err := exec.Command("xdg-open", path).Start(); err != nil {
			return "", err
		}
		if folder == "trash:///" {
			return "Opening the trash", nil
		}
		return "Opening " + filepath.Base(path), nil
	}
	if target == "launcher" || target == "apps" || target == "app launcher" {
		_, err := v.run(ctx, "shell.launcher")
		return "Opening the launcher", err
	}
	apps, err := desktopApps()
	if err != nil {
		return "", err
	}
	if id := defaultApp(ctx, target); id != "" {
		for _, app := range apps {
			if app.ID == id {
				_, err := v.run(ctx, "app.launch", app.ID)
				v.launched(app.ID)
				return "Opening " + app.Name, err
			}
		}
	}
	names := make([]string, len(apps))
	for i, app := range apps {
		names[i] = app.Name
	}
	index := bestMatch(target, names)
	if index < 0 {
		return "", fmt.Errorf("no app called %s", target)
	}
	if _, err := v.run(ctx, "app.launch", apps[index].ID); err != nil {
		return "", err
	}
	v.launched(apps[index].ID)
	return "Opening " + apps[index].Name, nil
}

var settingsPages = map[string]string{
	"wi-fi": "wifi", "wifi": "wifi", "wireless": "wifi", "bluetooth": "bluetooth", "display": "displays",
	"displays": "displays", "screen": "displays", "sound": "sounds", "audio": "sounds", "power": "power",
	"battery": "power", "keyboard": "keyboard", "shortcuts": "shortcuts", "mouse": "mouse-touchpad",
	"touchpad": "mouse-touchpad", "voice": "voice-typing", "voice typing": "voice-typing", "update": "updates",
	"updates": "updates", "notification": "notifications", "notifications": "notifications", "network": "wifi",
	"style": "style", "appearance": "style", "lock screen": "lock-screen", "phone": "phone", "time": "time-language",
	"language": "time-language", "users": "users", "apps": "installed-apps", "startup": "startup-apps",
}

func settingsPage(spoken string) string {
	if id, ok := settingsPages[spoken]; ok {
		return id
	}
	return "home"
}

func focusWindow(ctx context.Context, v *voiceRun, m []string) (string, error) {
	target := m[2]
	state, err := v.client.StateContext(ctx)
	if err != nil {
		return "", err
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimPrefix(target, "workspace "), "desktop ")); err == nil {
		focused := ""
		for _, o := range state.Outputs {
			if o.Focused {
				focused = o.Name
			}
		}
		for _, space := range state.Workspaces {
			if (space.Index == n && (space.Output == focused || focused == "")) || space.Name == strconv.Itoa(n) {
				_, err := v.run(ctx, "workspace.focus", space.ID)
				return fmt.Sprintf("Workspace %d", n), err
			}
		}
		return "", fmt.Errorf("there is no workspace %d", n)
	}
	labels := make([]string, len(state.Windows))
	for i, w := range state.Windows {
		labels[i] = w.AppID + " " + w.Title
	}
	index := bestMatch(target, labels)
	if index < 0 {
		return openThing(ctx, v, []string{"", "open", target})
	}
	window := state.Windows[index]
	if _, err := v.run(ctx, "window.focus", window.ID); err != nil {
		return "", err
	}
	return "Switched to " + cleanLabel(window.Title), nil
}

func focusedWindowID(ctx context.Context, v *voiceRun) (string, error) {
	window, err := targetWindow(ctx, v.client, "")
	return window.ID, err
}

func onFocused(id, reply string, extra ...string) func(context.Context, *voiceRun, []string) (string, error) {
	return func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		window, err := focusedWindowID(ctx, v)
		if err != nil {
			return "", err
		}
		_, err = v.run(ctx, id, append([]string{window}, extra...)...)
		return reply, err
	}
}

func closeWindow(ctx context.Context, v *voiceRun, m []string) (string, error) {
	target := m[2]
	if target == "" || target == "window" || target == "this" || target == "this window" || target == "app" || target == "this app" {
		window, err := targetWindow(ctx, v.client, "")
		if err != nil {
			return "", err
		}
		_, err = v.run(ctx, "window.close", window.ID)
		return "Closed " + cleanLabel(window.Title), err
	}
	state, err := v.client.StateContext(ctx)
	if err != nil {
		return "", err
	}
	labels := make([]string, len(state.Windows))
	for i, w := range state.Windows {
		labels[i] = w.AppID + " " + w.Title
	}
	index := bestMatch(target, labels)
	if index < 0 {
		return "", fmt.Errorf("no open window matches %s", target)
	}
	_, err = v.run(ctx, "window.close", state.Windows[index].ID)
	return "Closed " + cleanLabel(state.Windows[index].Title), err
}

func clickLabel(ctx context.Context, v *voiceRun, m []string) (string, error) {
	snap, err := snapshotUI(ctx, v.client, "")
	if err != nil {
		return "", err
	}
	labels := make([]string, len(snap.Elements))
	for i, el := range snap.Elements {
		labels[i] = el.Name
	}
	index := bestMatch(m[1], labels)
	v.op = "ui.click"
	if index < 0 {
		ref, label := decideControl(ctx, m[1], snap)
		if ref == "" {
			return "", fmt.Errorf("nothing called %s here", m[1])
		}
		if _, err := actOnElement(ctx, "click", ref, ""); err != nil {
			return "", err
		}
		return "Clicked " + label, nil
	}
	if _, err := actOnElement(ctx, "click", snap.Elements[index].Ref, ""); err != nil {
		return "", err
	}
	return "Clicked " + snap.Elements[index].Name, nil
}

// spokenChord turns "control shift t" or "alt f four" into ctrl+shift+t.
func spokenChord(words string) string {
	replacer := strings.NewReplacer("control", "ctrl", "page up", "pageup", "page down", "pagedown", "back space", "backspace", "escape", "esc")
	parts := strings.Fields(replacer.Replace(words))
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == "f" {
			if _, err := strconv.Atoi(parts[i+1]); err == nil {
				parts[i] += parts[i+1]
				parts = slices.Delete(parts, i+1, i+2)
			}
		}
	}
	return strings.Join(parts, "+")
}

func pressSpoken(ctx context.Context, v *voiceRun, m []string) (string, error) {
	repeat := 1
	if m[3] != "" {
		repeat, _ = strconv.Atoi(m[3])
	}
	chord := spokenChord(m[1])
	v.op = "keyboard.key"
	if err := pressKey(ctx, chord, max(1, min(repeat, 50))); err != nil {
		return "", err
	}
	return "Pressed " + chord, nil
}

var voiceRules = []voiceRule{
	{pattern: regexp.MustCompile(`^(what can i say|help|voice commands|show commands)$`), run: say("Try: %s.", strings.Join(voiceExamples[:12], ", "))},
	{pattern: regexp.MustCompile(`^(cancel|never ?mind|nothing|that'?s all|that is all|thanks|thank you|i'?m done)$`), run: say("Okay"), ends: true},
	{pattern: regexp.MustCompile(`^(?:ask )?ryoni (.+)$`), free: true},
	{pattern: regexp.MustCompile(`^(?:show (?:numbers|labels|tags|hints|links)|hints|numbers|links)$`), run: showNumbers},
	{pattern: regexp.MustCompile(`^(?:show )?(?:mouse )?grid$`), run: showGrid},
	{pattern: regexp.MustCompile(`^(?:hide|close) (?:numbers|labels|tags|hints|links|(?:mouse )?grid)$`), run: hideVoiceMarks},
	// "press 5" stays a key press; "3 6 3" looks closer three times
	{pattern: regexp.MustCompile(`^(?:(double click|right click|middle click|click|tap|choose|pick) )?(?:number )?(\d+(?: \d+)*)$`), run: pickMark},
	{pattern: regexp.MustCompile(`^(double click|right click|middle click|click)(?: here| it| that)?$`), run: clickHere},
	{pattern: regexp.MustCompile(`^drag(?: from)? (?:number )?(\d+) to (?:number )?(\d+)$`), run: dragMarks},
	{pattern: regexp.MustCompile(`^mark(?: this| here| it)?$`), run: markGrid},
	{pattern: regexp.MustCompile(`^(?:drag|drop)(?: it| here)?$`), run: dropGrid},
	{pattern: regexp.MustCompile(`^(?:again|grid again)$`), run: gridAgain},
	// on the grid "close" hides it; elsewhere it closes the window
	{pattern: regexp.MustCompile(`^close$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		if _, _, ok := activeGrid(); ok {
			return hideVoiceMarks(ctx, v, m)
		}
		return closeWindow(ctx, v, []string{m[0], "close", ""})
	}},
	// easyspeak's head tracking words
	{pattern: regexp.MustCompile(`^(?:(?:start|begin|enable) (?:head )?tracking|(?:head tracking|track my head)(?: on)?)$`), run: headVoice("start")},
	{pattern: regexp.MustCompile(`^(?:(?:stop|end|close|quit|disable) (?:head )?track(?:ing)?|(?:head )?tracking off)$`), run: headVoice("stop")},
	{pattern: regexp.MustCompile(`^freeze$`), run: headVoice("freeze")},
	{pattern: regexp.MustCompile(`^(?:go|unfreeze|resume tracking)$`), run: headVoice("go")},
	{pattern: regexp.MustCompile(`^(?:re)?calibrate$`), run: headVoice("recalibrate")},
	{pattern: regexp.MustCompile(`^(?:go to sleep|stop listening|deactivate(?: yourself)?|goodbye|stop listening for (?:me|wake word))$`), run: setDictation("wake", false, "Asleep. Use the voice shortcut to wake me"), ends: true},
	// easyspeak's names for listening on after an answer without the wake word
	{pattern: regexp.MustCompile(`^require(?: the)? wake word$`), run: setDictation("followUp", false, "Commands now need the wake word or the shortcut")},
	{pattern: regexp.MustCompile(`^free listening$`), run: setDictation("followUp", true, "Listening on after each answer")},
	onOffRule(`(?:wi-?fi|wireless)`, "Wi-Fi", "network.wifi"),
	onOffRule(`bluetooth`, "Bluetooth", "network.bluetooth"),
	onOffRule(`(?:do not disturb|dnd)(?: mode)?`, "Do Not Disturb", "notifications.dnd"),
	onOffRule(`(?:airplane|aeroplane|flight) mode`, "Airplane mode", "network.wifi", "network.bluetooth"),
	{pattern: regexp.MustCompile(`^new tab$`), run: keys("ctrl+t", "New tab")},
	{pattern: regexp.MustCompile(`^close tab$`), run: keys("ctrl+w", "Closed the tab")},
	{pattern: regexp.MustCompile(`^(reopen|restore) tab$`), run: keys("ctrl+shift+t", "Reopened the tab")},
	{pattern: regexp.MustCompile(`^(?:next|switch) tab$`), run: keys("ctrl+tab", "Next tab")},
	{pattern: regexp.MustCompile(`^(?:previous|last) tab$`), run: keys("ctrl+shift+tab", "Previous tab")},
	{pattern: regexp.MustCompile(`^undo tab$`), run: keys("ctrl+shift+t", "Reopened the tab")},
	// browsers number their first eight tabs, and 9 is the last
	{pattern: regexp.MustCompile(`^(close |go to |switch to )?tab ([1-9])$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		if _, err := keys("ctrl+"+m[2], "")(ctx, v, m); err != nil || m[1] != "close " {
			return "Tab " + m[2], err
		}
		time.Sleep(150 * time.Millisecond)
		return keys("ctrl+w", "Closed tab "+m[2])(ctx, v, m)
	}},
	{pattern: regexp.MustCompile(`^find (next|previous)$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		if m[1] == "next" {
			return keys("f3", "Next match")(ctx, v, m)
		}
		return keys("shift+f3", "Previous match")(ctx, v, m)
	}},
	{pattern: regexp.MustCompile(`^(?:search|google)(?: (?:the web|online))?(?: for)? (.+)$`), free: true, run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		query := strings.TrimRight(m[1], " .!?")
		for _, lead := range []string{"the web for ", "online for ", "for "} {
			if strings.HasPrefix(strings.ToLower(query), lead) {
				query = query[len(lead):]
			}
		}
		if m := siteSuffix.FindStringSubmatch(query); m != nil {
			site := strings.ToLower(m[2])
			return openURL(v, siteSearch[site]+url.QueryEscape(m[1]), "Searching "+m[2]+" for "+m[1])
		}
		return openURL(v, "https://www.google.com/search?q="+url.QueryEscape(query), "Searching for "+query)
	}},
	{pattern: regexp.MustCompile(`^(?:go to|open|visit) (` + strings.Join(slices.Sorted(maps.Keys(bookmarks)), "|") + `)$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		// an installed app of that name wins, as "open spotify" should
		if apps, _ := desktopApps(); slices.ContainsFunc(apps, func(a desktopApp) bool { return strings.EqualFold(a.Name, m[1]) }) {
			return openThing(ctx, v, []string{m[0], "open", m[1]})
		}
		return openURL(v, bookmarks[m[1]], "Opening "+m[1])
	}},
	// "go to github.com" arrives as "go to github com"; other endings need "dot"
	{pattern: regexp.MustCompile(`^(?:go to|open|visit) ([a-z0-9-]+(?: dot [a-z0-9-]+)+|(?:[a-z0-9-]+ )+(?:com|org|net|dev|io|edu|gov))$`), run: func(_ context.Context, v *voiceRun, m []string) (string, error) {
		host := strings.ReplaceAll(strings.ReplaceAll(m[1], " dot ", "."), " ", ".")
		return openURL(v, "https://"+host, "Opening "+host)
	}},
	{pattern: regexp.MustCompile(`^(?:go to |scroll to )?(top|bottom)$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		if m[1] == "top" {
			return keys("ctrl+home", "Top")(ctx, v, m)
		}
		return keys("ctrl+end", "Bottom")(ctx, v, m)
	}},
	{pattern: regexp.MustCompile(`^(go back|back)$`), run: keys("alt+left", "Back")},
	{pattern: regexp.MustCompile(`^(go forward|forward)$`), run: keys("alt+right", "Forward")},
	// what was drawn goes on request, before its 20 s are up
	{pattern: regexp.MustCompile(`^(?:clear|erase|remove|delete|hide) (?:that|it|(?:the )?screen|(?:the |that |this |all )*(?:circles?|marks?|notes?|drawings?|annotations?|writing))$`), run: func(context.Context, *voiceRun, []string) (string, error) {
		return "Cleared", eraseNotes()
	}},
	{pattern: regexp.MustCompile(`^(?:write|put) (.+?) on (?:the )?screen$`), free: true, asSaid: true, run: writeOnScreen},
	{pattern: regexp.MustCompile(`^(?:type|write) (.+)$`), free: true, run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		v.op = "keyboard.type"
		return "Typed", typeText(ctx, m[1])
	}},
	{pattern: regexp.MustCompile(`^find (.+)$`), free: true, run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		if err := pressKey(ctx, "ctrl+f", 1); err != nil {
			return "", err
		}
		time.Sleep(150 * time.Millisecond)
		v.op = "keyboard.type"
		return "Finding " + m[1], typeText(ctx, m[1])
	}},
	{pattern: regexp.MustCompile(`^(?:workspace|desktop) (\d+)$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		return focusWindow(ctx, v, []string{m[0], "", "workspace " + m[1]})
	}},
	{pattern: regexp.MustCompile(`^(?:(?:show|tell) me )?where(?: is| are|s)? (?:the )?(.+?)(?: is| are)?$`), free: true, asSaid: true, run: showWhere},
	{pattern: regexp.MustCompile(`^(?:point (?:at|to)|circle|highlight) (?:the )?(.+)$`), free: true, asSaid: true, run: showWhere},
	{pattern: regexp.MustCompile(`^(open|launch|start|run|show) (.+)$`), free: true, run: openThing},
	{pattern: regexp.MustCompile(`^(switch to|go to|focus|bring up) (.+)$`), free: true, run: focusWindow},
	{pattern: regexp.MustCompile(`^(close|quit|exit)(?: (.+))?$`), free: true, run: closeWindow},
	{pattern: regexp.MustCompile(`^play (.+)$`), free: true, run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		if m[1] == "music" {
			return media("play", "Playing")(ctx, v, m)
		}
		_, err := v.run(ctx, "music.play", m[1])
		return "Playing " + m[1], err
	}},
	{pattern: regexp.MustCompile(`^(?:make it |go )?(full ?screen|maximi[sz]e)(?: this| window| this window)?$`), run: onFocused("window.fullscreen", "Full screen")},
	{pattern: regexp.MustCompile(`^float(?: this)?(?: window)?$`), run: onFocused("window.floating", "Floating", "on")},
	{pattern: regexp.MustCompile(`^tile(?: this)?(?: window)?$`), run: onFocused("window.floating", "Tiled", "off")},
	{pattern: regexp.MustCompile(`^(?:move|send)(?: this)?(?: window)? to (?:workspace|desktop) (\d+)$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		window, err := focusedWindowID(ctx, v)
		if err != nil {
			return "", err
		}
		state, err := v.client.StateContext(ctx)
		if err != nil {
			return "", err
		}
		n, _ := strconv.Atoi(m[1])
		for _, space := range state.Workspaces {
			if space.Index == n || space.Name == m[1] {
				_, err := v.run(ctx, "window.move", window, space.ID)
				return "Moved to workspace " + m[1], err
			}
		}
		return "", fmt.Errorf("there is no workspace %d", n)
	}},
	{pattern: regexp.MustCompile(`^(?:set )?volume(?: to)? (\d+)(?: percent)?$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		n, _ := strconv.Atoi(m[1])
		return setVolume(ctx, v, n)
	}},
	{pattern: regexp.MustCompile(`^(volume up|louder|turn it up|turn up|raise volume)$`), run: stepVolume(10)},
	{pattern: regexp.MustCompile(`^(volume down|quieter|softer|turn it down|turn down|lower volume)$`), run: stepVolume(-10)},
	{pattern: regexp.MustCompile(`^(max volume|full volume)$`), run: stepVolume(200)},
	// easyspeak's levels: near the top, and low without muting
	{pattern: regexp.MustCompile(`^very loud$`), run: func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		return setVolume(ctx, v, 85)
	}},
	{pattern: regexp.MustCompile(`^(very quiet|very silent|min volume|minimum volume)$`), run: func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		return setVolume(ctx, v, 15)
	}},
	{pattern: regexp.MustCompile(`^(mute|silence)(?: sound| audio| volume)?$`), run: func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		_, err := v.run(ctx, "audio.mute", "on")
		return "Muted", err
	}},
	{pattern: regexp.MustCompile(`^unmute(?: sound| audio| volume)?$`), run: func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		_, err := v.run(ctx, "audio.mute", "off")
		return "Sound on", err
	}},
	{pattern: regexp.MustCompile(`^(play|resume)(?: music)?$`), run: media("play", "Playing")},
	{pattern: regexp.MustCompile(`^(pause|stop)(?: music| song)?$`), run: media("pause", "Paused")},
	{pattern: regexp.MustCompile(`^(next|skip)(?: song| track)?$`), run: media("next", "Next song")},
	{pattern: regexp.MustCompile(`^previous(?: song| track)?$`), run: media("previous", "Previous song")},
	{pattern: regexp.MustCompile(`^(brightness up|brighter)$`), run: func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		_, err := v.run(ctx, "brightness.step", "up")
		return "Brighter", err
	}},
	{pattern: regexp.MustCompile(`^(brightness down|dimmer|darker)$`), run: func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		_, err := v.run(ctx, "brightness.step", "down")
		return "Dimmer", err
	}},
	{pattern: regexp.MustCompile(`^lock(?: screen| computer)?$`), run: func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		_, err := v.run(ctx, "session.lock")
		return "Locked", err
	}},
	{pattern: regexp.MustCompile(`^(?:next|new|change)(?: the)? wallpaper$`), run: func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		_, err := v.run(ctx, "wallpaper.next")
		return "New wallpaper", err
	}},
	{pattern: regexp.MustCompile(`^(power saver|balanced|performance)(?: mode)?$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		_, err := v.run(ctx, "power.profile", strings.ReplaceAll(m[1], " ", "-"))
		return strings.ToUpper(m[1][:1]) + m[1][1:], err
	}},
	{pattern: regexp.MustCompile(`^scroll (up|down|left|right)(?: (\d+))?$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		n := 5
		if m[2] != "" {
			n, _ = strconv.Atoi(m[2])
		}
		if m[1] == "up" || m[1] == "left" {
			n = -n
		}
		axis := uint32(axisVertical)
		if m[1] == "left" || m[1] == "right" {
			axis = axisHorizontal
		}
		v.op = "pointer.scroll"
		// on the grid it scrolls at the grid's middle
		if marks, area, ok := activeGrid(); ok {
			session, err := pointerOnOutput(ctx, v.client, marks.Output)
			if err != nil {
				return "", err
			}
			defer session.close()
			x, y := middle(area)
			dx, dy := 0, n
			if axis == axisHorizontal {
				dx, dy = n, 0
			}
			return "Scrolled " + m[1], session.scroll(x, y, dx, dy)
		}
		return "Scrolled " + m[1], wheel(axis, n)
	}},
	{pattern: regexp.MustCompile(`^page (up|down)$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		return keys("page"+m[1], "Page "+m[1])(ctx, v, m)
	}},
	{pattern: regexp.MustCompile(`^copy(?: that| this)?$`), run: keys("ctrl+c", "Copied")},
	{pattern: regexp.MustCompile(`^paste(?: that| it)?$`), run: keys("ctrl+v", "Pasted")},
	{pattern: regexp.MustCompile(`^cut(?: that| this)?$`), run: keys("ctrl+x", "Cut")},
	{pattern: regexp.MustCompile(`^(undo|undo that|scratch that)$`), run: keys("ctrl+z", "Undone")},
	{pattern: regexp.MustCompile(`^redo$`), run: keys("ctrl+shift+z", "Redone")},
	{pattern: regexp.MustCompile(`^select all$`), run: keys("ctrl+a", "Selected all")},
	{pattern: regexp.MustCompile(`^save(?: this| file)?$`), run: keys("ctrl+s", "Saved")},
	{pattern: regexp.MustCompile(`^(reload|refresh)(?: page)?$`), run: keys("f5", "Reloaded")},
	{pattern: regexp.MustCompile(`^(?:new line|enter)$`), run: keys("enter", "New line")},
	{pattern: regexp.MustCompile(`^new paragraph$`), run: func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		v.op = "keyboard.key"
		return "New paragraph", pressKey(ctx, "enter", 2)
	}},
	// on the grid "left 5" nudges it; elsewhere arrows are keys
	{pattern: regexp.MustCompile(`^(?:nudge )?(up|down|left|right)(?: (\d+))?(?: times)?$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		n := 1
		if m[2] != "" {
			n, _ = strconv.Atoi(m[2])
		}
		if _, _, ok := activeGrid(); ok || strings.HasPrefix(m[0], "nudge") {
			return nudgeGrid(m[1], max(1, min(n, 50)))
		}
		return pressSpoken(ctx, v, []string{m[0], m[1], "", strconv.Itoa(n)})
	}},
	// "press down 5" moves five times; "press f 5" stays the F5 key
	{pattern: regexp.MustCompile(`^(?:press )?(up|down|left|right|tab|back ?space|delete|enter|escape|page up|page down)(?: (\d+))?(?: times)?$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		return pressSpoken(ctx, v, []string{m[0], m[1], "", m[2]})
	}},
	{pattern: regexp.MustCompile(`^press (.+?)(?: (\d+) times| (twice))?$`), run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		times := m[2]
		if m[3] != "" {
			times = "2"
		}
		return pressSpoken(ctx, v, []string{m[0], m[1], "", times})
	}},
	{pattern: regexp.MustCompile(`^(?:click|press|tap|select) (.+)$`), free: true, run: clickLabel},
}

// onOffRule hears "bluetooth off", "turn off bluetooth" and "turn bluetooth
// off". Airplane mode turns its radios the other way.
func onOffRule(name, label string, ops ...string) voiceRule {
	pattern := regexp.MustCompile(`^(?:turn |switch )?(?:(on|off) )?` + name + `(?: (on|off))?$`)
	return voiceRule{pattern: pattern, run: func(ctx context.Context, v *voiceRun, m []string) (string, error) {
		state := m[1] + m[2]
		if state != "on" && state != "off" {
			return "", fmt.Errorf("say %s on or %s off", strings.ToLower(label), strings.ToLower(label))
		}
		radio := state
		if label == "Airplane mode" {
			radio = map[string]string{"on": "off", "off": "on"}[state]
		}
		for _, op := range ops {
			if _, err := v.run(ctx, op, radio); err != nil {
				return "", err
			}
		}
		return label + " " + state, nil
	}}
}

// handleVoice runs what was heard and says what happened. Ryoni gets the
// words, as heard, when no rule fits.
func handleVoice(ctx context.Context, heard string, askRyoni bool) voiceResult {
	result := voiceResult{Heard: strings.TrimSpace(heard)}
	if normalizeSpeech(heard, false) == "" {
		result.Reply = "I didn't hear anything."
		return result
	}
	if babble(heard) {
		result.Reply = "I didn't catch that."
		return result
	}
	ownerSpeaking = true
	defer func() { ownerSpeaking = false }()
	live := taskLive()
	if live {
		if reply, handled, err := taskVoice(ctx, heard); handled {
			result.Operation = "ryoni.computer-control"
			result.OK, result.Reply = err == nil, reply
			if err != nil {
				result.Reply = sentence(err.Error())
			}
			return result
		}
	}
	run := &voiceRun{client: wm.Open()}
	if steps := voiceSteps(heard); steps != nil {
		return runVoiceSteps(ctx, run, result, steps)
	}
	rule, m, ok := findVoiceRule(heard)
	if ok && rule.run == nil {
		// while a task works, what the owner tells Ryoni steers it
		if live {
			return computerAnswer(ctx, result, m[1])
		}
		return ryoniAnswer(ctx, result, m[1])
	}
	if ok && askRyoni && voiceTask(heard, rule) {
		return computerAnswer(ctx, result, result.Heard)
	}
	if !ok {
		// a paraphrase may still mean a known command
		if phrase := decideCommand(ctx, result.Heard); phrase != "" {
			rule, m, ok = findVoiceRule(phrase)
			ok = ok && rule.run != nil
		}
	}
	if ok {
		reply, err := rule.run(ctx, run, m)
		result.Operation = run.op
		if err != nil {
			result.Reply = sentence(err.Error())
			return result
		}
		result.OK, result.Reply, result.Done = true, reply, rule.ends
		return result
	}
	// "hold on" or "keep going" with no job running must not start one
	if !live && taskWord(heard) {
		result.Reply = "I'm not working on anything right now."
		return result
	}
	if askRyoni {
		return computerAnswer(ctx, result, result.Heard)
	}
	result.Reply = "I didn't catch a command. Say \"what can I say\" for ideas."
	return result
}

// voiceJoin splits a sentence into the commands it chains
var voiceJoin = regexp.MustCompile(`(?i)\s*(?:,\s*)?\b(?:and then|and|then)\b\s*`)

// voiceSteps splits "open firefox and search for ryoku on youtube" into the
// commands it is made of, when every part is one; nil when it is not.
func voiceSteps(heard string) []string {
	parts := voiceJoin.Split(strings.TrimSpace(heard), -1)
	if len(parts) < 2 || keepsAnd(heard) {
		return nil
	}
	for i, part := range parts {
		// a step that names a thing keeps the rest: "save and close" is a name
		if i > 0 && keepsAnd(part) {
			parts = append(parts[:i], strings.Join(parts[i:], " and "))
			break
		}
	}
	for _, part := range parts {
		// a part long enough to be a job of its own makes the whole a job
		if rule, _, ok := findVoiceRule(part); !ok || rule.run == nil || longAsk(part, rule) {
			return nil
		}
	}
	return parts
}

// voiceTask is a job for the agent that a rule would otherwise take whole:
// a chained sentence read as an app, window or button name, or a long ask
// that starts like a command ("find the GitHub pages of ... and tell me ...",
// which typed itself into the find bar). "type" is always dictation.
func voiceTask(heard string, rule voiceRule) bool {
	return longAsk(heard, rule) || (rule.free && voiceJoin.MatchString(heard) && (!keepsAnd(heard) || len(strings.Fields(heard)) >= 8) && !dictation(heard))
}

// longAsk: more words than one command takes, whatever joins them
func longAsk(heard string, rule voiceRule) bool {
	n := len(strings.Fields(normalizeSpeech(heard, false)))
	if !rule.free || dictation(heard) {
		return false
	}
	if keepsAnd(heard) {
		return n >= 12
	}
	return n >= 8
}

func dictation(heard string) bool {
	words := strings.Fields(normalizeSpeech(heard, false))
	return len(words) == 0 || words[0] == "type"
}

// keepsAnd: text, a song or a button name may hold "and" ("Save and Close")
func keepsAnd(heard string) bool {
	if rule, _, ok := matchVoiceRule(heard, normalizeSpeech(heard, true), normalizeSpeech(heard, false)); ok && rule.asSaid {
		return true
	}
	lead := strings.Fields(normalizeSpeech(heard, false))
	return len(lead) > 0 && (slices.Contains(textLeads, lead[0]) ||
		slices.Contains([]string{"play", "click", "press", "tap", "select"}, lead[0]))
}

// runVoiceSteps runs chained commands in order and stops at the first that fails.
func runVoiceSteps(ctx context.Context, v *voiceRun, result voiceResult, steps []string) voiceResult {
	var replies []string
	for i, step := range steps {
		rule, m, _ := findVoiceRule(step)
		reply, err := rule.run(ctx, v, m)
		result.Operation = v.op
		if err != nil {
			result.Reply = strings.Join(append(replies, sentence(err.Error())), " ")
			return result
		}
		replies = append(replies, sentence(reply))
		// ponytail: a fixed wait for an opened app's window; watch for it if steps race it
		if v.op == "app.launch" && i < len(steps)-1 {
			time.Sleep(1500 * time.Millisecond)
		}
	}
	result.OK, result.Reply = true, strings.Join(replies, " ")
	return result
}

// babble is a speech model looping over noise: a phrase of up to three words
// said four times running ("brownie brown, brownie brown, ...").
func babble(heard string) bool {
	words := strings.Fields(normalizeSpeech(heard, false))
	for n := 1; n <= 3; n++ {
		for i := 0; i+4*n <= len(words); i++ {
			runs := 1
			for at := i + n; at+n <= len(words) && slices.Equal(words[at:at+n], words[i:i+n]); at += n {
				runs++
			}
			if runs >= 4 {
				return true
			}
		}
	}
	return false
}

// errVoiceFindOff is what voice says to a find while Off is chosen.
var errVoiceFindOff = errors.New("Finding things on the screen is off for voice. To use it, choose Ryoku Ember or TypeSafe Jev instead of Off in Ryoku Settings › Voice and agents")

// showWhere circles what the owner asked about, as Skydive points: Jev
// finds it in a fresh screenshot and the overlay draws round it, with no
// agent in between. With Off chosen it does not even take the picture.
func showWhere(ctx context.Context, v *voiceRun, m []string) (string, error) {
	if voiceOff() {
		return "", errVoiceFindOff
	}
	v.op = "ui.locate"
	out, err := locateOnScreen(ctx, []string{m[len(m)-1]})
	if err != nil {
		return "", err
	}
	var spot screenSpot
	if err := json.Unmarshal([]byte(out), &spot); err != nil {
		return "", err
	}
	b := spot.Box
	_, err = annotate(ctx, []string{"circle", strconv.Itoa(b[0]), strconv.Itoa(b[1]), strconv.Itoa(b[2] - b[0]), strconv.Itoa(b[3] - b[1]), ""})
	return "Here", err
}

// writeOnScreen puts the owner's words in a note near the top of the
// focused display, over every app, without typing them anywhere.
func writeOnScreen(ctx context.Context, v *voiceRun, m []string) (string, error) {
	v.op = "screen.annotate"
	shot, err := screenshot(ctx, wm.Open(), "", defaultMaxEdge)
	if err != nil {
		return "", err
	}
	x, y := shot.ImageWidth/2-200, shot.ImageHeight/8
	_, err = annotate(ctx, []string{"note", strconv.Itoa(x), strconv.Itoa(y), "400", "0", m[len(m)-1]})
	return "Written on the screen", err
}

func (v *voiceRun) launched(id string) {
	if isBrowser(id) {
		v.browser = id
	}
}

// findVoiceRule picks the first rule the words fit and its captures.
func findVoiceRule(heard string) (voiceRule, []string, bool) {
	words, plain := normalizeSpeech(heard, true), normalizeSpeech(heard, false)
	if rule, m, ok := matchVoiceRule(heard, words, plain); ok {
		return rule, m, ok
	}
	// then as a command in German, French, Spanish or Italian
	words, plain = normalizeSpeech(fromForeign(words), true), fromForeign(plain)
	return matchVoiceRule(heard, words, plain)
}

func matchVoiceRule(heard, words, plain string) (voiceRule, []string, bool) {
	for _, rule := range voiceRules {
		m := rule.pattern.FindStringSubmatch(words)
		if m == nil {
			continue
		}
		if rule.free {
			if named := rule.pattern.FindStringSubmatch(plain); named != nil {
				m = named
			}
			// dictated text keeps its own case, punctuation and small words
			if said := spokenAfter(heard, m); said != "" && !rule.asSaid {
				m[len(m)-1] = said
			}
			if last := m[len(m)-1]; rule.asSaid {
				if at := strings.Index(strings.ToLower(heard), strings.ToLower(last)); at >= 0 {
					m[len(m)-1] = heard[at : at+len(last)]
				}
			}
		}
		return rule, m, true
	}
	return voiceRule{}, nil, false
}

// textLeads start commands whose rest is text, not a name, so "and" in it is
// part of what was said
var textLeads = []string{"type", "write", "find", "ryoni", "ask", "search", "google"}

// spokenAfter returns the words as heard after the command's lead word, for
// type, write, find and ryoni, which pass the rest on unchanged.
func spokenAfter(heard string, m []string) string {
	lead := strings.Fields(m[0])
	if len(lead) == 0 || !slices.Contains(textLeads, lead[0]) {
		return ""
	}
	if lead[0] == "ask" && len(lead) > 1 {
		lead = lead[1:]
	}
	lower := strings.ToLower(heard)
	at := strings.Index(lower, lead[0])
	if at < 0 {
		return ""
	}
	return strings.TrimLeft(heard[at+len(lead[0]):], " ,.:;!?")
}

// easyspeak's built-in bookmarks
var bookmarks = map[string]string{
	"youtube": "https://www.youtube.com", "google": "https://www.google.com", "gmail": "https://mail.google.com",
	"github": "https://github.com", "reddit": "https://www.reddit.com", "twitter": "https://x.com",
	"facebook": "https://www.facebook.com", "amazon": "https://www.amazon.com", "netflix": "https://www.netflix.com",
	"duckduckgo": "https://duckduckgo.com",
}

func setDictation(key string, on bool, reply string) func(context.Context, *voiceRun, []string) (string, error) {
	return func(ctx context.Context, v *voiceRun, _ []string) (string, error) {
		v.op = "dictation." + key
		body := fmt.Sprintf(`{%q:%t}`, key, on)
		if out, err := exec.CommandContext(ctx, "ryoku-hub", "dictation", "set", body).CombinedOutput(); err != nil {
			return "", fmt.Errorf("the voice settings did not change: %s", strings.TrimSpace(string(out)))
		}
		return reply, nil
	}
}

func openURL(v *voiceRun, address, reply string) (string, error) {
	v.op = "web.open"
	if v.browser != "" {
		return reply, exec.Command("gtk-launch", v.browser, address).Start()
	}
	return reply, exec.Command("xdg-open", address).Start()
}

// "search for ryoku on youtube" searches the site itself
var siteSearch = map[string]string{
	"youtube": "https://www.youtube.com/results?search_query=", "github": "https://github.com/search?q=",
	"wikipedia": "https://en.wikipedia.org/w/index.php?search=", "reddit": "https://www.reddit.com/search/?q=",
	"amazon": "https://www.amazon.com/s?k=", "x": "https://x.com/search?q=", "twitter": "https://x.com/search?q=",
}

var siteSuffix = regexp.MustCompile(`(?i)^(.+?) (?:on|in) (youtube|github|wikipedia|reddit|amazon|x|twitter)$`)

// ponytail: known browser desktop IDs; read each entry's MimeType when one is missed
var browserIDs = []string{"firefox", "zen", "chrom", "brave", "vivaldi", "librewolf", "floorp", "edge",
	"opera", "epiphany", "falkon", "qutebrowser", "waterfox", "mullvad"}

func isBrowser(id string) bool {
	id = strings.ToLower(id)
	return slices.ContainsFunc(browserIDs, func(b string) bool { return strings.Contains(id, b) })
}

func sentence(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return text
	}
	text = strings.ToUpper(text[:1]) + text[1:]
	if !strings.HasSuffix(text, ".") {
		text += "."
	}
	return text
}

// ryoniAnswer hands the request to Ryoni's Controller and waits for its reply.
// ryoniCall runs one request through Ryoni's engine; tests swap it.
var ryoniCall = func(ctx context.Context, body any) (map[string]any, error) {
	engine, err := exec.LookPath("ryoku-ryoni-engine")
	if err != nil {
		return nil, errNoRyoni
	}
	payload, _ := json.Marshal(body)
	cmd := exec.CommandContext(ctx, engine, "rpc")
	cmd.Stdin = strings.NewReader(string(payload))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if said := strings.TrimSpace(stderr.String()); said != "" {
			return nil, errors.New(said)
		}
		return nil, err
	}
	reply := map[string]any{}
	return reply, json.Unmarshal(out, &reply)
}

var (
	errNoRyoni = errors.New("no Ryoni")
	ryoniPoll  = 1200 * time.Millisecond
)

// computerAnswer hands a task to the computer-use agent in Ryoni's engine,
// which looks, clicks, types and scrolls until it is done. A Ryoni without
// that agent gets the request as a question, as before.
func computerAnswer(ctx context.Context, result voiceResult, request string) voiceResult {
	done, err := ryoniCall(ctx, map[string]any{"op": "computer-task", "text": request, "wait": 10000})
	if err != nil && (strings.Contains(err.Error(), "Unknown Ryoni operation") || errors.Is(err, errNoRyoni)) {
		return ryoniAnswer(ctx, result, request)
	}
	result.Operation = "ryoni.computer"
	if err != nil {
		result.Reply = sentence(err.Error())
		return result
	}
	task, _ := done["computerTask"].(map[string]any)
	// the task carries on in the background and shows its progress itself
	if state, _ := task["state"].(string); state == "working" || state == "paused" {
		result.OK, result.Reply = true, "On it."
		if steered, _ := task["steered"].(bool); steered {
			result.Reply = "Got it."
		}
		return result
	}
	reply, _ := task["reply"].(string)
	result.OK, result.Reply = reply != "", strings.TrimSpace(cmp.Or(reply, "Ryoni finished without saying what it did."))
	return result
}

func ryoniAnswer(ctx context.Context, result voiceResult, request string) voiceResult {
	result.Operation = "ryoni.ask"
	started, err := ryoniCall(ctx, map[string]string{"op": "voice-ask", "text": request})
	older := err != nil && strings.Contains(err.Error(), "Unknown Ryoni operation")
	if older {
		started, err = ryoniSend(ctx, request)
	}
	if errors.Is(err, errNoRyoni) {
		// Ryoku apps offers Ryoni through pacman alone
		advice := "Install Ryoni from Ryoku Settings › Ryoku apps to ask anything."
		switch manager, _ := host.Default().PackageManager(); manager {
		case host.DNF:
			advice = "Ryoni is not available for Fedora yet."
		case host.XBPS:
			advice = "Ryoni is not available for Void Linux yet."
		}
		result.Reply = "I didn't catch a command. " + advice
		return result
	}
	if err != nil {
		result.Reply = sentence(err.Error())
		return result
	}
	thread, _ := started["threadId"].(string)
	message, _ := started["messageId"].(string)
	result.Thread = thread
	if started["botTurnBusy"] != nil || message == "" {
		result.Reply = "Ryoni is still answering your last request."
		return result
	}
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		time.Sleep(ryoniPoll)
		answer := map[string]any{}
		if older {
			answer = ryoniOldReply(ctx, thread, message)
		} else if state, err := ryoniCall(ctx, map[string]string{"op": "voice-reply", "threadId": thread, "messageId": message}); err == nil {
			answer, _ = state["voiceReply"].(map[string]any)
		}
		if done, _ := answer["done"].(bool); !done {
			continue
		}
		text, _ := answer["text"].(string)
		failed, _ := answer["failed"].(bool)
		result.OK = !failed
		result.Reply = strings.TrimSpace(text)
		if older {
			result.Reply = shortAnswer(result.Reply)
		}
		if result.Reply == "" {
			result.Reply = "Ryoni finished. The answer is in Ryoni."
		}
		return result
	}
	result.Reply = "Ryoni is still working. The answer will be in Ryoni."
	return result
}

// ryoniSend asks a Ryoni without voice-ask (0.1.12 and older) the way its
// own window does: it adds a Voice conversation with a revision-checked
// update, then sends to it.
func ryoniSend(ctx context.Context, request string) (map[string]any, error) {
	for range 3 {
		snap, err := ryoniCall(ctx, map[string]string{"op": "get"})
		if err != nil {
			return nil, err
		}
		workspace, _ := snap["workspace"].(map[string]any)
		bot, thread := voiceConversation(workspace)
		if bot == "" {
			return nil, errors.New("add a bot in Ryoni to ask it by voice")
		}
		if thread == "" {
			thread = "voice-" + strconv.FormatInt(time.Now().UnixMilli(), 36)
			threads, _ := workspace["threads"].([]any)
			workspace["threads"] = append(threads, map[string]any{"id": thread, "botId": bot, "title": "Voice requests",
				"messages": []any{}, "draft": "", "files": []any{}})
			saved, err := ryoniCall(ctx, map[string]any{"op": "update", "revision": snap["revision"], "workspace": workspace})
			if err != nil {
				return nil, err
			}
			if conflict, _ := saved["conflict"].(bool); conflict {
				continue
			}
		}
		return ryoniCall(ctx, map[string]string{"op": "send", "botId": bot, "threadId": thread, "text": request})
	}
	return nil, errors.New("Ryoni kept changing; try again")
}

// voiceConversation picks the bot the owner last chose, as voice-ask does,
// and its Voice conversation if it has one.
func voiceConversation(workspace map[string]any) (bot, thread string) {
	bots, _ := workspace["bots"].([]any)
	usable := func(id string) bool {
		for _, raw := range bots {
			b, _ := raw.(map[string]any)
			if paused, _ := b["paused"].(bool); b["id"] == id && id != "doctor" && !paused {
				return true
			}
		}
		return false
	}
	selected, _ := workspace["selectedBot"].(string)
	for _, id := range []string{selected, "controller"} {
		if usable(id) {
			bot = id
			break
		}
	}
	for _, raw := range bots {
		b, _ := raw.(map[string]any)
		if id, _ := b["id"].(string); bot == "" && usable(id) {
			bot = id
		}
	}
	threads, _ := workspace["threads"].([]any)
	for _, raw := range threads {
		t, _ := raw.(map[string]any)
		if t["botId"] == bot && t["title"] == "Voice requests" {
			thread, _ = t["id"].(string)
		}
	}
	return bot, thread
}

// ryoniOldReply reads the answer from the conversation itself.
func ryoniOldReply(ctx context.Context, thread, message string) map[string]any {
	snap, err := ryoniCall(ctx, map[string]string{"op": "get"})
	if err != nil {
		return nil
	}
	workspace, _ := snap["workspace"].(map[string]any)
	threads, _ := workspace["threads"].([]any)
	for _, raw := range threads {
		t, _ := raw.(map[string]any)
		messages, _ := t["messages"].([]any)
		for _, m := range messages {
			if m, _ := m.(map[string]any); t["id"] == thread && m["id"] == message {
				return map[string]any{"done": true, "text": m["text"], "failed": m["failed"] == true}
			}
		}
	}
	active, _ := snap["active"].([]any)
	if slices.Contains(active, any(thread)) {
		return map[string]any{"done": false}
	}
	return map[string]any{"done": true, "failed": true, "text": "Ryoni stopped before it answered."}
}

// shortAnswer keeps an answer card-sized. Ryoni before voice-ask was not told
// to answer briefly; the whole answer stays in Ryoni.
func shortAnswer(text string) string {
	first, rest, _ := strings.Cut(strings.TrimSpace(text), "\n\n")
	first = strings.NewReplacer("**", "", "__", "", "`", "", "## ", "", "# ", "").Replace(strings.TrimSpace(first))
	if len(first) > 280 {
		cut := strings.LastIndexAny(first[:280], ".!?")
		if cut < 80 {
			cut = strings.LastIndex(first[:280], " ")
		}
		first, rest = strings.ToValidUTF8(first[:cut+1], ""), "more"
	}
	if rest != "" {
		first += " The rest is in Ryoni."
	}
	return first
}

func voiceAsksRyoni() bool {
	home := os.Getenv("XDG_CONFIG_HOME")
	if home == "" {
		user, _ := os.UserHomeDir()
		home = filepath.Join(user, ".config")
	}
	file, err := os.Open(filepath.Join(home, "ryoku", "dictation.conf"))
	if err != nil {
		return true
	}
	defer file.Close()
	ask := true
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), "=")
		if ok && strings.TrimSpace(key) == "ask_ryoni" {
			ask = strings.TrimSpace(value) != "false"
		}
	}
	return ask
}

func runVoice(args []string, out io.Writer) error {
	asJSON := len(args) > 0 && args[0] == "--json"
	if asJSON {
		args = args[1:]
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		_, err := fmt.Fprintf(out, "Usage: ryoku agent voice [--json] <words>\nTry: %s\n", strings.Join(voiceExamples, "; "))
		return err
	}
	heard := strings.Join(args, " ")
	if len(heard) > 2000 {
		return errors.New("that is too long for a voice command")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	result := handleVoice(ctx, heard, voiceAsksRyoni())
	if asJSON {
		encoder := json.NewEncoder(out)
		encoder.SetEscapeHTML(false)
		return encoder.Encode(result)
	}
	_, err := fmt.Fprintln(out, result.Reply)
	return err
}

// readTask is Ryoni's computer task, from the file its engine keeps current.
func readTask() (task struct{ State, Question string }) {
	if dir, err := agentRuntime(); err == nil {
		if body, err := os.ReadFile(filepath.Join(dir, "task.json")); err == nil {
			_ = json.Unmarshal(body, &task)
		}
	}
	return task
}

func taskLive() bool {
	state := readTask().State
	return state == "working" || state == "paused"
}

// taskQuestion is the yes or no question Ryoni's task waits on, if any.
func taskQuestion() string {
	if task := readTask(); task.State == "paused" {
		return cleanLabel(task.Question)
	}
	return ""
}

// While a task is live these words control it instead of the music or
// the conversation.
var taskWords = []struct {
	pattern *regexp.Regexp
	action  string
	reply   string
}{
	{regexp.MustCompile(`^(?:(?:stop|pause|wait|hold on|please)(?: (?:it|that|this|now|right now|there))*(?: (?:please|now))?(?: |$))+$`), "pause", "Paused."},
	{regexp.MustCompile(`^(?:cancel(?: (?:it|that|this|the task))?|never ?mind|forget it|stop (?:the )?task)$`), "cancel", "Cancelled."},
	{regexp.MustCompile(`^(?:continue|resume|keep going|go on|carry on)$`), "resume", "Carrying on."},
	{regexp.MustCompile(`^(?:yes|yeah|yep|yes please|go ahead|do it|yes do it|yes go ahead)$`), "yes", "Doing it."},
	{regexp.MustCompile(`^(?:no|nope|no thanks|don'?t|do not|don'?t do it|no don'?t)$`), "no", "I won't."},
}

func taskWord(heard string) bool {
	words := normalizeSpeech(heard, true)
	return slices.ContainsFunc(taskWords, func(w struct {
		pattern *regexp.Regexp
		action  string
		reply   string
	}) bool {
		return w.pattern.MatchString(words)
	})
}

// taskVoice runs a control word on the live task. A Ryoni without the op
// leaves the words to the usual rules.
func taskVoice(ctx context.Context, heard string) (string, bool, error) {
	words := normalizeSpeech(heard, true)
	question := taskQuestion()
	for _, w := range taskWords {
		if !w.pattern.MatchString(words) {
			continue
		}
		// a yes answers a question and nothing else; carrying on is not a yes
		if answer := w.action == "yes" || w.action == "no"; answer && question == "" {
			return "", false, nil
		} else if !answer && w.action == "resume" && question != "" {
			return "Yes or no first. " + question, true, nil
		}
		if w.action == "pause" {
			_ = stopComputerUse() // what is being typed or clicked ends now too
		}
		body := map[string]string{"op": "computer-control", "action": w.action}
		if w.action == "yes" || w.action == "no" {
			body["question"] = readTask().Question
		}
		_, err := ryoniCall(ctx, body)
		if err != nil && oldOrNoRyoni(err) {
			return "", false, nil
		}
		return w.reply, true, err
	}
	return "", false, nil
}
