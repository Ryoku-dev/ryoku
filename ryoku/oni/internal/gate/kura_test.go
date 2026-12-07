package gate

import (
	"context"
	"net/http"
	"testing"

	"ryoku/oni/internal/gate/ledger"
)

func (e *env) available(id string) bool {
	e.t.Helper()
	for _, m := range e.g.router.Models(context.Background(), false) {
		if m.ID == id {
			return m.Available
		}
	}
	e.t.Fatalf("no model %s", id)
	return false
}

// TestKuraChangedEndsOnlyBadKeyRests: once Kura reports a change, a
// provider resting for a refused key may answer again and has its balance
// read anew, while one resting for a rate limit keeps resting.
func TestKuraChangedEndsOnlyBadKeyRests(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("generic", false, nil)
	header := map[string]string{"Authorization": "Bearer " + token}
	e.up.refuseNext(http.StatusUnauthorized)
	readBody(t, e.post(pathChat, header, requestBody("chat", "up-keyed/k1", false, false)))
	e.up.refuseNext(http.StatusTooManyRequests)
	readBody(t, e.post(pathChat, header, requestBody("chat", "up-resp/r1", false, false)))
	if e.available("up-keyed/k1") || e.available("up-resp/r1") {
		t.Fatal("the refused providers are not resting")
	}
	if err := e.g.ledger.PutCredits("up-keyed", ledger.Credits{Used: 3, Currency: "USD"}); err != nil {
		t.Fatal(err)
	}
	if err := e.g.ledger.PutCredits("up-resp", ledger.Credits{Used: 1, Currency: "USD"}); err != nil {
		t.Fatal(err)
	}

	e.g.KuraChanged()
	if !e.available("up-keyed/k1") {
		t.Fatal("a provider resting for a bad key is still out")
	}
	if e.available("up-resp/r1") {
		t.Fatal("a rate limit rest ended with Kura's change")
	}
	if c, _ := e.g.ledger.Credits("up-keyed"); c != nil {
		t.Fatalf("the replaced key's balance is kept: %+v", c)
	}
	if c, _ := e.g.ledger.Credits("up-resp"); c == nil {
		t.Fatal("another provider's balance was forgotten")
	}
	resp := e.post(pathChat, header, requestBody("chat", "up-keyed/k1", false, false))
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("the provider with the fixed key answered %d: %s", resp.StatusCode, body)
	}
}
