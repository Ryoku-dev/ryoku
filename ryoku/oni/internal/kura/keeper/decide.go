package keeper

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/internal/kura/store"
	"ryoku/oni/wire"
)

// Use kinds, as grants and events name them.
const (
	useHTTP = "http"
	useRun  = "run"
	useFill = "fill"
)

// Verdicts an event records besides the approval answers.
const (
	verdictAllow = "allow"
	verdictGrant = "grant"
	verdictBind  = "bind"
)

// use is one request to use items, as the decision sees it.
type use struct {
	kind      string
	requester wire.Requester
	// target names what the items would reach, for people and grants.
	target string
	// summary is the request in a few words for the approval.
	summary string
	// detail lines go on the approval and the prompt.
	detail []string
	// risk is "high" when the person should look twice.
	risk string
	// title replaces the approval's usual title when set.
	title string
	items []involved
	// gate uses skip one-click approvals; the binding must still match.
	gate bool
	// bindTo builds the binding that "allow and bind" adds to an item. It
	// runs only once the passphrase was typed, so it may look at the
	// filesystem on the person's behalf.
	bindTo func(store.Item) (store.Binding, error)
	// options are the approval answers that make sense for the use.
	options []string
	// noGrant makes a standing session grant count for nothing, so the
	// person is asked again.
	noGrant bool
	// grantFor names what a session grant covers; nil means the binding's
	// place.
	grantFor func(store.Binding) string
}

// grantTarget is what a session grant for b is given for and found by.
func (u *use) grantTarget(b store.Binding) string {
	if u.grantFor != nil {
		return u.grantFor(b)
	}
	return bindingTarget(b)
}

// involved is one item a use needs and the binding that lets it go there,
// when one does.
type involved struct {
	item    store.Item
	binding *store.Binding
}

// requesterLabel names the caller for people: the harness of its session,
// else the harness it runs under, else its program.
func requesterLabel(r wire.Requester) string {
	switch {
	case r.Bot != "":
		return "bot " + shownText(r.Bot, 80)
	case r.Harness != "":
		return shownText(r.Harness, 80)
	case r.Via != "":
		return shownText(r.Via, 80)
	case r.Exe != "":
		return shownText(filepath.Base(r.Exe), 80)
	case r.Pid > 0:
		return "process " + strconv.Itoa(r.Pid)
	}
	return "an unnamed program"
}

// grantRequester is the caller as a grant remembers it: the bot whose run
// the session is, else the harness of its session, else the full program
// path, which a label would make ambiguous. Via is never used: it is only
// the name a program's parents run under, which any program can borrow.
// Bot is set by onid from its own run table, never by the caller.
func grantRequester(r wire.Requester) string {
	switch {
	case r.Bot != "":
		return "bot:" + r.Bot
	case r.Harness != "":
		return r.Harness
	case r.Exe != "":
		return r.Exe
	}
	return requesterLabel(wire.Requester{Pid: r.Pid})
}

// bindingTarget names the place a binding stands for.
func bindingTarget(b store.Binding) string {
	switch b.Kind {
	case store.BindHost:
		return b.Host + b.PathPrefix
	case store.BindProgram:
		return b.Program
	case store.BindWindow:
		if b.Title != "" {
			return b.AppID + " " + b.Title
		}
		return b.AppID
	}
	return string(b.Kind)
}

func itemNames(items []involved) string {
	names := make([]string, len(items))
	for i, in := range items {
		names[i] = in.item.Name
	}
	return strings.Join(names, ", ")
}

// decide applies the use decision to an unlocked vault and returns the
// verdict an event records. Every item must be bound for the use to go
// without the passphrase; a binding in ask mode needs one click, unless a
// session grant already covers it.
//
// The Gate never asks. It uses a provider's key without a click because the
// person chose that key for that provider when they set the provider up;
// "ask first" is for agents, whose requests nobody chose in advance. What
// still holds for the Gate is the binding: a key goes only to a host it is
// bound to, and anything else is refused without a prompt.
func (k *Keeper) decide(ctx context.Context, v *store.Vault, u *use) (string, error) {
	unbound := slices.IndexFunc(u.items, func(in involved) bool { return in.binding == nil })
	if unbound >= 0 {
		if u.gate {
			return "", denied("The Gate may use only a key or variable bound to the host it calls.")
		}
		return k.askPassphrase(ctx, v, u, u.items[unbound].item)
	}
	if u.gate {
		return verdictAllow, nil
	}
	session := u.requester.Session
	who := grantRequester(u.requester)
	var asking []involved
	for _, in := range u.items {
		if in.binding.Mode == store.ModeAllow {
			continue
		}
		if session != "" && !u.noGrant {
			if _, ok, err := v.FindGrant(in.item.ID, u.kind, who, u.grantTarget(*in.binding), session); err != nil {
				return "", storeError(err)
			} else if ok {
				continue
			}
		}
		asking = append(asking, in)
	}
	if len(asking) == 0 {
		if slices.ContainsFunc(u.items, func(in involved) bool { return in.binding.Mode == store.ModeAsk }) {
			return verdictGrant, nil
		}
		return verdictAllow, nil
	}
	verdict, err := k.softApprove(ctx, u, asking)
	if err != nil {
		return "", err
	}
	switch verdict {
	case wire.VerdictDeny:
		return wire.VerdictDeny, denied("The use of " + itemNames(asking) + " was denied.")
	case wire.VerdictSession:
		for _, in := range asking {
			if _, err := v.AddGrant(store.GrantInput{ItemID: in.item.ID, Kind: u.kind, Requester: who, Target: u.grantTarget(*in.binding), Session: session}); err != nil {
				return "", storeError(err)
			}
		}
	case wire.VerdictAlways:
		for _, in := range asking {
			if _, err := v.SetBindingMode(in.item.ID, in.binding.ID, store.ModeAllow); err != nil {
				return "", storeError(err)
			}
		}
	}
	return verdict, nil
}

// approvalOptions are the answers a use offers. "For this session" means
// a grant that ends with the requester's harness session, so a caller
// outside any session is not offered it.
func approvalOptions(u *use) []string {
	if u.requester.Session != "" {
		return u.options
	}
	return slices.DeleteFunc(slices.Clone(u.options), func(o string) bool { return o == wire.VerdictSession })
}

// softApprove asks control for one click on the items in ask mode. An
// answer the approval did not offer counts as deny.
func (k *Keeper) softApprove(ctx context.Context, u *use, asking []involved) (string, error) {
	options := approvalOptions(u)
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return "", wire.NewError(wire.CodeInternal, "Kura could not name the approval.")
	}
	now := k.cfg.now()
	risk := u.risk
	if risk == "" {
		risk = "normal"
	}
	title := u.title
	if title == "" {
		title = requesterLabel(u.requester) + " wants to use " + itemNames(asking)
	}
	approval := wire.Approval{
		ID:        hex.EncodeToString(id),
		Kind:      "use",
		Title:     title,
		Subject:   u.summary,
		Risk:      risk,
		Detail:    u.detail,
		Options:   options,
		Requester: u.requester,
		Created:   now.UnixMilli(),
		Expires:   now.Add(approvalWait).UnixMilli(),
	}
	actx, cancel := context.WithTimeout(ctx, approvalWait)
	defer cancel()
	var answer wire.SoftApproveResult
	if err := k.control.call(actx, wire.OpSoftApprove, wire.SoftApproveArgs{Approval: approval}, &answer); err != nil {
		if ctx.Err() == nil && actx.Err() != nil {
			return "", wire.NewError(wire.CodeTimeout, "Nobody answered the approval in time.")
		}
		return "", err
	}
	if !slices.Contains(options, answer.Verdict) {
		return wire.VerdictDeny, nil
	}
	return answer.Verdict, nil
}

// askPassphrase is the decision for a use outside every binding: the
// person types the passphrase into Oni's own window and allows it once,
// allows it and binds it, or denies it.
func (k *Keeper) askPassphrase(ctx context.Context, v *store.Vault, u *use, item store.Item) (string, error) {
	who := requesterLabel(u.requester)
	lines := append([]string{item.Name + " is not bound to " + u.target + ".",
		"Type your passphrase to allow it once, or to allow it and bind it there so the next use needs one click."}, u.detail...)
	ask := promptAsk{
		Kind:      promptApprove,
		Title:     who + " wants to use " + item.Name,
		Lines:     lines,
		Requester: who,
		Item:      item.Name,
		Target:    u.target,
		Choices:   []string{choiceOnce, choiceBind, choiceDeny},
	}
	choice, err := k.runPrompt(ctx, ask, func(passphrase []byte, _ string) (bool, error) {
		if !v.Unlocked() {
			return false, store.ErrLocked
		}
		return v.Verify(passphrase), nil
	})
	if err != nil {
		return "", err
	}
	switch choice {
	case choiceDeny:
		return wire.VerdictDeny, denied("The use of " + item.Name + " was denied.")
	case choiceBind:
		for i, in := range u.items {
			if in.binding != nil {
				continue
			}
			nb, err := u.bindTo(in.item)
			if err != nil {
				return "", err
			}
			b, err := k.addBinding(v, in.item, nb)
			if err != nil {
				return "", err
			}
			u.items[i].binding = &b
		}
		return verdictBind, nil
	}
	return wire.VerdictOnce, nil
}

// addBinding adds b to item in ask mode and returns it as the store saved
// it, pinned where the store pins.
func (k *Keeper) addBinding(v *store.Vault, item store.Item, b store.Binding) (store.Binding, error) {
	b.Mode = store.ModeAsk
	b.ID = ""
	bindings := append(slices.Clone(item.Bindings), b)
	saved, err := v.Put(store.ItemInput{ID: item.ID, Kind: item.Kind, Bindings: &bindings})
	if err != nil {
		return store.Binding{}, storeError(err)
	}
	k.refresh(v)
	known := map[string]bool{}
	for _, old := range item.Bindings {
		known[old.ID] = true
	}
	for _, nb := range saved.Bindings {
		if !known[nb.ID] {
			return nb, nil
		}
	}
	// the store dropped it as a repeat of a binding the item already had
	for _, nb := range saved.Bindings {
		if bindingTarget(nb) == bindingTarget(b) && nb.Kind == b.Kind {
			return nb, nil
		}
	}
	return store.Binding{}, wire.NewError(wire.CodeInternal, "Kura could not add the binding.")
}

// record writes one event for a use and counts the use of each item that
// went out. Gate uses count without an event. Events and counters are
// written at most once a minute and always when Kura locks or the keeper
// exits, so a caller that loops refused uses cannot make every refusal
// rewrite the store; a person's own changes are written at once by the
// store and their notes by note.
func (k *Keeper) record(v *store.Vault, u *use, verdict, outcome string) {
	now := k.cfg.now()
	sent := outcome == "ok" || strings.HasPrefix(outcome, "status ") || strings.HasPrefix(outcome, "exit ")
	if sent {
		for _, in := range u.items {
			_ = v.CountUse(in.item.ID, now)
		}
	}
	if u.gate {
		if sent {
			k.flushSoon(v)
		}
		return
	}
	_, _ = v.AppendEvent(store.Event{
		Time:      now,
		Item:      itemNames(u.items),
		Kind:      u.kind,
		Target:    u.target,
		Requester: requesterLabel(u.requester),
		Verdict:   verdict,
		Outcome:   outcome,
	})
	k.flushSoon(v)
}

// flushSoon writes pending events and counters no more than once a minute.
func (k *Keeper) flushSoon(v *store.Vault) {
	now := k.cfg.now()
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.vault != v || k.flushTimer != nil {
		return
	}
	wait := k.cfg.flushEvery - now.Sub(k.lastFlush)
	if wait <= 0 {
		k.lastFlush = now
		go func() { _ = v.Flush() }()
		return
	}
	k.flushTimer = time.AfterFunc(wait, func() {
		k.mu.Lock()
		same := k.vault == v
		k.flushTimer = nil
		k.lastFlush = k.cfg.now()
		k.mu.Unlock()
		if same {
			_ = v.Flush()
		}
	})
}

// outcomeOf names how a use ended, for its event.
func outcomeOf(err error) string {
	if err == nil {
		return "ok"
	}
	switch wire.CodeOf(err) {
	case wire.CodeDenied:
		return "denied"
	case wire.CodeLocked:
		return "locked"
	case wire.CodeCancelled:
		return "cancelled"
	case wire.CodeTimeout:
		return "timeout"
	}
	return "failed"
}
