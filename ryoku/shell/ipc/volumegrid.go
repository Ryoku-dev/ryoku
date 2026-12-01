package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// volumegrid.go puts one quiet Bluetooth headset tap back on audio.volumeStep.
// The headset sends AVRCP straight to PipeWire, so the sink moves by the
// headset's own increment (3 points per touch on the WH-1000XM6). Nothing in
// PipeWire, WirePlumber, or BlueZ exposes that increment.
//
// A tap is one sink event, on the current default sink, whose name starts
// with bluez_output., moving the level by less than one configured step.
// The daemon then sets that same sink to the next grid point in the
// direction of the tap. These are left alone:
//   - a burst (a drag, or two sinks in one window)
//   - a move of a full step or more (a key or the bar wheel)
//   - a level already on the grid
//   - any sink that is not the default Bluetooth sink
//   - a write this daemon just made, including one that reads back a point off
//   - a pulse client (pactl, wpctl, another mixer) in the same moment
//   - audio.setNodeVolume, which is how the shell's own sliders write
//
// The sink name captured with the event is the one that is read and written.
// @DEFAULT_SINK@ is not used, so a headset that drops mid-correction cannot
// hand its target to the speakers.

const (
	volumeGridSettle     = 140 * time.Millisecond
	volumeGridMinStep    = 4
	volumeGridEchoFor    = 400 * time.Millisecond
	volumeGridForeignFor = 250 * time.Millisecond
	volumeGridSelfGrace  = 80 * time.Millisecond
)

// runVolumePactl is the pulse command runner. Tests replace it.
var runVolumePactl = func(args ...string) (string, error) {
	out, err := exec.Command("pactl", args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("pactl %s: %w: %s",
			strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

type volumeGrid struct {
	mu        sync.Mutex
	levels    map[string]float64
	step      func() int
	boost     func() bool
	self      int
	selfUntil time.Time

	events       int
	sink         string
	base         float64
	baseOK       bool
	now          float64
	skip         bool
	foreignUntil time.Time
	deadline     time.Time
	timer        *time.Timer

	expectSink  string
	expect      int
	expectUntil time.Time
}

func (d *daemon) startVolumeGrid() {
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
	g.seed()
	d.registerCall("audio.setNodeVolume", g.setNodeVolume)
	go g.watch(d.quit)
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
	if !sinkNameOK(args.Name) {
		return nil, fmt.Errorf("missing sink")
	}
	if math.IsNaN(args.Volume) || args.Volume < 0 || args.Volume > 1.5 {
		return nil, fmt.Errorf("volume out of range")
	}
	pct := int(math.Round(args.Volume * 100))
	g.mu.Lock()
	g.expectSink = args.Name
	g.expect = pct
	g.expectUntil = time.Now().Add(volumeGridEchoFor)
	g.levels[args.Name] = float64(pct) / 100
	g.mu.Unlock()
	if _, err := g.pactl("set-sink-volume", args.Name, strconv.Itoa(pct)+"%"); err != nil {
		return nil, err
	}
	return nil, nil
}

func sinkNameOK(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") {
		return false
	}
	return !strings.ContainsAny(name, " \t\r\n")
}

func (g *volumeGrid) seed() {
	info, err := g.pactl("info")
	if err != nil {
		return
	}
	name := defaultSinkName(info)
	if !strings.HasPrefix(name, "bluez_output.") {
		return
	}
	out, err := g.pactl("get-sink-volume", name)
	if err != nil {
		return
	}
	now := parseGridPercent(out)
	if now < 0 {
		return
	}
	g.mu.Lock()
	g.levels[name] = now
	g.mu.Unlock()
}

func (g *volumeGrid) watch(quit <-chan struct{}) {
	delay := 250 * time.Millisecond
	for {
		select {
		case <-quit:
			return
		default:
		}
		sub, err := startVolumeSubscribe()
		if err != nil {
			select {
			case <-quit:
				return
			case <-time.After(delay):
			}
			if delay < 2*time.Second {
				delay *= 2
			}
			continue
		}
		delay = 250 * time.Millisecond
		for {
			select {
			case <-quit:
				sub.Kill()
				return
			case line, open := <-sub.Lines():
				if !open {
					goto reopen
				}
				if volumeClientLine(line) {
					g.noteClient()
					continue
				}
				if id, ok := volumeSinkLine(line); ok {
					g.noteSink(id)
				}
			}
		}
	reopen:
		_ = sub.Wait()
		select {
		case <-quit:
			return
		case <-time.After(delay):
		}
	}
}

func (g *volumeGrid) noteClient() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.self > 0 || time.Now().Before(g.selfUntil) {
		return
	}
	g.foreignUntil = time.Now().Add(volumeGridForeignFor)
	if g.events > 0 {
		g.skip = true
	}
}

func (g *volumeGrid) noteSink(id string) {
	name := g.sinkByID(id)
	if !strings.HasPrefix(name, "bluez_output.") {
		return
	}
	info, err := g.pactl("info")
	if err != nil || defaultSinkName(info) != name {
		return
	}
	out, err := g.pactl("get-sink-volume", name)
	if err != nil {
		return
	}
	now := parseGridPercent(out)
	if now < 0 {
		return
	}
	g.observe(name, now)
}

// observe records one reading of a default Bluetooth sink. The previous
// reading for that sink is the baseline, so a late OSD publish cannot
// move the comparison.
func (g *volumeGrid) observe(name string, now float64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.echoLocked(name, now) {
		g.levels[name] = now
		return
	}
	if time.Now().Before(g.foreignUntil) {
		g.levels[name] = now
		g.events = 0
		return
	}
	if g.events == 0 {
		g.sink = name
		g.base, g.baseOK = g.levels[name]
		g.skip = false
	} else if name != g.sink {
		g.skip = true
	}
	g.now = now
	g.events++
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
		if wait > 0 {
			time.AfterFunc(wait, g.settle)
		}
		return
	}
	events, sink, base, baseOK, now, skip := g.events, g.sink, g.base, g.baseOK, g.now, g.skip
	g.events = 0
	g.skip = false
	g.mu.Unlock()
	if events != 1 || skip || !baseOK || sink == "" {
		g.keep(sink, now)
		return
	}
	info, err := g.pactl("info")
	if err != nil || defaultSinkName(info) != sink {
		g.keep(sink, now)
		return
	}
	step := 5
	if g.step != nil {
		step = g.step()
	}
	boost := g.boost != nil && g.boost()
	target, ok := volumeGridTarget(base, now, step, boost)
	if !ok {
		g.keep(sink, now)
		return
	}
	if _, err := g.pactl("set-sink-volume", sink, strconv.Itoa(target)+"%"); err != nil {
		log.Printf("ryoku-shell: bluetooth volume tap: %v", err)
		g.keep(sink, now)
		return
	}
	g.mu.Lock()
	g.levels[sink] = float64(target) / 100
	g.expectSink = sink
	g.expect = target
	g.expectUntil = time.Now().Add(volumeGridEchoFor)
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

func (g *volumeGrid) pactl(args ...string) (string, error) {
	g.mu.Lock()
	g.self++
	g.mu.Unlock()
	out, err := runVolumePactl(args...)
	g.mu.Lock()
	g.self--
	g.selfUntil = time.Now().Add(volumeGridSelfGrace)
	g.mu.Unlock()
	return out, err
}

func (g *volumeGrid) sinkByID(id string) string {
	out, err := g.pactl("list", "short", "sinks")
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
	if step < volumeGridMinStep || base < 0 || now < 0 {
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

func volumeClientLine(line string) bool {
	return strings.HasPrefix(line, "Event 'new' on client #") ||
		strings.HasPrefix(line, "Event 'change' on client #")
}

func defaultSinkName(info string) string {
	for _, line := range strings.Split(info, "\n") {
		if rest, ok := strings.CutPrefix(line, "Default Sink: "); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// parseGridPercent reads the first percentage in a get-sink-volume line.
func parseGridPercent(out string) float64 {
	// First percentage token. "41287 /  63% / -12.00 dB" yields 0.63.
	for _, field := range strings.Fields(out) {
		if !strings.HasSuffix(field, "%") {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSuffix(field, "%"), 64)
		if err != nil {
			return -1
		}
		return v / 100
	}
	return -1
}

type volumeSubscribe interface {
	Lines() <-chan string
	Wait() error
	Kill()
}

func startVolumeSubscribe() (volumeSubscribe, error) {
	cmd := exec.Command("pactl", "subscribe")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	lines := make(chan string, 64)
	done := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
		done <- cmd.Wait()
	}()
	return &volumeSub{lines: lines, done: done, cmd: cmd}, nil
}

type volumeSub struct {
	lines chan string
	done  chan error
	cmd   *exec.Cmd
}

func (p *volumeSub) Lines() <-chan string { return p.lines }
func (p *volumeSub) Wait() error          { return <-p.done }
func (p *volumeSub) Kill() {
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
}
