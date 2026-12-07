package control

import "ryoku/oni/wire"

// harnessOps change what a harness looks like; subscribers get the whole
// registry after each.
var harnessOps = map[string]bool{
	wire.OpHarnessRegister: true, wire.OpHarnessUnregister: true, wire.OpHarnessSelect: true,
	wire.OpHarnessConnect: true, wire.OpHarnessDisconnect: true, wire.OpHarnessRefresh: true,
	wire.OpHarnessUpdate: true, wire.OpHarnessModelSet: true,
}

// gateOps change the Gate; subscribers get its whole status after each.
var gateOps = map[string]bool{
	wire.OpGateSet: true, wire.OpGateProviderPut: true, wire.OpGateProviderRemove: true,
	wire.OpGateModelFavourite: true, wire.OpGateRoutePut: true, wire.OpGateRouteRemove: true,
	wire.OpGateClientCreate: true, wire.OpGateClientPut: true, wire.OpGateClientRevoke: true,
}

// changedBy tells subscribers what a successful op changed. The status is
// gathered again after any of them, since the selected harness, its model
// or the Gate may be among what changed.
func (d *daemon) changedBy(op string) {
	switch {
	case harnessOps[op]:
		go d.publishHarness()
	case gateOps[op]:
		d.hub.publish(wire.TopicGate, d.gate.Status())
		if op == wire.OpGateClientPut || op == wire.OpGateClientCreate {
			// a client's pass-through switch is part of its harness's
			// wiring (Codex's provider table follows it)
			d.refreshWiring()
		}
	default:
		return
	}
	d.status.kick()
}

// publishHarness sends the registry as it now is.
func (d *daemon) publishHarness() {
	if ev, err := harnessEvent(); err == nil {
		d.hub.publish(wire.TopicHarness, ev)
	}
}
