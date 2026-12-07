package logbook

import (
	"time"

	"ryoku/oni/wire"
)

// DefaultTail is how many lines Tail returns when asked for none.
const DefaultTail = 20

// Tail returns the last n lines of the log, oldest first. They were
// redacted when they were written.
func (l *Log) Tail(n int) []wire.LogLine {
	if n <= 0 {
		n = DefaultTail
	}
	lines := l.lines()
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	out := make([]wire.LogLine, 0, len(lines))
	for _, ln := range lines {
		out = append(out, wire.LogLine{
			Time:     millis(ln.Time),
			Command:  ln.Command,
			Args:     ln.Args,
			Invoker:  ln.Invoker,
			Harness:  ln.Harness,
			Via:      ln.Via,
			Model:    ln.Model,
			Request:  ln.Request,
			Response: ln.Response,
			Error:    errorOf(ln),
			Ms:       ln.Ms,
			OK:       ln.OK,
		})
	}
	return out
}

// millis is a line's time in unix milliseconds, zero when it has none.
func millis(stamp string) int64 {
	t, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}

// errorOf is the line's error sentence, or its wire code when the sentence
// was not kept.
func errorOf(ln line) string {
	if ln.Error != "" {
		return ln.Error
	}
	return ln.Code
}
