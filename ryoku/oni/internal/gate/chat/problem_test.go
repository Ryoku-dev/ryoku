package chat

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ryoku/oni/internal/gate/proto"
)

func TestWriteProblemUsesOpenAIStatusAndTypes(t *testing.T) {
	for _, tc := range []struct {
		problem    proto.Problem
		status     int
		kind, code string
		retryAfter string
	}{
		{proto.Problem{Code: proto.CodeInvalid, Message: "Bad."}, 400, "invalid_request_error", "invalid_request", ""},
		{proto.Problem{Code: proto.CodeAuth, Message: "No key."}, 401, "invalid_request_error", "invalid_api_key", ""},
		{proto.Problem{Code: proto.CodeNotFound, Message: "No route."}, 404, "invalid_request_error", "not_found", ""},
		{proto.Problem{Code: proto.CodeTooLarge, Message: "Too big."}, 413, "invalid_request_error", "request_too_large", ""},
		{proto.Problem{Code: proto.CodeRateLimit, Message: "Slow down.", RetryAfter: 12}, 429, "rate_limit_error", "rate_limit_exceeded", "12"},
		{proto.Problem{Code: proto.CodeLocked, Message: "Kura is locked."}, 503, "service_unavailable_error", "kura_locked", ""},
		{proto.Problem{Code: proto.CodeUpstream, Message: "The provider failed."}, 502, "server_error", "upstream", ""},
		{proto.Problem{Status: 504, Code: proto.CodeInvalid, Message: "Timed out."}, 504, "server_error", "invalid_request", ""},
	} {
		recorder := httptest.NewRecorder()
		testCodec().WriteProblem(recorder, tc.problem)
		var body errorBody
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if recorder.Code != tc.status || body.Error.Type != tc.kind || body.Error.Code != tc.code || body.Error.Message != tc.problem.Message || recorder.Header().Get("Retry-After") != tc.retryAfter {
			t.Errorf("%s: %d %s %v", tc.problem.Code, recorder.Code, recorder.Body.String(), recorder.Header())
		}
	}
}

func TestErrorTextFindsTheMessage(t *testing.T) {
	for body, want := range map[string]string{
		`{"error":{"message":"Incorrect API key provided","type":"invalid_request_error"}}`: "Incorrect API key provided",
		`{"error":"model not found"}`:       "model not found",
		`{"message":"upstream overloaded"}`: "upstream overloaded",
		`{"detail":"Not Found"}`:            "Not Found",
		"  Service Unavailable\n":           "Service Unavailable",
		`{"error":{"code":500}}`:            `{"error":{"code":500}}`,
	} {
		if got := testCodec().ErrorText([]byte(body)); got != want {
			t.Errorf("ErrorText(%s) = %q, want %q", body, got, want)
		}
	}
}

func TestWriteModelsListsInOpenAIShape(t *testing.T) {
	recorder := httptest.NewRecorder()
	testCodec().WriteModels(recorder, []proto.ModelInfo{{ID: "oni/auto"}, {ID: "openrouter/qwen", Owner: "openrouter", Created: 5}})
	var list struct {
		Object string     `json:"object"`
		Data   []modelOut `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &list); err != nil || recorder.Code != http.StatusOK {
		t.Fatal(err)
	}
	if list.Object != "list" || len(list.Data) != 2 || list.Data[0].Object != "model" || list.Data[0].OwnedBy != "oni" || list.Data[1].OwnedBy != "openrouter" || list.Data[1].Created != 5 {
		t.Fatalf("models = %s", recorder.Body.String())
	}
}
