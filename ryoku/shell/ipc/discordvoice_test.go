package main

import (
	"encoding/json"
	"testing"
)

func TestDiscordVoiceTopicPublishesAndClears(t *testing.T) {
	d := &daemon{}
	d.startDiscordVoice()

	topic := d.topic("discordvoice")
	call := d.connCallHandler("discordvoice.publish")
	if topic == nil || call == nil {
		t.Fatal("discordvoice topic or publish call missing")
	}

	pubA := &busConn{done: make(chan struct{})}
	pubB := &busConn{done: make(chan struct{})}

	raw := json.RawMessage(`{"inVoice":true,"channel":{"id":"c1","name":"Squad"},"users":[{"id":"u1","nick":"Alex","speaking":true}],"mute":true,"deaf":false}`)
	if _, err := call(pubA, raw); err != nil {
		t.Fatalf("publish active call: %v", err)
	}
	var got discordVoiceFrame
	if err := json.Unmarshal(topic.last, &got); err != nil {
		t.Fatalf("unmarshal active frame: %v", err)
	}
	if !got.InVoice || got.Channel == nil || got.Channel.Name != "Squad" || len(got.Users) != 1 || !got.Mute {
		t.Fatalf("unexpected active frame: %+v", got)
	}

	// Non-owner disconnect must not clear the live snapshot.
	d.runBusCloseHooks(pubB)
	var stillLive discordVoiceFrame
	if err := json.Unmarshal(topic.last, &stillLive); err != nil {
		t.Fatalf("unmarshal after non-owner close: %v", err)
	}
	if !stillLive.InVoice {
		t.Fatalf("non-owner disconnect cleared active call: %+v", stillLive)
	}

	// Owner disconnect clears the snapshot.
	close(pubA.done)
	d.runBusCloseHooks(pubA)
	var clearedOnExit discordVoiceFrame
	if err := json.Unmarshal(topic.last, &clearedOnExit); err != nil {
		t.Fatalf("unmarshal cleared-on-exit frame: %v", err)
	}
	if clearedOnExit.InVoice || clearedOnExit.Channel != nil || len(clearedOnExit.Users) != 0 {
		t.Fatalf("expected cleared frame on owner exit, got %+v", clearedOnExit)
	}

	// Late publish from a closed connection must not resurrect the snapshot.
	if _, err := call(pubA, raw); err != nil {
		t.Fatalf("publish from closed conn: %v", err)
	}
	var stillCleared discordVoiceFrame
	if err := json.Unmarshal(topic.last, &stillCleared); err != nil {
		t.Fatalf("unmarshal after late publish: %v", err)
	}
	if stillCleared.InVoice {
		t.Fatalf("late publish from closed conn resurrected call: %+v", stillCleared)
	}

	// Explicit end clears snapshot even while owner stays connected.
	if _, err := call(pubB, raw); err != nil {
		t.Fatalf("publish active call from pubB: %v", err)
	}
	if _, err := call(pubB, json.RawMessage(`{"inVoice":false,"channel":{"id":"c1"},"users":[{"id":"u1"}]}`)); err != nil {
		t.Fatalf("publish ended call: %v", err)
	}
	var cleared discordVoiceFrame
	if err := json.Unmarshal(topic.last, &cleared); err != nil {
		t.Fatalf("unmarshal cleared frame: %v", err)
	}
	if cleared.InVoice || cleared.Channel != nil || len(cleared.Users) != 0 {
		t.Fatalf("expected cleared frame, got %+v", cleared)
	}
}
