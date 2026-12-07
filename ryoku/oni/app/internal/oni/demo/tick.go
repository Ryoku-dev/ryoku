package demo

import (
	"time"

	"ryoku/oni/wire"
)

// tick is the demo's life for motion work: a request finishes every second
// or two and, now and then, an approval arrives.
func (d *Daemon) tick() {
	defer d.wg.Done()
	for n := 1; ; n++ {
		d.mu.Lock()
		wait := 900*time.Millisecond + time.Duration(d.rng.IntN(1100))*time.Millisecond
		d.mu.Unlock()
		select {
		case <-d.ctx.Done():
			return
		case <-time.After(wait):
		}
		d.mu.Lock()
		if d.on {
			d.finish(d.pickFlow())
			if n%9 == 0 && len(d.pending) < 5 {
				d.arrive()
				d.publish(wire.TopicApprovals, wire.TopicStatus)
			}
		}
		d.mu.Unlock()
	}
}
