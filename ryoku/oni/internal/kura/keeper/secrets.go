package keeper

import (
	"context"
	"slices"
	"strings"

	"ryoku/oni/internal/kura/connect"
	"ryoku/oni/internal/kura/store"
)

// splitRef reads a key or variable reference the way the store does: NAME,
// set/NAME or oni://set/<set>/NAME.
func splitRef(ref string) (set, name string) {
	ref = strings.TrimPrefix(ref, "oni://set/")
	if i := strings.LastIndexByte(ref, '/'); i >= 0 {
		return ref[:i], ref[i+1:]
	}
	return "", ref
}

// findItem finds the listing of the item ref names among kinds, without
// touching its value: a key or variable by reference, a login by label.
func findItem(v *store.Vault, ref string, kinds ...store.Kind) (store.Item, error) {
	items, err := v.Items(store.ItemFilter{})
	if err != nil {
		return store.Item{}, err
	}
	set, name := splitRef(ref)
	for _, item := range items {
		if !slices.Contains(kinds, item.Kind) {
			continue
		}
		if item.Kind == store.KindLogin {
			if item.Name == ref {
				return item, nil
			}
			continue
		}
		if item.Name == name && item.Set == set {
			return item, nil
		}
	}
	return store.Item{}, store.ErrNotFound
}

// secretOf fetches the value of a key or variable once its use is decided.
// The caller wipes it.
func secretOf(v *store.Vault, item store.Item) ([]byte, error) {
	ref := item.Name
	if item.Set != "" {
		ref = item.Set + "/" + item.Name
	}
	secret, err := v.Secret(ref)
	if err != nil {
		return nil, err
	}
	if secret.Item.ID != item.ID {
		secret.Wipe()
		return nil, store.ErrNotFound
	}
	return secret.Value, nil
}

// bound is ctx that also ends, with the locked code, when Kura locks.
func bound(ctx, gen context.Context) (context.Context, func()) {
	c, cancel := context.WithCancelCause(ctx)
	stop := context.AfterFunc(gen, func() { cancel(context.Cause(gen)) })
	return c, func() {
		stop()
		cancel(nil)
	}
}

// textScrubber is one scrubber over every value a use involves, for the
// sentences that leave the keeper: error texts and the link.scrub answer.
// Text needs no quiet release, so none is set.
func textScrubber(secrets []connect.Secret) func(string) string {
	return connect.NewScrubber(secrets, connect.ScrubOptions{}).Text
}
