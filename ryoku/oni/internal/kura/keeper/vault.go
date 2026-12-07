package keeper

import (
	"context"
	"errors"

	"ryoku/oni/internal/kura/store"
	"ryoku/oni/wire"
)

// errLockedDuringUse is the cause every use in flight sees when Kura locks.
var errLockedDuringUse = wire.NewError(wire.CodeLocked, "Kura was locked while this use was running.")

// current returns the unlocked vault and the context that ends when it
// locks, or nil while Kura is locked.
func (k *Keeper) current() (*store.Vault, context.Context) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.vault, k.gen
}

// adopt makes v the keeper's vault. Session grants a keeper that died left
// behind are dropped first, since their sessions cannot be known any more.
func (k *Keeper) adopt(v *store.Vault, how, who string) {
	// read before anything saves: the vault forgets it at its first save
	fromBackup := v.FromBackup()
	if fromBackup {
		k.noticeBackup()
	}
	if grants, err := v.Grants(""); err == nil {
		for _, g := range grants {
			if g.Scope == store.ScopeSession {
				_ = v.EndSession(g.Session)
			}
		}
	}
	options, err := v.Options()
	if err != nil {
		options = store.Options{LockOnScreen: true, LockOnSuspend: true}
	}
	items, _ := v.Items(store.ItemFilter{})
	_, _ = v.AppendEvent(store.Event{Kind: "unlock", Target: how, Requester: who, Verdict: how, Outcome: "ok"})
	_ = v.Flush()
	k.rebuildScrubber(v)
	gen, end := context.WithCancelCause(context.Background())
	k.mu.Lock()
	k.vault, k.gen, k.endGen = v, gen, end
	k.options, k.items, k.autoUnlock, k.fromBackup = options, len(items), v.AutoUnlock(), fromBackup
	k.lastUse, k.lastFlush = k.cfg.now(), k.cfg.now()
	k.mu.Unlock()
	if v.MemoryLocked() {
		k.logf("Kura unlocked; its stored values are held in locked memory.")
	} else {
		k.logf("Kura unlocked, but its stored values could not be locked in memory, so they could reach swap.")
	}
	k.publish()
}

// lock forgets the data key: uses in flight end with the locked code,
// session grants end, and pending events and counters are written first.
// What else held a value goes with it: the pooled connections that carried
// one, and the scrubber's copies.
func (k *Keeper) lock() {
	k.mu.Lock()
	v, end := k.vault, k.endGen
	k.vault, k.gen, k.endGen = nil, nil, nil
	if k.flushTimer != nil {
		k.flushTimer.Stop()
		k.flushTimer = nil
	}
	k.mu.Unlock()
	if v == nil {
		return
	}
	end(errLockedDuringUse)
	endSessions(v)
	if err := v.Lock(); err != nil {
		k.logf("Kura locked, but its last events could not be written: %v", err)
	}
	k.client.CloseIdleConnections()
	k.wipeScrubber()
	k.publish()
}

// endSessions removes every grant a session verdict made.
func endSessions(v *store.Vault) {
	grants, err := v.Grants("")
	if err != nil {
		return
	}
	for _, g := range grants {
		if g.Scope == store.ScopeSession {
			_ = v.EndSession(g.Session)
		}
	}
}

// refresh rereads what the state message shows after a change.
func (k *Keeper) refresh(v *store.Vault) {
	options, err := v.Options()
	if err != nil {
		return
	}
	items, err := v.Items(store.ItemFilter{})
	if err != nil {
		return
	}
	k.mu.Lock()
	if k.vault == v {
		k.options, k.items, k.autoUnlock = options, len(items), v.AutoUnlock()
	}
	k.mu.Unlock()
	k.publish()
}

// unlockSilently opens the store through the login keyring when it has a
// keyring slot. It reports false, with no error, when there is no slot,
// the keyring does not hold the key, or the file is not the one last used
// on this computer (another store, or an earlier save): such a file opens
// only with the passphrase, so the caller falls back to the prompt.
func (k *Keeper) unlockSilently(who string) (bool, error) {
	if k.cfg.keyring == nil {
		return false, nil
	}
	sealed, err := k.open()
	if err != nil {
		return false, err
	}
	if !sealed.AutoUnlock() {
		return false, nil
	}
	if changed := sealed.Changed(); changed != "" {
		k.logf("Kura's file is not the one last used here (%s), so it waits for the passphrase.", changed)
		return false, nil
	}
	v, err := sealed.UnlockKeyring(k.cfg.keyring)
	if errors.Is(err, store.ErrKeyringMissing) || errors.Is(err, store.ErrNoKeyring) || errors.Is(err, store.ErrChanged) {
		k.logf("Kura has a login keyring slot, but it did not open through the keyring.")
		return false, nil
	}
	if err != nil {
		return false, err
	}
	k.adopt(v, "keyring", who)
	return true, nil
}

// open reads the store's header, with the memory of the file and save
// this computer last used.
func (k *Keeper) open() (*store.Sealed, error) { return store.Open(k.path, k.memory) }

// ensureUnlocked returns the vault, unlocking it first: silently through
// the login keyring when it can, otherwise through the prompt window that
// asks for the passphrase on behalf of who, for item.
func (k *Keeper) ensureUnlocked(ctx context.Context, who, item, reason string) (*store.Vault, context.Context, error) {
	if v, gen := k.current(); v != nil {
		return v, gen, nil
	}
	if !store.Exists(k.path) {
		return nil, nil, wire.NewError(wire.CodeNotFound, "There is no Kura store yet. Set it up in Oni first.")
	}
	if err := k.mayUnlock(); err != nil {
		return nil, nil, err
	}
	k.unlockMu.Lock()
	if v, gen := k.current(); v != nil {
		k.unlockMu.Unlock()
		return v, gen, nil
	}
	ok, err := k.unlockSilently(who)
	k.unlockMu.Unlock()
	if err != nil {
		return nil, nil, storeError(err)
	}
	if ok {
		v, gen := k.current()
		if v == nil {
			return nil, nil, wire.NewError(wire.CodeLocked, "Kura locked again before it could be used.")
		}
		return v, gen, nil
	}
	ask := promptAsk{Kind: promptUnlock, Requester: who, Item: item}
	switch {
	case item != "":
		ask.Title = "Unlock Kura so " + who + " can use " + item
	default:
		ask.Title = "Unlock Kura for " + who
	}
	if reason != "" {
		ask.Lines = []string{reason}
	}
	// say why the passphrase is asked for when the file is not the one
	// unlocking at login would open
	if sealed, err := k.open(); err == nil {
		if why := unlockReason(sealed.Changed(), sealed.FromBackup()); why != "" {
			ask.Lines = append(ask.Lines, why)
		}
	}
	_, err = k.runPrompt(ctx, ask, func(passphrase []byte, _ string) (bool, error) {
		k.unlockMu.Lock()
		defer k.unlockMu.Unlock()
		if v, _ := k.current(); v != nil {
			return v.Verify(passphrase), nil
		}
		if err := k.mayUnlock(); err != nil {
			return false, err
		}
		sealed, err := k.open()
		if err != nil {
			return false, err
		}
		v, err := sealed.Unlock(passphrase)
		if errors.Is(err, store.ErrWrongPassphrase) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		k.adopt(v, "passphrase", who)
		return true, nil
	})
	if err != nil {
		return nil, nil, err
	}
	v, gen := k.current()
	if v == nil {
		return nil, nil, wire.NewError(wire.CodeLocked, "Kura locked again before it could be used.")
	}
	return v, gen, nil
}

// state is Kura as everyone may see it: never a name, only a count. It
// says when the store was read from its backup, and when the file is not
// the one this computer last used, so the app can say so.
func (k *Keeper) state() wire.KuraState {
	exists := store.Exists(k.path)
	k.mu.Lock()
	v, adoptedBackup := k.vault, k.fromBackup
	k.mu.Unlock()
	var fromBackup bool
	var changed string
	switch {
	case v != nil:
		fromBackup = adoptedBackup
	case exists:
		if sealed, err := k.open(); err == nil {
			fromBackup, changed = sealed.FromBackup(), sealed.Changed()
		}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	st := wire.KuraState{
		Exists:        exists,
		Locked:        k.vault == nil,
		AutoUnlock:    exists && k.autoUnlock,
		Running:       true,
		LockOnScreen:  k.options.LockOnScreen,
		LockOnSuspend: k.options.LockOnSuspend,
		PromptOpen:    k.promptOpen,
		FromBackup:    fromBackup,
		Changed:       changed,
		IdleMinutes:   k.options.IdleMinutes,
	}
	if k.vault != nil {
		st.Items = k.items
	}
	return st
}

// publish tells control about a change of state, once per change.
func (k *Keeper) publish() {
	k.stateMu.Lock()
	defer k.stateMu.Unlock()
	st := k.state()
	if k.sent != nil && *k.sent == st {
		return
	}
	if err := k.control.notify(wire.TopicKura, st); err != nil {
		return
	}
	k.sent = &st
}
