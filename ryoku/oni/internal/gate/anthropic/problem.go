package anthropic

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/internal/gate/proto"
)

// errorBody is the API's error shape, whole or as an in-stream event.
type errorBody struct {
	Type      string      `json:"type"`
	Error     errorDetail `json:"error"`
	RequestID string      `json:"request_id,omitempty"`
}

type errorDetail struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// errorType is the API's error type for a problem code, and the status the
// API answers with for it.
func errorType(code string) (string, int) {
	switch code {
	case proto.CodeInvalid:
		return "invalid_request_error", http.StatusBadRequest
	case proto.CodeAuth:
		return "authentication_error", http.StatusUnauthorized
	case proto.CodeNotFound:
		return "not_found_error", http.StatusNotFound
	case proto.CodeTooLarge:
		return "request_too_large", http.StatusRequestEntityTooLarge
	case proto.CodeRateLimit:
		return "rate_limit_error", http.StatusTooManyRequests
	case proto.CodeLocked:
		return "permission_error", http.StatusForbidden
	case proto.CodeUnavailable:
		return "overloaded_error", 529
	case proto.CodeUpstream:
		return "api_error", 502
	}
	return "api_error", http.StatusInternalServerError
}

// problemFor reads a provider's error type and status as a problem.
func problemFor(typ string, status int, message string) *proto.Problem {
	p := &proto.Problem{Status: status, Message: message}
	switch typ {
	case "invalid_request_error":
		p.Code = proto.CodeInvalid
	case "authentication_error", "permission_error", "billing_error":
		p.Code = proto.CodeAuth
	case "not_found_error":
		p.Code = proto.CodeNotFound
	case "request_too_large":
		p.Code = proto.CodeTooLarge
	case "rate_limit_error":
		p.Code = proto.CodeRateLimit
	case "overloaded_error", "timeout_error":
		p.Code = proto.CodeUnavailable
	default:
		p.Code = proto.CodeUpstream
	}
	if p.Status == 0 {
		_, p.Status = errorType(p.Code)
	}
	if p.Message == "" {
		p.Message = "The provider failed without saying why."
	}
	return p
}

// WriteProblem answers with the API's error shape.
func (Codec) WriteProblem(w http.ResponseWriter, p proto.Problem) {
	writeProblem(w, p, newID("req_"))
}

func writeProblem(w http.ResponseWriter, p proto.Problem, requestID string) {
	typ, status := errorType(p.Code)
	if p.Status != 0 {
		status = p.Status
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	if p.RetryAfter > 0 {
		h.Set("Retry-After", strconv.Itoa(p.RetryAfter))
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(errorBody{Type: "error", Error: errorDetail{Type: typ, Message: p.Message}, RequestID: requestID})
}

// WriteCount answers count_tokens.
func (Codec) WriteCount(w http.ResponseWriter, in *proto.Inbound, tokens int) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		InputTokens int `json:"input_tokens"`
	}{tokens})
}

type modelEntry struct {
	Type           string `json:"type"`
	ID             string `json:"id"`
	DisplayName    string `json:"display_name"`
	CreatedAt      string `json:"created_at"`
	MaxInputTokens *int   `json:"max_input_tokens"`
}

// WriteModels answers a model listing in the API's list shape, whole, so
// has_more is false.
func (Codec) WriteModels(w http.ResponseWriter, models []proto.ModelInfo) {
	list := struct {
		Data    []modelEntry `json:"data"`
		HasMore bool         `json:"has_more"`
		FirstID *string      `json:"first_id"`
		LastID  *string      `json:"last_id"`
	}{Data: make([]modelEntry, 0, len(models))}
	for _, m := range models {
		e := modelEntry{Type: "model", ID: m.ID, DisplayName: m.Name, CreatedAt: time.Unix(m.Created, 0).UTC().Format(time.RFC3339)}
		if e.DisplayName == "" {
			e.DisplayName = m.ID
		}
		if m.Context > 0 {
			e.MaxInputTokens = new(m.Context)
		}
		list.Data = append(list.Data, e)
	}
	if n := len(list.Data); n > 0 {
		list.FirstID, list.LastID = &list.Data[0].ID, &list.Data[n-1].ID
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
}

// maxErrorText bounds the message pulled from a body that is not the API's
// error shape.
const maxErrorText = 500

// ErrorText pulls the message out of a provider's error body.
func (Codec) ErrorText(body []byte) string {
	_, msg := errorFields(body)
	return msg
}

// errorFields reads the error type and message of an error body; a body in
// no known shape gives its own trimmed text.
func errorFields(body []byte) (string, string) {
	var e struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if json.Unmarshal(body, &e) == nil {
		var d errorDetail
		if json.Unmarshal(e.Error, &d) == nil && d.Message != "" {
			return d.Type, d.Message
		}
		var s string
		if json.Unmarshal(e.Error, &s) == nil && s != "" {
			return "", s
		}
		if e.Message != "" {
			return "", e.Message
		}
	}
	text := strings.TrimSpace(string(body))
	if len(text) > maxErrorText {
		text = strings.ToValidUTF8(text[:maxErrorText], "")
	}
	return "", text
}
