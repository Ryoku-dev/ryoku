package route

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Classifier asks an OpenAI-compatible Chat Completions endpoint to
// classify the last message, for a person who has only a small chat model.
// It is experimental: a chat model judging itself is weaker and slower
// than a decision model, and its stated confidence is the model's own
// word. The answer is held to a JSON schema, which servers that honour
// response_format (OpenAI, llama-server, vLLM) enforce.
type Classifier struct {
	DeciderEndpoint
}

// classifierPrompt is the system message: what to judge and how to answer.
const classifierPrompt = `You route requests to a model of the right class. Read the person's message and answer only with JSON: {"tier": "light" | "standard" | "strong", "sure": a number from 0 to 1}.
light: greetings, short facts, titles, one-line rewrites, small everyday questions.
standard: code and configuration work, multi-step explanations, routine tool use.
strong: debugging, design, planning, comparing options, proofs, long documents.`

// classifierSchema is the shape the answer must take.
var classifierSchema = json.RawMessage(`{"type":"json_schema","json_schema":{"name":"route","strict":true,"schema":{"type":"object","properties":{"tier":{"type":"string","enum":["light","standard","strong"]},"sure":{"type":"number","minimum":0,"maximum":1}},"required":["tier","sure"],"additionalProperties":false}}}`)

func (c Classifier) Decide(ctx context.Context, f Features) (Need, error) {
	body := map[string]any{
		"model": c.Model,
		"messages": []map[string]string{
			{"role": "system", "content": classifierPrompt},
			{"role": "user", "content": f.Text},
		},
		"max_tokens":      24,
		"temperature":     0,
		"stream":          false,
		"response_format": classifierSchema,
	}
	var answer struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := c.post(ctx, "/chat/completions", body, &answer); err != nil {
		return Need{}, err
	}
	if len(answer.Choices) == 0 {
		return Need{}, errors.New("the classifier gave no answer")
	}
	var verdict struct {
		Tier string   `json:"tier"`
		Sure *float64 `json:"sure"`
	}
	content := strings.TrimSpace(answer.Choices[0].Message.Content)
	if err := json.Unmarshal([]byte(content), &verdict); err != nil {
		return Need{}, errors.New("the classifier did not answer in JSON")
	}
	if !slices.Contains([]string{Light, Standard, Strong}, verdict.Tier) || verdict.Sure == nil || *verdict.Sure < 0 || *verdict.Sure > 1 {
		return Need{}, errors.New("the classifier's answer does not match the schema")
	}
	return Need{Tier: verdict.Tier, Conf: *verdict.Sure, Reason: fmt.Sprintf("classified %s", verdict.Tier)}, nil
}
