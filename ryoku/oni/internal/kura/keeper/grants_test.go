package keeper

import (
	"testing"

	"ryoku/oni/wire"
)

// The person grants a bot an item ahead on a proven connection; the bot's
// runs then use it without a question, onid lists and revokes only that
// bot's grants, and a locked Kura says so.
func TestGrantsMadeAheadForABot(t *testing.T) {
	h := newHarness(t)
	add := func(c *client, a wire.KuraGrantAddArgs) answer { return c.call(wire.OpKuraGrantAdd, a, nil) }
	unproven := h.mustDial(wire.SideKuraAdmin)
	if code := add(unproven, wire.KuraGrantAddArgs{Item: "ASK_KEY", Kind: "http", Requester: "bot:night"}).code(); code != wire.CodeDenied {
		t.Fatalf("an unproven connection made a grant: %q", code)
	}
	admin := h.unlock()
	for _, bad := range []struct {
		args wire.KuraGrantAddArgs
		code string
	}{
		{wire.KuraGrantAddArgs{Item: "ASK_KEY", Kind: "fill", Requester: "bot:night"}, wire.CodeInvalid},
		{wire.KuraGrantAddArgs{Item: "ASK_KEY", Kind: "http", Requester: "omp"}, wire.CodeInvalid},
		{wire.KuraGrantAddArgs{Item: "ASK_KEY", Kind: "http", Requester: "bot:Night/../x"}, wire.CodeInvalid},
		{wire.KuraGrantAddArgs{Item: "ASK_KEY", Kind: "http", Requester: "bot:night", Target: "evil.example"}, wire.CodeInvalid},
		{wire.KuraGrantAddArgs{Item: "ASK_KEY", Kind: "run", Requester: "bot:night"}, wire.CodeInvalid},
		{wire.KuraGrantAddArgs{Item: "NOPE", Kind: "http", Requester: "bot:night"}, wire.CodeNotFound},
	} {
		if code := add(admin, bad.args).code(); code != bad.code {
			t.Errorf("%+v answered %q, want %q", bad.args, code, bad.code)
		}
	}
	var made wire.KuraGrantsResult
	add(admin, wire.KuraGrantAddArgs{Item: "ASK_KEY", Kind: "http", Requester: "bot:night"}).decode(t, &made)
	if len(made.Grants) != 1 || made.Grants[0].Target != "example.com" || made.Grants[0].Requester != "bot:night" || made.Grants[0].Scope != "always" {
		t.Fatalf("made = %+v", made)
	}

	link := h.mustDial(wire.SideLink)
	h.control.setVerdict(wire.VerdictDeny)
	before := h.control.approvalCount()
	bot := wire.LinkUseHTTPArgs{Item: "ASK_KEY", Method: "GET", URL: "https://example.com/v1/echo", Role: wire.RoleAgent,
		Requester: wire.Requester{Session: "run-1", Harness: "omp", Bot: "night"}}
	if a := link.call(wire.OpLinkUseHTTP, bot, nil); a.code() != "" {
		t.Fatalf("the bot's use with a grant: %q", a.code())
	}
	bot.Requester.Session = "run-2"
	if a := link.call(wire.OpLinkUseHTTP, bot, nil); a.code() != "" {
		t.Fatalf("the bot's next run with the grant: %q", a.code())
	}
	if h.control.approvalCount() != before {
		t.Fatal("a granted use asked the person")
	}
	other := bot
	other.Requester.Bot = "day"
	if a := link.call(wire.OpLinkUseHTTP, other, nil); a.code() != wire.CodeDenied {
		t.Fatalf("another bot used the grant: %q", a.code())
	}

	var listed wire.BotGrantsResult
	link.call(wire.OpLinkGrants, wire.LinkGrantsArgs{Requester: "bot:night"}, nil).decode(t, &listed)
	if listed.Locked || len(listed.Grants) != 1 || listed.Grants[0].ID != made.Grants[0].ID {
		t.Fatalf("listed = %+v", listed)
	}
	if code := link.call(wire.OpLinkGrantRevoke, wire.LinkGrantRevokeArgs{ID: made.Grants[0].ID, Requester: "bot:day"}, nil).code(); code != wire.CodeNotFound {
		t.Fatalf("revoke as another requester: %q", code)
	}
	link.call(wire.OpLinkGrantRevoke, wire.LinkGrantRevokeArgs{ID: made.Grants[0].ID, Requester: "bot:night"}, nil).decode(t, &wire.Empty{})
	link.call(wire.OpLinkGrants, wire.LinkGrantsArgs{Requester: "bot:night"}, nil).decode(t, &listed)
	if len(listed.Grants) != 0 {
		t.Fatalf("after revoke: %+v", listed)
	}

	admin.call(wire.OpKuraLock, wire.Empty{}, nil).decode(t, &wire.KuraState{})
	link.call(wire.OpLinkGrants, wire.LinkGrantsArgs{Requester: "bot:night"}, nil).decode(t, &listed)
	if !listed.Locked {
		t.Fatalf("a locked Kura listed %+v", listed)
	}
}
