package route

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// candidate is one model a request may go to.
type candidate struct {
	e       *entry
	m       *catalog.Model
	stat    ledger.Stat
	hasStat bool
	// named is the model's place in the plan's candidates, -1 when the plan
	// named none
	named int
}

func (c candidate) id() string { return c.e.p.ID + "/" + c.m.ID }

func (c candidate) local() bool { return c.e.local }

// class is the model's class, standard when nothing settled one.
func (c candidate) class() string {
	if c.m.Class == "" {
		return Standard
	}
	return c.m.Class
}

// name is the model as a person knows it.
func (c candidate) name() string {
	if c.m.Name != "" {
		return c.m.Name
	}
	return c.m.ID
}

// lockedProblem is what a client is told when the keys it needs are behind
// a locked Kura.
func lockedProblem() *proto.Problem {
	return &proto.Problem{Status: http.StatusServiceUnavailable, Code: proto.CodeLocked, Message: "Kura is locked. Unlock it in Oni."}
}

const phraseLocked = "Kura is locked"

// phraseUnbound is a provider whose key Kura holds but has not bound to the
// provider's host.
const phraseUnbound = "its key in Kura is not bound to its host"

// selection is the candidates of one request, tried in order, why the
// first one is first, and the class the request needs when the order is
// by class.
type selection struct {
	list  []candidate
	first string
	need  Need
}

// candidates are the models a request may go to, in the order they are
// tried. An automatic order never reaches a paid model; one answers only
// when the plan names it. An automatic order puts the class the request
// needs first, then the nearest class.
func (r *Router) candidates(ctx context.Context, req llm.Request, plan Plan) (selection, error) {
	now := r.now()
	entries := r.entries(ctx, false)
	rests, err := r.rests(now)
	if err != nil {
		return selection{}, err
	}
	tested, err := r.opts.Ledger.ToolsTests(now)
	if err != nil {
		return selection{}, err
	}
	named := make(map[string]int, len(plan.Candidates))
	namedProviders := make(map[string]bool, len(plan.Candidates))
	for i, id := range plan.Candidates {
		id = strings.TrimSpace(id)
		if _, seen := named[id]; !seen && id != "" {
			named[id] = i
			provider, _, _ := strings.Cut(id, "/")
			namedProviders[provider] = true
		}
		if plan.Strict {
			break
		}
	}
	listed := len(named) > 0
	strictID := ""
	if plan.Strict && listed {
		strictID = strings.TrimSpace(plan.Candidates[0])
	}
	localOnly := plan.LocalOnly || req.LocalOnly
	needTools := len(req.Tools) > 0
	// A model without vision answers a picture it never saw, or refuses the
	// whole request, so the user's pictures only ever go to one that reads
	// them. A tool's pictures prefer such a model and are left out for one
	// that cannot, when no other is in use or it is the model asked for.
	pictures := userImages(req)
	toolPictures := !pictures && toolImages(req)
	need := llm.EstimateRequest(req)

	// widened are models that read pictures but were not selected for
	// automatic routing: a request with pictures goes to one of them when
	// no selected model reads pictures, since Auto that cannot see a
	// picture is no Auto at all. A paid model and a harness sign-in still
	// answer only when selected or named.
	var list, blind, widened []candidate
	var locked, wrongProtocol, strictFound bool
	strictWhy := ""
	// nearest is the first model whose provider could answer but which
	// itself could not, so a refusal can say what stood in the way;
	// visionNearest the same for a model that reads pictures.
	nearest, visionNearest := "", ""
	for i := range entries {
		e := &entries[i]
		strictHere := strictID != "" && strings.HasPrefix(strictID, e.p.ID+"/")
		if strictHere {
			if _, ok := e.p.FindModel(strings.TrimPrefix(strictID, e.p.ID+"/")); ok {
				strictFound = true
			}
		}
		if listed && !namedProviders[e.p.ID] {
			continue
		}
		why := r.providerBlock(e, localOnly, plan.Protocol, rests)
		if why == blockProtocol {
			wrongProtocol = true
		}
		if why == "" {
			switch r.keyState(&e.p) {
			case catalog.KeyMissing:
				why = "it needs a key in Kura"
			case catalog.KeyUnbound:
				why = phraseUnbound
			case catalog.KeyLocked:
				why, locked = phraseLocked, true
			}
		}
		if why != "" {
			if strictHere {
				strictWhy = why
			}
			if pictures && visionNearest == "" {
				if m := firstVision(&e.p); m != nil {
					visionNearest = fmt.Sprintf("%s of %s reads pictures, but %s", nameOf(m), e.p.Name, why)
				}
			}
			continue
		}
		var selected map[string]bool
		all := true
		widen := false
		if !listed {
			selected, all = r.automatic(&e.p)
			widen = pictures && !all && !e.login
			if !all && len(selected) == 0 && !widen {
				if nearest == "" {
					nearest = fmt.Sprintf("%s lists %d models and none is selected for automatic routing; mark the ones to use as favourites", e.p.Name, len(e.p.Models))
				}
				if pictures && visionNearest == "" {
					if m := firstVision(&e.p); m != nil {
						visionNearest = fmt.Sprintf("%s of %s reads pictures, but it is not selected; mark it as a favourite", nameOf(m), e.p.Name)
					}
				}
				continue
			}
		}
		var stats map[string]ledger.Stat
		for j := range e.p.Models {
			m := &e.p.Models[j]
			id := e.p.ID + "/" + m.ID
			place, isNamed := named[id]
			if listed && !isNamed {
				continue
			}
			unselected := !all && !selected[m.ID]
			if unselected && !(widen && m.Vision) {
				continue
			}
			if !isNamed {
				place = -1
			}
			strictModel := strictID == id
			if t, ok := tested[id]; ok && m.ToolsUnknown {
				// a tools test answered what the listing did not
				known := *m
				known.Tools, known.ToolsUnknown, known.ToolsBy = t.Tools, false, catalog.ToolsByTest
				m = &known
			}
			if plan.TestTools && strictModel {
				probe := *m
				probe.Tools, probe.ToolsUnknown = true, false
				m = &probe
			}
			if why := modelBlock(&e.p, m, isNamed, needTools, need, rests); why != "" {
				if strictModel {
					strictWhy = why
				}
				if nearest == "" && !unselected {
					nearest = nameOf(m) + " came nearest, but " + why
				}
				if pictures && m.Vision && visionNearest == "" {
					visionNearest = fmt.Sprintf("%s of %s reads pictures, but %s", nameOf(m), e.p.Name, why)
				}
				continue
			}
			if pictures && !m.Vision {
				if strictModel {
					return selection{}, &llm.NoRoute{Reason: fmt.Sprintf("%s cannot read pictures. Choose a route, or a model that can.", nameOf(m)), NoVision: true}
				}
				continue
			}
			if stats == nil {
				if stats, err = r.opts.Ledger.Stats(e.p.ID); err != nil {
					return selection{}, err
				}
			}
			stat, hasStat := stats[m.ID]
			c := candidate{e: e, m: m, stat: stat, hasStat: hasStat, named: place}
			switch {
			case unselected:
				widened = append(widened, c)
			case toolPictures && !m.Vision && !strictModel:
				blind = append(blind, c)
			default:
				list = append(list, c)
			}
		}
	}
	wide := false
	if len(list) == 0 {
		list = blind
	}
	if len(list) == 0 && len(widened) > 0 {
		list, wide = widened, true
	}
	if len(list) == 0 {
		return selection{}, r.noCandidate(plan, noCandidate{strictID, strictFound, strictWhy, locked, wrongProtocol, pictures, localOnly, listed, nearest, visionNearest})
	}
	sel := selection{list: list}
	inherited := false
	switch {
	case listed:
		slices.SortStableFunc(list, func(a, b candidate) int { return a.named - b.named })
		sel.first = "first in route " + plan.label()
		if plan.Strict {
			sel.first = "named by the client"
		}
	case req.Light:
		sortCandidates(list, order{mode: plan.Mode, light: true})
		sel.first = "first for light work"
	case plan.Mode == Local:
		sortCandidates(list, order{mode: Local})
		sel.first = "first in route " + plan.label()
	default:
		sel.need, inherited = r.need(ctx, req, plan, list, now)
		sortCandidates(list, order{mode: plan.Mode, tier: sel.need.Tier})
		sel.first = sel.need.String()
		if got := list[0].class(); got != sel.need.Tier {
			// the nearest class stands in, and the reason says so
			sel.first += fmt.Sprintf("; no %s model available, used %s", sel.need.Tier, got)
		}
	}
	if !plan.Strict && plan.Conversation != "" && plan.Sticky > 0 {
		if kept, ok := r.sticky.get(plan.Client, plan.Conversation, now); ok {
			i := slices.IndexFunc(list, func(c candidate) bool { return c.id() == kept.id })
			// a new turn that needs another class leaves the kept model when a
			// model nearer that class can take it
			if i >= 0 && (sel.need.Tier == "" || inherited || tierDistance(sel.need.Tier, list[i].class()) <= tierDistance(sel.need.Tier, list[0].class())) {
				held := list[i]
				copy(list[1:i+1], list[:i])
				list[0] = held
				sel.first = "kept for this conversation"
				if inherited {
					sel.first += " (" + sel.need.Tier + " for this turn)"
				}
			}
		}
	}
	if wide {
		sel.first += "; no selected model reads pictures, so one that does stood in"
	} else {
		// the models that read pictures but were not selected come after
		// the selected ones, should those all fail
		sel.list = append(sel.list, widened...)
	}
	return sel, nil
}

// need is the class an automatic request needs: forced by the fast and
// smart routes, inherited by a tool-loop step from its turn's first request,
// or decided anew for a new user turn. inherited says it came from the turn.
func (r *Router) need(ctx context.Context, req llm.Request, plan Plan, list []candidate, now time.Time) (Need, bool) {
	switch plan.Mode {
	case Fast:
		return Need{Tier: Light, Conf: 1, By: "route", Reason: "route " + plan.label()}, false
	case Smart:
		return Need{Tier: Strong, Conf: 1, By: "route", Reason: "route " + plan.label()}, false
	}
	f := features(req, plan)
	if f.ToolResult && plan.Conversation != "" && plan.Sticky > 0 {
		if kept, ok := r.sticky.get(plan.Client, plan.Conversation, now); ok && kept.tier != "" {
			return Need{Tier: kept.tier, Conf: 1, By: "turn", Reason: "a tool step of the turn"}, true
		}
	}
	for _, c := range list {
		if c.class() != Light && c.m.Context > f.Largest {
			f.Largest = c.m.Context
		}
	}
	return r.decide(ctx, f, plan.LocalOnly || req.LocalOnly), false
}

func (p Plan) label() string {
	switch {
	case p.Route != "":
		return p.Route
	case p.LocalOnly && len(p.Candidates) == 0:
		return "local"
	}
	return p.Mode.String()
}

const blockProtocol = "it does not speak the protocol this request needs"

// providerBlock is why no model of e can be used now, empty when one may.
// The key is asked last: Kura is the slowest to answer.
func (r *Router) providerBlock(e *entry, localOnly bool, protocol proto.Kind, rests restBook) string {
	switch {
	case localOnly && !e.local:
		return "it does not run on this computer, and this request may only use local models"
	case protocol != "" && (e.login || e.p.Protocol != protocol):
		return blockProtocol
	case r.disabled(e.p.ID):
		return "its provider is turned off"
	case e.login && !e.running:
		if e.refused != "" {
			return e.refused
		}
		return "its harness cannot answer now"
	case !e.login && r.opts.Codecs[e.p.Protocol] == nil:
		return "Oni cannot speak its protocol"
	case e.local && !e.running:
		return "its server is not running"
	}
	if rest, ok := rests.provider(e.p.ID); ok {
		return restPhrase(rest)
	}
	return ""
}

// modelBlock is why m cannot take a request, empty when it can. A paid
// model, or one whose tool support nobody knows, answers only when named.
func modelBlock(p *catalog.Provider, m *catalog.Model, named, needTools bool, need int, rests restBook) string {
	switch {
	case needTools && m.ToolsUnknown && !named:
		return "nobody knows whether it calls tools"
	case needTools && !m.Tools && !m.ToolsUnknown:
		return "it does not call tools"
	case p.TierOf(m) == catalog.TierPaid && !named:
		return "it is paid and was not named"
	case m.Context > 0 && need > m.Context:
		return fmt.Sprintf("its window of %d tokens is smaller than this request of about %d", m.Context, need)
	}
	if rest, ok := rests.model(p.ID, m.ID); ok {
		return restPhrase(rest)
	}
	return ""
}

func restPhrase(rest ledger.Cooldown) string {
	return fmt.Sprintf("it is resting until %s UTC (%s)", rest.Until.UTC().Format("15:04"), rest.Reason)
}

func nameOf(m *catalog.Model) string {
	if m.Name != "" {
		return m.Name
	}
	return m.ID
}

// noCandidate is what was seen of a request nothing could take.
type noCandidate struct {
	strictID      string
	strictFound   bool
	strictWhy     string
	locked        bool
	wrongProtocol bool
	pictures      bool
	localOnly     bool
	listed        bool
	nearest       string
	visionNearest string
}

// noCandidate says why nothing can take a request, and what to do.
func (r *Router) noCandidate(plan Plan, seen noCandidate) error {
	switch {
	case seen.strictID != "" && seen.strictWhy == phraseLocked:
		return lockedProblem()
	case seen.strictID != "" && seen.strictWhy != "":
		return &llm.NoRoute{Reason: fmt.Sprintf("%s is not available: %s. Choose another model or a route.", seen.strictID, seen.strictWhy)}
	case seen.strictID != "" && !seen.strictFound:
		return &llm.NoRoute{Reason: fmt.Sprintf("Oni knows no model %s. Choose one from the model list, or a route.", seen.strictID)}
	case seen.locked:
		return lockedProblem()
	case seen.wrongProtocol:
		return &llm.NoRoute{Reason: fmt.Sprintf("This request uses what only a provider speaking %s can honour, and none is available. Add such a provider in Oni.", protocolName(plan.Protocol))}
	case seen.pictures:
		return &llm.NoRoute{Reason: r.noPictureModel(plan, seen), NoVision: true}
	case seen.localOnly:
		return &llm.NoRoute{Reason: "No model on this computer can take this request." + seen.nearestSaid() + " Start a model in llama.cpp, or allow models that are not local."}
	case seen.listed:
		return &llm.NoRoute{Reason: "None of the models in this route can take this request now." + seen.nearestSaid() + " Check in Oni which are resting, switched off or missing a key."}
	}
	return &llm.NoRoute{Reason: "No model can take this request now." + seen.nearestSaid() + " Add or switch on a provider in Oni, or start a model on this computer."}
}

// nearestSaid is the sentence naming what kept the nearest model out, empty
// when no model came close.
func (seen noCandidate) nearestSaid() string {
	if seen.nearest == "" {
		return ""
	}
	return " " + seen.nearest + "."
}

func protocolName(k proto.Kind) string {
	switch k {
	case proto.Anthropic:
		return "Anthropic Messages"
	case proto.Responses:
		return "OpenAI Responses"
	case proto.Chat:
		return "OpenAI Chat Completions"
	}
	return string(k)
}

// noPictureModel says that no model that reads pictures can take a
// request with pictures, why not for the nearest one, and what to add.
func (r *Router) noPictureModel(plan Plan, seen noCandidate) string {
	var b strings.Builder
	switch {
	case seen.listed:
		fmt.Fprintf(&b, "None of the models in route %s reads pictures, and this request carries pictures.", plan.label())
	case seen.localOnly:
		b.WriteString("No model on this computer reads pictures, and this request carries pictures.")
	default:
		b.WriteString("No model in use reads pictures, and this request carries pictures.")
	}
	if seen.visionNearest != "" {
		b.WriteString(" " + seen.visionNearest + ".")
	}
	switch {
	case seen.listed:
		b.WriteString(" Add a model that reads pictures to the route, or ask Auto.")
	case seen.localOnly:
		b.WriteString(" Start llama.cpp with a model that reads pictures and its projector (--mmproj).")
	default:
		b.WriteString(" Add a provider with a model that reads pictures (a Codex or Claude sign-in reads them), set Vision on a model you know reads them, or start llama.cpp with such a model and its projector (--mmproj).")
	}
	return b.String()
}

// firstVision is p's first model that reads pictures, nil for none.
func firstVision(p *catalog.Provider) *catalog.Model {
	for i := range p.Models {
		if p.Models[i].Vision {
			return &p.Models[i]
		}
	}
	return nil
}

func userImages(req llm.Request) bool {
	return slices.ContainsFunc(req.Messages, func(m llm.Message) bool { return m.Role == llm.RoleUser && len(m.Images) > 0 })
}

func toolImages(req llm.Request) bool {
	return slices.ContainsFunc(req.Messages, func(m llm.Message) bool { return m.Role == llm.RoleTool && len(m.Images) > 0 })
}

// restBook is every rest in force, by provider and model; "" is the whole
// provider.
type restBook map[string]map[string]ledger.Cooldown

func (r *Router) rests(now time.Time) (restBook, error) {
	all, err := r.opts.Ledger.Cooldowns(now)
	if err != nil {
		return nil, err
	}
	book := make(restBook)
	for _, rest := range all {
		if book[rest.Provider] == nil {
			book[rest.Provider] = make(map[string]ledger.Cooldown)
		}
		book[rest.Provider][rest.Model] = rest
	}
	return book, nil
}

func (b restBook) provider(id string) (ledger.Cooldown, bool) {
	rest, ok := b[id][""]
	return rest, ok
}

func (b restBook) model(provider, model string) (ledger.Cooldown, bool) {
	rest, ok := b[provider][model]
	return rest, ok
}
