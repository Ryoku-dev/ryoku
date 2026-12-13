package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// Only one quiet sink change following a BlueZ transport volume event can
// be a headset tap. Count events before querying pactl so a burst is not
// mistaken for its last value. Local slider writes always take precedence.
const (
	// Settle before audioState's 100 ms read opens its own Pulse clients.
	volumeGridSettle    = 80 * time.Millisecond
	volumeGridEchoFor   = 400 * time.Millisecond
	volumeGridDeviceFor = 200 * time.Millisecond
)

type volumeGrid struct {
	mu     sync.Mutex
	levels map[string]float64
	step   func() int
	boost  func() bool

	events   int
	sinkID   string
	mixed    bool
	clients  int
	trusted  bool
	seedWait bool
	deadline time.Time
	timer    *time.Timer
	// deviceUntil is set when BlueZ reports a transport volume change and
	// cleared when the next sink event consumes it. A sink event with the
	// flag still in the future started at the headset.
	deviceUntil time.Time
	// deviceIgnoreUntil swallows the BlueZ confirmation of our own write.
	// It is the settle window, not the echo window, so the next tap still counts.
	deviceIgnoreUntil time.Time
	localGen          uint64

	expectSink  string
	expect      int
	expectUntil time.Time
}

func (d *daemon) startVolumeGrid() *volumeGrid {
	g := &volumeGrid{
		levels: map[string]float64{},
		expect: -1,
		step:   func() int { return 5 },
		boost:  func() bool { return false },
	}
	if d.settings != nil {
		g.step = d.settings.audioStep
		g.boost = func() bool { return d.settings.boolAt("audio.boost") }
	}
	d.registerCall("audio.setNodeVolume", g.setNodeVolume)
	go g.seed()
	return g
}

// setNodeVolume is the shell slider path. The write is recorded before
// pactl runs, so the sink event it produces is an echo and is not snapped.
func (g *volumeGrid) setNodeVolume(raw json.RawMessage) (any, error) {
	var args struct {
		Name   string  `json:"name"`
		Volume float64 `json:"volume"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(args.Name, "bluez_output.") || !sinkNameOK(args.Name) {
		return nil, fmt.Errorf("missing sink")
	}
	if math.IsNaN(args.Volume) || args.Volume < 0 || args.Volume > 1.5 {
		return nil, fmt.Errorf("volume out of range")
	}
	pct := int(math.Round(args.Volume * 100))
	g.mu.Lock()
	g.localGen++
	// Drop a tap that is still waiting. settle also compares localGen, so a
	// correction that already copied its inputs still will not write.
	g.events = 0
	g.clients = 0
	g.mixed = false
	g.trusted = false
	g.seedWait = false
	g.sinkID = ""
	g.deviceUntil = time.Time{}
	g.expectSink = args.Name
	g.expect = pct
	g.expectUntil = time.Now().Add(volumeGridEchoFor)
	// The lock is held across the write so a tap correction cannot start
	// its own set-sink-volume until this one has finished.
	_, err := runPactl("set-sink-volume", args.Name, strconv.Itoa(pct)+"%")
	if err != nil {
		g.expect = -1
		g.expectUntil = time.Time{}
		g.mu.Unlock()
		return nil, err
	}
	g.levels[args.Name] = float64(pct) / 100
	g.deviceIgnoreUntil = time.Now().Add(volumeGridSettle)
	g.mu.Unlock()
	return nil, nil
}

func sinkNameOK(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") {
		return false
	}
	return !strings.ContainsAny(name, " \t\r\n")
}

func (g *volumeGrid) seed() {
	info, err := runPactl("info")
	if err != nil {
		return
	}
	name := defaultSinkName(info)
	if !strings.HasPrefix(name, "bluez_output.") {
		return
	}
	out, err := runPactl("get-sink-volume", name)
	if err != nil {
		return
	}
	now := parseAudioPercent(out)
	if now < 0 {
		return
	}
	g.mu.Lock()
	g.levels[name] = now
	g.mu.Unlock()
}

func (g *volumeGrid) noteDevice() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if time.Now().Before(g.deviceIgnoreUntil) {
		return
	}
	g.deviceUntil = time.Now().Add(volumeGridDeviceFor)
}

// noteLine records one subscribe line. It does not run pactl: the reads
// happen once the window is quiet, so a burst stays a burst.
func (g *volumeGrid) noteLine(line string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if volumeClientLine(line) {
		g.clients++
		g.armLocked()
		return
	}
	if _, ok := volumeSinkNew(line); ok || volumeServerLine(line) {
		g.seedWait = true
		g.armLocked()
	}
	id, ok := volumeSinkLine(line)
	if !ok {
		return
	}
	trusted := time.Now().Before(g.deviceUntil)
	g.deviceUntil = time.Time{}
	if g.events == 0 {
		g.sinkID = id
		g.mixed = false
		g.trusted = trusted
	} else if id != g.sinkID {
		g.mixed = true
	}
	if !trusted {
		g.trusted = false
	}
	g.events++
	g.armLocked()
}

func (g *volumeGrid) armLocked() {
	g.deadline = time.Now().Add(volumeGridSettle)
	if g.timer == nil {
		g.timer = time.AfterFunc(volumeGridSettle, g.settle)
		return
	}
	g.timer.Reset(volumeGridSettle)
}

func (g *volumeGrid) settle() {
	g.mu.Lock()
	if g.deadline.After(time.Now()) {
		wait := time.Until(g.deadline)
		g.mu.Unlock()
		time.AfterFunc(max(0, wait), g.settle)
		return
	}
	events, sinkID, mixed, clients, trusted, seedWait := g.events, g.sinkID, g.mixed, g.clients, g.trusted, g.seedWait
	gen := g.localGen
	g.events = 0
	g.clients = 0
	g.mixed = false
	g.trusted = false
	g.seedWait = false
	g.sinkID = ""
	g.mu.Unlock()

	if events == 0 {
		if seedWait {
			g.seed()
		}
		return
	}
	name := g.sinkByID(sinkID)
	if !strings.HasPrefix(name, "bluez_output.") {
		return
	}
	info, err := runPactl("info")
	if err != nil || defaultSinkName(info) != name {
		return
	}
	out, err := runPactl("get-sink-volume", name)
	if err != nil {
		return
	}
	now := parseAudioPercent(out)
	if now < 0 {
		return
	}
	g.mu.Lock()
	base, baseOK := g.levels[name]
	echo := g.echoLocked(name, now)
	g.mu.Unlock()
	if echo || !baseOK || events != 1 || mixed || clients > 0 || !trusted {
		g.keep(name, now)
		return
	}
	step := 5
	if g.step != nil {
		step = g.step()
	}
	boost := g.boost != nil && g.boost()
	target, ok := volumeGridTarget(base, now, step, boost)
	if !ok {
		g.keep(name, now)
		return
	}
	// A slider or another client may have written while the reads ran.
	again, err := runPactl("get-sink-volume", name)
	if err != nil || parseAudioPercent(again) != now {
		if err == nil {
			g.keep(name, parseAudioPercent(again))
		}
		return
	}
	info, err = runPactl("info")
	if err != nil || defaultSinkName(info) != name {
		return
	}
	g.mu.Lock()
	// g.clients is not consulted here. The reads above open pactl clients,
	// and those events are not another program changing the volume. A real
	// write during the reads shows up as g.events or localGen.
	if g.localGen != gen || g.events != 0 {
		g.mu.Unlock()
		return
	}
	// Still holding the lock, so setNodeVolume cannot pass its own write
	// in between this check and the command.
	_, err = runPactl("set-sink-volume", name, strconv.Itoa(target)+"%")
	if err != nil {
		g.mu.Unlock()
		log.Printf("ryoku-shell: bluetooth volume tap: %v", err)
		g.keep(name, now)
		return
	}
	g.levels[name] = float64(target) / 100
	g.expectSink = name
	g.expect = target
	g.expectUntil = time.Now().Add(volumeGridEchoFor)
	g.deviceUntil = time.Time{}
	g.deviceIgnoreUntil = time.Now().Add(volumeGridSettle)
	g.mu.Unlock()
}

func (g *volumeGrid) keep(sink string, now float64) {
	if sink == "" || now < 0 {
		return
	}
	g.mu.Lock()
	if g.levels == nil {
		g.levels = map[string]float64{}
	}
	g.levels[sink] = now
	g.mu.Unlock()
}

func (g *volumeGrid) echoLocked(name string, now float64) bool {
	if name != g.expectSink || !time.Now().Before(g.expectUntil) || g.expect < 0 {
		return false
	}
	level := int(math.Round(now * 100))
	d := level - g.expect
	if d < 0 {
		d = -d
	}
	return d <= 1
}

func (g *volumeGrid) sinkByID(id string) string {
	out, err := runPactl("list", "short", "sinks")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == id {
			return fields[1]
		}
	}
	return ""
}

// volumeGridTarget is the grid level a device tap should land on.
// A move of a full step or more is a key, a wheel, or a jump. A level
// already on the grid is left alone, which is also what keeps a write
// that landed cleanly from being chased.
func volumeGridTarget(base, now float64, step int, boost bool) (int, bool) {
	if step < 1 || base < 0 || now < 0 {
		return 0, false
	}
	moved := int(math.Round(math.Abs(now-base) * 100))
	if moved == 0 || moved >= step {
		return 0, false
	}
	level := int(math.Round(now * 100))
	if level < 0 || level%step == 0 {
		return 0, false
	}
	target := (level/step + 1) * step
	if now < base {
		target = (level / step) * step
	}
	limit := 100
	if boost {
		limit = 150
	}
	if target > limit {
		target = limit
	}
	if target < 0 {
		target = 0
	}
	if now > base && target <= level || now < base && target >= level {
		return 0, false
	}
	return target, true
}

func volumeSinkLine(line string) (string, bool) {
	const prefix = "Event 'change' on sink #"
	if !strings.HasPrefix(line, prefix) || strings.Contains(line, "sink-input") {
		return "", false
	}
	id := strings.TrimSpace(line[len(prefix):])
	if id == "" || strings.ContainsAny(id, " \t'") {
		return "", false
	}
	return id, true
}

func volumeSinkNew(line string) (string, bool) {
	const prefix = "Event 'new' on sink #"
	if !strings.HasPrefix(line, prefix) || strings.Contains(line, "sink-input") {
		return "", false
	}
	id := strings.TrimSpace(line[len(prefix):])
	if id == "" || strings.ContainsAny(id, " \t'") {
		return "", false
	}
	return id, true
}

func volumeServerLine(line string) bool {
	return strings.HasPrefix(line, "Event 'change' on server")
}

func volumeClientLine(line string) bool {
	return strings.HasPrefix(line, "Event 'new' on client #") ||
		strings.HasPrefix(line, "Event 'change' on client #")
}

func defaultSinkName(info string) string {
	sink, _ := parseAudioDefaults(info)
	return sink
}

func transportVolumeChanged(sig *dbus.Signal) bool {
	if sig == nil || sig.Name != propertiesInterface+".PropertiesChanged" || len(sig.Body) < 2 {
		return false
	}
	iface, _ := sig.Body[0].(string)
	if iface != "org.bluez.MediaTransport1" {
		return false
	}
	changed, ok := sig.Body[1].(map[string]dbus.Variant)
	if !ok {
		return false
	}
	_, ok = changed["Volume"]
	return ok
}
