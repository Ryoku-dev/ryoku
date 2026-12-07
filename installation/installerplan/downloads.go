package installerplan

// DeliveryDownload marks an opt-in app fetched from its pinned upstream
// release into the primary user's home after installation.
const DeliveryDownload = "download"

// SelectedDownloads returns optional user applications in catalogue order.
func (p EditionPlan) SelectedDownloads(selected map[string]bool) []string {
	var ids []string
	for _, item := range p.Components() {
		if item.Available && item.Component.Delivery == DeliveryDownload && componentSelected(item, selected) {
			ids = append(ids, item.Component.ID)
		}
	}
	return ids
}
