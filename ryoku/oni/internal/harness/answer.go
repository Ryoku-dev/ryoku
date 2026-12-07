package harness

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// Only a run's final assistant message is an answer, never tool output or
// progress events.

var (
	errInvalidAnswer = errors.New("the harness returned an invalid response")
	errNoAnswer      = errors.New("the harness returned no answer")
	errFailedAnswer  = errors.New("the harness could not complete the request; check its permissions and configuration")
)

// answerClaude reads Claude Code's --output-format json result.
func answerClaude(out []byte) (string, error) {
	var result struct {
		Type    string            `json:"type"`
		Result  string            `json:"result"`
		IsError bool              `json:"is_error"`
		Denials []json.RawMessage `json:"permission_denials"`
	}
	if json.Unmarshal(out, &result) != nil || result.Type != "result" {
		return "", errInvalidAnswer
	}
	if result.IsError {
		return "", errFailedAnswer
	}
	if len(result.Denials) != 0 {
		return "", errors.New("the harness asked for a permission Oni cannot show; run this request in the harness to approve it")
	}
	if text := strings.TrimSpace(result.Result); text != "" {
		return text, nil
	}
	return "", errNoAnswer
}

// eachEvent calls fn for every JSON line of out.
func eachEvent(out []byte, fn func(line []byte) error) error {
	scanner := bufio.NewScanner(bytes.NewReader(out))
	scanner.Buffer(make([]byte, 4096), OutputLimit)
	for scanner.Scan() {
		if len(bytes.TrimSpace(scanner.Bytes())) == 0 {
			continue
		}
		if err := fn(scanner.Bytes()); err != nil {
			return err
		}
	}
	if scanner.Err() != nil {
		return errInvalidAnswer
	}
	return nil
}

func failedEvent(kind string) bool { return kind == "turn.failed" || kind == "error" }

// answerCodex reads codex exec --json: the last completed agent message.
func answerCodex(out []byte) (string, error) {
	var answer string
	err := eachEvent(out, func(line []byte) error {
		var event struct {
			Type string `json:"type"`
			Item struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"item"`
		}
		if json.Unmarshal(line, &event) != nil {
			return errInvalidAnswer
		}
		if failedEvent(event.Type) {
			return errFailedAnswer
		}
		if event.Type == "item.completed" && event.Item.Type == "agent_message" {
			answer = event.Item.Text
		}
		return nil
	})
	return finalAnswer(answer, err)
}

// answerAgentStream reads the --mode json stream omp and pi print: the text
// of the last assistant message_end.
func answerAgentStream(out []byte) (string, error) {
	var answer string
	err := eachEvent(out, func(line []byte) error {
		var event struct {
			Type    string          `json:"type"`
			Message json.RawMessage `json:"message"`
		}
		if json.Unmarshal(line, &event) != nil {
			return errInvalidAnswer
		}
		if failedEvent(event.Type) {
			return errFailedAnswer
		}
		if event.Type != "message_end" {
			return nil
		}
		var message struct {
			Role       string          `json:"role"`
			StopReason string          `json:"stopReason"`
			Content    json.RawMessage `json:"content"`
		}
		if json.Unmarshal(event.Message, &message) != nil {
			return errInvalidAnswer
		}
		if message.Role != "assistant" {
			return nil
		}
		if message.StopReason == "error" || message.StopReason == "aborted" {
			return errFailedAnswer
		}
		var content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(message.Content, &content) != nil {
			return errInvalidAnswer
		}
		var parts []string
		for _, part := range content {
			if part.Type == "text" {
				parts = append(parts, part.Text)
			}
		}
		if len(parts) > 0 {
			answer = strings.Join(parts, "\n")
		}
		return nil
	})
	return finalAnswer(answer, err)
}

// answerRaw is a generic harness's whole standard output.
func answerRaw(out []byte) (string, error) { return finalAnswer(string(out), nil) }

func finalAnswer(answer string, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if answer = strings.TrimSpace(answer); answer == "" {
		return "", errNoAnswer
	}
	return answer, nil
}
