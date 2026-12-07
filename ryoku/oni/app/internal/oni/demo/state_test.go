package demo

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

var bg = context.Background()

func TestKuraProofBelongsToItsConnectionAndEndsWithALock(t *testing.T) {
	startDemo(t, Options{})
	first, second := dial(t, wire.SideKuraAdmin), dial(t, wire.SideKuraAdmin)

	if err := first.Call(bg, wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: "not the passphrase"}, nil); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a wrong passphrase unlocked Kura: %v", err)
	}
	if err := first.Call(bg, wire.OpKuraItems, wire.KuraItemsArgs{}, nil); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("an unproved connection listed items: %v", err)
	}
	if err := first.Call(bg, wire.OpKuraUnlock, wire.KuraUnlockArgs{Recovery: "kura-demo-7q2m-xh4b-9rtv-c6np-w3zk-ld5f"}, nil); err != nil {
		t.Fatalf("the recovery code did not unlock: %v", err)
	}
	var items wire.KuraItemsResult
	if err := first.Call(bg, wire.OpKuraItems, wire.KuraItemsArgs{Kind: "login"}, &items); err != nil || len(items.Items) != 3 {
		t.Fatalf("the unlocked connection lists %d logins, %v", len(items.Items), err)
	}
	// the store is unlocked now, yet the second connection proved nothing
	if err := second.Call(bg, wire.OpKuraItems, wire.KuraItemsArgs{}, nil); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a second connection rode on the first one's proof: %v", err)
	}
	if err := dial(t, wire.SideAdmin).Call(bg, wire.OpKuraLock, wire.Empty{}, nil); err != nil {
		t.Fatal(err)
	}
	if err := first.Call(bg, wire.OpKuraItems, wire.KuraItemsArgs{}, nil); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a proof outlived the lock: %v", err)
	}
	if err := first.Call(bg, wire.OpKuraAuth, wire.PassphraseArgs{Passphrase: Passphrase}, nil); err != nil {
		t.Fatal(err)
	}
	if err := first.Call(bg, wire.OpKuraItems, wire.KuraItemsArgs{}, nil); wire.CodeOf(err) != wire.CodeLocked {
		t.Fatalf("auth alone opened a locked store: %v", err)
	}
}

func TestKuraItemsChangeTheStoreAndRevealNeedsThePassphrase(t *testing.T) {
	startDemo(t, Options{})
	c := unlocked(t)
	var before wire.KuraState
	if err := c.Call(bg, wire.OpKuraState, wire.Empty{}, &before); err != nil {
		t.Fatal(err)
	}
	site := setID(t, c, "site")
	held := func() int {
		t.Helper()
		var sets wire.KuraSetsResult
		if err := c.Call(bg, wire.OpKuraSets, wire.Empty{}, &sets); err != nil {
			t.Fatal(err)
		}
		for _, set := range sets.Sets {
			if set.ID == site {
				return set.Items
			}
		}
		t.Fatal("the site set is gone")
		return 0
	}
	had := held()
	value := "postgres://reader@db/analytics"
	var put wire.Item
	in := wire.ItemInput{Kind: "variable", Name: "ANALYTICS_URL", Set: site, Value: &value,
		Bindings: []wire.Binding{{Kind: "program", Program: "/usr/bin/psql", Mode: wire.ModeAsk}}}
	if err := c.Call(bg, wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: in}, &put); err != nil {
		t.Fatal(err)
	}
	if put.ID == "" || put.Size != len(value) || len(put.Bindings) != 1 || put.Bindings[0].ID == "" {
		t.Fatalf("the stored item came back as %+v", put)
	}
	if err := c.Call(bg, wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: in}, nil); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a second item took the same name: %v", err)
	}
	if now := held(); now != had+1 {
		t.Fatalf("the site set counts %d variables after one was added to its %d", now, had)
	}
	// an edit that leaves the value nil keeps it
	edit := wire.ItemInput{ID: put.ID, Kind: "variable", Name: "ANALYTICS_URL", Note: "Read only.", Bindings: put.Bindings}
	if err := c.Call(bg, wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: edit}, nil); err != nil {
		t.Fatal(err)
	}
	reveal := wire.KuraItemRevealArgs{ID: put.ID, Field: wire.FieldValue, Passphrase: "guess"}
	if err := c.Call(bg, wire.OpKuraItemReveal, reveal, nil); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a value was revealed without the passphrase: %v", err)
	}
	reveal.Passphrase = Passphrase
	var shown wire.KuraItemRevealResult
	if err := c.Call(bg, wire.OpKuraItemReveal, reveal, &shown); err != nil || shown.Value != value {
		t.Fatalf("reveal gave %q, %v", shown.Value, err)
	}
	if err := c.Call(bg, wire.OpKuraItemRemove, wire.IDArgs{ID: put.ID}, nil); err != nil {
		t.Fatal(err)
	}
	var after wire.KuraState
	if err := c.Call(bg, wire.OpKuraState, wire.Empty{}, &after); err != nil {
		t.Fatal(err)
	}
	if before.Items == 0 || after.Items != before.Items {
		t.Fatalf("the item count went from %d to %d over an add and a remove", before.Items, after.Items)
	}
}

func TestAnsweringAnApprovalLeavesAGrantAndTellsSubscribers(t *testing.T) {
	d := startDemo(t, Options{})
	events := make(chan wire.ApprovalsEvent, 4)
	ctx, cancel := context.WithCancel(bg)
	defer cancel()
	go dial(t, wire.SideAdmin).Subscribe(ctx, []string{wire.TopicApprovals}, func(_ string, data json.RawMessage) {
		var event wire.ApprovalsEvent
		if wire.DecodeArgs(data, &event) == nil {
			events <- event
		}
	})
	c := dial(t, wire.SideAdmin)
	var pending wire.ApprovalsListResult
	if err := c.Call(bg, wire.OpApprovalsList, wire.Empty{}, &pending); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, approval := range pending.Pending {
		kinds[approval.Kind] = true
	}
	if !kinds["tool"] || !kinds["use"] {
		t.Fatalf("the demo should wait on both kinds of approval, got %v", kinds)
	}
	target := pending.Pending[0]
	if err := c.Call(bg, wire.OpApprovalsAnswer, wire.ApprovalsAnswerArgs{ID: target.ID, Verdict: "maybe"}, nil); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an unknown verdict was taken: %v", err)
	}
	// a subscription that is not in place yet would miss the change
	deadline := time.Now().Add(5 * time.Second)
	for subscribed := false; !subscribed; {
		if time.Now().After(deadline) {
			t.Fatal("the subscription never arrived")
		}
		time.Sleep(time.Millisecond)
		d.locked(func() { subscribed = len(d.subs) == 1 })
	}
	if err := c.Call(bg, wire.OpApprovalsAnswer, wire.ApprovalsAnswerArgs{ID: target.ID, Verdict: wire.VerdictSession}, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-events:
		if len(event.Pending) != len(pending.Pending)-1 {
			t.Fatalf("%d approvals are announced as waiting after one of %d was answered", len(event.Pending), len(pending.Pending))
		}
		for _, approval := range event.Pending {
			if approval.ID == target.ID {
				t.Fatal("the answered approval is still announced as waiting")
			}
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no subscriber heard the answer")
	}
	var grants wire.ApprovalsGrantsResult
	if err := c.Call(bg, wire.OpApprovalsGrants, wire.Empty{}, &grants); err != nil {
		t.Fatal(err)
	}
	// grants are listed oldest first, as the daemon lists them
	if len(grants.Grants) == 0 {
		t.Fatal("answering for the session left no grant")
	}
	if newest := grants.Grants[len(grants.Grants)-1]; newest.Subject != target.Subject || newest.Scope != wire.VerdictSession {
		t.Fatalf("the newest grant is %+v", newest)
	}
	if err := c.Call(bg, wire.OpApprovalsAnswer, wire.ApprovalsAnswerArgs{ID: target.ID, Verdict: wire.VerdictOnce}, nil); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("an approval was answered twice: %v", err)
	}
}

func harnessByID(t *testing.T, c *client.Conn, id string) wire.Harness {
	t.Helper()
	var list wire.HarnessListResult
	if err := c.Call(bg, wire.OpHarnessList, wire.Empty{}, &list); err != nil {
		t.Fatal(err)
	}
	for _, h := range list.Harnesses {
		if h.ID == id {
			return h
		}
	}
	t.Fatalf("no harness called %s", id)
	return wire.Harness{}
}

func TestGateSwitchWiresAndUnwiresConnectedHarnesses(t *testing.T) {
	startDemo(t, Options{})
	c := dial(t, wire.SideAdmin)
	var list wire.HarnessListResult
	if err := c.Call(bg, wire.OpHarnessList, wire.Empty{}, &list); err != nil {
		t.Fatal(err)
	}
	states := map[string]bool{}
	for _, h := range list.Harnesses {
		states[h.Connected] = true
	}
	if len(list.Harnesses) != 5 || !states[wire.ConnectedYes] || !states[wire.ConnectedNo] || !states[wire.ConnectedPartial] {
		t.Fatalf("the demo should show five harnesses in mixed states, got %d in %v", len(list.Harnesses), states)
	}
	if err := c.Call(bg, wire.OpHarnessConnect, wire.IDArgs{ID: "hermes"}, nil); wire.CodeOf(err) != wire.CodeUnavailable {
		t.Fatalf("a harness that is not installed was connected: %v", err)
	}
	if err := c.Call(bg, wire.OpHarnessConnect, wire.IDArgs{ID: "pi"}, nil); err != nil {
		t.Fatal(err)
	}
	if h := harnessByID(t, c, "pi"); h.Connected != wire.ConnectedYes || !h.Wired {
		t.Fatalf("connecting with the Gate on left pi %s, wired %v", h.Connected, h.Wired)
	}
	off, on := false, true
	var gate wire.GateStatus
	if err := c.Call(bg, wire.OpGateSet, wire.GateSetArgs{On: &off}, &gate); err != nil {
		t.Fatal(err)
	}
	if gate.On || len(gate.Wired) != 0 || harnessByID(t, c, "omp").Wired {
		t.Fatalf("the Gate went off and left harnesses wired: %+v", gate)
	}
	if err := c.Call(bg, wire.OpGateTest, wire.GateTestArgs{Model: "oni/fast"}, nil); wire.CodeOf(err) != wire.CodeUnavailable {
		t.Fatalf("a switched-off Gate answered a test: %v", err)
	}
	if err := c.Call(bg, wire.OpGateSet, wire.GateSetArgs{On: &on}, &gate); err != nil {
		t.Fatal(err)
	}
	if len(gate.Wired) != 3 || harnessByID(t, c, "codex").Wired {
		t.Fatalf("the Gate came on wired to %v; Codex stays direct", gate.Wired)
	}
}

func TestUsageCoversThirtyDaysWithADailyRhythm(t *testing.T) {
	// a Wednesday afternoon, so the window holds whole working days
	now := time.Date(2026, 12, 2, 15, 20, 0, 0, time.UTC)
	startDemo(t, Options{Now: func() time.Time { return now }})
	c := dial(t, wire.SideAdmin)
	var days wire.GateUsageResult
	args := wire.GateUsageArgs{From: now.Add(-30 * 24 * time.Hour).Unix(), To: now.Unix(), Bucket: "day", Group: "provider"}
	if err := c.Call(bg, wire.OpGateUsage, args, &days); err != nil {
		t.Fatal(err)
	}
	if len(days.Buckets) != 31 || len(days.Series) < 5 {
		t.Fatalf("thirty days by provider gave %d buckets and %d series", len(days.Buckets), len(days.Series))
	}
	var requests, input int64
	for _, series := range days.Series {
		for b := range days.Buckets {
			requests += series.Requests[b]
			input += series.Input[b]
		}
	}
	if requests != days.Totals.Requests || input != days.Totals.Input || requests < 5000 {
		t.Fatalf("series add up to %d requests and %d input tokens, totals say %d and %d", requests, input, days.Totals.Requests, days.Totals.Input)
	}

	var hours wire.GateUsageResult
	tuesday := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	args = wire.GateUsageArgs{From: tuesday.Unix(), To: tuesday.Add(24 * time.Hour).Unix(), Bucket: "hour"}
	if err := c.Call(bg, wire.OpGateUsage, args, &hours); err != nil {
		t.Fatal(err)
	}
	if len(hours.Buckets) != 24 || len(hours.Series) != 1 {
		t.Fatalf("one day by hour gave %d buckets and %d series", len(hours.Buckets), len(hours.Series))
	}
	all := hours.Series[0].Requests
	night, work := all[1]+all[2]+all[3]+all[4], all[10]+all[11]+all[14]+all[15]
	if night*5 > work {
		t.Fatalf("the night hours carry %d requests against %d in working hours", night, work)
	}
	if err := c.Call(bg, wire.OpGateUsage, wire.GateUsageArgs{Bucket: "week"}, nil); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an unknown bucket was accepted: %v", err)
	}
}

func TestModelCatalogueIsLargeSearchableAndPagesWithoutOverlap(t *testing.T) {
	startDemo(t, Options{})
	c := dial(t, wire.SideAdmin)
	var providers wire.GateProvidersResult
	if err := c.Call(bg, wire.OpGateProviders, wire.Empty{}, &providers); err != nil {
		t.Fatal(err)
	}
	tiers, listed := map[string]bool{}, 0
	for _, p := range providers.Providers {
		tiers[p.Tier] = true
		listed += p.Models
	}
	if len(providers.Providers) != 12 || len(tiers) < 4 {
		t.Fatalf("%d providers across tiers %v", len(providers.Providers), tiers)
	}
	var all wire.GateModelsResult
	if err := c.Call(bg, wire.OpGateModels, wire.GateModelsArgs{Limit: 1}, &all); err != nil {
		t.Fatal(err)
	}
	if all.Total < 2000 || all.Total != listed {
		t.Fatalf("the catalogue holds %d models while the providers count %d", all.Total, listed)
	}
	seen := map[string]bool{}
	for offset := 0; offset < 150; offset += 50 {
		var page wire.GateModelsResult
		if err := c.Call(bg, wire.OpGateModels, wire.GateModelsArgs{Provider: "openrouter", Limit: 50, Offset: offset}, &page); err != nil {
			t.Fatal(err)
		}
		for _, m := range page.Models {
			if seen[m.ID] || m.Provider != "openrouter" {
				t.Fatalf("page at %d repeats or strays: %s", offset, m.ID)
			}
			seen[m.ID] = true
		}
	}
	var local wire.GateModelsResult
	if err := c.Call(bg, wire.OpGateModels, wire.GateModelsArgs{Abilities: []string{"local", "tools"}}, &local); err != nil {
		t.Fatal(err)
	}
	for _, m := range local.Models {
		if !m.Local || !m.Tools {
			t.Fatalf("%s is not a local model with tools", m.ID)
		}
	}
	if local.Total == 0 || local.Total > 20 {
		t.Fatalf("%d local models with tools", local.Total)
	}
	// every route must lead somewhere the catalogue knows
	var routes wire.GateRoutesResult
	if err := c.Call(bg, wire.OpGateRoutes, wire.Empty{}, &routes); err != nil {
		t.Fatal(err)
	}
	for _, route := range routes.Routes {
		for _, target := range route.Targets {
			var hit wire.GateModelsResult
			if err := c.Call(bg, wire.OpGateModels, wire.GateModelsArgs{Query: target}, &hit); err != nil || hit.Total == 0 {
				t.Fatalf("route %s names %s, which the catalogue does not hold", route.ID, target)
			}
		}
	}
}

func TestSwitchingOffClosesTheSocketsUntilSwitchedOn(t *testing.T) {
	d := startDemo(t, Options{})
	c := dial(t, wire.SideAdmin)
	if err := c.Call(bg, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingOn, Value: json.RawMessage("false")}, nil); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, err := client.Dial(bg, wire.SideAdmin)
		if wire.CodeOf(err) == wire.CodeDisabled {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("a switched-off demo still answers: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := d.TurnOn(bg); err != nil {
		t.Fatal(err)
	}
	var status wire.Status
	if err := dial(t, wire.SideAdmin).Call(bg, wire.OpStatus, wire.Empty{}, &status); err != nil || !status.On || !status.Kura.Locked {
		t.Fatalf("after switching on: %+v, %v", status, err)
	}
}

func TestTickFinishesRequestsThatTheLedgerCounts(t *testing.T) {
	startDemo(t, Options{Tick: true})
	c := dial(t, wire.SideAdmin)
	var before wire.GateUsageResult
	if err := c.Call(bg, wire.OpGateUsage, wire.GateUsageArgs{}, &before); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(bg, 10*time.Second)
	defer cancel()
	var row wire.RequestRow
	err := dial(t, wire.SideAdmin).Subscribe(ctx, []string{wire.TopicUsage}, func(_ string, data json.RawMessage) {
		if wire.DecodeArgs(data, &row) == nil {
			cancel()
		}
	})
	if row.ID == "" {
		t.Fatalf("no request finished while ticking: %v", err)
	}
	var after wire.GateUsageResult
	if err := c.Call(bg, wire.OpGateUsage, wire.GateUsageArgs{}, &after); err != nil {
		t.Fatal(err)
	}
	if after.Totals.Requests <= before.Totals.Requests {
		t.Fatalf("the ledger still counts %d requests after one more finished", after.Totals.Requests)
	}
	var recent wire.GateRequestsResult
	if err := c.Call(bg, wire.OpGateRequests, wire.GateRequestsArgs{Limit: 3}, &recent); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range recent.Rows {
		found = found || r.ID == row.ID
	}
	if !found {
		t.Fatalf("the finished request %s is not at the head of the recent rows", row.ID)
	}
}

func TestSettingsPatchAnswersAsTheDaemonDoes(t *testing.T) {
	d := startDemo(t, Options{})
	c := dial(t, wire.SideAdmin)
	patch := func(key, value string) (wire.SettingsGetResult, error) {
		var result wire.SettingsGetResult
		err := c.Call(bg, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: key, Value: json.RawMessage(value)}, &result)
		return result, err
	}
	// the reply is every setting as it now stands
	result, err := patch(wire.SettingShieldHide, `["~/Documents/Tax","/srv/backups"]`)
	if err != nil || len(result.ShieldHide) != 2 || result.ShieldHide[1] != "/srv/backups" || !result.VoiceCommand {
		t.Fatalf("two good paths answered %+v, %v", result, err)
	}
	for value, want := range map[string]string{
		`["Documents/Tax"]`: `"Documents/Tax" is not a full path or a path in your home folder starting with ~/.`,
		`["~/../etc"]`:      `"~/../etc" is not a full path or a path in your home folder starting with ~/.`,
		`["/srv//backups"]`: `"/srv//backups" is not a full path or a path in your home folder starting with ~/.`,
		`["/"]`:             `"/" is not a full path or a path in your home folder starting with ~/.`,
		`"~/Documents"`:     "The setting shieldHide takes a list of at most 64 paths.",
		`[` + strings.Repeat(`"/a",`, 64) + `"/a"]`: "The setting shieldHide takes a list of at most 64 paths.",
	} {
		if _, err := patch(wire.SettingShieldHide, value); wire.CodeOf(err) != wire.CodeInvalid || err.Error() != want {
			t.Errorf("hiding %.40s answered %v, want %q", value, err, want)
		}
	}
	var kept wire.SettingsGetResult
	if err := c.Call(bg, wire.OpSettingsGet, wire.Empty{}, &kept); err != nil || len(kept.ShieldHide) != 2 {
		t.Fatalf("a refused list changed what is hidden: %+v, %v", kept, err)
	}
	if _, err := patch(wire.SettingShield, `"yes"`); err == nil || err.Error() != "The setting shield takes on or off." {
		t.Errorf("a switch given a word answered %v", err)
	}
	if _, err := patch(wire.SettingThinking, `"`+strings.Repeat("x", 65)+`"`); err == nil || err.Error() != "The setting thinking takes a short word." {
		t.Errorf("a long thinking level answered %v", err)
	}
	if _, err := patch("gate", `true`); wire.CodeOf(err) != wire.CodeInvalid || err.Error() != `"gate" is not a setting Oni can change here.` {
		t.Errorf("a key that is not Oni's answered %v", err)
	}
	// a write that fails says so and changes nothing
	d.FailSystem(wire.OpSettingsPatch, "The settings file could not be written.")
	if _, err := patch(wire.SettingShield, `false`); err == nil || err.Error() != "The settings file could not be written." {
		t.Fatalf("a failing settings file answered %v", err)
	}
	d.FailSystem(wire.OpSettingsPatch, "")
	if result, err := patch(wire.SettingShield, `false`); err != nil || result.Shield {
		t.Fatalf("after the fault cleared the Shield reads %v, %v", result.Shield, err)
	}
}

func TestAFirstRunHasNothingChosenStoredOrAsked(t *testing.T) {
	startDemo(t, Options{Fresh: true})
	c := dial(t, wire.SideAdmin)
	var status wire.Status
	if err := c.Call(bg, wire.OpStatus, wire.Empty{}, &status); err != nil {
		t.Fatal(err)
	}
	if status.Kura.Exists {
		t.Error("a first run already has a Kura store")
	}
	var history wire.HistoryListResult
	if err := c.Call(bg, wire.OpHistoryList, wire.Empty{}, &history); err != nil || len(history.Entries) != 0 {
		t.Errorf("a first run remembers %d asks, %v", len(history.Entries), err)
	}
	var kept wire.SettingsGetResult
	if err := c.Call(bg, wire.OpSettingsGet, wire.Empty{}, &kept); err != nil || len(kept.ShieldHide) != 0 {
		t.Errorf("a first run hides %v of its own, %v", kept.ShieldHide, err)
	}
	var providers wire.GateProvidersResult
	if err := c.Call(bg, wire.OpGateProviders, wire.Empty{}, &providers); err != nil {
		t.Fatal(err)
	}
	for _, p := range providers.Providers {
		if p.Enabled {
			t.Errorf("the provider %s is on before anyone chose it", p.ID)
		}
	}
}

func TestTheKuraStartCanBeChosenApartFromAFirstRun(t *testing.T) {
	for _, c := range []struct {
		options Options
		want    string
	}{
		{Options{}, KuraLocked},
		{Options{Fresh: true}, KuraFresh},
		{Options{Kura: KuraFresh}, KuraFresh},
		{Options{Kura: KuraOpen}, KuraOpen},
		{Options{Fresh: true, Kura: KuraLocked}, KuraLocked},
	} {
		options, want := c.options, c.want
		d := &Daemon{options: options}
		if got := d.kuraStart(); got != want {
			t.Errorf("%+v starts Kura as %q, want %q", options, got, want)
		}
	}
}
