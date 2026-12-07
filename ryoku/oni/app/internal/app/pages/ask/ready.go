package ask

import (
	"strings"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// why the next question would get no answer: a claim, one line about it, and Providers to change it
type answering struct {
	word   string
	tone   palette.Tone
	detail string
}

// said under a new ask only when the question would not be answered
type readiness struct {
	act kit.Plaque
}

func (r *readiness) trouble(e *env.Env, model string) (answering, bool) {
	snapshot := e.Snapshot()
	return whatFails(snapshot.Local, snapshot.Providers, snapshot.Settings.Providers.Models.RemoteFirst, model, env.ModelWords(e, model))
}

func (r *readiness) layout(gtx layout.Context, e *env.Env, state answering) layout.Dimensions {
	th := e.Theme
	r.act.Kind, r.act.Small, r.act.Label = kit.PlaqueTonal, true, i18n.T("Open providers")
	if r.act.Clicked(gtx) && e.OpenSettings != nil {
		e.OpenSettings("providers")
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(kit.Claim(th.Theme, state.tone, state.word)),
		layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
		layout.Flexed(1, look.Paragraph(th, th.T.Detail, th.R.Fg2, state.detail)),
		layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return r.act.Layout(gtx, th.Theme) }),
	)
}

// local comes first, as the routes do: Rashin's own model, then a server on this computer, then the free providers;
// the line speaks only when the one that would answer can't, a ready or resting model says nothing
func whatFails(local protocol.LocalResult, providers []protocol.ProviderInfo, remoteFirst bool, model, name string) (answering, bool) {
	if pinned(model) {
		return pinnedFails(local, providers, model, name)
	}
	server, remote := false, 0
	for _, provider := range providers {
		if !provider.Enabled || provider.Available == 0 || provider.ID == protocol.ProviderRashinModels {
			continue
		}
		switch {
		case !provider.Local:
			remote++
		case provider.Running:
			server = true
		}
	}
	if remoteFirst && remote > 0 {
		return answering{}, false
	}
	stand, _ := env.LocalStand(local)
	switch stand {
	case env.LocalReady, env.LocalStarting, env.LocalStopping, env.LocalResting:
		return answering{}, false
	}
	switch {
	case server:
		return answering{}, false
	case stand == env.LocalFailed && remote > 0:
		return answering{word: i18n.T("The local model failed"), tone: palette.Failed, detail: i18n.T("Free providers answer meanwhile.")}, true
	case stand == env.LocalFailed:
		return answering{word: i18n.T("The local model failed"), tone: palette.Failed, detail: i18n.T("Providers shows why and how to start it again.")}, true
	case remote == 0:
		return answering{word: i18n.T("Nothing can answer"), tone: palette.Attention, detail: i18n.T("Get a local model, or add a free key.")}, true
	}
	return answering{}, false
}

// a model the reader picked answers alone, so the line is about that model and nothing else
func pinnedFails(local protocol.LocalResult, providers []protocol.ProviderInfo, model, name string) (answering, bool) {
	id, selected, _ := strings.Cut(model, "/")
	unavailable := answering{
		word: i18n.T("Cannot answer now"), tone: palette.Attention,
		detail: i18n.Tf("%s is not available. Pick another model, or open Providers.", name),
	}
	for _, provider := range providers {
		if provider.ID != id || !provider.Enabled {
			continue
		}
		if id == protocol.ProviderRashinModels {
			for _, own := range local.Models {
				if own.ID != selected || own.State != protocol.LocalInstalled {
					continue
				}
				switch local.Runtime.State {
				case protocol.RuntimeMissing, protocol.RuntimeTooOld, protocol.RuntimeFailed:
					return unavailable, true
				}
				return answering{}, false
			}
			return unavailable, true
		}
		if provider.Available > 0 && (!provider.Local || provider.Running) {
			return answering{}, false
		}
		return unavailable, true
	}
	return unavailable, true
}
