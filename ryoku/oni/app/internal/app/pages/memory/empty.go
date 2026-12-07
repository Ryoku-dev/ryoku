package memory

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/memoryui"
	"ryoku/oni/app/internal/protocol"
)

// the plaques the empty states offer
type emptyActs struct {
	turnOn, add, projects, teams, clear, retry, settings kit.Plaque
	// why the last Try again failed, shown under the empty state
	failed string
}

func (acts *emptyActs) handle(gtx layout.Context, e *env.Env, p *Page) {
	if acts.turnOn.Clicked(gtx) {
		e.SetSettings(map[string]any{"memory": map[string]any{"asked": true, "use": true, "learn": true}}, func(err error) {
			if err != nil {
				e.Report(err)
				return
			}
			e.Notify(i18n.T("Memory is on. Rashin starts with your next conversation."))
		})
	}
	if acts.add.Clicked(gtx) {
		p.AddMemory()
	}
	if acts.projects.Clicked(gtx) {
		e.Navigate(protocol.TabProjects, "")
	}
	if acts.teams.Clicked(gtx) && e.NavigateTeams != nil {
		e.NavigateTeams(env.TeamsPlace{Tab: protocol.TabTeams})
	}
	if acts.clear.Clicked(gtx) {
		p.search.SetText("")
	}
	if acts.retry.Clicked(gtx) && !acts.retry.Busy {
		acts.retry.Busy = true
		var result protocol.MemoryEngineTest
		e.Call(protocol.MMemoryEngineTest, protocol.MemoryEngineParams{Engine: memoryStatus(e).Engine}, &result, func(err error) {
			switch {
			case err != nil:
				acts.retry.Busy, acts.failed = false, err.Error()
			case !result.OK:
				acts.retry.Busy, acts.failed = false, result.Detail
			default:
				// the test publishes nothing, so the page asks for the status the engine now has
				acts.failed = ""
				var status protocol.MemoryStatus
				e.Call(protocol.MMemoryStatus, protocol.Empty{}, &status, func(err error) {
					acts.retry.Busy = false
					if err != nil {
						e.Report(err)
						return
					}
					e.Store.SetMemoryStatus(status)
				})
			}
		})
	}
	if acts.settings.Clicked(gtx) {
		e.OpenSettings("memory")
	}
}

func (acts *emptyActs) plaque(plaque *kit.Plaque, kind kit.PlaqueKind, label string) *kit.Plaque {
	plaque.Kind, plaque.Label = kind, label
	return plaque
}

// the page stands empty when memory is off with nothing kept, when nothing was ever remembered, or when the engine can't be reached and nothing is cached
func (p *Page) pageEmpty(e *env.Env, status protocol.MemoryStatus) (layout.Widget, bool) {
	th, acts := e.Theme, &p.empty
	settings := e.Snapshot().Settings.Memory
	stored := status.Counts.All + status.Counts.Suggested + status.Counts.Replaced + status.Counts.Blocked
	var empty kit.Empty
	switch {
	case p.panel.editor.IsOpen() || stored > 0:
		return nil, false
	case status.EngineState == protocol.EngineUnreachable:
		name, address := memoryui.EngineName(status.Engine), settings.Honcho.URL
		if status.Engine == protocol.MemoryHindsight {
			address = settings.Hindsight.URL
		}
		body := i18n.Tf("Rashin couldn't reach %s: %s. Start it, or switch back to Built in in Settings.", name, status.EngineDetail)
		if address != "" {
			body = i18n.Tf("Rashin couldn't reach %s at %s: %s. Start it, or switch back to Built in in Settings.", name, address, status.EngineDetail)
		}
		if acts.failed != "" {
			body += " " + i18n.Tf("It still doesn't answer: %s", acts.failed)
		}
		empty = kit.Empty{
			Icon:  look.Icon.Warning,
			Title: i18n.Tf("Can't reach %s", name),
			Body:  body,
			Actions: []*kit.Plaque{
				acts.plaque(&acts.retry, kit.PlaqueTonal, i18n.T("Try again")),
				acts.plaque(&acts.settings, kit.PlaqueQuiet, i18n.T("Settings")),
			},
		}
	case !memoryOn(settings):
		empty = kit.Empty{
			Icon:    look.Icon.Memory,
			Title:   i18n.T("Memory is off"),
			Body:    i18n.T("Turn it on and Rashin remembers what helps, on this computer."),
			Actions: []*kit.Plaque{acts.plaque(&acts.turnOn, kit.PlaqueGold, i18n.T("Turn on memory"))},
		}
	default:
		empty = kit.Empty{
			Icon:    look.Icon.Memory,
			Title:   i18n.T("Nothing remembered yet"),
			Body:    i18n.T("Rashin remembers after a conversation goes quiet, or when you add something here."),
			Actions: []*kit.Plaque{acts.plaque(&acts.add, kit.PlaqueGold, i18n.T("Add memory"))},
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return empty.Layout(gtx, th.Theme) })
	}, true
}

// a filter or a search that shows nothing says what would show there
func (p *Page) layoutListEmpty(gtx layout.Context, e *env.Env) layout.Dimensions {
	th, acts := e.Theme, &p.empty
	empty := kit.Empty{Icon: look.Icon.Memory}
	switch query := p.search.Text(); {
	case query != "":
		empty.Icon = look.Icon.Search
		empty.Title = i18n.Tf("Nothing matches \"%s\"", query)
		empty.Body = i18n.T("Try another word.")
		empty.Actions = []*kit.Plaque{acts.plaque(&acts.clear, kit.PlaqueQuiet, i18n.T("Clear search"))}
	case p.place.Filter == env.MemoryAbout:
		empty.Title = i18n.T("Nothing about you yet")
		empty.Body = i18n.T("What you tell Rashin about yourself shows here.")
		empty.Actions = []*kit.Plaque{acts.plaque(&acts.add, kit.PlaqueTonal, i18n.T("Add memory"))}
	case p.place.Filter == env.MemoryProjects:
		empty.Title = i18n.T("No project memories yet")
		empty.Body = i18n.T("What Rashin learns in a project stays with that project.")
		empty.Actions = []*kit.Plaque{acts.plaque(&acts.projects, kit.PlaqueTonal, i18n.T("Open Projects"))}
	case p.place.Filter == env.MemoryTeams:
		empty.Title = i18n.T("No team memories yet")
		empty.Body = i18n.T("What a team learns between its runs shows here.")
		empty.Actions = []*kit.Plaque{acts.plaque(&acts.teams, kit.PlaqueTonal, i18n.T("Open Teams"))}
	case p.place.Filter == env.MemorySuggested:
		empty.Title = i18n.T("Nothing waiting")
		empty.Body = i18n.T("Suggestions from teams and imports wait here for you.")
	case p.place.Filter == env.MemoryReplaced:
		empty.Title = i18n.T("Nothing replaced")
		empty.Body = i18n.Tf("A fact a newer one replaced waits here for %d days.", protocol.MemoryReplacedDays)
	default:
		empty.Title = i18n.T("Nothing remembered yet")
		empty.Body = i18n.T("Rashin remembers after a conversation goes quiet.")
	}
	return layout.Inset{Top: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return empty.Layout(gtx, th.Theme) })
}
