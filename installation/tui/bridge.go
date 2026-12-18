// bridge.go is `ryoku-tui bridge`: the JSON-lines RPC the Shinkigen GUI
// installer drives. It owns no install logic of its own. Facts come from the
// same probes and catalogues the wizard renders, and an install fills the
// wizard's own model and hands the backend the environment installEnvChecked
// builds, so the GUI and the text installer cannot disagree about what a
// choice means on disk.
//
// stdin carries one request per line, stdout one reply or event per line and
// nothing else; stderr is free for logging. Secrets (the password, its hash,
// the LUKS passphrase) never reach either stream or the install log.
package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"ryoku-i18n"
	installerplan "ryoku-installerplan"

	"rsc.io/qr"
)

// bridgeDisk is one installable whole disk as the wizard lists it.
type bridgeDisk = diskRow

// The disk seams are vars so a test can stand in a disk the machine does not
// have; everything else the bridge reads runs the wizard's own code.
var (
	bridgeListDisks = listInstallableDisks
	bridgeDiskBytes = diskBytes
	// xkbHandoffPath is the keyboard handoff the live session reads, the same
	// file keymapRelaunch writes for the text installer.
	xkbHandoffPath = "/tmp/ryoku-xkb"
	// bridgeLsblkJSON reads one disk's partition table as lsblk JSON, and
	// bridgeZoneTab is the tzdata table the map places zones from.
	bridgeLsblkJSON = func(dev string) ([]byte, bool) {
		out, err := exec.Command("lsblk", "-J", "-b", "-p", "-o", "NAME,PARTLABEL,LABEL,FSTYPE,SIZE", dev).Output()
		return out, err == nil
	}
	bridgeZoneTab = "/usr/share/zoneinfo/zone1970.tab"
)

// diskBytes is sysDiskBytes with lsblk's byte count behind it: blockdev needs
// root, and a dry run of the GUI runs as the desktop user.
func diskBytes(dev string) int64 {
	if dev == demoDiskDev && demoDiskOn() {
		return demoDiskBytes
	}
	if n := sysDiskBytes(dev); n > 0 {
		return n
	}
	out, ok := run("lsblk", "-bdno", "SIZE", dev)
	if !ok {
		return 0
	}
	n, _ := strconv.ParseInt(firstField(out), 10, 64)
	return n
}

// listInstallableDisks is the wizard's own disk list (no pseudo devices, eMMC
// boot areas or the live medium; internal disks before USB ones), plus the
// dry run demo disk among the internal ones.
func listInstallableDisks() []bridgeDisk {
	disks := append(installableDisks(), demoDisks()...)
	slices.SortStableFunc(disks, func(a, b bridgeDisk) int {
		return cmp.Compare(boolRank(a.external()), boolRank(b.external()))
	})
	return disks
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ───────────────────────── dry run demo disk ─────────────────────────

// The dry run demo adds one made-up disk holding a Windows install with room
// beside it, so the GUI's drive picker offers a real choice on a dev box. It
// exists only with RYOKU_DRYRUN set and RYOKU_DRYRUN_DEMO_DISK=1, and the mock
// backend is the only thing that ever sees its name.
const (
	demoDiskDev   = "/dev/demo0"
	demoDiskModel = "Demo drive"
	demoDiskBytes = 512_000_000_000
)

// demoParts is the demo disk's table as the Windows installer leaves it.
var demoParts = []struct {
	name, partLabel, label, fstype, partType string
	bytes                                    int64
}{
	{"/dev/demo0p1", "EFI system partition", "SYSTEM", "vfat", espTypeGUID, 100 << 20},
	{"/dev/demo0p2", "Microsoft reserved partition", "", "", "e3c9e316-0b5c-4db8-817d-f92df00215ae", 16 << 20},
	{"/dev/demo0p3", "Basic data partition", "Windows", "ntfs", "ebd0a0a2-b9e5-4433-87c0-68b6b72699c7", 300_000_000_000},
	{"/dev/demo0p4", "", "Recovery", "ntfs", "de94bba4-06d1-4d40-a16a-bfd50179d6ac", 750 << 20},
}

func demoDiskOn() bool {
	return os.Getenv("RYOKU_DRYRUN") != "" && os.Getenv("RYOKU_DRYRUN_DEMO_DISK") == "1"
}

func demoDisks() []bridgeDisk {
	if !demoDiskOn() {
		return nil
	}
	return []bridgeDisk{{dev: demoDiskDev, model: demoDiskModel, tran: "sata"}}
}

// demoDiskLayout is what sysDiskLayout reads for the demo disk: the table
// through the wizard's own lsblk parser, and the alongside probe's answer for
// the space after the last partition.
func demoDiskLayout(disk string) (diskLayout, bool) {
	if disk != demoDiskDev || !demoDiskOn() {
		return diskLayout{}, false
	}
	var rows strings.Builder
	used := int64(1 << 20) // the GPT header and first alignment
	for _, p := range demoParts {
		fmt.Fprintf(&rows, "NAME=%q TYPE=\"part\" SIZE=\"%d\" FSTYPE=%q PARTTYPE=%q PARTLABEL=%q\n",
			p.name, p.bytes, p.fstype, p.partType, p.partLabel)
		used += p.bytes
	}
	dl := diskLayout{
		gpt: true, probeVerdict: "ok", espKind: "windows", espCount: 1, espFreeKiB: 70 << 10,
		existingBoot: "/EFI/Microsoft/Boot/bootmgfw.efi",
		regionStart:  used / 512, regionEnd: demoDiskBytes/512 - 34, // before the backup GPT
		freeG: int((demoDiskBytes - used) >> 30),
	}
	dl.parts, dl.windows, dl.bitlocker = parseDiskParts(rows.String())
	return dl, true
}

func demoDiskParts() []bridgePart {
	parts := make([]bridgePart, 0, len(demoParts))
	for _, p := range demoParts {
		parts = append(parts, bridgePart{Name: p.name, Label: def(p.label, p.partLabel), FSType: p.fstype, SizeBytes: p.bytes})
	}
	return parts
}

// bridgeHeartbeat touches shinkigen.alive: the session's watchdog reads its
// age to tell a hung GUI from a busy one.
func bridgeHeartbeat() error {
	path, now := runtimePath("shinkigen.alive"), time.Now()
	if err := os.Chtimes(path, now, now); err == nil {
		return nil
	}
	return os.WriteFile(path, nil, 0o644)
}

type bridge struct {
	in  io.Reader
	out *json.Encoder
	dry bool

	outMu sync.Mutex // one writer on stdout: replies and install events interleave
	base  *model     // the wizard model the facts and every install start from

	runMu     sync.Mutex
	running   *exec.Cmd
	lock      *installLock // the install lock, held while running (the backend holds it too)
	cancelled bool
	// retryDisk is the disk a failed install already partitioned: its debris is
	// that run's own, so a retry on it carries the wizard's retry permissions.
	retryDisk string
	installs  sync.WaitGroup
}

func newBridge(in io.Reader, out io.Writer) *bridge {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	return &bridge{in: in, out: enc, dry: os.Getenv("RYOKU_DRYRUN") != ""}
}

// runBridge serves requests until stdin closes, then waits for a running
// install to end: leaving would break its output pipe and kill the backend
// mid-write. A GUI that dies mid-install closes stdout too, so a broken pipe
// must fail the write, not end the process: the install runs on, holding the
// lock and writing its log, and the relaunched GUI follows it there.
// Returns the process exit code.
func runBridge(in io.Reader, out io.Writer) int {
	signal.Ignore(syscall.SIGPIPE)
	return newBridge(in, out).serve()
}

type bridgeRequest struct {
	Target   string          `json:"target"`
	ID       json.RawMessage `json:"id"`
	Op       string          `json:"op"`
	SSID     string          `json:"ssid"`
	Password string          `json:"password"`
	Keymap   string          `json:"keymap"`
	Lang     string          `json:"lang"`
	Action   string          `json:"action"`
	Answers  *bridgeAnswers  `json:"answers"`
}

type bridgeReply struct {
	ID     json.RawMessage `json:"id"`
	OK     bool            `json:"ok"`
	Result any             `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

func (b *bridge) emit(v any) {
	b.outMu.Lock()
	defer b.outMu.Unlock()
	if err := b.out.Encode(v); err != nil {
		fmt.Fprintln(os.Stderr, "ryoku-tui bridge: write:", err)
	}
}

func (b *bridge) reply(id json.RawMessage, result any, err error) {
	if err != nil {
		b.emit(bridgeReply{ID: id, OK: false, Error: guiText(err.Error())})
		return
	}
	if result == nil {
		result = struct{}{}
	}
	b.emit(bridgeReply{ID: id, OK: true, Result: result})
}

func (b *bridge) serve() int {
	// Wi-Fi association and disk probing can outlast the session watchdog.
	// Keep stateful commands ordered while the reader handles GUI heartbeats.
	requests := make(chan bridgeRequest, 8)
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for req := range requests {
			b.handle(req)
		}
	}()
	sc := bufio.NewScanner(b.in)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req bridgeRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			b.reply(nil, nil, fmt.Errorf("%s", i18n.T("The request is not valid JSON.")))
			continue
		}
		if req.Op == "heartbeat" {
			b.handle(req)
		} else {
			requests <- req
		}
	}
	close(requests)
	<-drained
	code := 0
	if err := sc.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "ryoku-tui bridge: read:", err)
		code = 1
	}
	b.installs.Wait()
	return code
}

func (b *bridge) handle(req bridgeRequest) {
	switch req.Op {
	case "facts":
		if req.Target != "" {
			if err := b.pickTarget(req.Target, req.Keymap); err != nil {
				b.reply(req.ID, nil, err)
				return
			}
		}
		b.reply(req.ID, b.facts(), nil)
	case "network":
		b.reply(req.ID, map[string]bool{"online": probeNetworkOnline()}, nil)
	case "wifi.scan":
		b.reply(req.ID, bridgeWifiScan(), nil)
	case "wifi.connect":
		b.reply(req.ID, nil, b.wifiConnect(req.SSID, req.Password))
	case "keyboard.set":
		b.reply(req.ID, nil, b.keyboardSet(req.Keymap))
	case "lang.set":
		b.reply(req.ID, nil, bridgeLangSet(req.Lang))
	case "install":
		b.install(req)
	case "cancel":
		b.cancel()
		b.reply(req.ID, nil, nil)
	case "power":
		b.power(req)
	case "socials":
		items, err := bridgeSocials()
		b.reply(req.ID, map[string]any{"items": items}, err)
	case "zones":
		b.reply(req.ID, map[string]any{"zones": bridgeZones(time.Now())}, nil)
	case "heartbeat":
		b.reply(req.ID, nil, bridgeHeartbeat())
	case "verify":
		b.verify(req)
	case "verify.cancel":
		b.verifyCancel()
		b.reply(req.ID, nil, nil)
	default:
		b.reply(req.ID, nil, fmt.Errorf("%s", i18n.Tf("Unknown request %q.", req.Op)))
	}
}

// bridgeSocial is one community link the done page shows, with its QR code as
// rows of '0'/'1' (one string per row, '1' a dark module) the GUI paints.
type bridgeSocial struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	URL   string   `json:"url"`
	Size  int      `json:"size"`
	Rows  []string `json:"rows"`
}

// bridgeSocials encodes the text installer's community links, then the docs.
func bridgeSocials() ([]bridgeSocial, error) {
	links := append(socialLinks[:len(socialLinks):len(socialLinks)], socialLink{id: "docs", label: "Docs", url: ryokuSupportURL})
	items := make([]bridgeSocial, 0, len(links))
	for _, l := range links {
		code, err := qr.Encode(l.url, qr.M)
		if err != nil {
			return nil, err
		}
		rows := make([]string, code.Size)
		row := make([]byte, code.Size)
		for y := range code.Size {
			for x := range code.Size {
				row[x] = '0'
				if code.Black(x, y) {
					row[x] = '1'
				}
			}
			rows[y] = string(row)
		}
		items = append(items, bridgeSocial{ID: l.id, Label: l.label, URL: l.url, Size: code.Size, Rows: rows})
	}
	return items, nil
}

// model returns the wizard model, built once: newModel runs the hardware,
// disk and network probes the wizard itself starts with.
func (b *bridge) model() model {
	if b.base == nil {
		m := newModel()
		b.base = &m
	}
	m := *b.base
	m.picks = make(map[string]string, len(b.base.picks))
	for k, v := range b.base.picks {
		m.picks[k] = v
	}
	return m
}

// withDisk loads the disk-layout step for dev under strategy, exactly as the
// wizard does when it reaches it. The GUI offers no carve, so a partition is
// never shrunk unless the user picked it: the carve candidates are dropped and
// the free-space gate decides alone.
func (m model) withDisk(dev, strategy string) model {
	return m.withDiskLayout(dev, strategy, sysDiskLayout(dev))
}

// withDiskLayout is withDisk with the disk already read, so facts can judge
// both strategies from one probe.
func (m model) withDiskLayout(dev, strategy string, dl diskLayout) model {
	m.diskDev = dev
	m.diskBytes = bridgeDiskBytes(dev)
	m.diskTotal = int(m.diskBytes / (1 << 30))
	m.picks = maps.Clone(m.picks) // the strategy is this copy's own
	m.picks["disk"] = strategy
	if idx := flowIndex(m.flow, "partitions"); idx >= 0 {
		m.idx = idx
		m.enterPos, m.enterVel = 0, 0
		m.applyDiskLayout(dl)
	}
	m.resizeParts, m.carvePart, m.carveTakeMiB = nil, -1, 0
	return m
}

// ───────────────────────── facts ─────────────────────────

type bridgeLabel struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type bridgeOption struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

type bridgeChoice struct {
	Scrolling bool   `json:"scrolling,omitempty"`
	ID        string `json:"id"`
	Label     string `json:"label"`
	Detail    string `json:"detail"`
	Default   bool   `json:"default"`
}

type bridgeAlongside struct {
	Possible  bool   `json:"possible"`
	FreeBytes int64  `json:"freeBytes"`
	Reason    string `json:"reason"`
}

type bridgeDiskFact struct {
	Dev       string                  `json:"dev"`
	Model     string                  `json:"model"`
	SizeBytes int64                   `json:"sizeBytes"`
	SizeLabel string                  `json:"sizeLabel"`
	Removable bool                    `json:"removable"`
	Bus       string                  `json:"bus"`      // lsblk TRAN: nvme, sata, usb, ... ("" when unknown)
	External  bool                    `json:"external"` // on USB or removable: never the default target
	Existing  []string                `json:"existing"`
	Parts     []bridgePart            `json:"parts"`
	TooSmall  bool                    `json:"tooSmall"`
	BitLocker bool                    `json:"bitlocker"`
	Alongside bridgeAlongside         `json:"alongside"`
	Layouts   map[string]bridgeLayout `json:"layouts"`
	Ack       bridgeAck               `json:"ack"`
}

// bridgeLayout is the layout step's rows for one strategy: the ESP and swap
// ranges in GiB (esp is null when the strategy keeps the existing ESP) and the
// subvolume defaults. swap.max assumes esp.def; the install clamps again.
type bridgeLayout struct {
	ESP       *bridgeRange `json:"esp"`
	Swap      bridgeRange  `json:"swap"`
	Snapshots bool         `json:"snapshots"`
	Home      bool         `json:"home"`
	Backups   bool         `json:"backups"`
}

type bridgeRange struct {
	Min  int `json:"min"`
	Max  int `json:"max"`
	Def  int `json:"def"`
	Step int `json:"step"`
}

// bridgeAck says which strategies make install demand wipeConfirmed.
type bridgeAck struct {
	Whole     bool `json:"whole"`
	Alongside bool `json:"alongside"`
}

func layoutFact(m model) bridgeLayout {
	l := bridgeLayout{Snapshots: m.snapshots, Home: m.sepHome, Backups: m.backups}
	if m.picks["disk"] != "alongside" { // alongside boots from a fixed 2 GiB partition
		v, mn, mx, step, _ := m.rowSpec("esp")
		l.ESP = &bridgeRange{mn, mx, v, step}
	}
	v, mn, mx, step, _ := m.rowSpec("swap")
	l.Swap = bridgeRange{mn, mx, v, step}
	return l
}

// bridgePart is one partition already on a disk, so the GUI can show what a
// wipe or an alongside install touches. Label is the filesystem label, else
// the GPT partition name.
type bridgePart struct {
	Name      string `json:"name"`
	Label     string `json:"label"`
	FSType    string `json:"fstype"`
	SizeBytes int64  `json:"sizeBytes"`
}

// diskParts lists the partitions lsblk reports for dev; none when it cannot
// read the disk.
func diskParts(dev string) []bridgePart {
	if dev == demoDiskDev && demoDiskOn() {
		return demoDiskParts()
	}
	out, ok := bridgeLsblkJSON(dev)
	if !ok {
		return []bridgePart{}
	}
	return parseLsblkParts(out)
}

// parseLsblkParts reads `lsblk -J -b` output for one disk: the disk's direct
// children are its partitions. Older lsblk prints sizes as strings, newer as
// numbers; both parse.
func parseLsblkParts(data []byte) []bridgePart {
	type node struct {
		Name      string          `json:"name"`
		PartLabel string          `json:"partlabel"`
		Label     string          `json:"label"`
		FSType    string          `json:"fstype"`
		Size      json.RawMessage `json:"size"`
		Children  []node          `json:"children"`
	}
	var doc struct {
		Devices []node `json:"blockdevices"`
	}
	parts := []bridgePart{}
	if json.Unmarshal(data, &doc) != nil {
		return parts
	}
	for _, d := range doc.Devices {
		for _, c := range d.Children {
			size, _ := strconv.ParseInt(strings.Trim(string(c.Size), `"`), 10, 64)
			parts = append(parts, bridgePart{Name: c.Name, Label: def(c.Label, c.PartLabel), FSType: c.FSType, SizeBytes: size})
		}
	}
	return parts
}

// bridgeZone places one timezone on the GUI's map.
type bridgeZone struct {
	ID     string  `json:"id"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Offset string  `json:"offset"`
}

// bridgeZones reads zone1970.tab, keeping the zones the timezone list offers
// so every point on the map is a zone the install accepts.
func bridgeZones(now time.Time) []bridgeZone {
	data, err := os.ReadFile(bridgeZoneTab)
	if err != nil {
		return []bridgeZone{}
	}
	offered := map[string]bool{}
	for _, it := range timezones() {
		offered[it.key] = true
	}
	return parseZoneTab(string(data), offered, now)
}

// parseZoneTab turns zone1970.tab lines (codes, coordinates, TZ, comment)
// into map points with each zone's UTC offset at now.
func parseZoneTab(tab string, offered map[string]bool, now time.Time) []bridgeZone {
	zones := []bridgeZone{}
	for _, line := range strings.Split(tab, "\n") {
		if line == "" || line[0] == '#' {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 3 || !offered[f[2]] {
			continue
		}
		lat, lon, ok := parseISO6709(f[1])
		if !ok {
			continue
		}
		loc, err := time.LoadLocation(f[2])
		if err != nil {
			continue
		}
		_, secs := now.In(loc).Zone()
		zones = append(zones, bridgeZone{ID: f[2], Lat: lat, Lon: lon, Offset: utcOffsetLabel(secs)})
	}
	return zones
}

// parseISO6709 reads zone.tab's ±DDMM±DDDMM or ±DDMMSS±DDDMMSS into decimal
// degrees.
func parseISO6709(s string) (lat, lon float64, ok bool) {
	if s == "" {
		return 0, 0, false
	}
	cut := strings.IndexAny(s[1:], "+-") + 1
	if cut < 1 {
		return 0, 0, false
	}
	lat, ok1 := iso6709Part(s[:cut], 2)
	lon, ok2 := iso6709Part(s[cut:], 3)
	return lat, lon, ok1 && ok2
}

// iso6709Part reads one signed component: deg degree digits, then minutes
// and optional seconds.
func iso6709Part(s string, deg int) (float64, bool) {
	if len(s) != 1+deg+2 && len(s) != 1+deg+4 || (s[0] != '+' && s[0] != '-') {
		return 0, false
	}
	v, scale := 0.0, 1.0
	for i, n := 1, deg; i < len(s); i, n = i+n, 2 {
		d, err := strconv.Atoi(s[i : i+n])
		if err != nil {
			return 0, false
		}
		v += float64(d) / scale
		scale *= 60
	}
	if s[0] == '-' {
		v = -v
	}
	return v, true
}

// utcOffsetLabel writes an offset in seconds east of UTC as "UTC+0",
// "UTC-5" or "UTC+5:30".
func utcOffsetLabel(secs int) string {
	sign := "+"
	if secs < 0 {
		sign, secs = "-", -secs
	}
	label := fmt.Sprintf("UTC%s%d", sign, secs/3600)
	if m := secs % 3600 / 60; m != 0 {
		label += fmt.Sprintf(":%02d", m)
	}
	return label
}

type bridgeComponent struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Group        string `json:"group"`
	GroupLabel   string `json:"groupLabel"`
	Detail       string `json:"detail"`
	Default      bool   `json:"default"`
	Locked       bool   `json:"locked"`
	LockReason   string `json:"lockReason"`
	Available    bool   `json:"available"`
	NeedsNetwork bool   `json:"needsNetwork"`
}

type bridgeGaming struct {
	Offered bool   `json:"offered"`
	Label   string `json:"label"`
	Detail  string `json:"detail"`
	Reason  string `json:"reason"`
}

type bridgeFacts struct {
	Universal      bool                      `json:"universal"`
	Target         string                    `json:"target"`
	Kernel         string                    `json:"kernel"`
	Targets        []onlineTarget            `json:"targets,omitempty"`
	Variant        string                    `json:"variant"`
	DryRun         bool                      `json:"dryRun"`
	Offline        bool                      `json:"offline"`
	MediaError     string                    `json:"mediaError,omitempty"`
	Firmware       string                    `json:"firmware"`
	SecureBoot     bool                      `json:"secureBoot"`
	Online         bool                      `json:"online"`
	HasWifi        bool                      `json:"hasWifi"`
	HostnameGuess  string                    `json:"hostnameGuess"`
	ProfileGuess   string                    `json:"profileGuess"`
	Profiles       []bridgeOption            `json:"profiles"`
	Hardware       bridgeHardware            `json:"hardware"`
	GPUModes       []bridgeOption            `json:"gpuModes"`
	Disks          []bridgeDiskFact          `json:"disks"`
	Keymaps        []bridgeLabel             `json:"keymaps"`
	Locales        []bridgeLabel             `json:"locales"`
	Timezones      []string                  `json:"timezones"`
	TimezoneGuess  string                    `json:"timezoneGuess"`
	DiskGuess      string                    `json:"diskGuess"` // the default target: "" when no internal disk fits
	Languages      []bridgeLabel             `json:"languages"`
	Choices        map[string][]bridgeChoice `json:"choices"`
	Components     []bridgeComponent         `json:"components"`
	Gaming         bridgeGaming              `json:"gaming"`
	Limits         bridgeLimits              `json:"limits"`
	InstallRunning bool                      `json:"installRunning"`
	InstallLog     string                    `json:"installLog"` // the running install's log, when installRunning
	// answers this image cannot change (the NixOS offline image's prebuilt
	// setup), keyed like the GUI's answers
	Fixed map[string]string `json:"fixed,omitempty"`
}

// bridgeHardware is the wizard's hardware card as data.
type bridgeHardware struct {
	CPU        string      `json:"cpu"`
	GPUs       []bridgeGPU `json:"gpus"`
	RAMBytes   int64       `json:"ramBytes"`
	Firmware   string      `json:"firmware"`
	SecureBoot bool        `json:"secureBoot"`
	Hybrid     bool        `json:"hybrid"`
	VM         bool        `json:"vm"`
	BitLocker  bool        `json:"bitlocker"` // a BitLocker volume on any installable disk
}

type bridgeGPU struct {
	Vendor string `json:"vendor"` // amd, intel, nvidia or other
	Name   string `json:"name"`
}

// bridgeLimits are the account rules install checks, for the GUI to check as
// the user types.
type bridgeLimits struct {
	UsernameRe  string `json:"usernameRe"`
	HostnameRe  string `json:"hostnameRe"`
	MinPassword int    `json:"minPassword"`
}

func hardwareFact(m model, disks []bridgeDiskFact) bridgeHardware {
	hw := ensureHW()
	h := bridgeHardware{
		CPU: hw.cpu, GPUs: []bridgeGPU{}, RAMBytes: hw.memBytes, Firmware: "uefi",
		SecureBoot: m.hwSecureBoot, Hybrid: m.hwHybrid, VM: hw.vm,
	}
	if m.hwBIOS {
		h.Firmware = "bios"
	}
	for _, line := range hw.gpus {
		h.GPUs = append(h.GPUs, bridgeGPU{gpuVendor(line), gpuName(line)})
	}
	for _, d := range disks {
		h.BitLocker = h.BitLocker || d.BitLocker
	}
	return h
}

func (b *bridge) pickTarget(id, keymap string) error {
	if b.base == nil {
		b.model()
	}
	if b.base.target.ID == id {
		return b.base.selectTarget(id, keymap)
	}
	b.runMu.Lock()
	defer b.runMu.Unlock()
	if b.running != nil {
		return bridgeErr("Wait for the install to finish first.")
	}
	if err := b.base.selectTarget(id, keymap); err != nil {
		return err
	}
	b.retryDisk = ""
	return nil
}

func (b *bridge) facts() bridgeFacts {
	m := b.model()
	m.refreshNetwork()
	plan := installerChoicesForVariant(m.variant)
	f := bridgeFacts{
		Universal:     m.universal(),
		Target:        m.target.ID,
		Kernel:        m.target.Kernel,
		Variant:       m.variant,
		DryRun:        b.dry,
		Offline:       m.source.repo != "",
		MediaError:    m.source.problem,
		Firmware:      "uefi",
		SecureBoot:    m.hwSecureBoot,
		Online:        m.netOnline,
		HasWifi:       hasWifiDevice(),
		HostnameGuess: "ryoku",
		ProfileGuess:  def(m.hwProfile, "vm"),
		GPUModes:      []bridgeOption{},
		Disks:         []bridgeDiskFact{},
		TimezoneGuess: timezoneGuess(),
		Choices:       map[string][]bridgeChoice{},
	}
	if m.universal() {
		f.Targets = onlineTargets()
	}
	if m.hwBIOS {
		f.Firmware = "bios"
	}
	if m.hwHybrid && m.variant != variantNixOS && m.variant != variantUniversal {
		for _, it := range gpuModes() {
			f.GPUModes = append(f.GPUModes, bridgeOption{it.key, it.label, it.hint})
		}
	}
	if m.variant != variantUniversal {
		for _, d := range bridgeListDisks() {
			f.Disks = append(f.Disks, diskFact(m, d, b.dry))
		}
	}
	f.Keymaps = labelsOf(keymaps())
	f.Locales = labelsOf(locales())
	for _, it := range timezones() {
		f.Timezones = append(f.Timezones, it.key)
	}
	for _, l := range i18n.Languages() {
		label := l.Native
		if label == "" {
			label = l.Name
		}
		f.Languages = append(f.Languages, bridgeLabel{l.Code, label})
	}

	var compositors []bridgeChoice
	for _, it := range compositorsForVariant(m.variant) {
		if a, ok := plan.Lookup(installerplan.Compositor, it.key); ok && a.Available {
			compositors = append(compositors, bridgeChoice{
				ID: it.key, Label: it.label, Detail: it.hint,
				Default: it.key == m.picks["compositor"], Scrolling: a.Choice.Scrolling,
			})
		}
	}
	f.Choices[installerplan.Compositor] = compositors
	f.Choices[installerplan.Browser] = choicesOf(browsersForVariant(m.variant), installerplan.FreshDefault(installerplan.Browser))
	f.Choices[installerplan.LoginShell] = choicesOf(loginShellsForVariant(m.variant), installerplan.FreshDefault(installerplan.LoginShell))
	f.Choices[installerplan.FileManager] = choicesOf(fileManagersForVariant(m.variant), installerplan.FreshDefault(installerplan.FileManager))

	f.Components = []bridgeComponent{}
	for _, a := range plan.Components() {
		c := a.Component
		if c.Step != installerplan.ComponentApps {
			continue
		}
		reason := ""
		if a.Locked || !a.Available {
			reason = i18n.T(a.Reason)
		}
		f.Components = append(f.Components, bridgeComponent{
			ID: c.ID, Label: i18n.T(c.Label), Group: c.Group, GroupLabel: i18n.T(c.GroupLabel),
			Detail: i18n.T(c.Detail), Default: c.DefaultOn || a.Locked, Locked: a.Locked,
			LockReason: reason, Available: a.Available,
			NeedsNetwork: c.NeedsNetwork || c.Delivery == installerplan.DeliveryDownload,
		})
	}
	if gaming, ok := plan.GamingComponent(); ok {
		label := i18n.T(gaming.Component.Label)
		reason := m.gamingUnavailableReason()
		f.Gaming = bridgeGaming{
			Offered: reason == "",
			Label:   label,
			Detail:  strings.Join(gamingStep(m.variant, gaming.Component.Label).desc, " "),
			Reason:  guiText(reason),
		}
	}
	f.DiskGuess = diskGuess(f.Disks)
	f.Hardware = hardwareFact(m, f.Disks)
	f.Profiles = []bridgeOption{}
	if m.variant != variantNixOS && m.variant != variantUniversal {
		for _, it := range profiles() {
			f.Profiles = append(f.Profiles, bridgeOption{it.key, it.label, it.hint})
		}
	} else {
		f.ProfileGuess = ""
	}
	if m.variant == variantUniversal {
		f.Choices = map[string][]bridgeChoice{}
		f.Components = []bridgeComponent{}
		f.Gaming = bridgeGaming{}
	}
	if p, ok := m.nixOffline(); ok {
		f.pinNixOffline(p)
	}
	f.Limits = bridgeLimits{UsernameRe: accountNameRe.String(), HostnameRe: hostRe.String(), MinPassword: 1}
	// installRunning means another process's install (a GUI relaunched over a
	// running one); this bridge's own install holds the lock too but is no
	// stranger, and the GUI already follows it through events.
	b.runMu.Lock()
	own := b.running != nil
	b.runMu.Unlock()
	if !own {
		f.InstallRunning, f.InstallLog = installLockHeld()
	}
	return f
}

// pinNixOffline narrows every choice to the one setup the offline NixOS
// image carries prebuilt.
func (f *bridgeFacts) pinNixOffline(p nixOffline) {
	f.Fixed = map[string]string{
		"username": p.Username, "hostname": p.Hostname, "timezone": p.TimeZone, "locale": p.Locale,
		"keymap": p.KeyboardLayout, "compositor": p.Compositor, "browser": p.Browser, "loginShell": p.Shell,
	}
	f.HostnameGuess, f.TimezoneGuess, f.Timezones = p.Hostname, p.TimeZone, []string{p.TimeZone}
	only := func(labels []bridgeLabel, id string) []bridgeLabel {
		for _, l := range labels {
			if l.ID == id {
				return []bridgeLabel{l}
			}
		}
		return []bridgeLabel{{ID: id, Label: id}}
	}
	f.Keymaps, f.Locales = only(f.Keymaps, p.KeyboardLayout), only(f.Locales, p.Locale)
	for kind, id := range map[string]string{installerplan.Compositor: p.Compositor, installerplan.Browser: p.Browser, installerplan.LoginShell: p.Shell} {
		var keep []bridgeChoice
		for _, c := range f.Choices[kind] {
			if c.ID == id {
				c.Default = true
				keep = append(keep, c)
			}
		}
		f.Choices[kind] = keep
	}
	var apps []bridgeComponent
	for _, c := range f.Components {
		if slices.Contains(p.OptionalApps, c.ID) {
			c.Default, c.Locked, c.LockReason = true, true, i18n.T("Part of the offline system")
			apps = append(apps, c)
		}
	}
	f.Components = apps
	f.Gaming = bridgeGaming{}
}

// diskFact describes one disk the way the wizard's target and layout steps
// judge it: the size label, what is on it, and whether alongside can run.
func diskFact(base model, d bridgeDisk, dry bool) bridgeDiskFact {
	dl := sysDiskLayout(d.dev)
	m := base.withDiskLayout(d.dev, "alongside", dl)
	whole := base.withDiskLayout(d.dev, "whole", dl)
	fact := bridgeDiskFact{
		Dev: d.dev, Model: d.model, Removable: d.removable, Bus: d.tran, External: d.external(),
		SizeBytes: m.diskBytes, SizeLabel: humanSize(m.diskBytes),
		Existing: []string{}, Parts: diskParts(d.dev), TooSmall: m.diskTotal < m.minimumDiskGiB(),
		BitLocker: m.bitlocker,
		Layouts:   map[string]bridgeLayout{"whole": layoutFact(whole)},
		Ack:       bridgeAck{Whole: whole.needsEraseAck()},
	}
	for _, p := range m.existing {
		fact.Existing = append(fact.Existing, p.dev)
	}
	if base.variant == variantNixOS {
		fact.Alongside.Reason = i18n.T("NixOS requires a whole disk.")
		fact.Layouts = map[string]bridgeLayout{}
		return fact
	}
	fact.Alongside.FreeBytes = int64(m.freeAlongside()) << 30
	if len(m.existing) == 0 {
		fact.Alongside.Reason = i18n.T("The disk is empty, so there is nothing to keep.")
	} else {
		fact.Alongside.Reason = layoutReason(m, dry)
	}
	fact.Alongside.Possible = fact.Alongside.Reason == ""
	if fact.Alongside.Possible {
		fact.Layouts["alongside"] = layoutFact(m)
		fact.Ack.Alongside = m.needsEraseAck()
	}
	return fact
}

// diskGuess is the target the GUI starts on: the first internal disk big
// enough for Ryoku. Never an external (USB or removable) one, which is most
// likely someone's data drive; with no internal disk that fits, the user
// picks one themselves.
func diskGuess(disks []bridgeDiskFact) string {
	for _, d := range disks {
		if !d.External && !d.TooSmall {
			return d.Dev
		}
	}
	return ""
}

// bridgeIsRoot is a var so a test can play the unprivileged dry run.
var bridgeIsRoot = func() bool { return os.Geteuid() == 0 }

// layoutReason is partBlockReason in GUI wording. An unprivileged dry run
// cannot read the partition table (blkid needs root), so the wizard's verdict
// there would be a false "needs a GPT disk"; say what is actually missing.
func layoutReason(m model, dry bool) string {
	if m.picks["disk"] == "alongside" && dry && !bridgeIsRoot() && m.diskDev != demoDiskDev {
		return i18n.T("Run as root to check free space.")
	}
	return guiText(m.partBlockReason())
}

// guiPhrasings maps wizard sentences that point at TUI keys and menu labels
// to the same advice in the GUI's terms. Keys are the English sources; the
// match runs against their translation, so it holds in every language.
var guiPhrasings = [][2]string{
	{"Disk is %dG; Ryoku needs at least %dG. Press esc to pick another.",
		"Disk is %dG; Ryoku needs at least %dG. Pick another disk."},
	{"Legacy BIOS supports whole-disk installation only; press esc and choose 'Erase whole disk'.",
		"Legacy BIOS supports whole-disk installation only; choose the whole disk instead."},
	{"alongside needs a GPT disk; press esc and choose 'Erase whole disk'.",
		"Installing alongside needs a GPT disk; choose the whole disk instead."},
	{"Only %dG free; alongside needs %dG (a %dG root plus a %dG boot partition). Shrink an existing partition first, or press esc and choose 'Erase whole disk'.",
		"Only %dG free; alongside needs %dG (a %dG root plus a %dG boot partition). Shrink an existing partition first, or choose the whole disk instead."},
	{"Not enough free space; select a partition below and use ←/→ to set how much space Ryoku gets.",
		"Not enough free space on this disk; choose the whole disk instead."},
	{"No free space, and no partition here can be shrunk safely (see reasons below). Press esc to pick another disk or 'Erase whole disk'.",
		"No free space, and no partition here can be shrunk safely. Pick another disk or choose the whole disk instead."},
	{"Choose a disk strategy first (press esc).",
		"Choose a disk strategy first."},
	{"No internet connection, and this image has no offline package set. Go back to the Network step to connect.",
		"No internet connection, and this image has no offline package set. Connect to a network first."},
}

var fmtVerbRe = regexp.MustCompile(`%(?:\[(\d+)\])?d`)

// guiPattern turns a translated format string into a regexp whose groups are
// its %d arguments, plus each group's argument position (explicit %[n]d too).
func guiPattern(format string) (*regexp.Regexp, []int) {
	var pat strings.Builder
	var order []int
	next, last := 0, 0
	for _, loc := range fmtVerbRe.FindAllStringSubmatchIndex(format, -1) {
		pat.WriteString(regexp.QuoteMeta(format[last:loc[0]]))
		pat.WriteString(`(-?\d+)`)
		arg := next
		if loc[2] >= 0 {
			n, _ := strconv.Atoi(format[loc[2]:loc[3]])
			arg = n - 1
		}
		order = append(order, arg)
		next = arg + 1
		last = loc[1]
	}
	pat.WriteString(regexp.QuoteMeta(format[last:]))
	re, err := regexp.Compile("^" + pat.String() + "$")
	if err != nil {
		return nil, nil
	}
	return re, order
}

// keyHintRe catches a trailing key-hint clause a TUI sentence the table above
// does not know may still carry ("press esc to ...", "(press enter)", "q to quit").
var keyHintRe = regexp.MustCompile(`(?i)\s*(?:[;,]\s*(?:or\s+)?|\(\s*)?(?:(?:press|hit)\s+(?:esc|enter|tab|space|q|r|ctrl\+\S+)|q to quit|ctrl\+\S+)\b[^.;)]*\)?[.;]?`)

// guiText rewords a reason or error for the GUI: it has no esc key, no
// 'Erase whole disk' menu row and no Network step to go back to.
func guiText(s string) string {
	if s == "" {
		return s
	}
	for _, p := range guiPhrasings {
		from := i18n.T(p[0])
		if !strings.Contains(p[0], "%") {
			if s == from {
				return i18n.T(p[1])
			}
			continue
		}
		re, order := guiPattern(from)
		if re == nil {
			continue
		}
		match := re.FindStringSubmatch(s)
		if match == nil {
			continue
		}
		args := make([]any, len(order))
		for i, arg := range order {
			if arg < 0 || arg >= len(args) {
				return strings.TrimSpace(keyHintRe.ReplaceAllString(s, "."))
			}
			n, _ := strconv.Atoi(match[i+1])
			args[arg] = n
		}
		return i18n.Tf(p[1], args...)
	}
	out := strings.TrimSpace(keyHintRe.ReplaceAllString(s, "."))
	out = strings.ReplaceAll(out, "..", ".")
	if out == "." {
		return ""
	}
	return out
}

func labelsOf(items []item) []bridgeLabel {
	out := make([]bridgeLabel, 0, len(items))
	for _, it := range items {
		out = append(out, bridgeLabel{it.key, it.label})
	}
	return out
}

func choicesOf(items []item, fresh string) []bridgeChoice {
	out := make([]bridgeChoice, 0, len(items))
	for _, it := range items {
		out = append(out, bridgeChoice{ID: it.key, Label: it.label, Detail: it.hint, Default: it.key == fresh})
	}
	return out
}

func hasWifiDevice() bool {
	out, ok := run("nmcli", "-t", "-f", "TYPE", "dev")
	if !ok {
		return false
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.TrimSpace(l) == "wifi" {
			return true
		}
	}
	return false
}

func timezoneGuess() string {
	if tz, ok := run("timedatectl", "show", "-p", "Timezone", "--value"); ok {
		if tz, err := normalizeTimezone(tz); err == nil && tz != "auto" {
			return tz
		}
	}
	return "UTC"
}

// ───────────────────────── small live actions ─────────────────────────

type bridgeNetwork struct {
	SSID      string `json:"ssid"`
	Signal    int    `json:"signal"`
	Secure    bool   `json:"secure"`
	Connected bool   `json:"connected"`
}

// bridgeWifiScan lists nearby networks, one row per SSID (the strongest
// access point, connected if any of them is). Read-only, so a dry run scans too.
func bridgeWifiScan() []bridgeNetwork {
	nets := []bridgeNetwork{}
	out, ok := run("nmcli", "-t", "-f", "IN-USE,SSID,SIGNAL,SECURITY", "dev", "wifi", "list", "--rescan", "auto")
	if !ok {
		return nets
	}
	at := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		f := splitNMTerse(line) // nmcli terse escapes ':' and '\' inside SSIDs
		if len(f) < 4 || f[1] == "" {
			continue
		}
		signal, _ := strconv.Atoi(strings.TrimSpace(f[2]))
		sec := strings.TrimSpace(f[3])
		n := bridgeNetwork{SSID: f[1], Signal: max(0, min(100, signal)), Secure: sec != "" && sec != "--", Connected: strings.TrimSpace(f[0]) == "*"}
		if i, seen := at[n.SSID]; seen {
			prev := &nets[i]
			prev.Connected = prev.Connected || n.Connected
			prev.Signal = max(prev.Signal, n.Signal)
			continue
		}
		at[n.SSID] = len(nets)
		nets = append(nets, n)
	}
	return nets
}

func (b *bridge) wifiConnect(ssid, password string) error {
	if strings.TrimSpace(ssid) == "" {
		return fmt.Errorf("%s", i18n.T("Pick a network first."))
	}
	if b.dry {
		return nil
	}
	if wifiConnect(ssid, password) && probeNetworkOnline() {
		return nil
	}
	return fmt.Errorf("%s", i18n.T("Could not connect. Check the password and try again."))
}

// keyboardSet hands the layout to the live session the way keymapRelaunch
// does for the text installer: console keymap, XKB layout, XKB variant.
func (b *bridge) keyboardSet(code string) error {
	if b.base != nil && b.base.variant == variantNixOS {
		if reason := nixKeyboardProblem(code); reason != "" {
			return fmt.Errorf("%s", reason)
		}
	}
	known := false
	for _, it := range keymaps() {
		if it.key == code {
			known = true
			break
		}
	}
	if !known {
		return fmt.Errorf("%s", i18n.Tf("Unknown keyboard layout %q.", code))
	}
	if b.dry {
		return nil
	}
	applyKeymap(code)
	lay, varnt := xkbFromKeymap(code)
	if err := os.WriteFile(xkbHandoffPath, []byte(code+"\n"+lay+"\n"+varnt+"\n"), 0o644); err != nil {
		return fmt.Errorf("%s", i18n.Tf("Could not save the keyboard layout: %s", err))
	}
	return nil
}

func bridgeLangSet(code string) error {
	if _, ok := i18n.Find(code); !ok {
		return fmt.Errorf("%s", i18n.Tf("Unknown language %q.", code))
	}
	i18n.Use(code)
	return nil
}

func (b *bridge) power(req bridgeRequest) {
	if req.Action != "reboot" && req.Action != "poweroff" && req.Action != "firmware" {
		b.reply(req.ID, nil, fmt.Errorf("%s", i18n.Tf("Unknown power action %q.", req.Action)))
		return
	}
	b.runMu.Lock()
	busy := b.running != nil
	b.runMu.Unlock()
	if busy {
		b.reply(req.ID, nil, fmt.Errorf("%s", i18n.T("Wait for the install to finish first.")))
		return
	}
	b.reply(req.ID, nil, nil) // answer first: the machine may go down next
	applyExit(req.Action)
}

func (b *bridge) cancel() {
	b.runMu.Lock()
	defer b.runMu.Unlock()
	if b.running != nil {
		b.cancelled = true
		killBackend(b.running)
	}
}

// ───────────────────────── install ─────────────────────────

type bridgeAnswers struct {
	Target         string              `json:"target"`
	Variant        string              `json:"variant"`
	Kernel         string              `json:"kernel"`
	ConfirmDisk    string              `json:"confirmDisk"`
	Lang           string              `json:"lang"`
	Keymap         string              `json:"keymap"`
	Locale         string              `json:"locale"`
	Timezone       string              `json:"timezone"`
	Disk           string              `json:"disk"`
	Strategy       string              `json:"strategy"`
	WipeConfirmed  bool                `json:"wipeConfirmed"`
	Encrypt        bool                `json:"encrypt"`
	LUKSPassphrase string              `json:"luksPassphrase"`
	SecureBoot     bool                `json:"secureBoot"`
	Compositor     string              `json:"compositor"`
	Browser        string              `json:"browser"`
	LoginShell     string              `json:"loginShell"`
	FileManager    string              `json:"fileManager"`
	Components     map[string]bool     `json:"components"`
	Gaming         bool                `json:"gaming"`
	GPU            string              `json:"gpu"`
	Profile        string              `json:"profile"`
	FullName       string              `json:"fullName"`
	Username       string              `json:"username"`
	Password       string              `json:"password"`
	Hostname       string              `json:"hostname"`
	RootMode       string              `json:"rootMode"` // locked (default) or password
	RootPassword   string              `json:"rootPassword"`
	People         []bridgePerson      `json:"people"`
	Layout         *bridgeLayoutAnswer `json:"layout"`
}

// bridgePerson is one more account beside the main one (which is always an
// administrator): the wizard's Other people step.
type bridgePerson struct {
	Username string `json:"username"`
	FullName string `json:"fullName"`
	Role     string `json:"role"` // admin or standard
	Password string `json:"password"`
}

// bridgeLayoutAnswer is the layout step's rows; an omitted one keeps the
// wizard default, and sizes clamp the way the wizard's arrows do.
type bridgeLayoutAnswer struct {
	ESPGiB    *int  `json:"espGiB"`
	SwapGiB   *int  `json:"swapGiB"`
	Snapshots *bool `json:"snapshots"`
	Home      *bool `json:"home"`
	Backups   *bool `json:"backups"`
}

func bridgeErr(s string) error { return fmt.Errorf("%s", i18n.T(s)) }

// applyLayout sets the layout rows the GUI chose on a model already at the
// layout step. The ESP row exists only for the whole disk, as in the wizard;
// it goes first because it moves the swap ceiling.
func (m *model) applyLayout(l *bridgeLayoutAnswer) {
	if l == nil {
		return
	}
	if l.ESPGiB != nil && m.picks["disk"] != "alongside" {
		m.setRow("esp", *l.ESPGiB)
	}
	if l.SwapGiB != nil {
		m.setRow("swap", *l.SwapGiB)
	}
	for _, t := range []struct {
		v   *bool
		dst *bool
	}{{l.Snapshots, &m.snapshots}, {l.Home, &m.sepHome}, {l.Backups, &m.backups}} {
		if t.v != nil {
			*t.dst = *t.v
		}
	}
}

// bridgeAccounts checks and hashes the accounts the way the wizard's
// Administrator, Root account and Other people steps do; accountsEnv and
// extraUsersTSV then turn them into the backend's environment.
func bridgeAccounts(a bridgeAnswers) (accountsState, error) {
	acc := accountsState{adminName: a.Username, adminFullName: strings.TrimSpace(a.FullName), rootMode: rootModeLocked}
	if err := validateAccountFullName(acc.adminFullName); err != nil {
		return acc, fmt.Errorf("%s", i18n.Tf("Full name: %s", err))
	}
	switch a.RootMode {
	case "", rootModeLocked:
	case rootModePassword:
		if a.RootPassword == "" {
			return acc, bridgeErr("Choose a password for the root account.")
		}
		hash, err := hashPassword(a.RootPassword)
		if err != nil {
			return acc, fmt.Errorf("%s", i18n.Tf("could not hash the password: %s", err))
		}
		acc.rootMode, acc.rootHash = rootModePassword, hash
	default:
		return acc, fmt.Errorf("%s", i18n.Tf("Unknown root account mode %q.", a.RootMode))
	}
	taken := []string{a.Username}
	for _, p := range a.People {
		name := strings.TrimSpace(p.Username)
		if err := validateAccountName(name, taken); err != nil {
			return acc, fmt.Errorf("%s", i18n.Tf("Account %q: %s", name, err))
		}
		full := strings.TrimSpace(p.FullName)
		if err := validateAccountFullName(full); err != nil {
			return acc, fmt.Errorf("%s", i18n.Tf("Account %q: %s", name, err))
		}
		if p.Role != accountRoleAdmin && p.Role != accountRoleStandard {
			return acc, fmt.Errorf("%s", i18n.Tf("Account %q: choose administrator or standard.", name))
		}
		if p.Password == "" {
			return acc, fmt.Errorf("%s", i18n.Tf("Account %q: choose a password.", name))
		}
		hash, err := hashPassword(p.Password)
		if err != nil {
			return acc, fmt.Errorf("%s", i18n.Tf("could not hash the password: %s", err))
		}
		acc.people = append(acc.people, installerAccount{
			Name: name, FullName: full, Role: p.Role,
			Permissions: []string{"devices"}, PasswordHash: hash,
		})
		taken = append(taken, name)
	}
	return acc, nil
}

// installModel fills the wizard model from the GUI's answers and runs every
// gate the wizard runs before it lets an install start.
func (b *bridge) installModel(a bridgeAnswers) (model, error) {
	switch {
	case strings.TrimSpace(a.Disk) == "":
		return model{}, bridgeErr("Pick a disk to install onto.")
	case a.Strategy != "whole" && a.Strategy != "alongside":
		return model{}, bridgeErr("Choose whether to use the whole disk or install alongside.")
	case strings.TrimSpace(a.Username) == "":
		return model{}, bridgeErr("Choose a user name.")
	case a.Password == "":
		return model{}, bridgeErr("Choose a password.")
	case a.Encrypt && a.LUKSPassphrase == "":
		return model{}, bridgeErr("Choose a passphrase for disk encryption.")
	}
	if a.Lang != "" {
		if err := bridgeLangSet(a.Lang); err != nil {
			return model{}, err
		}
	}
	m := b.model()
	if a.Target != m.target.ID || (m.universal() && !m.targetValid()) ||
		(a.Variant != "" && a.Variant != m.variant) || (a.Kernel != "" && a.Kernel != m.target.Kernel) {
		return model{}, bridgeErr("The system or kernel changed. Choose it again before installing.")
	}
	if m.variant == variantNixOS {
		if a.Strategy != "whole" || a.ConfirmDisk != a.Disk {
			return model{}, bridgeErr("Type the exact disk path to erase the whole disk.")
		}
		if a.Encrypt || a.LUKSPassphrase != "" || a.Gaming || a.GPU != "" || a.FileManager != "" ||
			len(a.People) > 0 || (a.RootMode != "" && a.RootMode != rootModeLocked) || a.RootPassword != "" ||
			(a.Layout != nil && *a.Layout != (bridgeLayoutAnswer{})) {
			return model{}, bridgeErr("NixOS does not support these install options.")
		}
		a.FullName = ""
	} else if a.ConfirmDisk != "" {
		return model{}, bridgeErr("Disk confirmation does not match the selected system.")
	}
	m.refreshNetwork()
	if m.biosBlocked() {
		return model{}, bridgeErr("This machine started in legacy BIOS mode. Ryoku installs in UEFI mode only: enable UEFI boot in firmware setup, then start the installer again.")
	}
	plan := installerChoicesForVariant(m.variant)

	hostname := def(strings.TrimSpace(a.Hostname), "ryoku")
	if ok, why := validInput("hostname", hostname); !ok {
		return model{}, fmt.Errorf("%s", i18n.Tf("Hostname: %s", why))
	}
	if ok, why := validInput("username", a.Username); !ok {
		return model{}, fmt.Errorf("%s", i18n.Tf("User name: %s", why))
	}
	profile := def(a.Profile, def(m.hwProfile, "vm"))
	if !hasItem(profiles(), profile) {
		return model{}, fmt.Errorf("%s", i18n.Tf("Unknown hardware profile %q.", profile))
	}
	if a.GPU != "" && !hasItem(gpuModes(), a.GPU) {
		return model{}, fmt.Errorf("%s", i18n.Tf("Unknown graphics mode %q.", a.GPU))
	}
	picks := map[string]string{
		installerplan.Compositor:  def(a.Compositor, m.picks["compositor"]),
		installerplan.Browser:     def(a.Browser, installerplan.FreshDefault(installerplan.Browser)),
		installerplan.LoginShell:  def(a.LoginShell, installerplan.FreshDefault(installerplan.LoginShell)),
		installerplan.FileManager: def(a.FileManager, installerplan.FreshDefault(installerplan.FileManager)),
	}
	for _, kind := range []string{installerplan.Compositor, installerplan.Browser, installerplan.LoginShell, installerplan.FileManager} {
		if kind == installerplan.FileManager && m.variant == variantNixOS {
			continue
		}
		if availability, ok := plan.Lookup(kind, picks[kind]); !ok || !availability.Available {
			return model{}, fmt.Errorf("%s", i18n.Tf("%s is not available on this edition.", picks[kind]))
		}
		m.picks[kind] = picks[kind]
	}
	m.picks["keyboard"] = def(a.Keymap, "us")
	m.picks["locale"] = def(a.Locale, "en_US.UTF-8")
	m.picks["timezone"] = def(a.Timezone, "UTC")
	m.picks["hostname"] = hostname
	m.picks["username"] = a.Username
	m.picks["profile"] = profile
	m.picks["gpu"] = a.GPU
	m.picks["gaming"] = "0"
	if _, offered := plan.GamingComponent(); offered && a.Gaming {
		if reason := m.gamingUnavailableReason(); reason != "" {
			return model{}, fmt.Errorf("%s", reason)
		}
		m.picks["gaming"] = "1"
	}
	m.keep = appDefaultsForVariant(m.variant)
	for id, on := range a.Components {
		if _, known := m.keep[id]; known {
			m.keep[id] = on
		} else if m.universal() && on {
			return model{}, fmt.Errorf("%s", i18n.Tf("%s is not available on this edition.", id))
		}
	}

	if !hasDisk(bridgeListDisks(), a.Disk) {
		return model{}, fmt.Errorf("%s", i18n.Tf("%s is not a disk this installer can use.", a.Disk))
	}
	m = m.withDisk(a.Disk, a.Strategy)
	if m.variant != variantNixOS {
		if reason := layoutReason(m, b.dry); reason != "" {
			return model{}, fmt.Errorf("%s", reason)
		}
		m.applyLayout(a.Layout)
	}
	b.runMu.Lock()
	retry := b.retryDisk != "" && b.retryDisk == a.Disk
	b.runMu.Unlock()
	switch {
	case m.variant == variantNixOS:
		m.wipeStage, m.eraseInput = 2, a.ConfirmDisk
	case retry:
		// The disk holds the failed attempt's own partitions; the wizard's retry
		// may clean those up (installEnvChecked reads these two flags).
		m.retried, m.partitioned, m.wipeStage = true, true, 2
	case m.needsEraseAck() && !a.WipeConfirmed:
		return model{}, bridgeErr("Confirm that the disk may be erased.")
	case a.WipeConfirmed:
		m.wipeStage = 2
	}
	if reason := m.reviewBlockReason(); reason != "" {
		return model{}, fmt.Errorf("%s", reason)
	}

	accounts, err := bridgeAccounts(a)
	if err != nil {
		return model{}, err
	}
	hash, err := hashPassword(a.Password)
	if err != nil {
		return model{}, fmt.Errorf("%s", i18n.Tf("could not hash the password: %s", err))
	}
	m.pwHash = hash
	m.accounts = accounts
	if a.Encrypt {
		m.picks["encryption"] = "LUKS"
		m.luksPass = a.LUKSPassphrase
	}
	if a.SecureBoot {
		m.picks["secureboot"] = "1" // signsBoot drops it where it cannot apply
	}
	return m, nil
}

func hasItem(items []item, key string) bool {
	for _, it := range items {
		if it.key == key {
			return true
		}
	}
	return false
}

func hasDisk(disks []bridgeDisk, dev string) bool {
	for _, d := range disks {
		if d.dev == dev {
			return true
		}
	}
	return false
}

// bridgeLogPath is where the install output is kept: the system log when the
// bridge runs a real install as root, the user's runtime dir otherwise.
func bridgeLogPath(dry bool) string {
	if !dry && os.Geteuid() == 0 {
		return "/var/log/ryoku-install.log"
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "shinkigen-install.log")
}

// failedStageRe reads the backend's failure line (ryoku-install's EXIT trap),
// dieRe any ERROR line; the last one before the trap's is die()'s real cause.
var (
	failedStageRe = regexp.MustCompile(`^ERROR: install failed at stage "([^"]+)"`)
	dieRe         = regexp.MustCompile(`^ERROR: (.+)$`)
)

type bridgeStepEvent struct {
	Event string `json:"event"`
	ID    string `json:"id"`
	Index int    `json:"index"`
	Count int    `json:"count"`
}

type bridgeLogEvent struct {
	Event string `json:"event"`
	Line  string `json:"line"`
}

type bridgeDoneEvent struct {
	Event      string `json:"event"`
	LogPath    string `json:"logPath"`
	SecureBoot string `json:"secureBoot"` // "enrolled", "signed" or ""
}

// bridgeFailedEvent: error is the trap's stage line (or why the run ended),
// reason the backend's own cause; both are the same when there is no cause.
type bridgeFailedEvent struct {
	Event   string `json:"event"`
	Error   string `json:"error"`
	Reason  string `json:"reason"`
	Stage   string `json:"stage"`
	LogPath string `json:"logPath"`
}

// install starts the backend like startInstall: its own process group (so
// cancel reaches pacstrap and friends), stdout and stderr merged. The backend
// writes straight into the install log and holds the install lock itself, so
// it outlives a bridge the GUI's watchdog kills: no pipe breaks under it, and
// a relaunched GUI finds the lock and follows the log. The bridge reads the
// log as it grows. The reply goes out before the first event.
func (b *bridge) install(req bridgeRequest) {
	if req.Answers == nil {
		b.reply(req.ID, nil, bridgeErr("The install request has no answers."))
		return
	}
	b.runMu.Lock()
	busy := b.running != nil
	b.runMu.Unlock()
	if held, _ := installLockHeld(); busy || held {
		b.reply(req.ID, nil, bridgeErr("An install is already running."))
		return
	}
	m, err := b.installModel(*req.Answers)
	if err != nil {
		b.reply(req.ID, nil, err)
		return
	}
	logPath := bridgeLogPath(b.dry)
	lock, err := takeInstallLock(logPath)
	if errors.Is(err, errInstallRunning) {
		b.reply(req.ID, nil, bridgeErr("An install is already running."))
		return
	} else if err != nil {
		b.reply(req.ID, nil, fmt.Errorf("%s", i18n.Tf("Could not take the install lock: %s", err)))
		return
	}
	installEnv, err := m.installEnvChecked()
	if err != nil {
		lock.Close()
		b.reply(req.ID, nil, err)
		return
	}
	// A dry run's other-people file is a temp file holding password hashes;
	// like startInstall, remove it once the run is over.
	cleanup := func() {}
	if m.dry {
		for _, value := range installEnv {
			if path, ok := strings.CutPrefix(value, "RYOKU_EXTRA_USERS_FILE="); ok {
				cleanup = func() { _ = os.Remove(path) }
			}
		}
	}
	fail := func(err error) {
		lock.Close()
		cleanup()
		b.reply(req.ID, nil, err)
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|os.O_APPEND, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ryoku-tui bridge: install log:", err)
		if logFile, err = os.CreateTemp("", "shinkigen-install-*.log"); err != nil {
			fail(fmt.Errorf("%s", i18n.Tf("Could not open the install log: %s", err)))
			return
		}
		logPath = logFile.Name()
		lock.record(logPath, 0)
	}
	defer logFile.Close() // the backend has its own copy once started
	reader, err := os.Open(logPath)
	if err != nil {
		fail(fmt.Errorf("%s", i18n.Tf("Could not open the install log: %s", err)))
		return
	}
	bin := os.Getenv("RYOKU_BACKEND")
	if bin == "" {
		bin = "ryoku-install"
	}
	cmd := exec.Command(bin)
	cmd.Env = backendEnviron(installEnv)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.ExtraFiles = []*os.File{lock.file()}

	b.runMu.Lock()
	if err := cmd.Start(); err != nil {
		b.runMu.Unlock()
		reader.Close()
		fail(fmt.Errorf("%s", i18n.Tf("Could not start the installer: %s", err)))
		return
	}
	lock.record(logPath, cmd.Process.Pid)
	b.running, b.lock, b.cancelled = cmd, lock, false
	b.runMu.Unlock()
	b.reply(req.ID, nil, nil)

	b.installs.Add(1)
	go func() {
		defer b.installs.Done()
		defer cleanup()
		b.stream(cmd, reader, logPath, m.diskDev)
	}()
}

// streamPoll is how often the bridge looks for more of a growing log.
var streamPoll = 50 * time.Millisecond

// stream follows the install log until the backend exits, turning its lines
// into events. A line past 1 MiB is cut there, not lost.
func (b *bridge) stream(cmd *exec.Cmd, log *os.File, logPath, disk string) {
	defer log.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	count := len(installSteps())
	stage, failStage, errLine, reason := "", "", "", ""
	sawDone := false
	progress := newProgressTracker(progressClock)
	handle := func(raw string) {
		raw = strings.TrimSuffix(raw, "\n")
		line := sanitizeLine(raw)
		if id, ok := strings.CutPrefix(raw, "@@RYOKU_STEP "); ok {
			id = strings.TrimSpace(id)
			if idx, ok := stepIndex(id); ok {
				stage = id
				progress.start(id)
				b.emit(bridgeStepEvent{"step", id, idx, count})
				return
			}
		}
		if raw == "@@RYOKU_DONE" {
			sawDone = true
			return
		}
		if match := failedStageRe.FindStringSubmatch(line); match != nil {
			failStage, errLine = match[1], line
		} else if match := dieRe.FindStringSubmatch(line); match != nil {
			reason = match[1]
		}
		b.emit(bridgeLogEvent{"log", line})
		if ev, ok := progress.line(line); ok {
			b.emit(ev)
		}
	}
	r := bufio.NewReaderSize(log, 64<<10)
	var partial []byte
	var werr error
	for exited := false; ; {
		chunk, err := r.ReadSlice('\n')
		partial = append(partial, chunk...)
		if err == nil || (errors.Is(err, bufio.ErrBufferFull) && len(partial) >= 1<<20) {
			handle(string(partial))
			partial = partial[:0]
			continue
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if !errors.Is(err, io.EOF) {
			fmt.Fprintln(os.Stderr, "ryoku-tui bridge: install log:", err)
		}
		if exited { // read once more after exit, so nothing written last is missed
			if len(partial) > 0 {
				handle(string(partial))
			}
			break
		}
		select {
		case werr = <-done:
			exited = true
		case <-time.After(streamPoll):
		}
	}

	b.runMu.Lock()
	cancelled := b.cancelled
	b.running, b.cancelled = nil, false
	b.lock.Close() // the backend's copy closed when it exited: the next install may start
	b.lock = nil
	switch {
	case werr == nil && sawDone:
		b.retryDisk = ""
	case stage != "":
		b.retryDisk = disk
	}
	b.runMu.Unlock()

	if werr == nil && sawDone {
		b.emit(bridgeDoneEvent{"done", logPath, secureBootResult()})
		return
	}
	if failStage == "" {
		failStage = def(stage, "startup")
	}
	msg := errLine
	switch {
	case cancelled:
		msg = i18n.T("The install was cancelled.")
	case msg != "":
	case werr != nil:
		msg = i18n.Tf("The installer stopped: %s", werr)
	default:
		msg = i18n.T("The installer stopped without finishing.")
	}
	if cancelled || reason == "" {
		reason = msg
	}
	b.emit(bridgeFailedEvent{"failed", msg, reason, failStage, logPath})
}
