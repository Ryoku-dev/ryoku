package installerplan

import "path"

// DeliveryFirstLogin marks a choice that already ships with the desktop and
// is switched on at the primary user's first desktop login. Choosing it only
// leaves an empty marker file in that user's state home.
const DeliveryFirstLogin = "first-login"

// SelectedFirstLogin returns the chosen first-login components in catalogue
// order.
func (p EditionPlan) SelectedFirstLogin(selected map[string]bool) []string {
	var ids []string
	for _, item := range p.Components() {
		if item.Available && item.Component.Delivery == DeliveryFirstLogin && componentSelected(item, selected) {
			ids = append(ids, item.Component.ID)
		}
	}
	return ids
}

// FirstLoginMarker is the marker path for a first-login component, relative
// to the user's state home (${XDG_STATE_HOME:-$HOME/.local/state}).
func FirstLoginMarker(id string) string {
	return path.Join("ryoku", "first-login", id)
}
