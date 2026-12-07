package browser

import (
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"ryoku/oni/wire"
)

// Verbs an agent may run. Each builds a fixed agent-browser command line
// or a fixed Obscura tool call; there is no way to pass either engine a
// command, an option or a script of the agent's own.
const (
	VerbOpen       = "open"
	VerbSnapshot   = "snapshot"
	VerbClick      = "click"
	VerbFill       = "fill"
	VerbType       = "type"
	VerbPress      = "press"
	VerbSelect     = "select"
	VerbCheck      = "check"
	VerbUncheck    = "uncheck"
	VerbScroll     = "scroll"
	VerbWait       = "wait"
	VerbTabList    = "tab list"
	VerbTabNew     = "tab new"
	VerbTabSwitch  = "tab switch"
	VerbTabClose   = "tab close"
	VerbScreenshot = "screenshot"
	VerbGetText    = "get text"
	VerbGetURL     = "get url"
	VerbGetTitle   = "get title"
)

// Limits on what an agent sends.
const (
	maxText     = 16 << 10
	maxURL      = 4096
	maxPattern  = 1024
	maxSelector = 512
	maxValues   = 16
	maxValue    = 1024
	maxDepth    = 50
	maxScroll   = 100000
	// waitTimeout is how long a wait may last, in milliseconds.
	waitTimeout = 20000
)

// Load states a wait accepts.
var loadStates = map[string]bool{"load": true, "domcontentloaded": true, "networkidle": true}

// Command is one typed browser verb and its operands.
type Command struct {
	Verb string
	// Ref is an element ref from a snapshot, "@e" and a number.
	Ref string
	// Text is typed or filled text, or the text a wait looks for.
	Text string
	// URL is a page address for open and tab new, or a URL pattern for wait.
	URL string
	// Key is a key or chord for press, such as Enter or Control+a.
	Key string
	// Values are the options select picks, by value or visible label.
	Values []string
	// Direction (up, down, left, right) and Amount in pixels for scroll.
	Direction string
	Amount    int
	// Snapshot options.
	Interactive, Compact, URLs, Delta bool
	Depth                             int
	Selector                          string
	// Load is the load state a wait waits for.
	Load string
	// Tab is a tab id such as t2.
	Tab string
	// Annotate draws numbered marks on a screenshot.
	Annotate bool
	// Engine asks for one engine: wire.BrowserEngineLight or
	// wire.BrowserEngineFull. Empty lets Oni choose; see Manager.Run.
	Engine string
}

var (
	// refPattern takes agent-browser's refs (@e3) and Obscura's, which
	// carry the snapshot they came from (@e2-3).
	refPattern = regexp.MustCompile(`^@e[1-9][0-9]{0,5}(-[1-9][0-9]{0,5})?$`)
	tabPattern = regexp.MustCompile(`^t[0-9]{1,5}$`)
	keyPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,24}(\+[A-Za-z0-9]{1,24}){0,4}$`)
)

func invalid(message string) error { return wire.NewError(wire.CodeInvalid, message) }

// Validate checks every operand. A command that passes builds an argument
// list in which no operand can be read by agent-browser as an option or as
// another command.
func (c Command) Validate() error {
	switch c.Engine {
	case "", wire.BrowserEngineLight, wire.BrowserEngineFull:
	default:
		return invalid("The engine is light or full.")
	}
	switch c.Verb {
	case VerbOpen:
		return checkPageURL(c.URL)
	case VerbSnapshot:
		if c.Depth < 0 || c.Depth > maxDepth {
			return invalid("The snapshot depth must be from 1 to 50.")
		}
		if c.Selector != "" {
			return checkWord(c.Selector, maxSelector, "The snapshot selector")
		}
		return nil
	case VerbClick, VerbCheck, VerbUncheck:
		return checkRef(c.Ref)
	case VerbFill, VerbType:
		if err := checkRef(c.Ref); err != nil {
			return err
		}
		return checkText(c.Text, maxText, "The text")
	case VerbPress:
		if !keyPattern.MatchString(c.Key) {
			return invalid("Name a key such as Enter, Tab, ArrowDown or Control+a.")
		}
		return nil
	case VerbSelect:
		if err := checkRef(c.Ref); err != nil {
			return err
		}
		if len(c.Values) == 0 || len(c.Values) > maxValues {
			return invalid("Name from 1 to 16 options to select.")
		}
		for _, v := range c.Values {
			if v == "" {
				return invalid("An option to select is empty.")
			}
			// agent-browser reads every word after the ref as an option,
			// "--" too, so an option may not look like a flag
			if err := checkWord(v, maxValue, "An option to select"); err != nil {
				return err
			}
		}
		return nil
	case VerbScroll:
		switch c.Direction {
		case "up", "down", "left", "right":
		default:
			return invalid("Scroll up, down, left or right.")
		}
		if c.Amount < 1 || c.Amount > maxScroll {
			return invalid("The scroll amount must be from 1 to 100000 pixels.")
		}
		return nil
	case VerbWait:
		set := 0
		for _, s := range []string{c.Text, c.URL, c.Load} {
			if s != "" {
				set++
			}
		}
		if set != 1 {
			return invalid("Wait for one of: text, a URL pattern or a load state.")
		}
		switch {
		case c.Text != "":
			return checkWord(c.Text, maxPattern, "The text to wait for")
		case c.URL != "":
			return checkWord(c.URL, maxPattern, "The URL pattern")
		case !loadStates[c.Load]:
			return invalid("Wait for load, domcontentloaded or networkidle.")
		}
		return nil
	case VerbTabList:
		return nil
	case VerbTabNew:
		if c.URL == "" {
			return nil
		}
		return checkPageURL(c.URL)
	case VerbTabSwitch, VerbTabClose:
		if !tabPattern.MatchString(c.Tab) {
			return invalid("Name a tab by its id, such as t2. List the tabs to see them.")
		}
		return nil
	case VerbScreenshot, VerbGetURL, VerbGetTitle:
		return nil
	case VerbGetText:
		if c.Ref == "" {
			return nil
		}
		return checkRef(c.Ref)
	}
	return invalid("That is not a browser verb.")
}

// words returns the agent-browser command line after the global options,
// for a command that passed Validate. shot is the screenshot's file path.
// Free text goes after "--", which agent-browser reads as data; operands
// that cannot follow "--" were refused by Validate when they start with "-".
func (c Command) words(shot string) []string {
	switch c.Verb {
	case VerbOpen:
		return []string{"open", c.URL}
	case VerbSnapshot:
		w := []string{"snapshot"}
		if c.Interactive {
			w = append(w, "--interactive")
		}
		if c.Compact {
			w = append(w, "--compact")
		}
		if c.URLs {
			w = append(w, "--urls")
		}
		if c.Delta {
			w = append(w, "--delta")
		}
		if c.Depth > 0 {
			w = append(w, "--depth", strconv.Itoa(c.Depth))
		}
		if c.Selector != "" {
			w = append(w, "--selector", c.Selector)
		}
		return w
	case VerbClick, VerbCheck, VerbUncheck:
		return []string{c.Verb, c.Ref}
	case VerbFill, VerbType:
		return []string{c.Verb, c.Ref, "--", c.Text}
	case VerbPress:
		return []string{"press", c.Key}
	case VerbSelect:
		return append([]string{"select", c.Ref}, c.Values...)
	case VerbScroll:
		return []string{"scroll", c.Direction, strconv.Itoa(c.Amount)}
	case VerbWait:
		timeout := []string{"--timeout", strconv.Itoa(waitTimeout)}
		switch {
		case c.Text != "":
			return append([]string{"wait", "--text", c.Text}, timeout...)
		case c.URL != "":
			return append([]string{"wait", "--url", c.URL}, timeout...)
		}
		return append([]string{"wait", "--load", c.Load}, timeout...)
	case VerbTabList:
		return []string{"tab", "list"}
	case VerbTabNew:
		if c.URL == "" {
			return []string{"tab", "new"}
		}
		// checkPageURL let only an http or https address through, which
		// cannot read as an option; agent-browser takes no "--" here
		return []string{"tab", "new", c.URL}
	case VerbTabSwitch:
		return []string{"tab", c.Tab}
	case VerbTabClose:
		return []string{"tab", "close", c.Tab}
	case VerbScreenshot:
		return []string{"screenshot", shot}
	case VerbGetText:
		if c.Ref == "" {
			return []string{"get", "text", "body"}
		}
		return []string{"get", "text", c.Ref}
	case VerbGetURL:
		return []string{"get", "url"}
	case VerbGetTitle:
		return []string{"get", "title"}
	}
	return nil
}

// reads reports whether the verb returns content from the page or acts on
// it, so the page's site must be approved first.
func (c Command) usesPage() bool {
	switch c.Verb {
	case VerbOpen, VerbTabList, VerbTabNew, VerbTabSwitch, VerbTabClose, VerbGetURL:
		return false
	}
	return true
}

func checkRef(ref string) error {
	if !refPattern.MatchString(ref) {
		return invalid("Name an element by its ref from a snapshot, such as @e3 or @e2-3.")
	}
	return nil
}

// checkText accepts any text without NUL bytes, up to limit bytes.
func checkText(s string, limit int, what string) error {
	if len(s) > limit {
		return wire.NewError(wire.CodeTooLarge, what+" is too long.")
	}
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return invalid(what + " is not valid text.")
	}
	return nil
}

// checkWord accepts a one-line operand that cannot be read as an option.
func checkWord(s string, limit int, what string) error {
	if err := checkText(s, limit, what); err != nil {
		return err
	}
	if strings.HasPrefix(s, "-") {
		return invalid(what + " may not start with -.")
	}
	if strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return invalid(what + " may not hold control characters.")
	}
	return nil
}

// checkPageURL accepts an absolute http or https address with a host.
func checkPageURL(raw string) error {
	if len(raw) > maxURL || strings.ContainsFunc(raw, func(r rune) bool { return r <= 0x20 || r == 0x7f }) {
		return invalid("Give an http or https address.")
	}
	if site(raw) == "" {
		return invalid("Give an http or https address.")
	}
	return nil
}

// site is the host an approval names for an http or https address: the
// host in lower case, with the port when it is not the scheme's default.
// Anything else gives "".
func site(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return ""
	}
	port := u.Port()
	if (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
		port = ""
	}
	if port == "" {
		if strings.Contains(host, ":") {
			return "[" + host + "]"
		}
		return host
	}
	return net.JoinHostPort(host, port)
}
