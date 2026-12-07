package gate

// restBadKey is the reason the router rests a provider whose key was
// refused.
const restBadKey = "bad key"

// KuraChanged ends every rest of a provider whose key was refused, and
// forgets those providers' balances so they are read again: the keeper's
// state changed, so the key may have been replaced, and the Gate cannot see
// a key itself. Rests for any other reason stay.
func (g *Gate) KuraChanged() {
	providers, err := g.ledger.EndRests(restBadKey)
	if err != nil {
		return
	}
	for _, id := range providers {
		_ = g.ledger.ClearCredits(id)
	}
}
