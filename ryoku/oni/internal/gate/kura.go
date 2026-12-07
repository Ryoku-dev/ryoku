package gate

// restBadKey is the reason the router rests a provider whose key was
// refused.
const restBadKey = "bad key"

// KuraChanged ends every rest of a provider whose key was refused: the
// keeper's state changed, so the key may have been replaced, and the Gate
// cannot see a key itself. Rests for any other reason stay.
func (g *Gate) KuraChanged() {
	_, _ = g.ledger.EndRests(restBadKey)
}
