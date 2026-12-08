package route

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/gate/proto"
)

// ModelView is one model as the app lists it.
type ModelView struct {
	// ID is provider/model, the exact name a client may use.
	ID       string
	Provider string
	Name     string
	// DisplayName is the model as a person reads it, ProviderName its
	// provider's name.
	DisplayName  string
	ProviderName string
	Tier         string
	Protocol     proto.Kind
	Context      int
	Tools        bool
	ToolsKnown   bool
	// ToolsBy says what decided Tools: setting, test, listing or server;
	// ToolsTested is when a tools test ran, zero when none stands.
	ToolsBy     string
	ToolsTested time.Time
	Reasoning   bool
	Vision      bool
	// VisionBy says what decided Vision: setting, listing, server or name.
	VisionBy string
	Params   int64
	// Class is light, standard or strong; ClassBy says what decided it.
	Class   string
	ClassBy string
	// Listed is a model only the provider's own listing names.
	Listed bool
	// Available says a request naming the model could reach it now; Reason
	// says why not, as a sentence.
	Available     bool
	Reason        string
	CooldownUntil *time.Time
}

// ProviderView is one provider as the app lists it.
type ProviderView struct {
	ID       string
	Name     string
	Tier     string
	Protocol proto.Kind
	BaseURL  string
	Local    bool
	// Login is a harness sign-in; Running then says it can answer now and
	// Refused why not.
	Login bool
	// Running is a local server that answered when last asked.
	Running bool
	// Refused says why Oni will not reach a local server: something other
	// than the user's model server listens at its address.
	Refused  string
	Keyless  bool
	Custom   bool
	Enabled  bool
	KeyState KeyState
	Note     string
	// Automatic is one sentence on which of its models route
	// automatically, empty when every listed model does.
	Automatic string
	// Models counts its models, Available those a request could reach now,
	// Free those it serves without billing.
	Models    int
	Available int
	Free      int
	// Listed is when its own listing was last read.
	Listed         *time.Time
	CooldownUntil  *time.Time
	CooldownReason string
	Limits         *Limits
}

// Limits is what is known of a provider's allowance: per span and unit the
// latest window its answers named, refilled once its reset has passed, and
// what Oni sent there today and this month (UTC).
type Limits struct {
	Windows []ledger.Window
	Today   Use
	Month   Use
}

// Use is what was sent to a provider over a span.
type Use struct {
	Requests int64
	Tokens   int64
}

// limitWindows are a provider's windows at now from what its answers said.
func limitWindows(kept []ledger.Window, now time.Time) []ledger.Window {
	windows := slices.Clone(kept)
	for i := range windows {
		w := &windows[i]
		if w.Reset != nil && !now.Before(*w.Reset) && w.Limit > 0 {
			full := w.Limit
			w.Remaining, w.Reset = &full, nil
		}
	}
	ledger.SortWindows(windows)
	return windows
}

// Models lists every model known, local ones first, with whether a request
// could reach it now. refresh asks the local servers now and reads the
// listing of every provider that is turned on, each at most once a minute,
// and waits for them.
func (r *Router) Models(ctx context.Context, refresh bool) []ModelView {
	if refresh && r.opts.Discover != nil {
		var on []catalog.Provider
		for _, p := range r.catalog().Providers() {
			if !r.disabled(p.ID) {
				on = append(on, p)
			}
		}
		r.opts.Discover.Refresh(ctx, on)
	}
	now := r.now()
	rests, _ := r.rests(now)
	tested, _ := r.opts.Ledger.ToolsTests(now)
	var views []ModelView
	for _, e := range r.entries(ctx, refresh) {
		block := r.availability(&e, rests)
		for i := range e.p.Models {
			m := &e.p.Models[i]
			view := ModelView{
				ID: e.p.ID + "/" + m.ID, Provider: e.p.ID, Name: m.Name, DisplayName: catalog.DisplayName(m), ProviderName: e.p.Name,
				Tier: e.p.TierOf(m), Protocol: e.p.Protocol,
				Context: m.Context, Tools: m.Tools, ToolsKnown: !m.ToolsUnknown, ToolsBy: m.ToolsBy, Reasoning: m.Reasoning,
				Vision: m.Vision, VisionBy: m.VisionBy,
				Params: m.Params, Class: m.Class, ClassBy: m.ClassBy, Listed: m.Listed,
			}
			if t, ok := tested[view.ID]; ok {
				view.ToolsTested = t.At
				if m.ToolsUnknown {
					view.Tools, view.ToolsKnown, view.ToolsBy = t.Tools, true, catalog.ToolsByTest
				}
			}
			why := block
			if why == "" {
				if rest, ok := rests.model(e.p.ID, m.ID); ok {
					why = restPhrase(rest)
					until := rest.Until
					view.CooldownUntil = &until
				}
			}
			view.Available, view.Reason = why == "", sentence(why)
			views = append(views, view)
		}
	}
	return views
}

// Providers lists every provider, local ones first, with its health, rest,
// model counts, key state and allowance.
func (r *Router) Providers(ctx context.Context) []ProviderView {
	now := r.now()
	rests, _ := r.rests(now)
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	use := map[string]Limits{}
	if report, err := r.opts.Ledger.Usage(month, today.AddDate(0, 0, 1), ledger.Day, ledger.Provider); err == nil {
		for _, series := range report.Series {
			var spent Limits
			for i, point := range series.Points {
				u := Use{Requests: point.Requests, Tokens: point.Input + point.Output}
				spent.Month.Requests += u.Requests
				spent.Month.Tokens += u.Tokens
				if report.Starts[i].Equal(today) {
					spent.Today = u
				}
			}
			use[series.Name] = spent
		}
	}
	var views []ProviderView
	for _, e := range r.entries(ctx, false) {
		view := ProviderView{
			ID: e.p.ID, Name: e.p.Name, Tier: e.p.Tier, Protocol: e.p.Protocol, BaseURL: e.p.BaseURL,
			Local: e.local, Login: e.login, Running: e.running, Refused: e.refused, Keyless: e.p.Keyless, Custom: e.p.Custom, Enabled: !r.disabled(e.p.ID),
			KeyState: r.keyState(&e.p), Note: e.p.Note, Models: len(e.p.Models), Automatic: r.automaticNote(&e.p),
		}
		if rest, ok := rests.provider(e.p.ID); ok {
			until := rest.Until
			view.CooldownUntil, view.CooldownReason = &until, rest.Reason
		}
		usable := r.availability(&e, rests) == ""
		for i := range e.p.Models {
			m := &e.p.Models[i]
			if e.p.TierOf(m) != catalog.TierPaid {
				view.Free++
			}
			if _, cooling := rests.model(e.p.ID, m.ID); usable && !cooling {
				view.Available++
			}
		}
		if !e.local && !e.login {
			if r.opts.Discover != nil {
				if read := r.opts.Discover.Read(e.p.ID); !read.IsZero() {
					view.Listed = &read
				}
			}
			kept, _ := r.opts.Ledger.Limits(e.p.ID)
			limits := use[e.p.ID]
			limits.Windows = limitWindows(kept, now)
			view.Limits = &limits
		}
		views = append(views, view)
	}
	return views
}

// availability is why no model of e can be reached now, empty when one may.
func (r *Router) availability(e *entry, rests restBook) string {
	if why := r.providerBlock(e, false, "", rests); why != "" {
		return why
	}
	switch r.keyState(&e.p) {
	case catalog.KeyMissing:
		return "it needs a key in Kura"
	case catalog.KeyUnbound:
		return phraseUnbound
	case catalog.KeyLocked:
		return phraseLocked
	}
	return ""
}

// sentence makes a reason phrase a sentence: "it needs a key" reads "Needs
// a key." in a list where the model is already named.
func sentence(phrase string) string {
	if phrase == "" {
		return ""
	}
	phrase = strings.TrimPrefix(strings.TrimPrefix(phrase, "it is "), "it ")
	runes := []rune(phrase)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes) + "."
}
