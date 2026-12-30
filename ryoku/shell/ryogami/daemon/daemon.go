package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
)

const (
	perConnectionAsyncLimit       = 6
	perConnectionAsyncQueue       = 24
	perConnectionSerialAsyncQueue = 8
)

var connectionSequence atomic.Uint64

// daemon wires the pieces: the wallpaper surface (rendered by the shell QML),
// the catalog store (served to the picker), the event hub, and the managed
// picker process. One unix socket serves everything.
type daemon struct {
	cfg     config
	cfgMu   sync.Mutex
	surface *wallSurface
	store   *store
	events  *eventHub
	ui      *managedProcess

	currentMu sync.Mutex
	current   string // basename of the last applied wallpaper

	// The one live wall preview (preview.go): a paint the picker has not
	// committed, held apart from the applied state it must never touch.
	previewMu sync.Mutex
	preview   *previewState

	restoreMu sync.Mutex // serializes restoreOutputs: startup, retry, output-added, manual

	random    *randomRotation
	video     *videoPlayer
	optimizer *Optimizer
	grader    *Grader
	upscaler  *Upscaler
	playlists *playlistManager

	workspaces       *workspaceManager
	wmEffectsMu      sync.Mutex
	wmEffectsStarted bool

	// Paint generations are per output, so a delayed video READY on one monitor
	// cannot cancel another monitor's independent wallpaper switch.
	paintMu    sync.Mutex
	paintNext  int64
	paintSeq   map[string]int64
	paintShows map[string]string // output ("" = broadcast default) -> beginPaint's shows

	// previous transition preset index (-1 = none); guards the no-repeat pick.
	lastTransition int

	previewRPCMu sync.Mutex

	workshopProgressMu sync.Mutex
	workshopProgress   map[string]progressEventState

	scanMu     sync.Mutex  // one scan at a time, held until its result is stored
	scanQueued atomic.Bool // at most one further scan waits behind the running one

	themeMu            sync.Mutex // serializes and coalesces shell theme/colour policy writes
	themePending       bool
	themeMirrorPending bool
	themeRunning       bool
	themeIdle          chan struct{}
	themeErr           error // the worker's last apply failure, read after waitThemePolicy

	sources *sources
	tasks   *taskRegistry

	workshop *workshopLib
	paper    *paperClient
	web      *webManager

	scenePointer *scenePointerFeed
}

func (d *daemon) config() config {
	d.cfgMu.Lock()
	defer d.cfgMu.Unlock()
	return d.cfg
}

func (d *daemon) reloadConfig() {
	fresh := loadConfig()
	d.cfgMu.Lock()
	d.cfg = fresh
	d.cfgMu.Unlock()
}

func (d *daemon) setCurrent(name string) {
	d.currentMu.Lock()
	d.current = name
	d.currentMu.Unlock()
}

func (d *daemon) currentName() string {
	d.currentMu.Lock()
	defer d.currentMu.Unlock()
	return d.current
}

func (d *daemon) broadcast(name string, data interface{}) {
	b, err := json.Marshal(event{Event: name, Data: data})
	if err != nil {
		return
	}
	if name == "ryogami.wall.toggle" || name == "ryogami.wall.settings" || name == "ryogami.wall.collection" {
		d.events.publishControl(string(b))
		return
	}
	d.events.publish(string(b))
}

// daemonLive reports whether a daemon is answering on the socket.
func daemonLive(sock string) bool {
	c, err := net.Dial("unix", sock)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func runDaemon() error {
	cfg := loadConfig()
	sock := socketPath()
	_ = os.MkdirAll(filepath.Dir(sock), 0o755)
	// A bare `ryogami` in a terminal must not steal the session daemon's
	// socket: the interloper restores the saved wallpaper over the live one
	// and dies with the terminal, leaving the picker with no daemon at all.
	// When a daemon answers the socket, bow out; a stale socket left by a
	// dead daemon falls through to the rebind.
	if daemonLive(sock) {
		return fmt.Errorf("a daemon is already running on %s", sock)
	}
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "ryogami: listening on %s\n", sock)
	writeWallPreviewPalette(nil)

	d := &daemon{
		cfg:            cfg,
		surface:        newWallSurface(),
		store:          openStore(cfg.cacheDir()),
		events:         newEventHub(),
		random:         newRandomRotation(),
		lastTransition: -1,
		video:          newVideoPlayer(),
		web:            newWebManager(),
	}
	d.web.onViewLive = d.setWebViewLive
	d.surface.layouts = loadLayouts()
	d.workspaces = newWorkspaceManager(d)
	d.ui = newPickerProcess(d.pickerGpuEnv, d.pickerIdleGrace)
	d.tasks = newTaskRegistry(d)
	d.playlists = newPlaylistManager(cfg.cacheDir(), d)
	d.sources = newSources(d)
	d.paper = newPaperClient(d)
	d.scenePointer = newScenePointerFeed(d.paper.workers)
	d.workshop = newWorkshopLib(d)
	d.migrateLegacyConfig()
	d.migratePickerState()
	d.migrateUIScale()
	d.migrateColourPolicy()
	cfg = d.config()
	// Temps from transcodes a previous daemon lost mid-run would leak forever.
	// Sweep synchronously, before any watcher, restore or rescan can start a
	// generator: doing it inside the restore goroutine races those generators
	// and can delete a live job's temp out from under it.
	sweepTmpFiles(cfg.cacheDir())
	// A worker the last daemon killed left its hidden file behind; the records
	// say which files were surely ours.
	sweepWorkingFiles()
	// A finished pipeline replaced sources on disk, so the catalog rescans;
	// every pipeline event also reaches subscribed clients untouched.
	d.optimizer = NewOptimizer(cfg.wallpaperDir(), cfg.videoDir(), func(ev string, data map[string]interface{}) {
		d.broadcast(ev, data)
		if strings.HasSuffix(ev, ".finished") {
			d.requestScan()
		}
	})
	d.optimizer.repoint = d.repointOptimizedWallpaper
	d.optimizer.scans = &d.scanMu

	// grade.* runs synchronously (no job), so it needs no event sink -- the RPC
	// returns the written path. upscale.* is a cancellable job like optimize.*:
	// its finished event rescans so an enhanced image/clip refreshes the catalog.
	d.grader = NewGrader(cfg.cacheDir())
	d.upscaler = NewUpscaler(stateHome(), func(ev string, data map[string]interface{}) {
		d.broadcast(ev, data)
		if strings.HasSuffix(ev, ".finished") {
			d.requestScan()
		}
	})
	d.warmAvailability()

	// livewall children must not outlive the daemon, and a previous daemon's
	// orphans must not play under a fresh restore.
	d.video.Stop()
	d.web.Stop()
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		d.video.Stop()
		d.web.Stop()
		d.ui.kill()
		os.Exit(0)
	}()

	// Preloading keeps the first login open warm. Once the picker has been
	// hidden and idle for its configured grace, the supervisor releases it;
	// every later entry point cold-starts directly onto the requested view.
	go d.ui.launch()
	go d.ui.idlePark()

	// Publish the empty snapshot so a subscriber before the first set sees a
	// defined frame, then restore the last wallpaper and rescan the catalog.
	d.surface.publishCurrent()
	go func() {
		d.healAnimatedWebp()
		if d.restoreOnStartup() {
			d.migrateLegacyOutputs()
			switch want, applied := d.restoreOutputs(); {
			case want == 0:
				// Nothing was ever recorded (a fresh install, or a box cut over
				// from awww without setting one through Ryogami). Paint a shipped
				// default so the desktop lands on a wallpaper instead of the empty
				// grey frame; "init" persists it, so the next login restores it.
				d.applyDefaultWallpaper()
			case applied == 0:
				// A login race can leave the file the choice names, or the
				// outputs a live wall spans, not yet present; keep trying rather
				// than leave the desktop on the empty grey frame until a manual set.
				go d.retryRestore()
			}
			d.restoreActiveWorkspaces()
		}
		d.rescan()
		d.playlists.resumeAll()
		d.broadcast("ryogami.wall.scan_done", map[string]interface{}{})
		d.runStartHooks()
	}()
	go d.watchSettingsFile()
	go d.startLibraryWatch()
	go d.watchWindowManager()
	go d.workshop.watch()

	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go func() {
			defer conn.Close()
			d.handle(conn)
		}()
	}
}

// handle serves one connection: a `subscribe <topic>` line streams that topic;
// anything else enters the request loop, which preserves order for state changes,
// permits independent slow replies out of order, and pushes subscribed events on
// the same connection. One-shot clients close after their reply.
func (d *daemon) handle(conn net.Conn) {
	r := bufio.NewReaderSize(conn, 64*1024)
	first, err := r.ReadString('\n')
	if err != nil && first == "" {
		return
	}
	cmd := strings.TrimSpace(first)
	if cmd == "" {
		return
	}
	if name, okSub := strings.CutPrefix(cmd, "subscribe "); okSub && !strings.HasPrefix(cmd, "{") {
		d.serveTopic(conn, r, strings.TrimSpace(name))
		return
	}
	d.serveRequests(conn, r, cmd)
}

func (d *daemon) serveTopic(conn net.Conn, r *bufio.Reader, name string) {
	if name != "wallpaper" {
		fmt.Fprintf(conn, "err unknown topic: %s\n", name)
		return
	}
	last, has, ch := d.surface.topic.subscribe()
	defer d.surface.topic.unsubscribe(ch)
	if has {
		if _, err := fmt.Fprintf(conn, "%s\n", last); err != nil {
			return
		}
	}
	done := make(chan struct{})
	go func() {
		// Further client input or EOF ends the stream.
		buf := make([]byte, 256)
		for {
			if _, err := r.Read(buf); err != nil {
				close(done)
				return
			}
		}
	}()
	for {
		select {
		case frame := <-ch:
			if _, err := fmt.Fprintf(conn, "%s\n", frame); err != nil {
				return
			}
		case <-done:
			return
		}
	}
}

// Network, subprocess, and preview RPCs use a small worker pool. Mutating calls
// stay on the ordered lane, while replies from independent work may arrive out
// of order (the wire IDs make that safe).
func (d *daemon) serveRequests(conn net.Conn, r *bufio.Reader, first string) {
	connectionID := connectionSequence.Add(1)
	if d.ui != nil {
		defer d.ui.unsubscribed(connectionID)
	}
	if d.sources != nil {
		d.sources.openSearchConnection(connectionID)
		defer d.sources.dropSearchConnection(connectionID)
	}
	closed := make(chan struct{})
	var closeOnce sync.Once
	stop := func() {
		closeOnce.Do(func() {
			close(closed)
			_ = conn.Close()
		})
	}

	var writeMu sync.Mutex
	write := func(line string) error {
		select {
		case <-closed:
			return net.ErrClosed
		default:
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		select {
		case <-closed:
			return net.ErrClosed
		default:
		}
		_, err := fmt.Fprintf(conn, "%s\n", line)
		return err
	}

	lines := make(chan string, 4)
	go func() {
		defer close(lines)
		for {
			l, err := r.ReadString('\n')
			if l != "" {
				select {
				case lines <- l:
				case <-closed:
					return
				}
			}
			if err != nil {
				stop()
				return
			}
		}
	}()

	type asyncJob struct {
		line   string
		method string
	}
	var asyncJobs chan asyncJob
	var serialAsyncJobs chan asyncJob
	runWorker := func(jobs <-chan asyncJob) {
		for job := range jobs {
			select {
			case <-closed:
				continue
			default:
			}
			reply := d.dispatchAsyncJSON(job.line, job.method, connectionID)
			if err := write(reply); err != nil {
				stop()
			}
		}
	}
	startAsyncWorkers := func() {
		if asyncJobs != nil {
			return
		}
		asyncJobs = make(chan asyncJob, perConnectionAsyncQueue)
		serialAsyncJobs = make(chan asyncJob, perConnectionSerialAsyncQueue)
		for range perConnectionAsyncLimit {
			go runWorker(asyncJobs)
		}
		go runWorker(serialAsyncJobs)
	}

	subscribed := make(chan chan string, 1)
	// Carries whether this connection painted a hover preview, which it restores on leaving.
	finished := make(chan bool, 1)
	go func() {
		var events chan string
		hovered := false
		defer func() {
			if asyncJobs != nil {
				close(asyncJobs)
				close(serialAsyncJobs)
			}
			finished <- hovered
		}()
		serve := func(line string) bool {
			cmd := strings.TrimSpace(line)
			if cmd == "" {
				return true
			}
			if !strings.HasPrefix(cmd, "{") {
				return write(d.dispatchVerb(cmd)) == nil
			}
			var req request
			if json.Unmarshal([]byte(cmd), &req) == nil {
				hovered = hovered || req.Method == "palette.hover"
				if asyncRPCMethod(req.Method) {
					startAsyncWorkers()
					jobs := asyncJobs
					if serialAsyncRPCMethod(req.Method) {
						jobs = serialAsyncJobs
					}
					select {
					case jobs <- asyncJob{line: cmd, method: req.Method}:
						return true
					default:
						b, _ := json.Marshal(errResp(req.ID, -32000, "connection work queue is full; retry shortly"))
						return write(string(b)) == nil
					}
				}
			}
			was := events
			reply := d.dispatchJSON(cmd, &events, connectionID)
			if err := write(reply); err != nil {
				if was == nil && events != nil {
					d.events.unsubscribe(events)
				}
				return false
			}
			if was == nil && events != nil {
				d.events.setControl(events)
				if d.ui != nil {
					d.ui.subscribed(connectionID, func(name string, data map[string]interface{}) {
						d.broadcast(name, data)
					})
				}
				subscribed <- events
			}
			return true
		}
		if !serve(first) {
			stop()
			return
		}
		for {
			select {
			case l, open := <-lines:
				if !open || !serve(l) {
					stop()
					return
				}
			case <-closed:
				return
			}
		}
	}()

	// Nil until the connection subscribes; a nil channel never fires.
	var events chan string
	defer func() {
		if events != nil {
			d.events.unsubscribe(events)
		}
	}()
	for {
		select {
		case ch := <-subscribed:
			events = ch
		case ev := <-events:
			if write(ev) != nil {
				d.events.unsubscribe(events)
				events = nil
				stop()
			}
		case hovered := <-finished:
			select {
			case ch := <-subscribed:
				events = ch
			default:
			}
			if hovered {
				d.restoreHoverPreview()
			}
			return
		}
	}
}

func asyncRPCMethod(method string) bool {
	switch method {
	case "source.search",
		"wallhaven.collections",
		"workshop.search",
		"semantic.query",
		"effects.preview",
		"grade.preview",
		"theme.previews",
		"palette.preview",
		"palette.previewColors":
		return true
	}
	return false
}

func serialAsyncRPCMethod(method string) bool {
	switch method {
	case "semantic.query", "effects.preview", "grade.preview", "theme.previews", "palette.preview", "palette.previewColors":
		return true
	}
	return false
}

func (d *daemon) dispatchAsyncJSON(cmd, method string, connectionID uint64) string {
	switch method {
	case "effects.preview", "grade.preview", "theme.previews", "palette.preview", "palette.previewColors":
		d.previewRPCMu.Lock()
		defer d.previewRPCMu.Unlock()
	}
	var events chan string
	return d.dispatchJSON(cmd, &events, connectionID)
}

// dispatchJSON answers one JSON-RPC line with the full serialized Response. A
// `subscribe` request attaches this connection to the event hub.
func (d *daemon) dispatchJSON(cmd string, events *chan string, connectionID uint64) string {
	var req request
	if err := json.Unmarshal([]byte(cmd), &req); err != nil {
		return fmt.Sprintf("err parse: %v", err)
	}
	req.ConnectionID = connectionID
	var resp response
	if req.Method == "subscribe" {
		if *events == nil {
			*events = d.events.subscribe()
		}
		resp = ok(req.ID, map[string]interface{}{"subscribed": true})
	} else {
		resp = d.dispatchRequest(&req)
	}
	b, err := json.Marshal(resp)
	if err != nil {
		return fmt.Sprintf("err serialize: %v", err)
	}
	return string(b)
}

// resetCache drops every derived artifact (thumbnails, colour data, animated
// previews, transcoded clips and stills) and the catalogue itself, then scans
// the folders from nothing. The picker's Refresh button: for a library the
// mtime-gated rescan cannot mend (a thumb that failed, a clip transcoded with
// flags livewall no longer expects, a file the watcher missed).
func (d *daemon) resetCache() {
	// Under the scan lock: a running scan would store rows that point at the
	// thumbnails wiped here, and the next scan reuses them by mtime.
	d.scanMu.Lock()
	cfg := d.config()
	cacheDir := cfg.cacheDir()
	for _, sub := range []string{"wallpaper/thumbs", "wallpaper/thumbs-sm", "wallpaper/video-thumbs", "wallpaper/anim"} {
		if err := os.RemoveAll(filepath.Join(cacheDir, sub)); err != nil {
			fmt.Fprintf(os.Stderr, "ryogami: cache reset: %v\n", err)
		}
	}
	// A playing clip reads its transcode from this cache: stop it first, then
	// restore the stored wallpaper after the wipe so the clip is transcoded
	// afresh and plays again.
	playing := d.video.Playing()
	if playing {
		d.video.Stop()
	}
	pruneLivewallCache(0)
	d.store.replaceAll(map[string]Entry{})
	d.broadcast("ryogami.wall.cache", map[string]interface{}{"status": "started", "progress": 0, "total": 0})
	if playing {
		d.restoreOutputs()
	}
	d.runScan()
}

// folderID tells a folder from another one at the same path (a drive mounted on
// it, a folder put in its place), and is "" while there is none.
func folderID(dir string) string {
	st, err := os.Stat(dir)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d %s", st.Sys().(*syscall.Stat_t).Ino, dir)
}

// personal reports a folder whose new files are the person's own rather than
// wallpapers: home, or Pictures, where screenshots land. Nothing rewrites those
// unasked. Ryoni saves its screenshots under ~/Pictures in any language.
func personal(dir string) bool {
	return holds(dir, home()) || holds(dir, picturesRoot()) || holds(dir, filepath.Join(home(), "Pictures"))
}

// holds reports that dir is kept or has it inside. Links are resolved for this
// comparison only.
func holds(dir, kept string) bool {
	resolved := func(p string) string {
		p, _ = filepath.Abs(p)
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return real
		}
		return p
	}
	rel, err := filepath.Rel(resolved(dir), resolved(kept))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

// scanTestHook lets tests hold a scan between its walk and its store.
var scanTestHook func()

// rescan returns once a scan of its own has been stored.
func (d *daemon) rescan() {
	d.scanMu.Lock()
	d.runScan()
}

// requestScan returns at once. Requests made while one is already waiting fold
// into it: it reads the folder when it starts, so it sees what they saw.
func (d *daemon) requestScan() {
	if !d.scanQueued.CompareAndSwap(false, true) {
		return
	}
	go func() {
		d.scanMu.Lock()
		d.scanQueued.Store(false)
		d.runScan()
	}()
}

// runScan is entered with scanMu held and releases it.
func (d *daemon) runScan() {
	cfg := d.config()
	prior := d.store.snapshotEntries()
	folder := folderID(cfg.wallpaperDir())
	// The chip appears only once a thumbnail is actually built, so warm rescans never flash one.
	built := 0
	fresh, err := ScanDirs(cfg.wallpaperDir(), cfg.videoDir(), cfg.cacheDir(), prior, func(e Entry) {
		if built == 0 {
			d.tasks.start("scan", "scan", "Scan", 0, nil)
		}
		built++
		d.tasks.progress("scan", built, 0, e.Name)
		d.broadcast("ryogami.wall.cached", e)
	})
	if scanTestHook != nil {
		scanTestHook()
	}
	if err != nil {
		d.scanMu.Unlock()
		d.tasks.finish("scan", taskFailed, built, err.Error())
		fmt.Fprintf(os.Stderr, "ryogami: scan: %v\n", err)
		return
	}
	d.tasks.finish("scan", taskCompleted, built, "")
	d.store.replaceAll(fresh)
	last, _ := d.store.stateGet("scanned_folder")
	if folder != last {
		d.store.stateSet("scanned_folder", &folder)
	}
	// The hooks run unheld: one of them asks for the next scan.
	d.scanMu.Unlock()
	// They write to the person's files, so pictures that already lie in a
	// folder just picked, or just back, are not arrivals.
	if folder != "" && folder == last && !personal(cfg.wallpaperDir()) && !personal(cfg.videoDir()) {
		d.runAfterScan(prior, fresh)
	}
	d.broadcast("ryogami.wall.cache", map[string]interface{}{"status": "ready", "count": len(fresh)})
}
