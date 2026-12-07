package llm

import (
	"encoding/json"
	"testing"
)

func TestEstimateTextRoundsUpPerFourBytes(t *testing.T) {
	for text, want := range map[string]int{"": 0, "a": 1, "abcd": 1, "abcde": 2, "鬼": 1, "鬼鬼": 2} {
		if got := EstimateText(text); got != want {
			t.Errorf("EstimateText(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestEstimateMessageCountsEveryPart(t *testing.T) {
	m := Message{
		Role:       RoleAssistant,
		Content:    "12345678",
		ToolCalls:  []ToolCall{{ID: "call", Name: "read", Arguments: `{"p":1}`}},
		Thinking:   []Thinking{{Text: "hmm", Signature: "sig1", Redacted: []byte("12345")}},
		Images:     []Image{{Mime: "image/png"}, {Mime: "image/png"}},
		ToolCallID: "c",
		Name:       "n",
	}
	// framing 16, content 2, id 1, name 1, call 1+1+2, thinking 1+1+2, images 2048
	if got, want := EstimateMessage(m), 16+2+1+1+4+4+2*ImageTokens; got != want {
		t.Fatalf("EstimateMessage = %d, want %d", got, want)
	}
}

func TestEstimateRequestAddsToolsAndAMargin(t *testing.T) {
	req := Request{
		Messages: []Message{{Role: RoleUser, Content: "abcd"}},
		Tools: []Tool{
			{Name: "read", Description: "abcdefgh", Parameters: json.RawMessage(`{"type":"object"}`)},
			{Kind: ToolCustom, Name: "patch", Format: json.RawMessage(`{"type":"grammar"}`)},
		},
	}
	messages := 16 + 1
	tools := (16 + 1 + 2 + 5) + (16 + 2 + 0 + 0 + 5)
	sum := messages + tools
	if got, want := EstimateRequest(req), sum+sum/10; got != want {
		t.Fatalf("EstimateRequest = %d, want %d", got, want)
	}
	if got, want := EstimateMessages(req.Messages), messages+messages/10; got != want {
		t.Fatalf("EstimateMessages = %d, want %d", got, want)
	}
}
