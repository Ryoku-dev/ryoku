package conn

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

var topics = []string{
	wire.TopicStatus, wire.TopicApprovals, wire.TopicActivity, wire.TopicUsage,
	wire.TopicHarness, wire.TopicGate, wire.TopicKura,
}

// run is the link's whole life: dial, fill, follow, and after a loss wait
// and dial again.
func (s *Store) run() {
	defer close(s.done)
	pause := s.options.RetryMin
	for s.ctx.Err() == nil {
		err := s.session()
		if s.ctx.Err() != nil {
			return
		}
		wait := pause
		switch {
		case wire.CodeOf(err) == wire.CodeDisabled:
			s.kura.drop()
			// asked again every few seconds: only the first answer is news worth a frame
			s.changeIf(func(snap *Snapshot) bool {
				if snap.Phase == Off && !snap.Switching {
					return false
				}
				if snap.Phase != Off {
					snap.Switching = false
				}
				snap.Phase, snap.Problem, snap.Reason, snap.KuraOpen, snap.Loaded = Off, "", "", false, false
				return true
			})
			wait, pause = s.options.OffPoll, s.options.RetryMin
		case err == nil:
			// a live link ended, most often because Oni was switched off: ask at once, and only a failed dial is a loss
			pause, wait = s.options.RetryMin, 0
		default:
			s.lost(err)
			pause = min(pause*2, s.options.RetryMax)
		}
		select {
		case <-s.ctx.Done():
			return
		case <-s.wake:
		case <-time.After(wait):
		}
	}
}

// lost records a dial that failed though Oni is switched on. The switch is
// let go, so a press that never arrived can be made again. A retry that
// fails the same way changes nothing and asks for no frame.
func (s *Store) lost(err error) {
	problem, reason := problem(err), reason(err)
	s.changeIf(func(snap *Snapshot) bool {
		if snap.Phase == Lost && snap.Problem == problem && snap.Reason == reason && !snap.Switching {
			return false
		}
		snap.Phase, snap.Problem, snap.Reason, snap.Switching = Lost, problem, reason, false
		return true
	})
}

// nudge makes a waiting link dial now.
func (s *Store) nudge() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// session is one connected stretch. It returns nil when a link that was
// ready ended, and the dial's error when it never got that far.
func (s *Store) session() error {
	follow, err := client.Dial(s.ctx, wire.SideAdmin)
	if err != nil {
		return err
	}
	defer follow.Close()
	cmd, err := client.Dial(s.ctx, wire.SideAdmin)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.cmd = cmd
	s.fresh = map[string]bool{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.cmd == cmd {
			s.cmd = nil
		}
		s.mu.Unlock()
		cmd.Close()
	}()

	filled := make(chan error, 1)
	go func() { filled <- s.fill(cmd) }()
	ended := make(chan error, 1)
	go func() { ended <- follow.Subscribe(s.ctx, topics, s.event) }()

	select {
	case err := <-filled:
		if err != nil {
			return err
		}
	case <-ended:
		return errors.New("the subscription ended before Oni answered")
	}
	s.change(func(snap *Snapshot) {
		snap.Phase, snap.Problem, snap.Reason, snap.Switching, snap.Loaded = Ready, "", "", false, true
		snap.Link++
	})
	<-ended
	return nil
}

// fill reads everything the pages show at rest. A topic an event already
// filled is left alone.
func (s *Store) fill(cmd *client.Conn) error {
	ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
	defer cancel()
	var status wire.Status
	if err := cmd.Call(ctx, wire.OpStatus, wire.Empty{}, &status); err != nil {
		return err
	}
	var harnesses wire.HarnessListResult
	if err := cmd.Call(ctx, wire.OpHarnessList, wire.Empty{}, &harnesses); err != nil {
		return err
	}
	var gate wire.GateStatus
	if err := cmd.Call(ctx, wire.OpGateStatus, wire.Empty{}, &gate); err != nil {
		return err
	}
	var pending wire.ApprovalsListResult
	if err := cmd.Call(ctx, wire.OpApprovalsList, wire.Empty{}, &pending); err != nil {
		return err
	}
	var activity wire.ActivityListResult
	if err := cmd.Call(ctx, wire.OpActivityList, wire.ActivityListArgs{Limit: Tail}, &activity); err != nil {
		return err
	}
	var requests wire.GateRequestsResult
	if err := cmd.Call(ctx, wire.OpGateRequests, wire.GateRequestsArgs{Limit: Tail}, &requests); err != nil {
		return err
	}
	s.mu.Lock()
	fresh := s.fresh
	if !fresh[wire.TopicStatus] {
		s.snap.Status = status
	}
	if !fresh[wire.TopicKura] {
		s.snap.Kura = status.Kura
	}
	if !fresh[wire.TopicHarness] {
		s.snap.Harnesses, s.snap.Selected = harnesses.Harnesses, harnesses.Selected
	}
	if !fresh[wire.TopicGate] {
		s.snap.Gate = gate
	}
	if !fresh[wire.TopicApprovals] {
		s.snap.Pending = pending.Pending
	}
	s.snap.Activity = mergeEntries(s.snap.Activity, activity.Entries, fresh[wire.TopicActivity])
	s.snap.Requests = mergeRows(s.snap.Requests, requests.Rows, fresh[wire.TopicUsage])
	s.mu.Unlock()
	return nil
}

// mergeEntries puts the entries that arrived as events during the fetch
// ahead of the fetched page, without repeating one.
func mergeEntries(live, fetched []wire.Entry, keepLive bool) []wire.Entry {
	if !keepLive {
		return fetched
	}
	seen := make(map[string]bool, len(fetched))
	for _, entry := range fetched {
		seen[entry.ID] = true
	}
	out := make([]wire.Entry, 0, len(fetched)+4)
	for _, entry := range live {
		if !seen[entry.ID] {
			out = append(out, entry)
		}
	}
	out = append(out, fetched...)
	return out[:min(len(out), Tail)]
}

func mergeRows(live, fetched []wire.RequestRow, keepLive bool) []wire.RequestRow {
	if !keepLive {
		return fetched
	}
	seen := make(map[string]bool, len(fetched))
	for _, row := range fetched {
		seen[row.ID] = true
	}
	out := make([]wire.RequestRow, 0, len(fetched)+4)
	for _, row := range live {
		if !seen[row.ID] {
			out = append(out, row)
		}
	}
	out = append(out, fetched...)
	return out[:min(len(out), Tail)]
}

// event applies one change the daemon announced.
func (s *Store) event(topic string, data json.RawMessage) {
	locked := false
	s.mu.Lock()
	switch topic {
	case wire.TopicStatus:
		var status wire.Status
		if wire.DecodeArgs(data, &status) == nil {
			s.snap.Status = status
		}
	case wire.TopicApprovals:
		var event wire.ApprovalsEvent
		if wire.DecodeArgs(data, &event) == nil {
			s.snap.Pending = event.Pending
		}
	case wire.TopicActivity:
		var entry wire.Entry
		if wire.DecodeArgs(data, &entry) == nil {
			s.snap.Activity = prepend(s.snap.Activity, entry)
		}
	case wire.TopicUsage:
		var row wire.RequestRow
		if wire.DecodeArgs(data, &row) == nil {
			s.snap.Requests = prepend(s.snap.Requests, row)
		}
	case wire.TopicHarness:
		var event wire.HarnessEvent
		if wire.DecodeArgs(data, &event) == nil {
			s.snap.Harnesses, s.snap.Selected = event.Harnesses, event.Selected
		}
	case wire.TopicGate:
		var gate wire.GateStatus
		if wire.DecodeArgs(data, &gate) == nil {
			s.snap.Gate = gate
		}
	case wire.TopicKura:
		var state wire.KuraState
		if wire.DecodeArgs(data, &state) == nil {
			s.snap.Kura = state
			locked = state.Locked || !state.Exists
			if locked {
				s.snap.KuraOpen = false
			}
		}
	}
	s.fresh[topic] = true
	s.mu.Unlock()
	if locked {
		s.kura.drop()
	}
	s.invalidate()
}

// prepend returns a new slice with item first, at most Tail long.
func prepend[T any](list []T, item T) []T {
	out := make([]T, 0, min(len(list)+1, Tail))
	out = append(out, item)
	return append(out, list[:min(len(list), Tail-1)]...)
}
