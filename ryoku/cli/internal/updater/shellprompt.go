package updater

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// shellprompt.go asks the running desktop for a yes/no before `ryoku update`
// moves a checkout that carries local edits. The shell daemon owns the card and
// the answer (`prompt.confirm`), so the CLI only sends one request and reads one
// reply line on the control socket the daemon already serves. Any failure here
// is an abstention, never an error: an old daemon, a stopped shell or a machine
// with no display falls through to the terminal question.
//
// The request is bound to the person, not to the terminal, so the card appears
// on the focused monitor even when the update runs from a keybind or the Hub.

// shellPromptGrace covers the daemon pushing the card, the answer travelling
// back and the occasional slow session bus around consentTimeout.
const shellPromptGrace = 15 * time.Second

// dialShellPrompt is a var so a test can answer over a socket it owns.
var dialShellPrompt = func() (net.Conn, error) {
	path := filepath.Join(runtimeDir(), "ryoku-shell.sock")
	if !accountEndpoint(path, os.ModeSocket) {
		return nil, fmt.Errorf("no account-owned desktop socket")
	}
	return net.DialTimeout("unix", path, 2*time.Second)
}

type shellPromptRequest struct {
	Eyebrow   string   `json:"eyebrow,omitempty"`
	Title     string   `json:"title"`
	Detail    string   `json:"detail,omitempty"`
	Items     []string `json:"items,omitempty"`
	Icon      string   `json:"icon,omitempty"`
	Positive  string   `json:"positive"`
	Negative  string   `json:"negative"`
	TimeoutMs int      `json:"timeoutMs,omitempty"`
}

// askShellPrompt shows the confirmation card and returns "positive" or
// "negative". ok is false when no desktop answered, so the caller can ask in
// the terminal instead.
func askShellPrompt(title, detail, positive, negative string) (string, bool) {
	return askShellPromptList(title, detail, nil, positive, negative)
}

// askShellPromptList carries a scrollable list with the question. An older
// daemon does not know prompt.confirmItems, so the caller falls back to a
// surface that can show every item instead of a card missing the list.
func askShellPromptList(title, detail string, items []string, positive, negative string) (string, bool) {
	// Without a display there is no shell to draw a card; skip the round trip
	// entirely so an SSH session does not wait on a socket it cannot use.
	// A shared runtime directory cannot establish who answers the socket.
	if os.Getenv("WAYLAND_DISPLAY") == "" || !consentRuntimeOK() {
		return "", false
	}
	conn, err := dialShellPrompt()
	if err != nil {
		return "", false
	}
	defer conn.Close()

	req := shellPromptRequest{
		Eyebrow:   "Update",
		Title:     title,
		Detail:    detail,
		Items:     items,
		Icon:      "system_update",
		Positive:  positive,
		Negative:  negative,
		TimeoutMs: int(consentTimeout / time.Millisecond),
	}
	b, err := json.Marshal(req)
	if err != nil {
		return "", false
	}
	_ = conn.SetDeadline(time.Now().Add(consentTimeout + shellPromptGrace))
	call := "prompt.confirm"
	if len(items) > 0 {
		call = "prompt.confirmItems"
	}
	if _, err := fmt.Fprintf(conn, "call %s %s\n", call, b); err != nil {
		return "", false
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return "", false
	}
	var reply struct {
		OK     bool   `json:"ok"`
		Error  string `json:"error"`
		Result struct {
			Choice string `json:"choice"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(line)), &reply) != nil || !reply.OK {
		return "", false
	}
	choice := reply.Result.Choice
	if choice != "positive" && choice != "negative" {
		return "", false
	}
	return choice, true
}
