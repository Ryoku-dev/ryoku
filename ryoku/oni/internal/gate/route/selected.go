package route

import (
	"fmt"
	"strings"

	"ryoku/oni/internal/gate/catalog"
)

// AutoListLimit is the most models a provider may list and still have all
// of them route automatically while the person selected none of them. A
// longer listing, such as a service's whole menu, routes only the models
// the person selected.
const AutoListLimit = 20

// automatic is which of p's models an automatic order may use: the models
// the person selected (a favourite, or a model with a setting from
// gate.model.set), or, when none is selected, every listed model of a
// provider that lists at most AutoListLimit. all reports the second case.
// A harness sign-in spends a subscription's allowance, so its models route
// automatically only once selected. Named routes and strict model ids do
// not ask it.
func (r *Router) automatic(p *catalog.Provider) (selected map[string]bool, all bool) {
	selected = map[string]bool{}
	if r.opts.Selected != nil {
		for _, id := range r.opts.Selected() {
			if model, ok := strings.CutPrefix(id, p.ID+"/"); ok && model != "" {
				selected[model] = true
			}
		}
	}
	for model := range p.Settings {
		selected[model] = true
	}
	return selected, len(selected) == 0 && len(p.Models) <= AutoListLimit && p.Protocol != catalog.ProtocolACP
}

// automaticNote is the one sentence a provider view gives on which of its
// models route automatically, empty when all of them do.
func (r *Router) automaticNote(p *catalog.Provider) string {
	selected, all := r.automatic(p)
	if all {
		return ""
	}
	n := 0
	for i := range p.Models {
		if selected[p.Models[i].ID] {
			n++
		}
	}
	switch {
	case n == 0 && p.Protocol == catalog.ProtocolACP:
		return "It spends your subscription, so none of its models routes automatically until you mark the ones to use as favourites or give them a setting."
	case n == 0:
		return fmt.Sprintf("It lists %d models, so none routes automatically until you mark the ones to use as favourites or give them a setting.", len(p.Models))
	case n == 1:
		return "Only the one model you selected routes automatically."
	}
	return fmt.Sprintf("Only the %d models you selected route automatically.", n)
}
