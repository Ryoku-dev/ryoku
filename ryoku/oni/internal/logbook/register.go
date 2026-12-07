package logbook

import (
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// Register answers the timeline, log and history ops with l.
func Register(r opmux.Registrar, l *Log) {
	r.Handle(wire.OpActivityList, func(c opmux.Call) (any, error) {
		var args wire.ActivityListArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		entries, more := l.Activity(args)
		return wire.ActivityListResult{Entries: entries, More: more}, nil
	})
	r.Handle(wire.OpLogTail, func(c opmux.Call) (any, error) {
		var args wire.LogTailArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return wire.LogTailResult{Lines: l.Tail(args.N)}, nil
	})
	r.Handle(wire.OpHistoryList, func(opmux.Call) (any, error) {
		return wire.HistoryListResult{Entries: l.History()}, nil
	})
	r.Handle(wire.OpHistoryClear, func(opmux.Call) (any, error) {
		if err := l.ClearHistory(); err != nil {
			return nil, err
		}
		return wire.Empty{}, nil
	})
}
