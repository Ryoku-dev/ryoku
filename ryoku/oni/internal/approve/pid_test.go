package approve

import (
	"context"
	"testing"

	"ryoku/oni/wire"
)

func TestRequesterPidNamesTheWaitingRequester(t *testing.T) {
	sc := newScreen()
	b, _ := newBroker(t, sc, nil)
	r := toolRequest("k", "s")
	r.Requester.Pid = 4242
	ch := ask(b, context.Background(), r)
	a := sc.next(t)
	if pid, ok := b.RequesterPid(a.ID); !ok || pid != 4242 {
		t.Fatalf("pid %d, ok %v", pid, ok)
	}
	if _, ok := b.RequesterPid("0123456789abcdef0123456789abcdef"); ok {
		t.Fatal("an unknown approval has a requester")
	}
	if err := b.Answer(a.ID, wire.VerdictOnce); err != nil {
		t.Fatal(err)
	}
	wait(t, ch)
	if _, ok := b.RequesterPid(a.ID); ok {
		t.Fatal("a finished approval still has a requester")
	}
}
