package main

// bridge_progress.go turns pacman's output inside a long install step
// (pacstrap, configure) into a fraction, so the GUI's bar moves through the
// minutes those steps take instead of sitting at the step's start. The backend
// has no progress marker of its own (README "Progress protocol" is only
// @@RYOKU_STEP and @@RYOKU_DONE), and pacman writing to a file is in its
// no-progress-bar mode, which prints one plain line per event:
//
//	Packages (3) filesystem-2025.10.12-1  iana-etc-20260617-1  tzdata-2026f-1
//	:: Retrieving packages...
//	 iana-etc-20260617-1-any downloading...
//	:: Processing package changes...
//	installing iana-etc...
//	:: Running post-transaction hooks...
//	(1/3) Arming ConditionNeedsUpdate...
//
// The counted "(i/N) installing x" form pacman prints with a progress bar is
// read too. Messages are pacman's English ones; under another locale nothing
// matches and the step simply shows no fraction.

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

type bridgeProgressEvent struct {
	Event    string  `json:"event"`
	Step     string  `json:"step"`
	Fraction float64 `json:"fraction"`
}

var (
	pacPackagesRe = regexp.MustCompile(`^Packages? \((\d+)\)`)
	pacDownloadRe = regexp.MustCompile(`^\S+ downloading\.\.\.$`)
	pacInstallRe  = regexp.MustCompile(`^(?:installing|upgrading|reinstalling|downgrading) \S+\.\.\.$`)
	pacCountedRe  = regexp.MustCompile(`^\(\s*(\d+)/(\d+)\)\s+(\S+)`)
)

// The parts of one pacman transaction, as shares of it: fetching the
// packages, unpacking them, and the post-transaction hooks (initramfs, dkms).
const (
	pacShareDownload = 0.35
	pacShareInstall  = 0.55
	pacShareHooks    = 0.10
)

// progressTracker follows one step. A step may run several transactions (the
// desktop install, then a smaller follow-up); not knowing how many, each new
// one takes a share of what is left of the bar sized by its package count, so
// the fraction only grows and stays below 1 until the next step starts.
type progressTracker struct {
	step string
	now  func() time.Time

	frac     float64 // the step's fraction so far, never lower than before
	sent     float64 // last fraction emitted
	lastSent time.Time

	base, share       float64 // where the current transaction starts, and its share of the rest
	total             int     // packages in the current transaction (0: none seen)
	fetched, unpacked int
	hooks             bool // in the post-transaction hooks
	hookDone, hookN   int
}

// progressInterval caps progress events at five a second; progressClock is a
// var so a test can step time.
const progressInterval = 200 * time.Millisecond

var progressClock = time.Now

func newProgressTracker(now func() time.Time) *progressTracker {
	return &progressTracker{now: now}
}

func (p *progressTracker) start(step string) {
	*p = progressTracker{step: step, now: p.now}
}

func (p *progressTracker) begin(total int) {
	p.base, p.total = p.frac, total
	p.share = float64(total) / float64(total+30)
	p.fetched, p.unpacked, p.hooks, p.hookDone, p.hookN = 0, 0, false, 0, 0
}

// line reads one backend line; it returns an event when the fraction moved
// and the last event is old enough.
func (p *progressTracker) line(raw string) (bridgeProgressEvent, bool) {
	if p.step == "" {
		return bridgeProgressEvent{}, false
	}
	s := strings.TrimSpace(raw)
	switch {
	case s == ":: Running post-transaction hooks...":
		if p.total == 0 {
			return bridgeProgressEvent{}, false
		}
		p.hooks, p.unpacked = true, p.total
	case pacPackagesRe.MatchString(s):
		n, _ := strconv.Atoi(pacPackagesRe.FindStringSubmatch(s)[1])
		if n == 0 {
			return bridgeProgressEvent{}, false
		}
		p.begin(n)
	case pacDownloadRe.MatchString(s):
		if p.total == 0 { // database downloads before the package list
			return bridgeProgressEvent{}, false
		}
		p.fetched++
	case pacInstallRe.MatchString(s):
		if p.total == 0 {
			return bridgeProgressEvent{}, false
		}
		p.unpacked++
	default:
		m := pacCountedRe.FindStringSubmatch(s)
		if m == nil {
			return bridgeProgressEvent{}, false
		}
		i, _ := strconv.Atoi(m[1])
		n, _ := strconv.Atoi(m[2])
		switch {
		case p.hooks:
			p.hookDone, p.hookN = i, n
		case pacInstallRe.MatchString(m[3] + " x..."):
			if p.total != n {
				p.begin(n)
			}
			p.unpacked = i
		default: // the counted checks before unpacking ("checking keys in keyring")
			return bridgeProgressEvent{}, false
		}
	}
	return p.update()
}

func (p *progressTracker) update() (bridgeProgressEvent, bool) {
	part := func(done, of int) float64 {
		if of <= 0 {
			return 0
		}
		return min(1, float64(done)/float64(of))
	}
	fetch := part(p.fetched, p.total)
	if p.unpacked > 0 { // unpacking means everything is fetched (or came from a local repo)
		fetch = 1
	}
	t := pacShareDownload*fetch + pacShareInstall*part(p.unpacked, p.total)
	if p.hooks {
		t += pacShareHooks * part(p.hookDone, p.hookN)
	}
	if f := p.base + (1-p.base)*p.share*t; f > p.frac {
		p.frac = f
	}
	now := p.now()
	if p.frac-p.sent < 0.002 || (!p.lastSent.IsZero() && now.Sub(p.lastSent) < progressInterval) {
		return bridgeProgressEvent{}, false
	}
	p.sent, p.lastSent = p.frac, now
	return bridgeProgressEvent{"progress", p.step, float64(int(p.frac*1000)) / 1000}, true
}
