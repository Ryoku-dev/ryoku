// ryostore is the Go data plane for the Ryostore app: it normalizes every
// product catalogue into one JSON contract and installs items without
// activating them. The Quickshell front end shells out to these subcommands.
//
//	ryostore catalog [--refresh] [--category <id> [--installed]]   normalized catalogue, JSON
//	ryostore install <category> <id> [--source <id>] [--from <dir>]  install-only, no activation
//	ryostore remove <category> <id> [--source <id>]  receipt-owned removal
//	ryostore sources list|add|remove|enable|disable  the stores the catalogue reads
//	ryostore new <kind> <name>                       a new addition in its own folder
//	ryostore test <folder> [--check|--done|--remove]  check it and put it on this machine
//	ryostore submit <folder|rice>                    open its pull request
//
// A full catalog answers from a disk snapshot so every launch after the first is
// instant; --refresh rebuilds it live. --category always probes live, and
// --installed answers with only what this computer has, for Settings.
//
// The internal namespace holds calls the extras actuator and Settings make
// directly; later tasks register those subcommands under it.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

func main() {
	scrubQuickshellCrashEnv()
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "ryostore:", err)
		os.Exit(1)
	}
}

// dispatch routes one command. It returns an error for every bad invocation so
// the caller reports one useful line and exits nonzero.
func dispatch(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("no command; expected catalog, install, remove, check, sources, open, settings, new, test, submit, or internal")
	}
	switch args[0] {
	case "catalog":
		// the store offers subshells alone, but a design installed from an older catalogue is
		// still on this computer and still the reader's to use
		if slices.Contains(args, "--installed") {
			return runInstalled(os.Stdout, providers(), args[1:])
		}
		return runCatalog(os.Stdout, browseProviders(providers()), args[1:])
	case "install":
		return runInstall(providers(), args[1:])
	case "remove":
		return runRemove(providers(), args[1:])
	case "run":
		return runItemApp(args[1:])
	case "warm":
		return runWarm(args[1:])
	case "check":
		return runCheck(os.Stdout, browseProviders(providers()))
	case "sources":
		return runSources(os.Stdout, args[1:])
	case "open":
		return runOpen(args[1:])
	case "settings":
		return runSettings(args[1:])
	case "new", "test", "submit":
		return runContribute(args)
	case "internal":
		return runInternal(args[1:])
	default:
		return fmt.Errorf("unknown command %q; expected catalog, install, remove, check, sources, warm, open, settings, new, test, submit, or internal", args[0])
	}
}

// snapshotPath is the instant-launch catalogue snapshot. With stores the user
// added it is keyed by the set of enabled stores, so adding, removing or
// turning one off never serves another set's catalogue.
func snapshotPath() string {
	key := ""
	if config, err := readSourcesConfig(); err == nil {
		key = enabledSourcesKey(config)
	}
	if key == "" {
		return filepath.Join(catalogCacheDir(), "catalog.json")
	}
	return filepath.Join(catalogCacheDir(), "catalog-"+key+".json")
}

// encodeSnapshot renders a catalogue for the store: previews already in the
// cache become local file:// paths (no downloads, so the catalogue stays
// instant); the detached `warm` command fills the rest, so the next open renders
// from disk with no network image loads to abort at close.
func encodeSnapshot(cat Catalog) ([]byte, error) {
	rewriteCachedAssets(cat.Items)
	data, err := json.Marshal(cat)
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// writeSnapshot stores an encoded catalogue as the launch snapshot. Best effort:
// a failed write only costs the next launch its instant render.
func writeSnapshot(data []byte) {
	_ = atomicWrite(snapshotPath(), data, 0o644)
}

const catalogSnapshotMaxAge = 2 * time.Minute

func snapshotFresh(data []byte, now time.Time) bool {
	var snapshot struct {
		GeneratedAt string `json:"generatedAt"`
	}
	if json.Unmarshal(data, &snapshot) != nil {
		return false
	}
	generated, err := time.Parse(time.RFC3339, snapshot.GeneratedAt)
	return err == nil && !generated.After(now) && now.Sub(generated) < catalogSnapshotMaxAge
}

func runCatalog(w io.Writer, provs []Provider, args []string) error {
	refresh := false
	category := ""
	haveCategory := false
	rest := args
	for len(rest) > 0 {
		switch rest[0] {
		case "--refresh":
			refresh = true
			rest = rest[1:]
		case "--category":
			if len(rest) < 2 {
				return fmt.Errorf("--category needs a category id")
			}
			category = rest[1]
			haveCategory = true
			rest = rest[2:]
		default:
			return fmt.Errorf("unknown catalog flag %q", rest[0])
		}
	}
	ctx := context.Background()
	if haveCategory {
		if category == "" {
			return fmt.Errorf("--category needs a non-empty id")
		}
		p, ok := providerFor(provs, category)
		if !ok {
			return fmt.Errorf("unknown category %q", category)
		}
		// A single-category probe is a subset of the store, never the snapshot.
		cat := BuildCatalog(ctx, catalogProviders(ctx, []Provider{p}, refresh), refresh)
		cat.Revision = catalogRevision(cat)
		return json.NewEncoder(w).Encode(cat)
	}
	// The full catalogue is snapshotted so a launch is instant and works offline;
	// the store's refresh button (--refresh) rebuilds it live and rewrites it.
	snapshot := snapshotPath()
	if !refresh {
		// A healthy snapshot answers instantly. One flagged offline came from a
		// transient source failure; serving it again pins the store to "offline"
		// forever, so fall through to a live rebuild that self-heals once the
		// source is reachable. A rebuild that still fails falls back to the same
		// cache, so this never does worse than serving the snapshot. A snapshot
		// built under another window manager is stale the same way: it answers
		// which products run here, and after a compositor switch that answer is
		// the old one.
		// the tier advice is per machine too, so a memory or GPU change rebuilds it
		if data, err := os.ReadFile(snapshot); err == nil && len(data) > 0 && snapshotFresh(data, time.Now()) && !snapshotOffline(data) && !snapshotCategoryFailed(data) && !snapshotForeignWindowManager(data) && !snapshotMachineChanged(data) && !snapshotProviderMismatch(data, provs) && !snapshotFlatpakRemoteMismatch(data, provs) {
			var cat Catalog
			if json.Unmarshal(data, &cat) == nil {
				if encoded, err := encodeSnapshot(cat); err == nil {
					data = encoded
				}
			}
			_, err := w.Write(data)
			return err
		}
	}
	cat := BuildCatalog(ctx, catalogProviders(ctx, provs, refresh), refresh)
	cat.Revision = catalogRevision(cat)
	data, err := encodeSnapshot(cat)
	if err != nil {
		return err
	}
	// Only snapshot a catalogue that produced items, so a failed first fetch is
	// retried live next launch instead of caching an empty store.
	if len(cat.Items) > 0 {
		writeSnapshot(data)
		// A freshly built catalogue is the baseline the user is now looking at,
		// so acknowledge it: the refresh dot stays clear until upstream advances.
		writeSeenRevision(cat.Revision)
	}
	_, err = w.Write(data)
	return err
}

// installedCatalog is one category's installed items, their pictures read from disk when the
// cache holds them.
func installedCatalog(ctx context.Context, provs []Provider, category string) (Catalog, error) {
	p, ok := providerFor(provs, category)
	if !ok {
		return Catalog{}, fmt.Errorf("unknown category %q", category)
	}
	cat := BuildCatalog(ctx, catalogProviders(ctx, []Provider{p}, false), false)
	cat.Items = slices.DeleteFunc(cat.Items, func(item Item) bool { return !item.owned() })
	for i := range cat.Categories {
		cat.Categories[i].Count = len(cat.Items)
	}
	cat.Revision = catalogRevision(cat)
	rewriteCachedAssets(cat.Items)
	return cat, nil
}

func runInstalled(w io.Writer, provs []Provider, args []string) error {
	category := ""
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--installed":
		case args[i] == "--category" && i+1 < len(args):
			i++
			category = args[i]
		default:
			return fmt.Errorf("catalog --installed takes only --category <id>, not %q", args[i])
		}
	}
	if category == "" {
		return fmt.Errorf("catalog --installed needs --category <id>")
	}
	cat, err := installedCatalog(context.Background(), provs, category)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(w).Encode(cat); err != nil {
		return err
	}
	if slices.ContainsFunc(cat.Items, hasRemoteAssets) {
		startWarm(category)
	}
	return nil
}

func hasRemoteAssets(item Item) bool {
	if !shouldWarmAssets(item) {
		return false
	}
	if remoteAsset(item.Art) {
		return true
	}
	return slices.ContainsFunc(galleries(item), func(shots []string) bool { return slices.ContainsFunc(shots, remoteAsset) })
}

// startWarm fetches the missing pictures behind the caller's back, so the next read of the
// category draws from disk. A variable so tests start no process.
var startWarm = func(category string) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(self, "warm", "--category", category)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

func snapshotProviderMismatch(data []byte, provs []Provider) bool {
	var s struct {
		Categories []struct {
			ID string `json:"id"`
		} `json:"categories"`
	}
	if json.Unmarshal(data, &s) != nil || len(s.Categories) != len(provs) {
		return true
	}
	for i, p := range provs {
		if s.Categories[i].ID != p.Category().ID {
			return true
		}
	}
	return false
}

func snapshotFlatpakRemoteMismatch(data []byte, provs []Provider) bool {
	var p flatpakProvider
	found := false
	for _, provider := range provs {
		if flatpak, ok := provider.(flatpakProvider); ok {
			p, found = flatpak, true
			break
		}
	}
	if !found {
		return false
	}
	var snapshot struct {
		Items []struct {
			Category          string         `json:"category"`
			Installed         bool           `json:"installed"`
			UnavailableReason string         `json:"unavailableReason"`
			Metadata          map[string]any `json:"metadata"`
		} `json:"items"`
	}
	if json.Unmarshal(data, &snapshot) != nil {
		return true
	}
	present := p.present()
	systemReason := "Flatpak is not installed on this system."
	checked := map[string]string{}
	if present {
		checked = p.remoteReasons(context.Background(), nil)
		_, systemReason = newFlatpakInstallation(checked)
	}
	for _, item := range snapshot.Items {
		if item.Category != flatpakCategory {
			continue
		}
		if !item.Installed {
			if item.UnavailableReason != systemReason {
				return true
			}
			continue
		}
		installation, ok := item.Metadata["installation"].(string)
		if !ok || !present {
			return true
		}
		if reason, ok := checked[installation]; ok {
			if reason != "" {
				return true
			}
		} else {
			checked[installation] = p.flathubRemoteReason(context.Background(), installation)
			if checked[installation] != "" {
				return true
			}
		}
	}
	return false
}

// snapshotOffline reports whether a cached catalogue was written while a source
// was failing, so a stale offline snapshot is retried live instead of pinning
// the store offline on every launch.
func snapshotOffline(data []byte) bool {
	var s struct {
		Offline bool `json:"offline"`
	}
	return json.Unmarshal(data, &s) == nil && s.Offline
}

// snapshotCategoryFailed reports whether a cached catalogue holds a category
// that failed to load. Like an offline snapshot it is rebuilt live: the failure
// may be gone (a source fixed, or this binary now reading a field an older one
// refused), and serving it again would keep that category empty until the user
// pressed refresh.
func snapshotCategoryFailed(data []byte) bool {
	var s struct {
		Categories []struct {
			Error string `json:"error"`
		} `json:"categories"`
	}
	if json.Unmarshal(data, &s) != nil {
		return false
	}
	for _, category := range s.Categories {
		if category.Error != "" {
			return true
		}
	}
	return false
}

// snapshotForeignWindowManager reports whether a cached catalogue was built
// against a window manager other than the running one. Its per-item availability
// answers belong to the desktop it was built on, so after a compositor switch the
// snapshot is rebuilt live instead of served. An unrecorded or undetectable
// manager is never foreign: nothing is rebuilt on a guess.
func snapshotForeignWindowManager(data []byte) bool {
	var s struct {
		WindowManager string `json:"windowManager"`
	}
	if json.Unmarshal(data, &s) != nil {
		return false
	}
	running := runningWindowManager()
	if s.WindowManager == "" || running == "" {
		return false
	}
	return !strings.EqualFold(s.WindowManager, running)
}

// cheap on every launch, the probe only reads meminfo and the DRM tree
func snapshotMachineChanged(data []byte) bool {
	var s struct {
		Machine *Machine `json:"machine"`
	}
	if json.Unmarshal(data, &s) != nil {
		return false
	}
	return s.Machine == nil || *s.Machine != probeMachine()
}

// runWarm is the detached background asset populator the store launches after a
// catalogue load: it pulls every preview and screenshot in the current snapshot
// into the cache without rewriting the catalogue snapshot, so the next
// open renders entirely from disk with no network image loads. Single-flight (a
// non-blocking lock) and idempotent, so repeated launches converge without
// duplicate downloads. With --category it fetches only what that category has
// installed, which is all Settings shows.
func runWarm(args []string) error {
	category := ""
	if len(args) == 2 && args[0] == "--category" {
		category = args[1]
	} else if len(args) != 0 {
		return fmt.Errorf("warm takes only --category <id>")
	}
	unlock, ok := warmLock()
	if !ok {
		return nil
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), warmBudget)
	defer cancel()
	if category != "" {
		cat, err := installedCatalog(ctx, providers(), category)
		if err != nil {
			return err
		}
		warmAssets(ctx, assetHTTPClient(), cat.Items)
		return nil
	}
	snapshot := snapshotPath()
	data, err := os.ReadFile(snapshot)
	if err != nil {
		return nil
	}
	var cat Catalog
	if err := json.Unmarshal(data, &cat); err != nil {
		return nil
	}
	warmAssets(ctx, assetHTTPClient(), cat.Items)
	// The snapshot may have been refreshed while artwork was downloading.
	// Only populate the asset cache; runCatalog resolves cached URLs on read.
	return nil
}

// runCheck probes the live registries (no asset downloads)
// and reports whether the catalogue has advanced past the last acknowledged
// revision, so the store lights its refresh dot only on a real ryostore
// change. It never writes the seen revision: only viewing the fresh catalogue
// (runCatalog) acknowledges it.
func runCheck(w io.Writer, provs []Provider) error {
	cat := BuildCatalog(context.Background(), catalogProviders(context.Background(), provs, true), true)
	cat.Revision = catalogRevision(cat)
	// The probe already built the catalogue live, so keep that build as the
	// launch snapshot. Installed state is local and never part of the revision,
	// so a part installed outside the store (Settings, a terminal) would
	// otherwise stay frozen as absent in the snapshot served on the next open.
	if data, err := encodeSnapshot(cat); err == nil && len(cat.Items) > 0 {
		writeSnapshot(data)
	}
	revision := cat.Revision
	seen := readSeenRevision()
	out := struct {
		Revision        string `json:"revision"`
		UpdateAvailable bool   `json:"updateAvailable"`
		Offline         bool   `json:"offline"`
	}{
		Revision:        revision,
		UpdateAvailable: seen != "" && !cat.Offline && revision != seen,
		Offline:         cat.Offline,
	}
	return json.NewEncoder(w).Encode(out)
}

// userSourceFlag reports whether a --source value names a store the user
// added; empty and the official ids mean the official stores.
func userSourceFlag(source string) bool {
	return source != "" && source != officialStoreID && source != legacyCatalogSourceID
}

func runInstall(provs []Provider, args []string) error {
	dither := false
	from := ""
	source := ""
	var only, parts []string
	rest := make([]string, 0, len(args))
	i := 0
	for i < len(args) {
		a := args[i]
		i++
		switch a {
		case "--dither":
			dither = true
		case "--from":
			if i < len(args) {
				from = args[i]
				i++
			}
		case "--source":
			if i < len(args) {
				source = args[i]
				i++
			}
		case "--only":
			if i < len(args) {
				for _, n := range strings.Split(args[i], ",") {
					if n = strings.TrimSpace(n); n != "" {
						only = append(only, n)
					}
				}
				i++
			}
		case "--part":
			if i >= len(args) {
				return fmt.Errorf("--part needs a part key")
			}
			parts = append(parts, args[i])
			i++
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) != 2 {
		return fmt.Errorf("install needs <category> <id>")
	}
	category, id := rest[0], rest[1]
	if retiredOffering(category, id) {
		return fmt.Errorf("%s/%s has been retired from RyoStore", category, id)
	}
	p, ok := providerFor(provs, category)
	if !ok {
		return fmt.Errorf("unknown category %q", category)
	}
	if len(parts) > 0 && (from != "" || len(only) > 0 || dither) {
		return fmt.Errorf("--part cannot be combined with --from, --only or --dither")
	}
	if userSourceFlag(source) {
		if from != "" || len(only) > 0 || dither {
			return fmt.Errorf("--source cannot be combined with --from, --only or --dither")
		}
		if !validUserSourceID(source) {
			return fmt.Errorf("invalid store source %q", source)
		}
		ctx := withProgress(context.Background(), newProgressReporter(os.Stderr))
		up, err := userSourceInstallProvider(ctx, source, category)
		if err != nil {
			return err
		}
		if err := installWithParts(ctx, up, id, parts); err != nil {
			return err
		}
		reportProgressNow(ctx, "apply", 1, 1)
		return nil
	}
	ctx := withProgress(context.Background(), newProgressReporter(os.Stderr))
	finish := func(err error) error {
		if err == nil {
			reportProgressNow(ctx, "apply", 1, 1)
		}
		return err
	}
	if from != "" {
		li, ok := p.(localInstaller)
		if !ok {
			return fmt.Errorf("category %q does not support --from", category)
		}
		return finish(li.InstallFrom(ctx, id, from))
	}
	if len(only) > 0 {
		if ci, ok := p.(componentInstaller); ok {
			return finish(ci.InstallComponents(ctx, id, only))
		}
	}
	if dither {
		if vi, ok := p.(variantInstaller); ok {
			return finish(vi.InstallVariant(ctx, id, true))
		}
	}
	var fresh bool
	if installCountsEnabled() {
		ctx = context.WithValue(ctx, installCountKey{category, id}, &fresh)
	}
	err := installWithParts(ctx, p, id, parts)
	if err == nil && fresh {
		recordInstallCount(category, id)
	}
	return finish(err)
}

// installWithParts installs the named parts through a provider that splits
// its items, or the whole item when no part is named.
func installWithParts(ctx context.Context, p Provider, id string, parts []string) error {
	if len(parts) == 0 {
		return p.Install(ctx, id)
	}
	installer, ok := p.(partInstaller)
	if !ok {
		return fmt.Errorf("category %q has no parts", p.Category().ID)
	}
	return installer.InstallParts(ctx, id, parts)
}

// localInstaller is a provider that can install a product from a local
// directory (the plugins provider, for `ryoku plugin add`).
type localInstaller interface {
	InstallFrom(ctx context.Context, id, dir string) error
}

// variantInstaller is a provider that offers install-time variants (the decors
// dither toggle). Providers that do not implement it ignore --dither.
type variantInstaller interface {
	InstallVariant(ctx context.Context, id string, dither bool) error
}

// componentInstaller is a provider that can install a named subset of a
// product's components (the bundles manual selection). Providers that do not
// implement it ignore --only.
type componentInstaller interface {
	InstallComponents(ctx context.Context, id string, only []string) error
}

// partInstaller is a provider whose items install and remove in parts (store
// subshells): `--part <key>`, repeatable, on install and remove.
type partInstaller interface {
	InstallParts(ctx context.Context, id string, parts []string) error
	RemoveParts(ctx context.Context, id string, parts []string) error
}

// runRemove removes one install. --source picks a store; without it the store
// whose copy is installed is found from its receipt, so an install from a
// store the user removed or turned off still goes.
func runRemove(provs []Provider, args []string) error {
	source := ""
	var parts []string
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--source" || args[i] == "--part" {
			if i+1 >= len(args) {
				return fmt.Errorf("%s needs a value", args[i])
			}
			if args[i] == "--source" {
				source = args[i+1]
			} else {
				parts = append(parts, args[i+1])
			}
			i++
			continue
		}
		rest = append(rest, args[i])
	}
	if len(rest) != 2 {
		return fmt.Errorf("remove needs <category> <id>")
	}
	category, id := rest[0], rest[1]
	var err error
	source, category, err = removalCategory(source, category, id)
	if err != nil {
		return err
	}
	p, ok := providerFor(provs, category)
	if !ok && (retiredCategory(category) || category == "barstyles") && len(parts) == 0 {
		if source == "" {
			if owners := productOwners(category, id); len(owners) == 1 {
				source = owners[0]
			}
		}
		return removeRetiredProduct(context.Background(), category, id, source)
	}
	if !ok {
		return fmt.Errorf("unknown category %q", category)
	}
	if source == "" && productIDPattern.MatchString(id) {
		if owners := productOwners(category, id); len(owners) == 1 && owners[0] != "" {
			source = owners[0]
		}
	}
	if len(parts) > 0 {
		if _, splits := p.(partInstaller); !splits {
			return fmt.Errorf("category %q has no parts", category)
		}
	}
	if userSourceFlag(source) {
		if !validUserSourceID(source) {
			return fmt.Errorf("invalid store source %q", source)
		}
		if len(parts) > 0 {
			whole, err := removeShellParts(context.Background(), source, category, id, parts)
			if err != nil || !whole {
				return err
			}
		}
		return removeUserSourceProduct(context.Background(), source, category, id)
	}
	if installer, splits := p.(partInstaller); splits && len(parts) > 0 {
		return installer.RemoveParts(context.Background(), id, parts)
	}
	return p.Remove(context.Background(), id)
}

// runInternal namespaces commands the extras actuator, Settings, the shell
// daemon and doctor call directly: the browse cache directory, this edition's
// bundle package table, an on-demand script installer path, the guest
// install/remove primitives, and the shells index. These are not public UI
// commands.
func runInternal(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("internal needs a subcommand")
	}
	switch args[0] {
	case "cache":
		fmt.Println(extrasCacheDir())
		return nil
	case "snapshot":
		fmt.Println(snapshotPath())
		return nil
	case "package-table":
		// Empty on pacman hosts, whose package names are the catalogue's.
		if path := ensureBundlePackageTable(context.Background(), newCache(), false); path != "" {
			fmt.Println(path)
		}
		return nil
	case "installer", "bundle":
		return fmt.Errorf("%s offerings have been retired from RyoStore", args[0])
	case "install-guest":
		if len(args) < 3 {
			return fmt.Errorf("internal install-guest needs <kind> <id>")
		}
		return installGuest(args[1], args[2])
	case "remove-guest":
		if len(args) < 3 {
			return fmt.Errorf("internal remove-guest needs <kind> <id>")
		}
		return removeGuest(args[1], args[2])
	case "apply-fastfetch":
		if len(args) != 2 {
			return fmt.Errorf("internal apply-fastfetch needs <id>")
		}
		return applyFastfetchStyle(args[1])
	case "shells-sync":
		return runShellsSyncCommand(os.Stdout, args[1:])
	case "shells-apply":
		switch len(args) {
		case 2:
			return applySubshellPreset(args[1])
		case 3:
			return applyItemPreset(args[1], args[2], os.Stdout)
		}
		return fmt.Errorf("internal shells-apply needs <id> [preset]")
	case "look-leave":
		if len(args) != 3 {
			return fmt.Errorf("internal look-leave needs <item> <preset>")
		}
		return leaveForSettings(args[1], args[2])
	case "look-undo":
		if len(args) != 1 {
			return fmt.Errorf("internal look-undo takes no arguments")
		}
		return undoSwitchLook()
	case "look-apply":
		if len(args) != 3 {
			return fmt.Errorf("internal look-apply needs <item> <preset>")
		}
		return applyLookPreset(args[1], args[2], os.Stdout)
	case "look-restore":
		if len(args) != 1 {
			return fmt.Errorf("internal look-restore takes no arguments")
		}
		return restoreLook()
	case "look-forget":
		if len(args) != 1 {
			return fmt.Errorf("internal look-forget takes no arguments")
		}
		return forgetLook()
	case "store-parts-off":
		if len(args) != 1 {
			return fmt.Errorf("internal store-parts-off takes no arguments")
		}
		return storePartsOff()
	case "shells-require":
		return runShellsRequireCommand(os.Stdout, args[1:])
	default:
		return fmt.Errorf("unknown internal command %q", args[0])
	}
}
