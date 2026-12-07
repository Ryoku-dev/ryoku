package kura

import (
	"errors"
	"time"

	"ryoku-i18n"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

// The keeper counts wrong passphrases and recovery codes together, whichever
// way they were typed, and keeps the count across a restart of Oni. After
// the third every try waits, and the wait doubles with each further wrong
// try up to a ceiling. A right passphrase clears it. The page does not keep
// a count of its own: it takes the wait from the keeper's refusal, which
// carries the seconds left.

// guard is the wait the keeper put on passphrases, as the lock pane shows it.
type guard struct {
	// until is when the keeper takes a try again; zero when it is not waiting.
	until time.Time
	// pending is a wait just named, which starts from the next frame's time:
	// an answer arrives between frames.
	pending int
}

// follow starts and ends the wait. Once Kura is open, here or elsewhere, a
// right passphrase has cleared the keeper's count.
func (g *guard) follow(env *pages.Env) {
	snap := env.Snap
	if snap.KuraOpen || !snap.Kura.Locked {
		g.pending, g.until = 0, time.Time{}
		return
	}
	if g.pending > 0 {
		g.until, g.pending = env.Now().Add(time.Duration(g.pending)*time.Second), 0
	}
	if !g.until.IsZero() && !env.Now().Before(g.until) {
		g.until = time.Time{}
	}
}

// wrong takes the failure of a call that carried a passphrase and returns
// the sentence to show for it. A refusal that carries a wait starts the count.
func (g *guard) wrong(err error) string {
	var refusal *wire.Error
	if errors.As(err, &refusal) && refusal.Wait > 0 {
		g.pending = refusal.Wait
	}
	return sentence(err)
}

// held reports whether the keeper is making passphrases wait, and for how
// many more seconds.
func (g *guard) held(now time.Time) (bool, int) {
	if g.pending > 0 {
		return true, g.pending
	}
	if g.until.IsZero() || !now.Before(g.until) {
		return false, 0
	}
	return true, int((g.until.Sub(now) + time.Second - 1) / time.Second)
}

// waitWords says a wait the way a person reads it: seconds while it is
// short, minutes and seconds after. A number stays with its unit when the
// line breaks.
func waitWords(seconds int) string {
	if seconds < 100 {
		return i18n.Tf("%d\u00a0s", seconds)
	}
	return i18n.Tf("%d\u00a0min %d\u00a0s", seconds/60, seconds%60)
}
