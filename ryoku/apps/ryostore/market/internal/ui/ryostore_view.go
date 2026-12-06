package ui

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	_ "golang.org/x/image/webp"

	"github.com/Ryoku-dev/ryomarket/internal/ryostore"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// RyostoreView is independent of the application catalogue and must be used
// only from the Gio event goroutine. invalidate may be called from any goroutine.
type RyostoreView struct {
	client                       *ryostore.Client
	invalidate                   func()
	results                      chan storeResult
	catalog                      ryostore.Catalog
	sources                      ryostore.SourceList
	loaded, busy, showingSources bool
	nextCatalogRefresh           time.Time
	sourcesLoaded                bool
	previewIndex                 int
	previewGroup                 int
	previewFull                  bool
	previewZoom                  float32
	previewPan                   f32.Point
	previewDragTag               struct{}
	previewDragging              bool
	previewPointer               pointer.ID
	previewDragPosition          f32.Point
	previewCache                 map[string]storeCachedPreview
	previewPending               map[string]bool
	previewQueue                 []storePreviewRequest
	previewActive                int
	previewResults               chan storePreviewResult
	previewClock                 uint64
	previewPixels                int64
	scroll                       NaturalScroll
	errorText                    string
	selected, pending            string
	pendingSource                string
	query                        kit.Search
	sourceURL, sourceName        kit.TextField
	installedOnly                kit.Toggle
	dither                       kit.Toggle
	list, galleryGroups          layout.List
	clicks                       map[string]*widget.Clickable
	progress                     chan storeProgress
	progressText                 string
	cancel                       context.CancelFunc
	batchPending                 bool
}

type storeResult struct {
	catalog *ryostore.Catalog
	sources *ryostore.SourceList
	err     error
	reload  bool
}

type storeProgress struct {
	item, stage string
	done, total int64
}

type storePreviewResult struct {
	url   string
	image image.Image
	err   error
}

// NewRyostoreView does not start a process. Call Load on first entry.
func NewRyostoreView(client *ryostore.Client, invalidate func()) *RyostoreView {
	if client == nil {
		client = ryostore.New("")
	}
	v := &RyostoreView{client: client, invalidate: invalidate, results: make(chan storeResult, 1), progress: make(chan storeProgress, 32), previewResults: make(chan storePreviewResult, 4), previewCache: make(map[string]storeCachedPreview), previewPending: make(map[string]bool), clicks: make(map[string]*widget.Clickable)}
	v.list.Axis = layout.Vertical
	v.galleryGroups.Axis = layout.Horizontal
	v.query.Placeholder = "Search store items"
	v.sourceURL.Label = "Source URL"
	v.sourceName.Label = "Name (optional)"
	v.installedOnly.Label = "Installed only"
	v.dither.Label = "Use dithered artwork"
	return v
}

// SetWayland selects the native backend for wheel delta conversion.
func (v *RyostoreView) SetWayland(wayland bool) {
	v.scroll.SetWayland(wayland)
}

// Open selects a deep-linked store section. Call on the Gio event goroutine.
// Legacy category links open the subshell catalogue.
func (v *RyostoreView) Open(section string) {
	v.showingSources = section == "sources"
	v.installedOnly.Value = section == "library"
	v.selected, v.pending, v.pendingSource, v.errorText = "", "", "", ""
	v.batchPending = false
	v.query.SetText("")
	v.previewIndex = 0
	v.previewGroup = 0
	v.previewFull = false
	v.list.Position = layout.Position{}
	if v.showingSources && !v.busy {
		v.loadSources()
	}
	if v.invalidate != nil {
		v.invalidate()
	}
}

func (v *RyostoreView) start(fn func() storeResult) {
	if v.busy {
		return
	}
	v.busy = true
	v.errorText = ""
	go func() {
		v.results <- fn()
		if v.invalidate != nil {
			v.invalidate()
		}
	}()
}

// Load refreshes the store snapshot when refresh is true.
const storeRefreshInterval = 2 * time.Minute

func (v *RyostoreView) Load(refresh bool) {
	if v.busy {
		return
	}
	v.nextCatalogRefresh = time.Now().Add(storeRefreshInterval)
	if refresh {
		for key, entry := range v.previewCache {
			if entry.err != nil {
				delete(v.previewCache, key)
			}
		}
	}
	v.start(func() storeResult {
		cat, err := v.client.Catalog(context.Background(), refresh, "")
		return storeResult{catalog: &cat, err: err}
	})
}

func (v *RyostoreView) loadSources() {
	v.start(func() storeResult {
		sources, err := v.client.Sources(context.Background())
		return storeResult{sources: &sources, err: err}
	})
}

func (v *RyostoreView) consume() {
	select {
	case result := <-v.results:
		v.busy = false
		v.cancel = nil
		v.progressText = ""
		if result.err != nil {
			if result.reload {
				v.Load(true)
			}
			v.errorText = result.err.Error()
			return
		}
		if result.catalog != nil {
			v.catalog = *result.catalog
			items := v.catalog.Items[:0]
			for _, item := range v.catalog.Items {
				if item.Category == "subshells" {
					items = append(items, item)
				}
			}
			v.catalog.Items = items
			v.loaded = true
		}
		if result.sources != nil {
			v.sources = *result.sources
			v.sourcesLoaded = true
		}
		if result.reload {
			if v.showingSources {
				v.loadSources()
			} else {
				v.Load(true)
			}
		}
	default:
	}
}

func (v *RyostoreView) loadPreview(raw string, thumbnail bool) {
	key := storePreviewKey(raw, thumbnail)
	if raw == "" || v.previewPending[key] {
		return
	}
	if _, ok := v.previewCache[key]; ok {
		return
	}
	request := storePreviewRequest{raw: raw, key: key, thumbnail: thumbnail}
	v.previewPending[key] = true
	if v.previewActive >= 4 {
		if len(v.previewQueue) < 128 {
			v.previewQueue = append(v.previewQueue, request)
		} else {
			delete(v.previewPending, key)
		}
		return
	}
	v.startPreview(request)
}

func (v *RyostoreView) startPreview(request storePreviewRequest) {
	v.previewActive++
	go func() {
		raw := request.raw
		result := storePreviewResult{url: request.key}
		u, err := url.Parse(raw)
		if err == nil {
			var r io.ReadCloser
			switch u.Scheme {
			case "", "file":
				if u.Scheme == "file" && u.Host != "" && u.Host != "localhost" {
					err = fmt.Errorf("unsupported file host")
				} else {
					path := raw
					if u.Scheme == "file" {
						path = u.Path
					}
					r, err = os.Open(path)
				}
			case "http", "https":
				client := http.Client{Timeout: 12 * time.Second}
				var response *http.Response
				response, err = client.Get(raw)
				if err == nil {
					if response.StatusCode != http.StatusOK {
						response.Body.Close()
						err = fmt.Errorf("preview returned %s", response.Status)
					} else {
						r = response.Body
					}
				}
			default:
				err = fmt.Errorf("unsupported preview URL")
			}
			if err == nil {
				var data []byte
				data, err = io.ReadAll(io.LimitReader(r, 8<<20+1))
				r.Close()
				if err == nil && len(data) > 8<<20 {
					err = fmt.Errorf("preview is too large")
				}
				if err == nil {
					var config image.Config
					config, _, err = image.DecodeConfig(bytes.NewReader(data))
					if err == nil && (config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 16000000) {
						err = fmt.Errorf("preview dimensions are too large")
					}
					if err == nil {
						result.image, _, err = image.Decode(bytes.NewReader(data))
						if err == nil && request.thumbnail {
							result.image = storeThumbnail(result.image)
						}
					}
				}
			}
		}
		result.err = err
		v.previewResults <- result
		if v.invalidate != nil {
			v.invalidate()
		}
	}()
}

func (v *RyostoreView) preview(gtx layout.Context, th *material.Theme, raw string, full bool) layout.Dimensions {
	bounds := gtx.Constraints.Max
	if !full {
		height := min(gtx.Dp(520), max(gtx.Dp(140), bounds.X*9/16))
		if entry, ok := v.previewCache[storePreviewKey(raw, false)]; ok && entry.err == nil {
			size := entry.image.Size()
			if size.X > 0 && size.Y > 0 {
				height = min(gtx.Dp(520), max(1, bounds.X*size.Y/size.X))
				bounds.X = min(bounds.X, max(1, height*size.X/size.Y))
			}
		}
		bounds.Y = height
	}
	return v.previewIn(gtx, th, raw, bounds, false)
}

func (v *RyostoreView) control(key string) *widget.Clickable {
	if v.clicks[key] == nil {
		v.clicks[key] = new(widget.Clickable)
	}
	return v.clicks[key]
}
func storeKey(item ryostore.Item) string {
	return item.Source + "\x00" + item.Category + "\x00" + item.ID
}
func (v *RyostoreView) selectedItem() *ryostore.Item {
	for i := range v.catalog.Items {
		if storeKey(v.catalog.Items[i]) == v.selected {
			return &v.catalog.Items[i]
		}
	}
	return nil
}
func storeInstalled(item ryostore.Item) bool {
	return item.Installed || item.Active || item.Enabled || item.InstalledCount > 0
}

func storeComponentsOnly(item ryostore.Item) bool {
	if components, known := item.Metadata["componentsOnly"].(bool); known {
		return components
	}
	if len(item.Parts) > 0 {
		_, desktop := item.Parts["desktop"]
		return !desktop
	}
	return false
}

func storeLegacy(item ryostore.Item) bool {
	legacy, _ := item.Metadata["legacyLayout"].(bool)
	return legacy
}

func storeCanInstallWhole(item ryostore.Item) bool {
	if storeComponentsOnly(item) {
		return false
	}
	if len(item.InstalledParts) == 0 {
		return true
	}
	_, offered := item.Parts["desktop"]
	return offered
}

func storeCanInstallBar(item ryostore.Item) bool {
	if !storeComponentsOnly(item) {
		return false
	}
	_, offered := item.Parts["bar"]
	if !offered {
		return false
	}
	for _, gate := range item.PartGates {
		if gate.Kind == "bar" && gate.Unavailable {
			return false
		}
	}
	return true
}

func (v *RyostoreView) apply(item ryostore.Item) {
	args := []string{"shells", "apply", item.ID}
	v.start(func() storeResult {
		out, err := exec.CommandContext(context.Background(), "ryoku-shell", args...).CombinedOutput()
		if err != nil {
			err = fmt.Errorf("apply %s: %w: %s", item.Name, err, strings.TrimSpace(string(out)))
		}
		return storeResult{err: err, reload: err == nil}
	})
}
func (v *RyostoreView) runInstall(ctx context.Context, item ryostore.Item, remove, dither bool) error {
	program := v.client.Executable
	if program == "" {
		program = "ryostore"
	}
	verb := "install"
	if remove {
		verb = "remove"
	}
	args := []string{verb, "subshells", item.ID}
	if item.Source != "" && item.Source != "ryostore" && item.Source != "ryostore-revamped" {
		args = append(args, "--source", item.Source)
	}
	if !remove && storeComponentsOnly(item) {
		if !storeCanInstallBar(item) {
			return fmt.Errorf("%s: manage the individual components in Ryoku Hub", item.Name)
		}
		args = append(args, "--part", "bar")
		dither = false
	} else if !remove && len(item.InstalledParts) > 0 {
		if _, offered := item.Parts["desktop"]; offered {
			args = append(args, "--part", "desktop")
		}
	}
	if dither && !remove && !item.UserSource {
		args = append(args, "--dither")
	}
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 3 * time.Second
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	var diagnostics strings.Builder
	scanner := bufio.NewScanner(stderr)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		var stage string
		var done, total int64
		if n, _ := fmt.Sscanf(line, "RYOSTORE-PROGRESS %s %d %d", &stage, &done, &total); n == 3 {
			select {
			case v.progress <- storeProgress{item: item.Name, stage: stage, done: done, total: total}:
			default:
			}
			if v.invalidate != nil {
				v.invalidate()
			}
		} else {
			diagnostics.WriteString(line)
			diagnostics.WriteByte('\n')
		}
	}
	scanErr := scanner.Err()
	err = cmd.Wait()
	if ctx.Err() != nil {
		return fmt.Errorf("%s %s: %w", verb, item.Name, ctx.Err())
	}
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", verb, item.Name, err, strings.TrimSpace(diagnostics.String()))
	}
	if scanErr != nil {
		return fmt.Errorf("%s %s: reading progress: %w", verb, item.Name, scanErr)
	}
	return nil
}

func (v *RyostoreView) runItems(items []ryostore.Item, remove, dither bool) {
	if v.busy {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	v.progressText = "Starting…"
	v.start(func() storeResult {
		defer cancel()
		completed := 0
		for _, item := range items {
			if err := v.runInstall(ctx, item, remove, dither); err != nil {
				return storeResult{err: err, reload: completed > 0 || ctx.Err() != nil}
			}
			completed++
		}
		return storeResult{reload: completed > 0}
	})
}

func (v *RyostoreView) action(item ryostore.Item, remove bool) {
	v.pending = ""
	v.runItems([]ryostore.Item{item}, remove, v.dither.Value)
}
func (v *RyostoreView) sourceAction(action, id string) {
	url, name := v.sourceURL.Text(), v.sourceName.Text()
	v.pendingSource = ""
	v.start(func() storeResult {
		var err error
		switch action {
		case "add":
			_, err = v.client.AddSource(context.Background(), url, name)
		case "remove":
			_, err = v.client.RemoveSource(context.Background(), id)
		case "enable":
			_, err = v.client.SetSourceEnabled(context.Background(), id, true)
		case "disable":
			_, err = v.client.SetSourceEnabled(context.Background(), id, false)
		}
		return storeResult{err: err, reload: err == nil}
	})
}

func (v *RyostoreView) openSettings(item ryostore.Item) {
	program := v.client.Executable
	args := []string{"settings", item.Category, item.ID}
	if program == "" {
		program = "ryostore"
	}
	v.start(func() storeResult {
		out, err := exec.CommandContext(context.Background(), program, args...).CombinedOutput()
		if err != nil {
			err = fmt.Errorf("open settings: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return storeResult{err: err}
	})
}
func (v *RyostoreView) openLink(url string) {
	v.start(func() storeResult {
		out, err := exec.CommandContext(context.Background(), "xdg-open", url).CombinedOutput()
		if err != nil {
			err = fmt.Errorf("open link: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return storeResult{err: err}
	})
}

func (v *RyostoreView) button(gtx layout.Context, th *material.Theme, key, title string, primary, enabled bool, action func()) layout.Dimensions {
	click := v.control(key)
	if enabled && click.Clicked(gtx) {
		action()
		gtx.Execute(op.InvalidateCmd{})
	}
	if !enabled {
		gtx = gtx.Disabled()
	}
	return button(th, click, title, primary && enabled).Layout(gtx)
}
func storeText(th *material.Theme, text string) layout.Widget {
	return label(th, unit.Sp(13), text, colors.subtle).Layout
}
func storeTitle(th *material.Theme, text string) layout.Widget {
	return heading(th, unit.Sp(20), text, colors.bright).Layout
}
func storeGap(dp unit.Dp) layout.FlexChild { return layout.Rigid(layout.Spacer{Height: dp}.Layout) }

// Layout renders the store using the application's current theme and palette.
// Call it for every frame while this view is visible.
func (v *RyostoreView) Layout(gtx layout.Context, th *material.Theme) layout.Dimensions {
	for {
		select {
		case progress := <-v.progress:
			v.progressText = progress.item + ": " + progress.stage
			if progress.total > 0 {
				v.progressText += fmt.Sprintf(" %d / %d", progress.done, progress.total)
			}
		default:
			goto progressDone
		}
	}
progressDone:
	v.consume()
	if v.consumePreviews() {
		gtx.Execute(op.InvalidateCmd{})
	}
	if !v.busy && v.errorText == "" {
		if v.showingSources && !v.sourcesLoaded {
			v.loadSources()
		} else if !v.showingSources && !v.loaded {
			v.Load(false)
		}
	}
	if !v.showingSources && v.loaded && !v.previewFull && v.pending == "" && !v.batchPending {
		if !v.busy && !gtx.Now.Before(v.nextCatalogRefresh) {
			v.Load(true)
		}
		if !v.busy {
			gtx.Execute(op.InvalidateCmd{At: v.nextCatalogRefresh})
		}
	}
	if v.previewFull {
		if item := v.selectedItem(); item != nil {
			return v.gallery(gtx, th, *item, true)
		}
		v.previewFull = false
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !v.showingSources && v.selectedItem() != nil {
						return v.button(gtx, th, "back", "Back", false, !v.busy, func() {
							v.selected = ""
							v.pending = ""
							v.list.Position = layout.Position{}
						})
					}
					return storeTitle(th, "RyoStore")(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: shapeTheme.Sp.S2}.Layout),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.button(gtx, th, "refresh", "Refresh", false, !v.busy, func() {
						if v.showingSources {
							v.loadSources()
						} else {
							v.Load(true)
						}
					})
				}),
				layout.Rigid(layout.Spacer{Width: shapeTheme.Sp.S2}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.button(gtx, th, "sources", choose(v.showingSources, "Catalogue", "Sources"), false, !v.busy, func() {
						v.showingSources = !v.showingSources
						v.selected = ""
						v.pending = ""
						v.list.Position = layout.Position{}
						if v.showingSources {
							v.loadSources()
						} else {
							v.Load(false)
						}
					})
				}),
			)
		}),
		storeGap(shapeTheme.Sp.S3),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if v.errorText != "" {
				return storeText(th, v.errorText)(gtx)
			}
			if v.busy {
				if v.progressText != "" {
					return storeText(th, v.progressText)(gtx)
				}
				return storeText(th, "Working…")(gtx)
			}
			if !v.showingSources {
				for _, cat := range v.catalog.Categories {
					if cat.ID == "subshells" && cat.Error != "" {
						return storeText(th, cat.Error)(gtx)
					}
				}
			}
			if v.catalog.Offline && !v.showingSources {
				return storeText(th, "Some sources are offline; cached items may be shown.")(gtx)
			}
			return layout.Dimensions{}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if v.cancel == nil {
				return layout.Dimensions{}
			}
			return v.button(gtx, th, "cancel-operation", "Cancel operation", false, true, func() { v.cancel(); v.cancel = nil; v.progressText = "Cancelling…" })
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if v.selectedItem() != nil && !v.showingSources {
				return layout.Dimensions{}
			}
			return layout.Spacer{Height: shapeTheme.Sp.S2}.Layout(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if v.showingSources {
				return v.sourceView(gtx, th)
			}
			if item := v.selectedItem(); item != nil {
				return v.detailView(gtx, th, *item)
			}
			return v.catalogView(gtx, th)
		}),
	)
}

type storePreviewGroup struct {
	name   string
	images []string
}

func storePreviewGroups(item ryostore.Item) []storePreviewGroup {
	var groups []storePreviewGroup
	if len(item.Screenshots) > 0 {
		groups = append(groups, storePreviewGroup{name: "Overview", images: item.Screenshots})
	}
	for _, part := range item.Previews {
		if len(part.Screenshots) == 0 {
			continue
		}
		name := part.Name
		if name == "" {
			name = part.Kind
		}
		groups = append(groups, storePreviewGroup{name: name, images: part.Screenshots})
	}
	if len(groups) == 0 {
		art := item.ArtRaw
		if art == "" {
			art = item.Art
		}
		if art != "" {
			groups = append(groups, storePreviewGroup{name: "Preview", images: []string{art}})
		}
	}
	return groups
}

func (v *RyostoreView) gallery(gtx layout.Context, th *material.Theme, item ryostore.Item, full bool) layout.Dimensions {
	return layoutStoreGallery(v, gtx, th, item, full)
}

func (v *RyostoreView) catalogView(gtx layout.Context, th *material.Theme) layout.Dimensions {
	query := strings.ToLower(strings.TrimSpace(v.query.Text()))
	var items []ryostore.Item
	for _, item := range v.catalog.Items {
		if v.installedOnly.Value && !storeInstalled(item) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(item.Name+" "+item.Summary+" "+item.Author+" "+strings.Join(item.Tags, " ")), query) {
			continue
		}
		items = append(items, item)
	}
	var installable []ryostore.Item
	for _, item := range items {
		if (!storeInstalled(item) || len(item.InstalledParts) > 0) && storeCanInstallWhole(item) && !item.Unavailable && !item.DownloadPaused && item.InstalledFrom == "" {
			installable = append(installable, item)
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			bulk := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				if v.batchPending {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(storeText(th, fmt.Sprintf("Install %d matching items? Stops on the first error.", len(installable)))),
						storeGap(shapeTheme.Sp.S1),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return v.button(gtx, th, "confirm-batch", "Confirm", true, !v.busy && len(installable) > 0, func() { v.batchPending = false; v.runItems(installable, false, false) })
								}),
								layout.Rigid(layout.Spacer{Width: shapeTheme.Sp.S2}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return v.button(gtx, th, "cancel-batch", "Cancel", false, !v.busy, func() { v.batchPending = false })
								}),
							)
						}),
					)
				}
				return v.button(gtx, th, "install-all", fmt.Sprintf("Install all matching (%d)", len(installable)), false, !v.busy && len(installable) > 0, func() { v.batchPending = true })
			}
			toggle := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return v.installedOnly.Layout(gtx, shapeTheme)
			}
			if gtx.Constraints.Max.X < gtx.Dp(620) || v.batchPending {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(toggle), storeGap(shapeTheme.Sp.S1), layout.Rigid(bulk))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(toggle),
				layout.Rigid(layout.Spacer{Width: shapeTheme.Sp.S3}.Layout),
				layout.Rigid(bulk),
			)
		}),
		storeGap(shapeTheme.Sp.S5),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(items) == 0 {
				return storeText(th, "No items match these filters.")(gtx)
			}
			return v.catalogGrid(gtx, th, items)
		}),
	)
}

// detailActions keeps the return affordance apart from the related item actions.
// Actions wrap as a group when the available width cannot hold the entire row.
func detailActions(gtx layout.Context, back layout.Widget, actions []layout.Widget) layout.Dimensions {
	type recorded struct {
		call op.CallOp
		size image.Point
	}
	record := func(w layout.Widget) recorded {
		child := gtx
		child.Constraints.Min = image.Point{}
		macro := op.Record(gtx.Ops)
		dims := w(child)
		return recorded{call: macro.Stop(), size: dims.Size}
	}
	b := record(back)
	items := make([]recorded, 0, len(actions))
	for _, action := range actions {
		items = append(items, record(action))
	}
	width := gtx.Constraints.Max.X
	gap := gtx.Dp(shapeTheme.Sp.S2)
	type row struct {
		items         []recorded
		width, height int
	}
	var rows []row
	for _, item := range items {
		if len(rows) == 0 || rows[len(rows)-1].width+gap+item.size.X > width {
			rows = append(rows, row{})
		}
		r := &rows[len(rows)-1]
		if len(r.items) > 0 {
			r.width += gap
		}
		r.items = append(r.items, item)
		r.width += item.size.X
		r.height = max(r.height, item.size.Y)
	}
	draw := func(item recorded, x, y int) {
		offset := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		item.call.Add(gtx.Ops)
		offset.Pop()
	}
	draw(b, 0, 0)
	y := 0
	if len(rows) == 0 {
		return layout.Dimensions{Size: image.Pt(width, b.size.Y)}
	}
	if b.size.X > 0 && b.size.X+gap+rows[0].width > width {
		y = b.size.Y + gap
	}
	for i, r := range rows {
		if i > 0 {
			y += gap
		}
		x := 0
		if b.size.X > 0 {
			x = max(0, width-r.width)
		}
		for _, item := range r.items {
			draw(item, x, y)
			x += item.size.X + gap
		}
		y += r.height
	}
	return layout.Dimensions{Size: image.Pt(width, max(y, b.size.Y))}
}

func detailConfirmation(verb, name string) string {
	return fmt.Sprintf("%s the whole %s?", verb, name)
}

func (v *RyostoreView) detailView(gtx layout.Context, th *material.Theme, item ryostore.Item) layout.Dimensions {
	var rows []layout.Widget
	viewportWidth := gtx.Constraints.Max.X
	var actions []layout.Widget
	if v.pending != "" {
		action := v.pending
		actions = append(actions, func(gtx layout.Context) layout.Dimensions {
			return v.button(gtx, th, "cancel", "Cancel", false, !v.busy, func() { v.pending = "" })
		}, func(gtx layout.Context) layout.Dimensions {
			return v.button(gtx, th, "confirm", choose(action == "remove", "Confirm removal", "Confirm"), action != "remove", !v.busy, func() { v.action(item, action == "remove") })
		})
	} else {
		componentBar := storeCanInstallBar(item)
		canInstall := (!storeInstalled(item) || item.UpdateAvailable || storeLegacy(item) || len(item.InstalledParts) > 0) && (storeCanInstallWhole(item) || componentBar)
		core, _ := item.Metadata["core"].(bool)
		if storeInstalled(item) && !core {
			actions = append(actions, func(gtx layout.Context) layout.Dimensions {
				return v.button(gtx, th, "remove", "Remove", false, !v.busy, func() { v.pending = "remove" })
			})
		}
		if storeInstalled(item) && len(item.InstalledParts) == 0 && !storeComponentsOnly(item) && !storeLegacy(item) {
			actions = append(actions, func(gtx layout.Context) layout.Dimensions {
				return v.button(gtx, th, "apply", choose(item.Active, "Active", "Apply"), !canInstall, !v.busy && !item.Unavailable && !item.Active, func() { v.apply(item) })
			})
		}
		if canInstall {
			actions = append(actions, func(gtx layout.Context) layout.Dimensions {
				title := choose(item.UpdateAvailable, "Update", "Install")
				if componentBar {
					title = choose(item.UpdateAvailable, "Update bar", "Install bar")
				}
				if storeLegacy(item) {
					title = "Migrate and update"
				}
				return v.button(gtx, th, "install", title, true, !v.busy && !item.Unavailable && !item.DownloadPaused && item.InstalledFrom == "", func() { v.pending = "install" })
			})
		}
	}
	var intro []layout.FlexChild
	intro = append(intro, layout.Rigid(storeTitle(th, item.Name)))
	if strings.TrimSpace(item.Summary) != "" {
		intro = append(intro, storeGap(shapeTheme.Sp.S2), layout.Rigid(storeText(th, item.Summary)))
	}
	if storeInstalled(item) {
		status := choose(item.Active, "Active", "Installed")
		if item.UpdateAvailable {
			status += " · Update available"
		}
		intro = append(intro, storeGap(shapeTheme.Sp.S2), layout.Rigid(storeText(th, status)))
	}
	if v.pending != "" {
		verb := "Install"
		if v.pending == "remove" {
			verb = "Remove"
		} else if item.UpdateAvailable {
			verb = "Update"
		}
		intro = append(intro, storeGap(shapeTheme.Sp.S3), layout.Rigid(storeText(th, detailConfirmation(verb, item.Name))))
	}
	intro = append(intro, storeGap(shapeTheme.Sp.S2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return detailActions(gtx, func(layout.Context) layout.Dimensions { return layout.Dimensions{} }, actions)
	}))
	introWidget := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, intro...)
	}
	var info []layout.FlexChild
	addInfo := func(text string) {
		if strings.TrimSpace(text) != "" {
			if len(info) > 0 {
				info = append(info, storeGap(shapeTheme.Sp.S2))
			}
			info = append(info, layout.Rigid(storeText(th, text)))
		}
	}
	if strings.TrimSpace(item.Description) != "" {
		info = append(info, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return boxed(gtx, colors.surface, colors.line, shapeTheme.Sp.S3, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(mediumLabel(th, 15, "About", colors.bright).Layout),
					storeGap(shapeTheme.Sp.S2),
					layout.Rigid(label(th, 13, item.Description, colors.subtle).Layout),
				)
			})
		}))
	}
	sourceName := item.SourceName
	if sourceName == "" {
		sourceName = item.Source
	}
	if sourceName != "" || item.Version != "" {
		info = append(info, storeGap(shapeTheme.Sp.S3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			field := func(name, value string) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(label(th, 11, name, colors.dim).Layout),
						storeGap(shapeTheme.Sp.S1),
						layout.Rigid(mediumLabel(th, 14, value, colors.bright).Layout),
					)
				}
			}
			if sourceName == "" {
				return field("Version", item.Version)(gtx)
			}
			if item.Version == "" {
				return field("Source", sourceName)(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Flexed(3, field("Source", sourceName)),
				layout.Rigid(layout.Spacer{Width: shapeTheme.Sp.S3}.Layout),
				layout.Flexed(2, field("Version", item.Version)),
			)
		}))
	}
	if item.Author != "" {
		addInfo("By " + item.Author)
	}
	if item.License != "" {
		addInfo("License: " + item.License)
	}
	if item.InstalledFrom != "" {
		addInfo("Installed from another source: " + item.InstalledFrom)
	}
	if item.UserSource {
		addInfo("This item comes from a user-added source, not a source reviewed by Ryoku.")
	}
	if item.NotRecommended {
		addInfo("This item is not recommended for this machine, but can still be installed.")
	}
	if item.Unavailable {
		addInfo("Unavailable: " + item.UnavailableReason)
	}
	if item.DownloadPaused {
		addInfo("Downloads paused: " + item.DownloadPauseReason)
	}
	if item.InstalledVersion != "" && item.InstalledVersion != item.Version {
		addInfo("Installed version: " + item.InstalledVersion)
	}
	if storeLegacy(item) {
		addInfo("Legacy installation: updating verifies and migrates the old files. Modified files are left in place; back up local changes before removing an old installation.")
	}
	if storeComponentsOnly(item) {
		addInfo("Component collection. Install the bar here when offered; manage and activate individual components in Ryoku Hub.")
	}
	if len(item.InstalledParts) > 0 && !storeCanInstallWhole(item) {
		addInfo("Whole-desktop installation is unavailable because this source does not advertise a desktop part. Manage installed parts in Ryoku Hub.")
	}
	for _, gate := range item.PartGates {
		if gate.Unavailable {
			addInfo(gate.Kind + ": " + gate.UnavailableReason)
		}
	}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(1280))
	gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
	rows = append(rows, introWidget)
	infoWidget := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, info...)
	}
	if len(storePreviewGroups(item)) == 0 {
		rows = append(rows, infoWidget)
	} else if gtx.Constraints.Max.X < gtx.Dp(820) {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return v.gallery(gtx, th, item, false)
		}, infoWidget)
	} else {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Flexed(3, func(gtx layout.Context) layout.Dimensions { return v.gallery(gtx, th, item, false) }),
				layout.Rigid(layout.Spacer{Width: shapeTheme.Sp.S4}.Layout),
				layout.Flexed(2, infoWidget),
			)
		})
	}
	if item.ArtRaw != "" && !item.UserSource && len(item.Parts) == 0 {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions { return v.dither.Layout(gtx, shapeTheme) })
	}
	if storeInstalled(item) {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return v.button(gtx, th, "settings", "Manage parts in Ryoku Hub", false, !v.busy, func() { v.openSettings(item) })
		})
	}
	if item.Upstream != "" {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return v.button(gtx, th, "upstream", "Project website", false, !v.busy, func() { v.openLink(item.Upstream) })
		})
	}
	offset := max(0, (viewportWidth-gtx.Constraints.Max.X)/2)
	defer op.Offset(image.Pt(offset, 0)).Push(gtx.Ops).Pop()
	dims := v.scroll.Layout(gtx, &v.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Bottom: shapeTheme.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return rows[i](gtx)
		})
	})
	dims.Size.X = viewportWidth
	return dims
}

func (v *RyostoreView) sourceView(gtx layout.Context, th *material.Theme) layout.Dimensions {
	var rows []layout.Widget
	rows = append(rows, storeTitle(th, "Store sources"), storeText(th, "Sources provide store items. Removing a source keeps its installed items removable."))
	rows = append(rows, storeText(th, "Only add a source you trust. Ryoku does not review third-party sources; their items can run code on your computer."))
	rows = append(rows, func(gtx layout.Context) layout.Dimensions { return v.sourceURL.Layout(gtx, shapeTheme) })
	rows = append(rows, func(gtx layout.Context) layout.Dimensions { return v.sourceName.Layout(gtx, shapeTheme) })
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		return v.button(gtx, th, "add-source", "Add source", true, !v.busy && strings.TrimSpace(v.sourceURL.Text()) != "", func() { v.sourceAction("add", "") })
	})
	for _, source := range v.sources.Sources {
		s := source
		rows = append(rows, heading(th, unit.Sp(16), s.Name, colors.bright).Layout, storeText(th, s.URL), storeText(th, "Status: "+s.Status))
		if s.Error != "" {
			rows = append(rows, storeText(th, s.Error))
		}
		if s.Note != "" {
			rows = append(rows, storeText(th, s.Note))
		}
		if !s.Official && s.Status != "removed" {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return v.button(gtx, th, "enable:"+s.ID, choose(s.Enabled, "Disable", "Enable"), false, !v.busy, func() { v.sourceAction(choose(s.Enabled, "disable", "enable"), s.ID) })
			})
			if v.pendingSource == s.ID {
				rows = append(rows, storeText(th, "Remove this source? Installed items will be retained."))
				rows = append(rows, func(gtx layout.Context) layout.Dimensions {
					return v.button(gtx, th, "confirm-source:"+s.ID, "Confirm removal", false, !v.busy, func() { v.sourceAction("remove", s.ID) })
				})
				rows = append(rows, func(gtx layout.Context) layout.Dimensions {
					return v.button(gtx, th, "cancel-source:"+s.ID, "Cancel", false, !v.busy, func() { v.pendingSource = "" })
				})
			} else {
				rows = append(rows, func(gtx layout.Context) layout.Dimensions {
					return v.button(gtx, th, "remove-source:"+s.ID, "Remove source", false, !v.busy, func() { v.pendingSource = s.ID })
				})
			}
		}
	}
	return v.scroll.Layout(gtx, &v.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Bottom: shapeTheme.Sp.S2}.Layout(gtx, rows[i])
	})
}
