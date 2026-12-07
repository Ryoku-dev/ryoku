package browser

import (
	"context"
	"encoding/json"
	"strings"

	"ryoku/oni/wire"
)

// Page is content that came from a web page. Every verb that returns page
// text wraps it in a Page whose Untrusted field is UntrustedNotice.
type Page struct {
	Untrusted string `json:"untrusted"`
	// Site is the approved site the content came from; empty for a blank
	// or error page.
	Site  string `json:"site"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
	// Snapshot is the page's elements as a string of lines: agent-browser's
	// accessibility tree, such as `- button "Go" [ref=e3]` (with --delta an
	// object {kind: full|delta|unchanged, revision, baseRevision, tree,
	// treeChange}), or Obscura's list, such as `ref=e2-3 button "Go"
	// role=button`, followed by the visible text.
	Snapshot json.RawMessage `json:"snapshot,omitempty"`
	// Refs maps each ref (without @) to {role, name}; RemovedRefs lists
	// refs of the previous snapshot that are gone.
	Refs        json.RawMessage `json:"refs,omitempty"`
	RemovedRefs json.RawMessage `json:"removedRefs,omitempty"`
	// Marks are the numbered boxes of an annotated screenshot.
	Marks []Mark `json:"marks,omitempty"`
}

// Mark is one numbered box on an annotated screenshot: mark N is element
// Ref. Box is {x, y, width, height} in CSS pixels of the screenshot.
type Mark struct {
	Number int             `json:"number"`
	Ref    string          `json:"ref"`
	Role   string          `json:"role,omitempty"`
	Name   string          `json:"name,omitempty"`
	Box    json.RawMessage `json:"box,omitempty"`
}

// OpenResult answers open: the address the page ended on, its title and
// the engine that opened it (wire.BrowserEngineLight or
// wire.BrowserEngineFull).
type OpenResult struct {
	URL    string `json:"url"`
	Page   Page   `json:"page"`
	Engine string `json:"engine"`
}

// PageResult answers snapshot, get text and get title.
type PageResult struct {
	URL  string `json:"url"`
	Page Page   `json:"page"`
}

// ActionResult answers click, fill, type, press, select, check, uncheck
// and scroll: what was done, to which ref, and the address the active tab
// shows afterwards (a click may have opened another page).
type ActionResult struct {
	Done string `json:"done"`
	Ref  string `json:"ref,omitempty"`
	URL  string `json:"url"`
}

// WaitResult answers wait: text, url or load, and the address afterwards.
type WaitResult struct {
	Waited string `json:"waited"`
	URL    string `json:"url"`
}

// Tab is one tab of Oni's browser. Title is left out for a site nobody
// approved while the browser runs.
type Tab struct {
	ID     string `json:"id"`
	Active bool   `json:"active"`
	URL    string `json:"url"`
	Site   string `json:"site"`
	Title  string `json:"title,omitempty"`
}

// TabsResult answers tab list. Titles are page content.
type TabsResult struct {
	Untrusted string `json:"untrusted"`
	Tabs      []Tab  `json:"tabs"`
}

// TabResult answers tab new and tab switch: the tab now active.
type TabResult struct {
	Tab string `json:"tab"`
	URL string `json:"url"`
}

// ClosedResult answers tab close.
type ClosedResult struct {
	Closed string `json:"closed"`
}

// ScreenshotResult answers screenshot: a PNG in Oni's private runtime
// folder (the newest eight are kept while the browser runs) and, with
// --annotate, the marks drawn on it.
type ScreenshotResult struct {
	Path string `json:"path"`
	URL  string `json:"url"`
	Page *Page  `json:"page,omitempty"`
}

// URLResult answers get url.
type URLResult struct {
	URL string `json:"url"`
}

// run is one verb in flight.
type run struct {
	m    *Manager
	inst *instance
	req  Request
	// handOver lets the light engine answer errNeedsFull.
	handOver bool
}

func (r *run) call(ctx context.Context, words []string, annotate bool) (map[string]json.RawMessage, error) {
	return r.m.agentCall(ctx, r.inst, true, words, annotate)
}

func (r *run) currentURL(ctx context.Context) (string, error) {
	data, err := r.call(ctx, []string{"get", "url"}, false)
	if err != nil {
		return "", err
	}
	return str(data["url"]), nil
}

// gate checks that the page at url may be used: a blank or error page
// needs nothing, an http or https page needs its site approved, and any
// other page is refused. It returns the site.
func (r *run) gate(ctx context.Context, url string) (string, error) {
	if url == "" || url == "about:blank" || strings.HasPrefix(url, "chrome-error:") {
		return "", nil
	}
	s := site(url)
	if s == "" {
		return "", errNotWeb
	}
	return s, r.visit(ctx, s)
}

func (r *run) page(s string) Page { return Page{Untrusted: UntrustedNotice, Site: s} }

// navigate opens url after approving its site, then approves the site the
// page ended on; a page that went somewhere refused is left for a blank one.
func (r *run) navigate(ctx context.Context, url string, words []string) (map[string]json.RawMessage, string, error) {
	if err := r.visit(ctx, site(url)); err != nil {
		return nil, "", err
	}
	data, err := r.call(ctx, words, false)
	if err != nil {
		return nil, "", err
	}
	end := str(data["url"])
	if end == "" {
		if end, err = r.currentURL(ctx); err != nil {
			return nil, "", err
		}
	}
	s, err := r.gate(ctx, end)
	if err != nil {
		r.call(context.WithoutCancel(ctx), []string{"open", "about:blank"}, false)
		return nil, "", err
	}
	return data, s, nil
}

func (r *run) do(ctx context.Context, c Command) (any, error) {
	if r.inst.light != nil {
		return r.doLight(ctx, c)
	}
	return r.doFull(ctx, c)
}

// doFull runs c on the full engine through agent-browser.
func (r *run) doFull(ctx context.Context, c Command) (any, error) {
	switch c.Verb {
	case VerbOpen:
		data, s, err := r.navigate(ctx, c.URL, c.words(""))
		if err != nil {
			return nil, err
		}
		p := r.page(s)
		p.Title = str(data["title"])
		return OpenResult{URL: str(data["url"]), Page: p, Engine: wire.BrowserEngineFull}, nil
	case VerbTabNew:
		var data map[string]json.RawMessage
		var err error
		if c.URL != "" {
			data, _, err = r.navigate(ctx, c.URL, c.words(""))
		} else {
			data, err = r.call(ctx, c.words(""), false)
		}
		if err != nil {
			return nil, err
		}
		url := str(data["url"])
		if url == "" {
			url = "about:blank"
		}
		return TabResult{Tab: str(data["tabId"]), URL: url}, nil
	case VerbTabList:
		data, err := r.call(ctx, c.words(""), false)
		if err != nil {
			return nil, err
		}
		return r.tabs(data), nil
	case VerbTabSwitch:
		if _, err := r.call(ctx, c.words(""), false); err != nil {
			return nil, err
		}
		url, err := r.currentURL(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := r.gate(ctx, url); err != nil {
			return nil, err
		}
		return TabResult{Tab: c.Tab, URL: url}, nil
	case VerbTabClose:
		if _, err := r.call(ctx, c.words(""), false); err != nil {
			return nil, err
		}
		return ClosedResult{Closed: c.Tab}, nil
	case VerbGetURL:
		url, err := r.currentURL(ctx)
		if err != nil {
			return nil, err
		}
		return URLResult{URL: url}, nil
	}
	url, err := r.currentURL(ctx)
	if err != nil {
		return nil, err
	}
	s, err := r.gate(ctx, url)
	if err != nil {
		return nil, err
	}
	switch c.Verb {
	case VerbSnapshot:
		data, err := r.call(ctx, c.words(""), false)
		if err != nil {
			return nil, err
		}
		p := r.page(s)
		p.Snapshot, p.Refs, p.RemovedRefs = data["snapshot"], data["refs"], data["removedRefs"]
		return PageResult{URL: url, Page: p}, nil
	case VerbGetText, VerbGetTitle:
		data, err := r.call(ctx, c.words(""), false)
		if err != nil {
			return nil, err
		}
		p := r.page(s)
		p.Text, p.Title = str(data["text"]), str(data["title"])
		return PageResult{URL: url, Page: p}, nil
	case VerbScreenshot:
		path := r.m.shotPath()
		data, err := r.call(ctx, c.words(path), c.Annotate)
		if err != nil {
			return nil, err
		}
		r.m.keepShot(r.inst, path)
		res := ScreenshotResult{Path: path, URL: url}
		if c.Annotate {
			p := r.page(s)
			p.Marks = marks(data["annotations"])
			res.Page = &p
		}
		return res, nil
	case VerbWait:
		if _, err := r.call(ctx, c.words(""), false); err != nil {
			return nil, err
		}
		waited := "load"
		switch {
		case c.Text != "":
			waited = "text"
		case c.URL != "":
			waited = "url"
		}
		after, err := r.currentURL(ctx)
		if err != nil {
			return nil, err
		}
		return WaitResult{Waited: waited, URL: after}, nil
	}
	if _, err := r.call(ctx, c.words(""), false); err != nil {
		return nil, err
	}
	after, err := r.currentURL(ctx)
	if err != nil {
		return nil, err
	}
	return ActionResult{Done: c.Verb, Ref: c.Ref, URL: after}, nil
}

// tabs lists the tabs, keeping titles only for approved sites.
func (r *run) tabs(data map[string]json.RawMessage) TabsResult {
	var raw []struct {
		TabID  string `json:"tabId"`
		Active bool   `json:"active"`
		URL    string `json:"url"`
		Title  string `json:"title"`
		Type   string `json:"type"`
	}
	json.Unmarshal(data["tabs"], &raw)
	res := TabsResult{Untrusted: UntrustedNotice, Tabs: []Tab{}}
	for _, t := range raw {
		if t.Type != "" && t.Type != "page" {
			continue
		}
		tab := Tab{ID: t.TabID, Active: t.Active, URL: t.URL, Site: site(t.URL)}
		if tab.Site != "" && r.approved(tab.Site) {
			tab.Title = t.Title
		}
		res.Tabs = append(res.Tabs, tab)
	}
	return res
}

func marks(raw json.RawMessage) []Mark {
	var in []struct {
		Number int             `json:"number"`
		Ref    string          `json:"ref"`
		Role   string          `json:"role"`
		Name   string          `json:"name"`
		Box    json.RawMessage `json:"box"`
	}
	json.Unmarshal(raw, &in)
	out := make([]Mark, 0, len(in))
	for _, a := range in {
		ref := a.Ref
		if ref != "" && !strings.HasPrefix(ref, "@") {
			ref = "@" + ref
		}
		out = append(out, Mark{Number: a.Number, Ref: ref, Role: a.Role, Name: a.Name, Box: a.Box})
	}
	return out
}

// str reads a JSON string, or "" for anything else.
func str(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}
