package keeper

import (
	"ryoku/oni/internal/kura/connect"
	"ryoku/oni/internal/kura/store"
)

// rebuildScrubber makes the one scrubber over every value Kura holds,
// used for the request log's text, and puts its forms in a locked block
// when the store can give one. The scrubber it replaces is wiped and its
// block released once no text is being scrubbed with it. It runs at each
// unlock and after each change to a value.
func (k *Keeper) rebuildScrubber(v *store.Vault) {
	secrets, wipe := allSecrets(v)
	s := connect.NewScrubber(secrets, connect.ScrubOptions{})
	wipe()
	var block *store.LockedMemory
	if size := s.Size(); size > 0 {
		m, err := store.NewLockedMemory(size)
		if err != nil {
			k.logf("The scrubber's copies of values stay in ordinary memory: %v", err)
		} else {
			// forms already moved live in the block even if a later one
			// does not fit, so the block is kept and closed with them
			if err := s.MoveTo(m.Alloc); err != nil {
				k.logf("Some of the scrubber's copies of values stay in ordinary memory: %v", err)
			}
			block = m
		}
	}
	k.scrubMu.Lock()
	defer k.scrubMu.Unlock()
	k.wipeScrubberLocked()
	k.allValues, k.allBlock = s, block
}

// wipeScrubber zeroes the scrubber's forms and releases their block, as
// Kura locks.
func (k *Keeper) wipeScrubber() {
	k.scrubMu.Lock()
	defer k.scrubMu.Unlock()
	k.wipeScrubberLocked()
}

func (k *Keeper) wipeScrubberLocked() {
	if k.allValues != nil {
		k.allValues.Wipe()
	}
	if k.allBlock != nil {
		k.allBlock.Close()
	}
	k.allValues, k.allBlock = nil, nil
}

// scrubAll replaces every value in text with its item's name.
func (k *Keeper) scrubAll(text string) string {
	k.scrubMu.RLock()
	defer k.scrubMu.RUnlock()
	if k.allValues == nil {
		return text
	}
	return k.allValues.Text(text)
}

// allSecrets fetches every value Kura holds, a login by its password. The
// returned wipe zeroes the copies.
func allSecrets(v *store.Vault) ([]connect.Secret, func()) {
	var secrets []connect.Secret
	wipe := func() {
		for _, s := range secrets {
			clear(s.Value)
		}
	}
	items, err := v.Items(store.ItemFilter{})
	if err != nil {
		return nil, wipe
	}
	for _, item := range items {
		if item.Kind == store.KindLogin {
			login, err := v.Login(item.Name)
			if err != nil {
				continue
			}
			clear(login.Seed)
			secrets = append(secrets, connect.Secret{Name: item.Name, Value: login.Password})
			continue
		}
		value, err := secretOf(v, item)
		if err != nil {
			continue
		}
		secrets = append(secrets, connect.Secret{Name: item.Name, Value: value})
	}
	return secrets, wipe
}
