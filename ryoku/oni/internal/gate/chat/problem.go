package chat

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"ryoku/oni/internal/gate/proto"
)

// errorBody is OpenAI's error object: {"error":{"message","type","param","code"}}.
type errorBody struct {
	Error errorOut `json:"error"`
}

type errorOut struct {
	Message string  `json:"message"`
	Type    string  `json:"type"`
	Param   *string `json:"param"`
	Code    string  `json:"code"`
}

// problemShape maps a Problem to the status, type and code OpenAI uses for
// the same failure, so a client's SDK raises its usual error class.
func problemShape(p proto.Problem) (int, errorOut) {
	status, kind, code := p.Status, "invalid_request_error", p.Code
	defaultStatus := http.StatusBadRequest
	switch p.Code {
	case proto.CodeAuth:
		defaultStatus, code = http.StatusUnauthorized, "invalid_api_key"
	case proto.CodeNotFound:
		defaultStatus = http.StatusNotFound
	case proto.CodeTooLarge:
		defaultStatus = http.StatusRequestEntityTooLarge
	case proto.CodeRateLimit:
		defaultStatus, kind, code = http.StatusTooManyRequests, "rate_limit_error", "rate_limit_exceeded"
	case proto.CodeUnavailable, proto.CodeLocked:
		defaultStatus, kind = http.StatusServiceUnavailable, "service_unavailable_error"
	case proto.CodeUpstream:
		defaultStatus, kind = 502, "server_error"
	case proto.CodeInternal:
		defaultStatus, kind = http.StatusInternalServerError, "server_error"
	}
	if status == 0 {
		status = defaultStatus
	}
	if status >= 500 && kind == "invalid_request_error" {
		kind = "server_error"
	}
	return status, errorOut{Message: p.Message, Type: kind, Code: code}
}

// WriteProblem writes a whole error response.
func (c *Codec) WriteProblem(w http.ResponseWriter, p proto.Problem) {
	status, body := problemShape(p)
	if p.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(p.RetryAfter))
	}
	writeJSON(w, status, errorBody{Error: body})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(marshal(value))
}

// ErrorText pulls the human message out of a provider's error body:
// OpenAI's error object, the bare string or message some servers send, or
// the start of the body as it is.
func (c *Codec) ErrorText(body []byte) string {
	var shaped struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Detail  json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(body, &shaped) == nil {
		var inner struct {
			Message string `json:"message"`
		}
		var text string
		switch {
		case json.Unmarshal(shaped.Error, &inner) == nil && inner.Message != "":
			return inner.Message
		case json.Unmarshal(shaped.Error, &text) == nil && text != "":
			return text
		case shaped.Message != "":
			return shaped.Message
		case json.Unmarshal(shaped.Detail, &text) == nil && text != "":
			return text
		}
	}
	text := strings.TrimSpace(string(body))
	const limit = 512
	if len(text) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut]
	}
	return text
}

// WriteCount answers a request to count input tokens. Chat Completions has no
// such route, so Decode never asks for it; the answer is the plain count.
func (c *Codec) WriteCount(w http.ResponseWriter, _ *proto.Inbound, tokens int) {
	writeJSON(w, http.StatusOK, map[string]int{"input_tokens": tokens})
}

type modelOut struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

// WriteModels answers GET /v1/models in OpenAI's list shape.
func (c *Codec) WriteModels(w http.ResponseWriter, models []proto.ModelInfo) {
	list := make([]modelOut, 0, len(models))
	for _, model := range models {
		list = append(list, modelOut{ID: model.ID, Object: "model", Created: model.Created, OwnedBy: firstNonEmpty(model.Owner, "oni")})
	}
	writeJSON(w, http.StatusOK, struct {
		Object string     `json:"object"`
		Data   []modelOut `json:"data"`
	}{Object: "list", Data: list})
}
