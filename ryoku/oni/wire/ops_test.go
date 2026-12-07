package wire

import "testing"

// A shielded session reaches only the agent side, so an op that slips onto
// it hands the sandbox a power the contract keeps for the person.
func TestAgentSideServesOnlyAgentOps(t *testing.T) {
	agent := map[string]bool{
		OpTool: true, OpContext: true, OpAsk: true, OpKuraNames: true,
		OpUseHTTP: true, OpUseRun: true, OpUseFill: true, OpSavedGet: true, OpBotAgent: true,
	}
	for op := range Ops {
		if Accepts(SideAgent, op) != agent[op] {
			t.Errorf("agent side serves %q: %v", op, Accepts(SideAgent, op))
		}
		if agent[op] && !Accepts(SideAdmin, op) {
			t.Errorf("admin side does not serve agent op %q", op)
		}
	}
}

func TestKuraSecretsStayOnKuraAdmin(t *testing.T) {
	for _, op := range []string{OpKuraItemReveal, OpKuraInit, OpKuraUnlock, OpKuraItemPut, OpKuraPassphrase} {
		for _, side := range []Side{SideAgent, SideAdmin, SideLink, SideKeeper} {
			if Accepts(side, op) {
				t.Errorf("%s side serves %q", side, op)
			}
		}
		if !Accepts(SideKuraAdmin, op) {
			t.Errorf("Kura admin side does not serve %q", op)
		}
	}
	if Accepts(SideKuraAdmin, OpKuraUnlockPrompt) || !Accepts(SideKuraAdmin, OpKuraState) || !Accepts(SideKuraAdmin, OpKuraLock) {
		t.Error("Kura admin side serves the wrong Kura control ops")
	}
}

func TestLinkOpsStayBetweenControlAndKeeper(t *testing.T) {
	for _, op := range []string{OpLinkUseHTTP, OpLinkScrub, OpLinkUnlockPrompt} {
		if !Accepts(SideLink, op) || Accepts(SideAgent, op) || Accepts(SideAdmin, op) || Accepts(SideKeeper, op) {
			t.Errorf("%q is served on the wrong sides", op)
		}
	}
	for _, op := range []string{OpSoftApprove, OpWindowFocus, OpNotify} {
		if !Accepts(SideKeeper, op) || Accepts(SideLink, op) || Accepts(SideAdmin, op) {
			t.Errorf("%q is served on the wrong sides", op)
		}
	}
	if Accepts(SideAdmin, "no.such.op") {
		t.Error("an unknown op is accepted")
	}
}
