package tools

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"ryoku/oni/internal/browser"
	"ryoku/oni/wire"
)

// browserUsage lists every browser verb; errors quote the line for the verb
// that was misused.
var browserUsage = map[string]string{
	"show":       "browser show [--browser <desktop-id>] <http-or-https-url>",
	"open":       "browser open <http-or-https-url>",
	"snapshot":   "browser snapshot [--interactive] [--compact] [--urls] [--delta] [--depth <n>] [--selector <css>]",
	"click":      "browser click <@ref>",
	"check":      "browser check <@ref>",
	"uncheck":    "browser uncheck <@ref>",
	"fill":       "browser fill <@ref> <text>",
	"type":       "browser type <@ref> <text>",
	"press":      "browser press <key>",
	"select":     "browser select <@ref> <option>...",
	"scroll":     "browser scroll <up|down|left|right> [pixels]",
	"wait":       "browser wait --text <text> | --url <pattern> | --load <load|domcontentloaded|networkidle>",
	"tab":        "browser tab list | tab new [url] | tab switch <tab-id> | tab close <tab-id>",
	"screenshot": "browser screenshot [--annotate]",
	"get":        "browser get text [@ref] | get url | get title",
}

// browserTool runs `ryoni tool browser ...`. show opens a page in the
// person's own browser after asking; every other verb drives Oni's own
// browser, asking once per site. `--engine light|full` before a verb picks
// Oni's light browser (Obscura) or its full one (a Chromium-family browser
// driven by agent-browser); without it Oni chooses (see browser.Manager).
func browserTool(ctx context.Context, args []string, env Env, hidden []string) (any, error) {
	if args[1] == "show" {
		return browserShow(ctx, args, env, hidden)
	}
	cmd, err := parseBrowserCommand(args[1:])
	if err != nil {
		return nil, err
	}
	if env.Browser == nil {
		return nil, wire.NewError(wire.CodeUnavailable, "Browser use is not available in this Oni.")
	}
	return env.Browser.Run(ctx, browser.Request{
		Command: cmd,
		Scope:   browserScope(env.Requester),
		// a bot's browser keeps a profile of its own
		Profile: env.Requester.Bot,
		Visit: func(ctx context.Context, site string) error {
			ask := browserSiteAsk(site)
			ask.Requester = env.Requester
			return authorize(ctx, env.Authorizer, ask)
		},
	})
}

// browserScope keeps one caller's site approvals to itself: its session,
// or its process when it runs in none.
func browserScope(who wire.Requester) string {
	if who.Session != "" {
		return "session:" + who.Session
	}
	return "pid:" + strconv.Itoa(who.Pid)
}

// browserSiteAsk is the question before Oni's browser uses a site's pages.
// Its key names the site only, so a session or lasting grant covers every
// page and verb on that site.
func browserSiteAsk(site string) Ask {
	return Ask{
		Class:   wire.ClassBrowser,
		Title:   SiteTitlePrefix + escapeControl(site) + " in its own browser.",
		Subject: escapeControl(site),
		Detail: []string{
			"What is on these pages may be sent to the model, and Oni may click and type on them.",
			"Oni's browser has its own profile: your browser, its logins and its history are not used.",
		},
		Risk: RiskNormal,
		Key:  approvalKey(wire.ClassBrowser, []string{"site", site}),
	}
}

// browserShow opens url in the person's default browser, or in the one
// named, once they said yes to that exact request.
func browserShow(ctx context.Context, args []string, env Env, hidden []string) (any, error) {
	if len(args) != 3 && len(args) != 5 {
		return nil, invalid("usage: " + browserUsage["show"])
	}
	url := args[len(args)-1]
	if !validToolURL(url) {
		return nil, invalid("invalid browser URL")
	}
	id := ""
	if len(args) == 5 {
		if args[2] != "--browser" || !validToolAppID(args[3]) {
			return nil, invalid("invalid browser desktop ID")
		}
		id = args[3]
		if !strings.HasSuffix(id, ".desktop") {
			id += ".desktop"
		}
	}
	ask := Ask{
		Class:     wire.ClassBrowser,
		Title:     "Oni wants to open a web page in your browser.",
		Subject:   quote(append([]string{"ryoni", "tool"}, args...)),
		Detail:    []string{},
		Risk:      RiskNormal,
		Key:       approvalKey(wire.ClassBrowser, args),
		Requester: env.Requester,
	}
	if err := authorize(ctx, env.Authorizer, ask); err != nil {
		return nil, err
	}
	if id == "" {
		if err := runToolProgram(ctx, "xdg-open", url); err != nil {
			return nil, fmt.Errorf("open browser: %w", err)
		}
		return map[string]any{"launch_started": url}, nil
	}
	app, err := findToolApp(ctx, id, hidden)
	if err != nil {
		return nil, err
	}
	if err := runToolProgram(ctx, "gio", "launch", app.path, url); err != nil {
		return nil, fmt.Errorf("open browser %q: %w", id, err)
	}
	return map[string]any{"launch_started": url}, nil
}

// parseBrowserCommand reads the verb's words into a typed command. Only the
// flags listed in browserUsage exist; anything else is refused.
func parseBrowserCommand(argv []string) (browser.Command, error) {
	engine := ""
	if argv[0] == "--engine" {
		if len(argv) < 3 || (argv[1] != wire.BrowserEngineLight && argv[1] != wire.BrowserEngineFull) {
			return browser.Command{}, invalid("usage: " + browserEngineUsage)
		}
		engine, argv = argv[1], argv[2:]
		if argv[0] == "show" {
			return browser.Command{}, invalid("show opens the person's own browser and takes no --engine.")
		}
	}
	c, err := parseBrowserVerb(argv)
	c.Engine = engine
	if err != nil {
		return c, err
	}
	return c, c.Validate()
}

// browserEngineUsage is the engine choice any verb but show takes first.
const browserEngineUsage = "browser [--engine <light|full>] <verb> ..."

// parseBrowserVerb reads one verb and its operands.
func parseBrowserVerb(argv []string) (browser.Command, error) {
	verb := argv[0]
	usage, ok := browserUsage[verb]
	if !ok {
		return browser.Command{}, invalid(fmt.Sprintf("%q is not a browser verb. The verbs are show, open, snapshot, click, fill, type, press, select, check, uncheck, scroll, wait, tab, screenshot and get.", verb))
	}
	bad := invalid("usage: " + usage)
	rest := argv[1:]
	var c browser.Command
	switch verb {
	case "open":
		if len(rest) != 1 {
			return c, bad
		}
		c = browser.Command{Verb: browser.VerbOpen, URL: rest[0]}
	case "snapshot":
		c.Verb = browser.VerbSnapshot
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--interactive", "-i":
				c.Interactive = true
			case "--compact", "-c":
				c.Compact = true
			case "--urls", "-u":
				c.URLs = true
			case "--delta":
				c.Delta = true
			case "--depth", "-d":
				if i+1 >= len(rest) {
					return c, bad
				}
				n, err := strconv.Atoi(rest[i+1])
				if err != nil || n < 1 {
					return c, invalid("The snapshot depth must be from 1 to 50.")
				}
				c.Depth = n
				i++
			case "--selector", "-s":
				if i+1 >= len(rest) || rest[i+1] == "" {
					return c, bad
				}
				c.Selector = rest[i+1]
				i++
			default:
				return c, bad
			}
		}
	case "click", "check", "uncheck":
		if len(rest) != 1 {
			return c, bad
		}
		c = browser.Command{Verb: verb, Ref: rest[0]}
	case "fill", "type":
		if len(rest) < 2 {
			return c, bad
		}
		text := rest[1:]
		if text[0] == "--" && len(text) > 1 {
			text = text[1:]
		}
		c = browser.Command{Verb: verb, Ref: rest[0], Text: strings.Join(text, " ")}
	case "press":
		if len(rest) != 1 {
			return c, bad
		}
		c = browser.Command{Verb: browser.VerbPress, Key: rest[0]}
	case "select":
		if len(rest) < 2 {
			return c, bad
		}
		values := rest[1:]
		if values[0] == "--" && len(values) > 1 {
			values = values[1:]
		}
		c = browser.Command{Verb: browser.VerbSelect, Ref: rest[0], Values: values}
	case "scroll":
		if len(rest) < 1 || len(rest) > 2 {
			return c, bad
		}
		c = browser.Command{Verb: browser.VerbScroll, Direction: rest[0], Amount: 300}
		if len(rest) == 2 {
			n, err := strconv.Atoi(rest[1])
			if err != nil {
				return c, invalid("The scroll amount must be from 1 to 100000 pixels.")
			}
			c.Amount = n
		}
	case "wait":
		if len(rest) != 2 {
			return c, bad
		}
		c.Verb = browser.VerbWait
		switch rest[0] {
		case "--text":
			c.Text = rest[1]
		case "--url":
			c.URL = rest[1]
		case "--load":
			c.Load = rest[1]
		default:
			return c, bad
		}
	case "tab":
		if len(rest) == 0 {
			return c, bad
		}
		switch {
		case rest[0] == "list" && len(rest) == 1:
			c.Verb = browser.VerbTabList
		case rest[0] == "new" && len(rest) <= 2:
			c.Verb = browser.VerbTabNew
			if len(rest) == 2 {
				c.URL = rest[1]
			}
		case rest[0] == "switch" && len(rest) == 2:
			c = browser.Command{Verb: browser.VerbTabSwitch, Tab: rest[1]}
		case rest[0] == "close" && len(rest) == 2:
			c = browser.Command{Verb: browser.VerbTabClose, Tab: rest[1]}
		default:
			return c, bad
		}
	case "screenshot":
		c.Verb = browser.VerbScreenshot
		switch {
		case len(rest) == 1 && rest[0] == "--annotate":
			c.Annotate = true
		case len(rest) != 0:
			return c, bad
		}
	case "get":
		switch {
		case len(rest) == 1 && rest[0] == "text":
			c.Verb = browser.VerbGetText
		case len(rest) == 2 && rest[0] == "text":
			c = browser.Command{Verb: browser.VerbGetText, Ref: rest[1]}
		case len(rest) == 1 && rest[0] == "url":
			c.Verb = browser.VerbGetURL
		case len(rest) == 1 && rest[0] == "title":
			c.Verb = browser.VerbGetTitle
		default:
			return c, bad
		}
	}
	return c, nil
}
