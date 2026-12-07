package keeper

import (
	"errors"
	"slices"

	"ryoku/oni/internal/kura/store"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/peer"
	"ryoku/oni/wire"
)

// adminServer serves kura-admin.sock to programs of this user. A
// connection may do nothing but read the state until it proves the
// passphrase; wrong passphrases count against the keeper's one failure
// counter, whichever connection sent them.
func (k *Keeper) adminServer(path string) (*server, error) {
	s, err := listen(wire.SideKuraAdmin, path, func(info peer.Info) bool { return info.SameUser() })
	if err != nil {
		return nil, err
	}
	s.opened = func() {
		k.mu.Lock()
		k.adminConns++
		k.mu.Unlock()
	}
	s.closed = func() {
		k.mu.Lock()
		k.adminConns--
		k.mu.Unlock()
	}
	k.registerAdmin(s)
	return s, nil
}

// admin wraps a handler that needs a proven connection.
func admin(h func(*call) (any, error)) opmux.Handler {
	return func(c opmux.Call) (any, error) {
		cl := c.(*call)
		if !cl.conn.authorized {
			return nil, denied("Unlock Kura or prove the passphrase on this connection first.")
		}
		return h(cl)
	}
}

// open is a handler on a connection that need not be proven yet.
func open(h func(*call) (any, error)) opmux.Handler {
	return func(c opmux.Call) (any, error) { return h(c.(*call)) }
}

func (k *Keeper) registerAdmin(r opmux.Registrar) {
	r.Handle(wire.OpKuraState, func(opmux.Call) (any, error) { return k.state(), nil })
	r.Handle(wire.OpKuraInit, open(k.adminInit))
	r.Handle(wire.OpKuraUnlock, open(k.adminUnlock))
	r.Handle(wire.OpKuraAuth, open(k.adminAuth))
	r.Handle(wire.OpKuraLock, admin(func(*call) (any, error) {
		k.lock()
		return k.state(), nil
	}))
	r.Handle(wire.OpKuraPassphrase, admin(k.adminPassphrase))
	r.Handle(wire.OpKuraRecovery, admin(k.adminRecovery))
	r.Handle(wire.OpKuraAutoUnlock, admin(k.adminAutoUnlock))
	r.Handle(wire.OpKuraOptions, admin(k.adminOptions))
	r.Handle(wire.OpKuraOptionsSet, admin(k.adminOptionsSet))
	r.Handle(wire.OpKuraItems, admin(k.adminItems))
	r.Handle(wire.OpKuraItemPut, admin(k.adminItemPut))
	r.Handle(wire.OpKuraItemRemove, admin(k.adminItemRemove))
	r.Handle(wire.OpKuraItemReveal, admin(k.adminItemReveal))
	r.Handle(wire.OpKuraSets, admin(k.adminSets))
	r.Handle(wire.OpKuraSetPut, admin(k.adminSetPut))
	r.Handle(wire.OpKuraSetRemove, admin(k.adminSetRemove))
	r.Handle(wire.OpKuraImportEnv, admin(k.adminImportEnv))
	r.Handle(wire.OpKuraExportRefs, admin(k.adminExportRefs))
	r.Handle(wire.OpKuraGrants, admin(k.adminGrants))
	r.Handle(wire.OpKuraGrantRevoke, admin(k.adminGrantRevoke))
	r.Handle(wire.OpKuraGrantAdd, admin(k.adminGrantAdd))
	r.Handle(wire.OpKuraEvents, admin(k.adminEvents))
}

// tryUnlock opens the store with open under the failure counter. A wrong
// secret comes back as wrong.
func (k *Keeper) tryUnlock(open func() (*store.Vault, error), wrong error) (*store.Vault, error) {
	if err := k.mayUnlock(); err != nil {
		return nil, err
	}
	var v *store.Vault
	ok, err := k.guarded(func() (bool, error) {
		opened, err := open()
		if errors.Is(err, store.ErrWrongPassphrase) || errors.Is(err, store.ErrWrongCode) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		v = opened
		return true, nil
	})
	if err != nil {
		return nil, storeError(err)
	}
	if !ok {
		return nil, storeError(wrong)
	}
	return v, nil
}

// note records an admin change. It names the item or setting and who made
// it, never a value.
func (k *Keeper) note(v *store.Vault, c *call, kind, item, target string) {
	_, _ = v.AppendEvent(store.Event{Kind: kind, Item: item, Target: target, Requester: peer.Label(c.conn.info), Verdict: "admin", Outcome: "ok"})
	_ = v.Flush()
}

// vaultFor returns the unlocked vault or the locked refusal.
func (k *Keeper) vaultFor() (*store.Vault, error) {
	v, _ := k.current()
	if v == nil {
		return nil, storeError(store.ErrLocked)
	}
	return v, nil
}

// verify proves the passphrase against the unlocked store, under the
// failure counter.
func (k *Keeper) verify(v *store.Vault, passphrase string) error {
	secret := []byte(passphrase)
	defer clear(secret)
	ok, err := k.guarded(func() (bool, error) {
		if !v.Unlocked() {
			return false, store.ErrLocked
		}
		return v.Verify(secret), nil
	})
	if err != nil {
		return storeError(err)
	}
	if !ok {
		return storeError(store.ErrWrongPassphrase)
	}
	return nil
}

func (k *Keeper) adminInit(c *call) (any, error) {
	var a wire.PassphraseArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	if _, err := paths.EnsureData(); err != nil {
		return nil, wire.NewError(wire.CodeUnavailable, err.Error())
	}
	if err := k.mayUnlock(); err != nil {
		return nil, err
	}
	k.unlockMu.Lock()
	defer k.unlockMu.Unlock()
	if v, _ := k.current(); v != nil || store.Exists(k.path) {
		return nil, storeError(store.ErrExists)
	}
	secret := []byte(a.Passphrase)
	v, code, err := store.Create(k.path, k.memory, secret)
	clear(secret)
	if err != nil {
		return nil, storeError(err)
	}
	k.adopt(v, "created", peer.Label(c.conn.info))
	c.conn.authorized = true
	return wire.RecoveryResult{Recovery: code}, nil
}

func (k *Keeper) adminUnlock(c *call) (any, error) {
	var a wire.KuraUnlockArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	if (a.Passphrase == "") == (a.Recovery == "") {
		return nil, invalidArgs("Give either the passphrase or the recovery code.")
	}
	k.unlockMu.Lock()
	defer k.unlockMu.Unlock()
	if v, _ := k.current(); v != nil {
		if a.Passphrase == "" {
			return nil, invalidArgs("Kura is already unlocked; prove the passphrase instead of the recovery code.")
		}
		if err := k.verify(v, a.Passphrase); err != nil {
			return nil, err
		}
		c.conn.authorized = true
		return k.state(), nil
	}
	sealed, err := k.open()
	if err != nil {
		return nil, storeError(err)
	}
	var v *store.Vault
	how := "passphrase"
	if a.Passphrase != "" {
		secret := []byte(a.Passphrase)
		v, err = k.tryUnlock(func() (*store.Vault, error) { return sealed.Unlock(secret) }, store.ErrWrongPassphrase)
		clear(secret)
	} else {
		how = "recovery code"
		v, err = k.tryUnlock(func() (*store.Vault, error) { return sealed.UnlockRecovery(a.Recovery) }, store.ErrWrongCode)
	}
	if err != nil {
		return nil, err
	}
	k.adopt(v, how, peer.Label(c.conn.info))
	c.conn.authorized = true
	return k.state(), nil
}

// adminAuth proves the passphrase without changing the lock: against the
// open store, or by opening and closing it again while locked.
func (k *Keeper) adminAuth(c *call) (any, error) {
	var a wire.PassphraseArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	k.unlockMu.Lock()
	defer k.unlockMu.Unlock()
	if v, _ := k.current(); v != nil {
		if err := k.verify(v, a.Passphrase); err != nil {
			return nil, err
		}
		c.conn.authorized = true
		return k.state(), nil
	}
	sealed, err := k.open()
	if err != nil {
		return nil, storeError(err)
	}
	secret := []byte(a.Passphrase)
	v, err := k.tryUnlock(func() (*store.Vault, error) { return sealed.Unlock(secret) }, store.ErrWrongPassphrase)
	clear(secret)
	if err != nil {
		return nil, err
	}
	_ = v.Lock()
	c.conn.authorized = true
	return k.state(), nil
}

func (k *Keeper) adminPassphrase(c *call) (any, error) {
	var a wire.KuraPassphraseArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	if err := k.verify(v, a.Current); err != nil {
		return nil, err
	}
	next := []byte(a.Next)
	err = v.ChangePassphrase(next)
	clear(next)
	if err != nil {
		return nil, storeError(err)
	}
	k.note(v, c, "passphrase", "", "passphrase changed")
	return wire.Empty{}, nil
}

func (k *Keeper) adminRecovery(c *call) (any, error) {
	var a wire.PassphraseArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	if err := k.verify(v, a.Passphrase); err != nil {
		return nil, err
	}
	code, err := v.NewRecovery()
	if err != nil {
		return nil, storeError(err)
	}
	k.note(v, c, "recovery", "", "recovery code replaced")
	return wire.RecoveryResult{Recovery: code}, nil
}

func (k *Keeper) adminAutoUnlock(c *call) (any, error) {
	var a wire.KuraAutoUnlockArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	if err := k.verify(v, a.Passphrase); err != nil {
		return nil, err
	}
	if k.cfg.keyring == nil {
		return nil, wire.NewError(wire.CodeUnavailable, "The login keyring cannot be reached, so Kura cannot unlock when you log in.")
	}
	if err := v.SetAutoUnlock(a.On, k.cfg.keyring); err != nil {
		return nil, storeError(err)
	}
	target := "off"
	if a.On {
		target = "on"
	}
	k.note(v, c, "autoUnlock", "", target)
	k.refresh(v)
	return k.state(), nil
}

func toWireOptions(o store.Options) wire.KuraOptions {
	return wire.KuraOptions{LockOnScreen: o.LockOnScreen, LockOnSuspend: o.LockOnSuspend, IdleMinutes: o.IdleMinutes}
}

func (k *Keeper) adminOptions(*call) (any, error) {
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	o, err := v.Options()
	if err != nil {
		return nil, storeError(err)
	}
	return toWireOptions(o), nil
}

func (k *Keeper) adminOptionsSet(c *call) (any, error) {
	var a wire.KuraOptionsSetArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	o := store.Options{LockOnScreen: a.Options.LockOnScreen, LockOnSuspend: a.Options.LockOnSuspend, IdleMinutes: a.Options.IdleMinutes}
	if err := v.SetOptions(o); err != nil {
		return nil, storeError(err)
	}
	k.note(v, c, "options", "", "options changed")
	k.refresh(v)
	return toWireOptions(o), nil
}

func (k *Keeper) adminItems(c *call) (any, error) {
	var a wire.KuraItemsArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	items, err := v.Items(store.ItemFilter{Kind: store.Kind(a.Kind), Set: a.Set, Query: a.Query})
	if err != nil {
		return nil, storeError(err)
	}
	out := wire.KuraItemsResult{Items: make([]wire.Item, len(items))}
	for i, item := range items {
		out.Items[i] = toWireItem(item)
	}
	return out, nil
}

func (k *Keeper) adminItemPut(c *call) (any, error) {
	var a wire.KuraItemPutArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	in := toStoreInput(a.Item)
	saved, err := v.Put(in)
	clear(in.Value)
	clear(in.Password)
	if err != nil {
		return nil, storeError(err)
	}
	k.note(v, c, "change", saved.Name, "item saved")
	k.refresh(v)
	k.rebuildScrubber(v)
	return toWireItem(saved), nil
}

func (k *Keeper) adminItemRemove(c *call) (any, error) {
	var a wire.IDArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	item, err := v.Item(a.ID)
	if err != nil {
		return nil, storeError(err)
	}
	if err := v.Remove(a.ID); err != nil {
		return nil, storeError(err)
	}
	k.note(v, c, "change", item.Name, "item removed")
	k.refresh(v)
	k.rebuildScrubber(v)
	return wire.Empty{}, nil
}

// adminItemReveal returns one value to the app, and only with the
// passphrase in the same request, however the connection was proven. The
// code field is a login's current one-time code and how many seconds it
// stays valid; the seed field is the seed itself, as base32.
func (k *Keeper) adminItemReveal(c *call) (any, error) {
	var a wire.KuraItemRevealArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	if a.Passphrase == "" {
		return nil, denied("Revealing a value needs the passphrase.")
	}
	if err := k.verify(v, a.Passphrase); err != nil {
		return nil, err
	}
	field := a.Field
	if field == "" {
		field = wire.FieldValue
	}
	if !slices.Contains([]string{wire.FieldValue, wire.FieldUsername, wire.FieldPassword, wire.FieldCode, wire.FieldSeed}, field) {
		return nil, invalidArgs("A field is value, username, password, code or seed.")
	}
	item, err := v.Item(a.ID)
	if err != nil {
		return nil, storeError(err)
	}
	var result wire.KuraItemRevealResult
	switch field {
	case wire.FieldCode:
		if item.Kind != store.KindLogin {
			return nil, wire.NewError(wire.CodeNotFound, "Only a login has a one-time code.")
		}
		login, err := v.Login(item.Name)
		if err != nil {
			return nil, storeError(err)
		}
		code, validFor, err := k.otpCode(login)
		login.Wipe()
		if err != nil {
			return nil, err
		}
		result = wire.KuraItemRevealResult{Value: code, ValidFor: validFor}
	case wire.FieldSeed:
		value, err := v.Reveal(a.ID, store.FieldCode)
		if err != nil {
			return nil, storeError(err)
		}
		result = wire.KuraItemRevealResult{Value: string(value)}
		clear(value)
	default:
		value, err := v.Reveal(a.ID, field)
		if err != nil {
			return nil, storeError(err)
		}
		result = wire.KuraItemRevealResult{Value: string(value)}
		clear(value)
	}
	k.note(v, c, "reveal", item.Name, field)
	return result, nil
}

func (k *Keeper) adminSets(*call) (any, error) {
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	sets, err := v.Sets()
	if err != nil {
		return nil, storeError(err)
	}
	out := wire.KuraSetsResult{Sets: make([]wire.Set, len(sets))}
	for i, s := range sets {
		out.Sets[i] = toWireSet(s)
	}
	return out, nil
}

func (k *Keeper) adminSetPut(c *call) (any, error) {
	var a wire.KuraSetPutArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	saved, err := v.PutSet(store.Set{ID: a.Set.ID, Name: a.Set.Name, Path: a.Set.Path})
	if err != nil {
		return nil, storeError(err)
	}
	k.note(v, c, "change", "", "set "+saved.Name+" saved")
	return toWireSet(saved), nil
}

func (k *Keeper) adminSetRemove(c *call) (any, error) {
	var a wire.IDArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	if err := v.RemoveSet(a.ID); err != nil {
		return nil, storeError(err)
	}
	k.note(v, c, "change", "", "set removed")
	return wire.Empty{}, nil
}

func (k *Keeper) adminImportEnv(c *call) (any, error) {
	var a wire.KuraImportEnvArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	pairs, err := store.ParseEnv(a.Text)
	if err != nil {
		return nil, storeError(err)
	}
	defer func() {
		for _, p := range pairs {
			clear(p.Value)
		}
	}()
	result, err := v.ImportEnv(a.Set, pairs, a.Overwrite)
	if err != nil {
		return nil, storeError(err)
	}
	k.note(v, c, "change", "", "variables imported")
	k.refresh(v)
	k.rebuildScrubber(v)
	return wire.KuraImportEnvResult{Added: result.Added, Updated: result.Updated, Skipped: result.Skipped, Names: result.Names}, nil
}

// adminExportRefs writes an env file of references to a set's variables,
// which holds no value and may be committed with the project.
func (k *Keeper) adminExportRefs(c *call) (any, error) {
	var a wire.KuraExportRefsArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	if err := store.CheckSetName(a.Set); err != nil {
		return nil, storeError(err)
	}
	items, err := v.Items(store.ItemFilter{Kind: store.KindVariable, Set: a.Set})
	if err != nil {
		return nil, storeError(err)
	}
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = item.Name
	}
	return wire.Text{Text: store.ExportRefs(a.Set, names)}, nil
}

func (k *Keeper) adminGrants(*call) (any, error) {
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	grants, err := v.Grants("")
	if err != nil {
		return nil, storeError(err)
	}
	out := wire.KuraGrantsResult{Grants: make([]wire.KuraGrant, len(grants))}
	for i, g := range grants {
		out.Grants[i] = toWireGrant(g)
	}
	return out, nil
}

func (k *Keeper) adminGrantRevoke(c *call) (any, error) {
	var a wire.IDArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	if err := v.RevokeGrant(a.ID); err != nil {
		return nil, storeError(err)
	}
	k.note(v, c, "change", "", "grant revoked")
	return wire.Empty{}, nil
}

func (k *Keeper) adminEvents(c *call) (any, error) {
	var a wire.EventsArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	return events(v, a)
}
