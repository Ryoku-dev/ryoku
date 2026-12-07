package route

import (
	"context"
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
	ID         string
	Provider   string
	Name       string
	Tier       string
	Protocol   proto.Kind
	Context    int
	Tools      bool
	ToolsKnown bool
	Reasoning  bool
	Vision     bool
	Quality    int
	Speed      int
	Params     int64
	Light      bool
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
	// Running is a local server that answered when last asked.
	Running bool
	// Refused says why Oni will not reach a local server: something other
	// than the user's model server listens at its address.
	Refused  string
	Keyless  bool
	Custom   bool
	Enabled  bool
	KeyState KeyState
	Signup   string
	KeyHint  string
	Note     string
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
	// Credits is the provider's last reported balance, nil when none was
	// read.
	Credits *ledger.Credits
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
	var views []ModelView
	for _, e := range r.entries(ctx, refresh) {
		block := r.availability(&e, rests)
		for i := range e.p.Models {
			m := &e.p.Models[i]
			view := ModelView{
				ID: e.p.ID + "/" + m.ID, Provider: e.p.ID, Name: m.Name, Tier: e.p.TierOf(m), Protocol: e.p.Protocol,
				Context: m.Context, Tools: m.Tools, ToolsKnown: !m.ToolsUnknown, Reasoning: m.Reasoning, Vision: m.Vision,
				Quality: m.QualityRank, Speed: m.SpeedRank, Params: m.Params, Light: m.Light, Listed: m.Listed,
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
			Local: e.local, Running: e.running, Refused: e.refused, Keyless: e.p.Keyless, Custom: e.p.Custom, Enabled: !r.disabled(e.p.ID),
			KeyState: r.keyState(&e.p), Signup: e.p.Signup, KeyHint: e.p.KeyHint, Note: e.p.Note, Models: len(e.p.Models),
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
		if !e.local {
			if r.opts.Discover != nil {
				if read := r.opts.Discover.Read(e.p.ID); !read.IsZero() {
					view.Listed = &read
				}
			}
			kept, _ := r.opts.Ledger.Limits(e.p.ID)
			limits := use[e.p.ID]
			limits.Windows = limitWindows(e.p.ID, kept, now)
			view.Limits = &limits
			view.Credits, _ = r.opts.Ledger.Credits(e.p.ID)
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
