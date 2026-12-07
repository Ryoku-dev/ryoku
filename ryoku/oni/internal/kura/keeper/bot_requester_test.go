package keeper

import (
	"testing"

	"ryoku/oni/wire"
)

// A grant made for a bot's run names the bot, whatever harness it runs on,
// so it carries over to the bot's next run and to no other bot.
func TestGrantsNameTheBot(t *testing.T) {
	run := wire.Requester{Session: "s1", Harness: "omp", Bot: "morning"}
	if got := grantRequester(run); got != "bot:morning" {
		t.Fatalf("grant requester = %q", got)
	}
	if got := grantRequester(wire.Requester{Session: "s2", Harness: "omp"}); got != "omp" {
		t.Fatalf("a harness's grant requester = %q", got)
	}
	if got := requesterLabel(run); got != "bot morning" {
		t.Fatalf("label = %q", got)
	}
}
