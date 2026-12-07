package env

import (
	"ryoku-i18n"

	"ryoku/oni/app/internal/protocol"
)

// what stands between a question and a model Rashin runs itself, worst first so pages can offer the one step that fixes it
type LocalStanding uint8

const (
	// no model is installed: offer a download
	LocalNothing LocalStanding = iota
	// a model is installed and no llama.cpp can run it
	LocalNoEngine
	// it starts when a question needs it, which is rest and not a fault
	LocalResting
	LocalStarting
	LocalStopping
	LocalReady
	LocalFailed
)

// the model is the one in memory, else the first installed; the zero model with LocalNothing
func LocalStand(local protocol.LocalResult) (LocalStanding, protocol.LocalModel) {
	var model protocol.LocalModel
	found := false
	for _, candidate := range local.Models {
		if candidate.State != protocol.LocalInstalled {
			continue
		}
		loaded := false
		for _, id := range local.Runtime.Loaded {
			loaded = loaded || id == candidate.ID
		}
		if !found || loaded {
			model, found = candidate, true
		}
		if loaded {
			break
		}
	}
	if !found {
		return LocalNothing, model
	}
	switch local.Runtime.State {
	case protocol.RuntimeMissing, protocol.RuntimeTooOld:
		return LocalNoEngine, model
	case protocol.RuntimeStarting:
		return LocalStarting, model
	case protocol.RuntimeStopping:
		return LocalStopping, model
	case protocol.RuntimeReady:
		return LocalReady, model
	case protocol.RuntimeFailed:
		return LocalFailed, model
	}
	return LocalResting, model
}

// done nil tells a refusal at the foot of the pane
func (e *Env) localCall(method string, params, result any, done func(error)) {
	if done == nil {
		done = e.Report
	}
	e.Call(method, params, result, done)
}

func (e *Env) LocalStop(done func(error)) {
	var runtime protocol.LocalRuntime
	e.localCall(protocol.MLocalStop, protocol.LocalModelParams{}, &runtime, e.keepRuntime(&runtime, func(err error) {
		if err == nil && e.Notify != nil {
			e.Notify(i18n.T("Stopped. No model runs on this computer now."))
		}
		if done != nil {
			done(err)
		} else {
			e.Report(err)
		}
	}))
}

// the answer is shown at once, the local.changed that follows says the same
func (e *Env) keepRuntime(runtime *protocol.LocalRuntime, done func(error)) func(error) {
	return func(err error) {
		if err == nil {
			e.Store.SetLocalRuntime(*runtime)
		}
		if done != nil {
			done(err)
		} else {
			e.Report(err)
		}
	}
}
