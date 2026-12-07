package conn

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// callTimeout bounds one ordinary call; a stream sets its own.
const callTimeout = 30 * time.Second

// call runs op on the shared command connection.
func (s *Store) call(ctx context.Context, op string, args, result any) error {
	s.mu.Lock()
	cmd := s.cmd
	s.mu.Unlock()
	if cmd == nil {
		return notConnected()
	}
	if !harnessReplies[op] {
		return say(cmd.Call(ctx, op, args, result))
	}
	var reply json.RawMessage
	if err := cmd.Call(ctx, op, args, &reply); err != nil {
		return say(err)
	}
	s.mergeHarness(op, args, reply)
	if result == nil {
		return nil
	}
	return say(wire.DecodeArgs(reply, result))
}

// linked reports whether the link is up. An op that needs a connection of
// its own asks first, so it fails at once instead of waiting out a dial.
func (s *Store) linked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cmd != nil
}

// Call runs an admin op off the window's goroutine and hands its result to
// done on it. The typed methods below are this with the op filled in.
func Call[R any](s *Store, op string, args any, done func(R, error)) {
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, callTimeout)
		defer cancel()
		var result R
		err := s.call(ctx, op, args, &result)
		s.post(func() {
			if done != nil {
				done(result, err)
			}
		})
	}()
}

// do runs an op whose result the caller does not read; the subscription
// brings the change back.
func (s *Store) do(op string, args any, done func(error)) {
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, callTimeout)
		defer cancel()
		err := s.call(ctx, op, args, nil)
		s.post(func() {
			if done != nil {
				done(err)
			}
		})
	}()
}

// stream runs a long op on a connection of its own, so the shared one stays
// free, and hands each event to part on the window's goroutine.
func stream[R any](s *Store, op string, args any, limit time.Duration, part func(event string, data []byte), done func(R, error)) (cancel func()) {
	ctx, cancel := context.WithTimeout(s.ctx, limit)
	go func() {
		defer cancel()
		var result R
		err := func() error {
			if !s.linked() {
				return notConnected()
			}
			c, err := client.Dial(ctx, wire.SideAdmin)
			if err != nil {
				return err
			}
			defer c.Close()
			st := c.Stream(ctx, op, args)
			defer st.Close()
			for {
				p, err := st.Recv()
				if errors.Is(err, io.EOF) {
					return st.Result(&result)
				}
				if err != nil {
					return err
				}
				if p.Event != "" && part != nil {
					event, data := p.Event, []byte(p.Data)
					s.post(func() { part(event, data) })
				}
			}
		}()
		err = say(err)
		s.post(func() {
			if done != nil {
				done(result, err)
			}
		})
	}()
	return cancel
}

// Refresh reads the status again, for a page that wants it now.
func (s *Store) Refresh() {
	Call(s, wire.OpStatus, wire.Empty{}, func(status wire.Status, err error) {
		if err == nil {
			s.change(func(snap *Snapshot) { snap.Status = status })
		}
	})
}

func (s *Store) SettingsGet(done func(wire.SettingsGetResult, error)) {
	Call(s, wire.OpSettingsGet, wire.Empty{}, done)
}

// SettingsPatch sets one key; value is any JSON-encodable value.
func (s *Store) SettingsPatch(key string, value any, done func(error)) {
	raw, err := wire.Raw(value)
	if err != nil {
		s.post(func() {
			if done != nil {
				done(err)
			}
		})
		return
	}
	s.do(wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: key, Value: raw}, done)
}

func (s *Store) HistoryList(done func(wire.HistoryListResult, error)) {
	Call(s, wire.OpHistoryList, wire.Empty{}, done)
}

func (s *Store) HistoryClear(done func(error)) { s.do(wire.OpHistoryClear, wire.Empty{}, done) }

func (s *Store) Context(question string, done func(wire.ContextResult, error)) {
	Call(s, wire.OpContext, wire.Text{Text: question}, done)
}

// The harness ops below answer with the harness as it stands after the op.
// The store has put it into the snapshot by the time done hears it.

func (s *Store) HarnessRegister(record wire.HarnessRecord, done func(wire.Harness, error)) {
	Call(s, wire.OpHarnessRegister, wire.HarnessRegisterArgs{Record: record}, done)
}

func (s *Store) HarnessUpdate(args wire.HarnessUpdateArgs, done func(wire.Harness, error)) {
	Call(s, wire.OpHarnessUpdate, args, done)
}

func (s *Store) HarnessUnregister(id string, done func(error)) {
	s.do(wire.OpHarnessUnregister, wire.IDArgs{ID: id}, done)
}

func (s *Store) HarnessSelect(id string, done func(wire.Harness, error)) {
	Call(s, wire.OpHarnessSelect, wire.IDArgs{ID: id}, done)
}

func (s *Store) HarnessConnect(id string, done func(wire.Harness, error)) {
	Call(s, wire.OpHarnessConnect, wire.IDArgs{ID: id}, done)
}

func (s *Store) HarnessDisconnect(id string, done func(wire.Harness, error)) {
	Call(s, wire.OpHarnessDisconnect, wire.IDArgs{ID: id}, done)
}

// HarnessRefresh checks one harness again, or all of them when id is empty.
func (s *Store) HarnessRefresh(id string, done func(wire.HarnessRefreshResult, error)) {
	Call(s, wire.OpHarnessRefresh, wire.IDArgs{ID: id}, done)
}

func (s *Store) HarnessModels(id string, done func(wire.HarnessModelsResult, error)) {
	Call(s, wire.OpHarnessModels, wire.IDArgs{ID: id}, done)
}

func (s *Store) HarnessModelSet(args wire.HarnessModelSetArgs, done func(wire.Harness, error)) {
	Call(s, wire.OpHarnessModelSet, args, done)
}

// HarnessTest runs a short prompt; step hears each step it reports.
func (s *Store) HarnessTest(id string, step func(string), done func(wire.HarnessTestResult, error)) (cancel func()) {
	return stream(s, wire.OpHarnessTest, wire.IDArgs{ID: id}, 2*time.Minute, textPart(step), done)
}

func (s *Store) HarnessSetupPrompt(id string, done func(wire.Text, error)) {
	Call(s, wire.OpHarnessSetupPrompt, wire.IDArgs{ID: id}, done)
}

// HarnessSkill is the text every connected harness is given about Oni.
func (s *Store) HarnessSkill(done func(wire.Text, error)) {
	Call(s, wire.OpHarnessSkill, wire.Empty{}, done)
}

func (s *Store) GateSet(args wire.GateSetArgs, done func(error)) { s.do(wire.OpGateSet, args, done) }

func (s *Store) GateProviders(done func(wire.GateProvidersResult, error)) {
	Call(s, wire.OpGateProviders, wire.Empty{}, done)
}

func (s *Store) GateProviderPut(provider wire.Provider, done func(error)) {
	s.do(wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: provider}, done)
}

func (s *Store) GateProviderRemove(id string, done func(error)) {
	s.do(wire.OpGateProviderRemove, wire.IDArgs{ID: id}, done)
}

func (s *Store) GateModels(args wire.GateModelsArgs, done func(wire.GateModelsResult, error)) {
	Call(s, wire.OpGateModels, args, done)
}

func (s *Store) GateModelFavourite(id string, on bool, done func(error)) {
	s.do(wire.OpGateModelFavourite, wire.GateModelFavouriteArgs{ID: id, On: on}, done)
}

func (s *Store) GateRoutes(done func(wire.GateRoutesResult, error)) {
	Call(s, wire.OpGateRoutes, wire.Empty{}, done)
}

func (s *Store) GateRoutePut(route wire.Route, done func(error)) {
	s.do(wire.OpGateRoutePut, wire.GateRoutePutArgs{Route: route}, done)
}

func (s *Store) GateRouteRemove(id string, done func(error)) {
	s.do(wire.OpGateRouteRemove, wire.IDArgs{ID: id}, done)
}

func (s *Store) GateClients(done func(wire.GateClientsResult, error)) {
	Call(s, wire.OpGateClients, wire.Empty{}, done)
}

func (s *Store) GateClientCreate(args wire.GateClientCreateArgs, done func(wire.GateClientCreateResult, error)) {
	Call(s, wire.OpGateClientCreate, args, done)
}

func (s *Store) GateClientPut(client wire.Client, done func(error)) {
	s.do(wire.OpGateClientPut, wire.GateClientPutArgs{Client: client}, done)
}

func (s *Store) GateClientRevoke(id string, done func(error)) {
	s.do(wire.OpGateClientRevoke, wire.IDArgs{ID: id}, done)
}

func (s *Store) GateUsage(args wire.GateUsageArgs, done func(wire.GateUsageResult, error)) {
	Call(s, wire.OpGateUsage, args, done)
}

func (s *Store) GateRequests(args wire.GateRequestsArgs, done func(wire.GateRequestsResult, error)) {
	Call(s, wire.OpGateRequests, args, done)
}

// GateTest sends a short prompt to a model; delta hears the answer as it streams.
func (s *Store) GateTest(model string, delta func(string), done func(wire.GateTestResult, error)) (cancel func()) {
	return stream(s, wire.OpGateTest, wire.GateTestArgs{Model: model}, 2*time.Minute, textPart(delta), done)
}

// GateLocalDeciderDownload downloads a preset decision model; progress hears how far it got.
func (s *Store) GateLocalDeciderDownload(preset string, progress func(wire.GateDownload), done func(wire.GateDecider, error)) (cancel func()) {
	part := func(event string, data []byte) {
		var d wire.GateDownload
		if event == wire.EventDownload && progress != nil && wire.DecodeArgs(data, &d) == nil {
			progress(d)
		}
	}
	return stream(s, wire.OpGateLocalDeciderDownload, wire.GateLocalDownloadArgs{Preset: preset}, 30*time.Minute, part, done)
}

// GateModelTestTools sends one request with a dummy tool to a model.
func (s *Store) GateModelTestTools(id string, done func(wire.GateToolsTestResult, error)) (cancel func()) {
	return stream(s, wire.OpGateModelTestTools, wire.GateModelTestToolsArgs{ID: id}, 2*time.Minute, nil, done)
}

// GateDeciderTest judges a text with the rules and the decider; a local decider may load first.
func (s *Store) GateDeciderTest(text string, done func(wire.GateDeciderTestResult, error)) (cancel func()) {
	return stream(s, wire.OpGateDeciderTest, wire.GateDeciderTestArgs{Text: text}, 2*time.Minute, nil, done)
}

// GateLocalDeciderStart starts the local decider and waits until it answers.
func (s *Store) GateLocalDeciderStart(done func(wire.GateDecider, error)) (cancel func()) {
	return stream(s, wire.OpGateLocalDeciderStart, wire.Empty{}, 2*time.Minute, nil, done)
}

// BrowserStatus reads browser use: its switch, what is downloaded and whether it runs.
func (s *Store) BrowserStatus(done func(wire.BrowserStatus, error)) {
	Call(s, wire.OpBrowserStatus, wire.Empty{}, done)
}

// BrowserInstall downloads agent-browser or Chrome for Testing; progress hears how far it got.
func (s *Store) BrowserInstall(what string, progress func(wire.BrowserProgress), done func(wire.BrowserStatus, error)) (cancel func()) {
	part := func(event string, data []byte) {
		var p wire.BrowserProgress
		if event == wire.EventBrowserProgress && progress != nil && wire.DecodeArgs(data, &p) == nil {
			progress(p)
		}
	}
	return stream(s, wire.OpBrowserInstall, wire.BrowserInstallArgs{What: what}, 30*time.Minute, part, done)
}

// BrowserRemove stops the browser and deletes what was downloaded for it.
func (s *Store) BrowserRemove(what string, done func(wire.BrowserStatus, error)) {
	Call(s, wire.OpBrowserRemove, wire.BrowserRemoveArgs{What: what}, done)
}

func (s *Store) ApprovalsAnswer(id, verdict string, done func(error)) {
	s.do(wire.OpApprovalsAnswer, wire.ApprovalsAnswerArgs{ID: id, Verdict: verdict}, done)
}

func (s *Store) ApprovalsGrants(done func(wire.ApprovalsGrantsResult, error)) {
	Call(s, wire.OpApprovalsGrants, wire.Empty{}, done)
}

func (s *Store) ApprovalsGrantRevoke(id string, done func(error)) {
	s.do(wire.OpApprovalsGrantRevoke, wire.IDArgs{ID: id}, done)
}

func (s *Store) RulesGet(done func(wire.RulesGetResult, error)) {
	Call(s, wire.OpRulesGet, wire.Empty{}, done)
}

// RulesSet changes how one class of tool is treated and answers with every
// rule as it now stands.
func (s *Store) RulesSet(class, mode string, done func(wire.RulesGetResult, error)) {
	Call(s, wire.OpRulesSet, wire.RulesSetArgs{Class: class, Mode: mode}, done)
}

func (s *Store) ActivityList(args wire.ActivityListArgs, done func(wire.ActivityListResult, error)) {
	Call(s, wire.OpActivityList, args, done)
}

func (s *Store) LogTail(n int, done func(wire.LogTailResult, error)) {
	Call(s, wire.OpLogTail, wire.LogTailArgs{N: n}, done)
}

func (s *Store) ProwlStatus(done func(wire.ProwlResult, error)) {
	Call(s, wire.OpProwlStatus, wire.Empty{}, done)
}

// ProwlIndex indexes a directory; step hears each step it reports.
func (s *Store) ProwlIndex(dir string, step func(string), done func(wire.ProwlResult, error)) (cancel func()) {
	return stream(s, wire.OpProwlIndex, wire.ProwlIndexArgs{Dir: dir}, 10*time.Minute, textPart(step), done)
}

// KuraUnlockPrompt asks the keeper to open its own unlock window.
func (s *Store) KuraUnlockPrompt(done func(error)) {
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, 5*time.Minute)
		defer cancel()
		err := s.call(ctx, wire.OpKuraUnlockPrompt, wire.Empty{}, nil)
		s.post(func() {
			if done != nil {
				done(err)
			}
		})
	}()
}

func textPart(fn func(string)) func(string, []byte) {
	if fn == nil {
		return nil
	}
	return func(_ string, data []byte) {
		var text wire.Text
		if wire.DecodeArgs(data, &text) == nil {
			fn(text.Text)
		}
	}
}
