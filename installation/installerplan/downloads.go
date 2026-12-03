package installerplan

// SelectedDownloads returns optional user applications in catalogue order.
func (p EditionPlan) SelectedDownloads(selected map[string]bool) []string {
	var ids []string
	for _, item := range p.Components() {
		if item.Available && item.Component.Delivery == "download" && componentSelected(item, selected) {
			ids = append(ids, item.Component.ID)
		}
	}
	return ids
}
