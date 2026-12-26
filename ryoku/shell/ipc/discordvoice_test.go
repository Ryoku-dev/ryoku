package main

import (
	"encoding/json"
	"testing"
)

func TestDiscordVoiceTopicPublishesAndClears(t *testing.T) {
	d := &daemon{}
	d.startDiscordVoice()

	topic := d.topic("discordvoice")
	call := d.callHandler("discordvoice.publish")
	if topic == nil || call == nil {
		t.Fatal("discordvoice topic or publish call missing")
	}

	raw := json.RawMessage(`{"inVoice":true,"channel":{"id":"c1","name":"Squad"},"users":[{"id":"u1","nick":"Alex","speaking":true}],"mute":true,"deaf":false}`)
	if _, err := call(raw); err != nil {
		t.Fatalf("publish active call: %v", err)
	}
	var got discordVoiceFrame
	if err := json.Unmarshal(topic.last, &got); err != nil {
		t.Fatalf("unmarshal active frame: %v", err)
	}
	if !got.InVoice || got.Channel == nil || got.Channel.Name != "Squad" || len(got.Users) != 1 || !got.Mute {
		t.Fatalf("unexpected active frame: %+v", got)
	}

	if _, err := call(json.RawMessage(`{"inVoice":false,"channel":{"id":"c1"},"users":[{"id":"u1"}]}`)); err != nil {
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
