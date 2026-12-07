package gate

import (
	"net/http"
	"strings"
)

// Codex pass-through: how OpenAI's Codex CLI (0.160.0, codex-rs at tag
// rust-v0.160.0) sends a request made with its own sign-in to a base URL
// the person chose, and what it needs back. Read in codex-rs:
// model-provider-info/src/lib.rs, model-provider/src/{auth,provider,
// bearer_auth_provider,models_endpoint}.rs, codex-api/src/endpoint/
// responses.rs, codex-api/src/requests/headers.rs, codex-api/src/sse/
// responses.rs, core/src/client.rs, core/src/responses_metadata.rs,
// login/src/auth/default_client.rs; and confirmed against the real 0.160.0
// binary with a made-up ChatGPT sign-in and a scripted host on loopback.
//
// Wiring. A provider in ~/.codex (config.toml, or a profile file such as
// oni.config.toml selected with --profile) with
//
//	model_provider = "oni"
//	[model_providers.oni]
//	name = "Oni"
//	base_url = "http://127.0.0.1:<port>/s/<oni token>/v1"
//	wire_api = "responses"
//	requires_openai_auth = true
//
// makes Codex attach the sign-in from its auth.json (ChatGPT tokens or an
// OpenAI API key) to requests for that base URL; without
// requires_openai_auth it sends no credential at all. The name must not be
// "OpenAI": only the built-in provider of that name gets zstd-compressed
// bodies, the Codex backend's routing headers, workspace routing and
// remote compaction. supports_websockets stays false (the default), so
// every turn is one HTTP POST. The built-in "openai" provider cannot be
// redefined, so the Gate is always a provider of its own.
//
// Request. POST {base_url}/responses, so /s/<token>/v1/responses at the
// Gate, with a plain JSON body: model, instructions, input, tools
// (function, custom, namespace, tool_search, web_search), tool_choice,
// parallel_tool_calls, reasoning, store false, stream true,
// include ["reasoning.encrypted_content"], prompt_cache_key, text and
// client_metadata. Headers seen from 0.160.0:
//
//	Authorization: Bearer <ChatGPT access token, or the API key>
//	ChatGPT-Account-ID: <workspace account id>   (ChatGPT sign-ins only)
//	X-OpenAI-Fedramp: true                        (FedRAMP accounts only)
//	Accept: text/event-stream, Content-Type: application/json
//	originator: codex_exec | codex_cli_rs, User-Agent: codex_exec/0.160.0 ...
//	session-id, thread-id, x-client-request-id
//	x-codex-beta-features, x-codex-window-id, x-codex-turn-metadata
//	x-codex-turn-state (echoed from the previous answer within a turn)
//	x-codex-parent-thread-id, x-openai-subagent, x-openai-memgen-request,
//	x-oai-attestation (when it applies)
//
// With the experimental use_agent_identity feature the Authorization value
// is "AgentAssertion ..." instead of a bearer; ChatGPT-Account-ID still
// comes with it. Codex's own default for a ChatGPT sign-in is
// https://chatgpt.com/backend-api/codex/responses, and for an API key
// https://api.openai.com/v1/responses, which is where the Gate sends each.
// Codex also asks GET {base_url}/models?client_version=0.160.0 with the
// same sign-in; for a client with pass-through on and a ChatGPT sign-in the
// Gate relays it to {chatgpt host}/models (modelspass.go), otherwise it
// answers with its own list, which Codex does not read as a catalogue, so
// it keeps its bundled model list. Everything
// else a ChatGPT sign-in fetches (plugins, accounts, analytics) goes to
// chatgpt_base_url, https://chatgpt.com/backend-api/ by default, never to
// the Gate.
//
// Answer. Server-sent events, each a "data:" JSON object whose type Codex
// acts on: response.created, response.output_item.added,
// response.output_text.delta, response.reasoning_summary_text.delta,
// response.function_call_arguments.delta, response.output_item.done,
// response.completed or response.incomplete (with usage: input_tokens,
// input_tokens_details.cached_tokens, output_tokens,
// output_tokens_details.reasoning_tokens), response.failed, error. It
// reads the answer headers x-codex-turn-state, openai-model,
// x-reasoning-included, x-request-id and the x-codex-* rate-limit ones.
// A 401 makes it refresh its ChatGPT token at auth.openai.com, which the
// Gate never sees, and send again; 5xx and transport failures are retried
// (request_max_retries, 4 by default); 429 is not.
//
// So the Gate relays the answer byte for byte with its headers (Set-Cookie
// aside: the host's cookies mean nothing to a harness on loopback), the
// status and body of a refusal included, and books the usage of
// response.completed.

// chatgptSignIn says a Codex request carries a ChatGPT sign-in rather than
// an OpenAI API key: Codex sends ChatGPT-Account-ID with every ChatGPT
// sign-in, and never with a key.
func chatgptSignIn(h http.Header) bool {
	return strings.TrimSpace(h.Get("Chatgpt-Account-Id")) != ""
}

// codexForwarded are the only request headers a Codex pass-through
// request carries on to OpenAI: the sign-in, the body's shape, and what
// Codex sends to keep a turn on one backend and tell its sessions apart.
// Cookies, X-Api-Key, proxy and forwarding headers, Content-Encoding and
// anything else the client adds stay at the Gate.
var codexForwarded = []string{
	"Authorization", "ChatGPT-Account-ID", "X-OpenAI-Fedramp",
	"Content-Type", "Accept", "User-Agent", "Originator", "Version",
	"OpenAI-Beta", "OpenAI-Organization", "OpenAI-Project",
	"Session-Id", "Thread-Id", "Session_id", "Conversation_id", "X-Client-Request-Id",
	"X-Codex-Beta-Features", "X-Codex-Turn-State", "X-Codex-Turn-Metadata", "X-Codex-Window-Id",
	"X-Codex-Parent-Thread-Id", "X-Codex-Installation-Id", "X-Codex-Routing-Hint",
	"X-OpenAI-Subagent", "X-OpenAI-Memgen-Request", "X-OpenAI-Internal-Codex-Responses-Lite",
	"X-OpenAI-Internal-Codex-Residency", "X-Oai-Attestation",
}

// codexHeaders are the allowed headers of a Codex request. An
// Authorization that carries an Oni token is never one of them.
func codexHeaders(in http.Header) http.Header {
	out := make(http.Header, len(codexForwarded))
	for _, name := range codexForwarded {
		if values := in.Values(name); len(values) > 0 {
			out[http.CanonicalHeaderKey(name)] = append([]string(nil), values...)
		}
	}
	if value := out.Get("Authorization"); len(value) > 7 && strings.EqualFold(value[:7], "Bearer ") && looksLikeToken(strings.TrimSpace(value[7:])) {
		out.Del("Authorization")
	}
	return out
}
