package responses

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"ryoku/oni/internal/gate/proto"
)

// WriteProblem writes an error in the API's shape:
// {"error":{"message","type","param","code"}}.
func (Codec) WriteProblem(w http.ResponseWriter, p proto.Problem) {
	status := p.Status
	if status == 0 {
		status = statusOf(p.Code)
	}
	if p.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(p.RetryAfter))
	}
	writeJSON(w, status, map[string]any{"error": map[string]any{
		"message": p.Message,
		"type":    errorType(p.Code),
		"param":   nil,
		"code":    httpCode(p.Code),
	}})
}

// httpCode is the error code of an HTTP error, as the API names the same
// conditions.
func httpCode(code string) string {
	switch code {
	case proto.CodeRateLimit:
		return "rate_limit_exceeded"
	case proto.CodeAuth:
		return "invalid_api_key"
	case proto.CodeNotFound:
		return "model_not_found"
	case proto.CodeUpstream, proto.CodeInternal:
		return "server_error"
	}
	return code
}

func statusOf(code string) int {
	switch code {
	case proto.CodeInvalid:
		return http.StatusBadRequest
	case proto.CodeAuth:
		return http.StatusUnauthorized
	case proto.CodeNotFound:
		return http.StatusNotFound
	case proto.CodeTooLarge:
		return http.StatusRequestEntityTooLarge
	case proto.CodeRateLimit:
		return http.StatusTooManyRequests
	case proto.CodeUnavailable, proto.CodeLocked:
		return http.StatusServiceUnavailable
	case proto.CodeUpstream:
		return 502
	}
	return http.StatusInternalServerError
}

func errorType(code string) string {
	switch code {
	case proto.CodeInvalid, proto.CodeNotFound, proto.CodeTooLarge:
		return "invalid_request_error"
	case proto.CodeAuth:
		return "authentication_error"
	case proto.CodeRateLimit:
		return "rate_limit_error"
	}
	return "server_error"
}

// streamCode is the error code a response.failed event carries. Codex acts
// on these: it compacts on context_length_exceeded and waits on
// rate_limit_exceeded.
func streamCode(code string) string {
	switch code {
	case proto.CodeRateLimit:
		return "rate_limit_exceeded"
	case proto.CodeTooLarge:
		return "context_length_exceeded"
	case proto.CodeInvalid:
		return "invalid_prompt"
	}
	return "server_error"
}

// ErrorText pulls the human message out of a provider's error body.
func (Codec) ErrorText(body []byte) string {
	var shaped struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if json.Unmarshal(body, &shaped) == nil {
		var inner struct {
			Message string `json:"message"`
		}
		var plain string
		switch {
		case json.Unmarshal(shaped.Error, &inner) == nil && inner.Message != "":
			return inner.Message
		case json.Unmarshal(shaped.Error, &plain) == nil && plain != "":
			return plain
		case shaped.Message != "":
			return shaped.Message
		}
	}
	text := strings.TrimSpace(strings.ToValidUTF8(string(body), ""))
	if len(text) > 512 {
		text = text[:512]
		for !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
	}
	return text
}

// WriteCount answers a token count the way POST /v1/responses/input_tokens
// does.
func (Codec) WriteCount(w http.ResponseWriter, in *proto.Inbound, tokens int) {
	writeJSON(w, http.StatusOK, map[string]any{"object": "response.input_tokens", "input_tokens": tokens})
}

// WriteModels answers a model listing in OpenAI's list shape.
func (Codec) WriteModels(w http.ResponseWriter, models []proto.ModelInfo) {
	data := make([]any, 0, len(models))
	for _, m := range models {
		owner := m.Owner
		if owner == "" {
			owner = "oni"
		}
		data = append(data, map[string]any{"id": m.ID, "object": "model", "created": m.Created, "owned_by": owner})
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}
