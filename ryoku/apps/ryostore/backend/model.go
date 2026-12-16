// Ryostore normalizes every product catalogue into one JSON contract the
// Quickshell app renders without per-category data models. These types are that
// contract; their field names and JSON tags match docs/store.md.
package main

// Catalog is one probe of every registered provider: the categories with their
// derived counts and the flat item list, plus an offline flag raised whenever a
// source is serving cached data or failed to load.
type Catalog struct {
	GeneratedAt string `json:"generatedAt"`
	Revision    string `json:"revision,omitempty"`
	// WindowManager is the provider this catalogue was built against, so a
	// snapshot records which desktop its per-item availability answers belong
	// to. Empty when no provider could be detected.
	WindowManager string     `json:"windowManager,omitempty"`
	Offline       bool       `json:"offline"`
	Categories    []Category `json:"categories"`
	Items         []Item     `json:"items"`
	// the machine the tier advice on Items was worked out for
	Machine Machine `json:"machine"`
}

// Category is one product kind. Count and InstalledCount are derived by
// BuildCatalog once its provider settles; Offline, CachedAt, and Error carry the
// source's fetch state so the UI can draw an honest running head.
type Category struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Group          string `json:"group"`
	Description    string `json:"description"`
	Count          int    `json:"count"`
	InstalledCount int    `json:"installedCount"`
	Offline        bool   `json:"offline,omitempty"`
	CachedAt       string `json:"cachedAt,omitempty"`
	Error          string `json:"error,omitempty"`
}

// Item is one specimen. Its state is explicit: Installed for an owned item,
// Active or Enabled for the refinement a worn rice or running plugin adds,
// InstalledCount/TotalCount for a partial bundle, UpdateAvailable when a newer
// store-managed version exists, and DownloadPaused when the source has paused
// new downloads (the item stays listed and removable). Unavailable is the same
// shape for a different cause: the product names a window manager other than the
// running one, so it is listed and removable but never offered as installable.
// Metadata carries category-specific facts and stays nil for a provider that has
// none.
type Item struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	// Source names the store the item comes from (an id from `ryostore sources
	// list`) and SourceName its display name; UserSource marks a store the user
	// added. Official says Ryoku-dev org members made the item's Ryoku-side
	// content (the registry entry's `official`, or a built-in that ships with
	// Ryoku); otherwise it is community-made. UpstreamTracked says the store's
	// upstream bot keeps the item in sync with its upstream. A store the user
	// added never earns either flag, whatever its registry entry says.
	Source          string `json:"source"`
	SourceName      string `json:"sourceName"`
	UserSource      bool   `json:"userSource"`
	Official        bool   `json:"official"`
	UpstreamTracked bool   `json:"upstreamTracked"`
	// InstalledFrom names the source whose copy of this category/id is
	// installed when that is not this item's source: one copy runs at a time,
	// so installing this one is refused until the other is removed.
	InstalledFrom       string `json:"installedFrom,omitempty"`
	Name                string `json:"name"`
	Summary             string `json:"summary,omitempty"`
	Description         string `json:"description,omitempty"`
	Art                 string `json:"art,omitempty"`
	ArtRaw              string `json:"artRaw,omitempty"`
	Author              string `json:"author,omitempty"`
	Version             string `json:"version,omitempty"`
	Manifest            string `json:"manifest,omitempty"`
	ManifestSHA256      string `json:"manifestSha256,omitempty"`
	InstalledVersion    string `json:"installedVersion,omitempty"`
	Compatibility       string `json:"compatibility,omitempty"`
	DownloadPauseReason string `json:"downloadPauseReason,omitempty"`
	Accent              string `json:"accent,omitempty"`
	Initials            string `json:"initials,omitempty"`
	Surface             string `json:"surface,omitempty"`
	// Upstream and Discord carry the product's provenance links from the
	// registry entry: the project's home (always present) and an optional
	// community invite. The app renders them as icon actions on the detail page.
	Upstream           string             `json:"upstream,omitempty"`
	Discord            string             `json:"discord,omitempty"`
	Screenshots        []string           `json:"screenshots,omitempty"`
	Previews           []ComponentPreview `json:"previews,omitempty"`
	Tags               []string           `json:"tags,omitempty"`
	Kind               string             `json:"kind,omitempty"`
	License            string             `json:"license,omitempty"`
	Stars              int                `json:"stars,omitempty"`
	VerificationStatus string             `json:"verificationStatus,omitempty"`
	ListedAt           string             `json:"listedAt,omitempty"`
	Installed          bool               `json:"installed"`
	Active             bool               `json:"active"`
	Enabled            bool               `json:"enabled"`
	InstalledCount     int                `json:"installedCount"`
	TotalCount         int                `json:"totalCount"`
	UpdateAvailable    bool               `json:"updateAvailable"`
	DownloadPaused     bool               `json:"downloadPaused"`
	// RequiredWindowManager is the window manager the product was authored for,
	// empty when it runs on any; RequiredPackageManagers the package managers
	// (editions) it runs on, empty for all. Unavailable says this host cannot run
	// it and UnavailableReason carries the catalogue's human note, if it wrote
	// one. UnavailableEdition names the cause: set when it is this edition (its
	// package manager, or a bundle with no part to offer here), clear when it is
	// the window manager.
	RequiredWindowManager   string           `json:"requiredWindowManager,omitempty"`
	RequiredPackageManagers []string         `json:"requiredPackageManagers,omitempty"`
	Unavailable             bool             `json:"unavailable"`
	UnavailableEdition      bool             `json:"unavailableEdition,omitempty"`
	UnavailableReason       string           `json:"unavailableReason,omitempty"`
	HasSettings             bool             `json:"hasSettings,omitempty"`
	Metadata                map[string]any   `json:"metadata,omitempty"`
	Provides                *ProductProvides `json:"provides,omitempty"`
	Settings                *ShellSettings   `json:"settings,omitempty"`
	// PartGates lists each part written for one window manager: a contribution
	// by its kind and id, or the bar and full desktop as kind "bar" under the
	// item's own id, as its previews name it. The item stays installable; a part
	// marked unavailable cannot be selected here.
	PartGates []PartGate `json:"partGates,omitempty"`
	// Parts is the registry's summary of each part a subshell installs on its
	// own, Widgets each desktop widget set's roster labels by row id, and
	// InstalledParts the installed part keys of an item installed in parts
	// (absent while installed means the whole item).
	Parts          map[string]ProductPartSummary   `json:"parts,omitempty"`
	Widgets        map[string][]ProductWidgetLabel `json:"widgets,omitempty"`
	InstalledParts []string                        `json:"installedParts,omitempty"`
	// advice only, install and apply still work
	NotRecommended bool `json:"notRecommended,omitempty"`
	// Unstable marks the unstable version a stable machine is offered for an
	// item that has no stable one yet; the UI warns before installing it.
	Unstable bool `json:"unstable,omitempty"`
}

// PartGate is one gated part's availability, read like the item's own.
type PartGate struct {
	Kind                  string `json:"kind"`
	ID                    string `json:"id"`
	RequiredWindowManager string `json:"requiredWindowManager"`
	Unavailable           bool   `json:"unavailable"`
	UnavailableReason     string `json:"unavailableReason,omitempty"`
}

// SourceState is a provider's fetch outcome: whether it fell back to cached data
// (Offline) and the timestamp of that cache (CachedAt). BuildCatalog folds it
// onto the item's Category, and Cache.Fetch returns it for a single fetch.
type SourceState struct {
	Offline  bool   `json:"offline,omitempty"`
	CachedAt string `json:"cachedAt,omitempty"`
}
