package chats

import (
	"testing"

	"ryoku/oni/wire"
)

// a new chat says nothing can answer only when that is so: Oni off, or on with no harness able to hold a chat
func TestANewChatSaysWhyNothingCanAnswer(t *testing.T) {
	ready1 := wire.Harness{AcpReady: true}
	waiting := wire.Harness{AcpReady: false, AcpNote: "Install claude-agent-acp"}
	cases := []struct {
		name        string
		known, live bool
		harnesses   []wire.Harness
		want        blocker
	}{
		{"no onid to ask at all blocks nothing", false, false, nil, ready},
		{"Oni off", true, false, []wire.Harness{ready1}, oniOff},
		{"Oni off with no harness reads as off, not as missing harnesses", true, false, nil, oniOff},
		{"a ready harness answers", true, true, []wire.Harness{waiting, ready1}, ready},
		{"no harness at all", true, true, nil, noHarness},
		{"only harnesses that cannot hold a chat", true, true, []wire.Harness{waiting}, noHarness},
	}
	for _, c := range cases {
		if got := whatBlocks(c.known, c.live, c.harnesses); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
