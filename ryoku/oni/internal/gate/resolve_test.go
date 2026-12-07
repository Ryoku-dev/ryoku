package gate

import (
	"net/http"
	"slices"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/route"
	"ryoku/oni/wire"
)

func TestModelNamesResolve(t *testing.T) {
	e := newEnv(t, nil)
	if _, err := e.g.PutRoute(wire.Route{ID: "mine", Name: "Mine", Targets: []string{"up-resp/r1", "up-chat/m1"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.g.PutRoute(wire.Route{ID: "smart", Targets: []string{"up-anth/a1"}}); err != nil {
		t.Fatal(err)
	}
	mapped := client{id: "c", mapping: map[string]string{
		"claude-opus-4-5": "up-chat/m1",
		"sonnet":          "route:fast",
		"haiku":           mapNative,
		"*":               "route:mine",
		"fallback":        "route:auto",
	}}
	plain := client{id: "p", mapping: map[string]string{"gpt-6": "oni/local"}}
	cases := []struct {
		name   string
		c      client
		kind   proto.Kind
		model  string
		want   route.Plan
		native bool
		status int
	}{
		{"auto route", plain, proto.Chat, "oni/auto", route.Plan{Route: "auto", Mode: route.Auto, Candidates: []string{}}, false, 0},
		{"fast route", plain, proto.Chat, "oni/fast", route.Plan{Route: "fast", Mode: route.Fast, Candidates: []string{}}, false, 0},
		{"smart route with the user's targets", plain, proto.Chat, "oni/smart", route.Plan{Route: "smart", Mode: route.Smart, Candidates: []string{"up-anth/a1"}}, false, 0},
		{"local route", plain, proto.Chat, "oni/local", route.Plan{Route: "local", Mode: route.Local, LocalOnly: true, Candidates: []string{}}, false, 0},
		{"the user's route", plain, proto.Chat, "oni/mine", route.Plan{Route: "mine", Candidates: []string{"up-resp/r1", "up-chat/m1"}}, false, 0},
		{"unknown route", plain, proto.Chat, "oni/nowhere", route.Plan{}, false, http.StatusNotFound},
		{"exact model", plain, proto.Chat, "up-chat/m1", route.Plan{Candidates: []string{"up-chat/m1"}, Strict: true}, false, 0},
		{"local exact model", plain, proto.Chat, "llamacpp/qwen", route.Plan{Candidates: []string{"llamacpp/qwen"}, Strict: true}, false, 0},
		{"mapped exact name", mapped, proto.Anthropic, "claude-opus-4-5", route.Plan{Candidates: []string{"up-chat/m1"}, Strict: true}, false, 0},
		{"class by substring", mapped, proto.Anthropic, "claude-sonnet-4-5-20250929", route.Plan{Route: "fast", Mode: route.Fast, Candidates: []string{}, Requested: "claude-sonnet-4-5-20250929"}, false, 0},
		{"native class", mapped, proto.Anthropic, "claude-haiku-4-5", route.Plan{Candidates: []string{"anthropic/claude-haiku-4-5"}, Strict: true}, true, 0},
		{"default", mapped, proto.Anthropic, "something-else", route.Plan{Route: "mine", Candidates: []string{"up-resp/r1", "up-chat/m1"}, Requested: "something-else"}, false, 0},
		{"oni route as a mapping value", plain, proto.Responses, "gpt-6", route.Plan{Route: "local", Mode: route.Local, LocalOnly: true, Candidates: []string{}, Requested: "gpt-6"}, false, 0},
		{"no mapping and no default", plain, proto.Responses, "gpt-7", route.Plan{}, false, http.StatusNotFound},
		{"a provider-shaped name of no provider", plain, proto.Chat, "meta-llama/llama-4", route.Plan{}, false, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, p := e.g.resolve(tc.c, tc.kind, tc.model)
			if tc.status != 0 {
				if p == nil || problemStatus(*p) != tc.status {
					t.Fatalf("problem %+v, want status %d", p, tc.status)
				}
				return
			}
			if p != nil {
				t.Fatalf("problem %s", p.Message)
			}
			if got.native != tc.native || got.plan.Route != tc.want.Route || got.plan.Mode != tc.want.Mode ||
				got.plan.LocalOnly != tc.want.LocalOnly || got.plan.Strict != tc.want.Strict || got.plan.Requested != tc.want.Requested ||
				!slices.Equal(got.plan.Candidates, tc.want.Candidates) {
				t.Fatalf("resolved to %+v native=%v, want %+v native=%v", got.plan, got.native, tc.want, tc.native)
			}
		})
	}
	if got, _ := e.g.resolve(mapped, proto.Anthropic, "claude-haiku-4-5"); got.fallback != "route:auto" {
		t.Fatalf("the fallback entry was not kept: %q", got.fallback)
	}
	if got, _ := e.g.resolve(mapped, proto.Responses, "gpt-5.5"); got.plan.Route != "mine" {
		t.Fatalf("a native name for another protocol did not fall to the default: %+v", got.plan)
	}
}

// TestRoutedRequestUsesTheMapping: a harness's own name reaches the model
// its client's mapping names.
func TestRoutedRequestUsesTheMapping(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("claude", false, map[string]string{"opus": "up-resp/r1", "*": "up-chat/m1"})
	for model, want := range map[string]string{"claude-opus-4-1": "up-resp/r1", "claude-3-7-sonnet": "up-chat/m1"} {
		resp := e.post(pathMessages, map[string]string{"X-Api-Key": token, "Anthropic-Version": "2023-06-01"}, requestBody("anthropic", model, false, false))
		body := readBody(t, resp)
		if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Oni-Model") != want {
			t.Fatalf("%s answered %d by %q: %s", model, resp.StatusCode, resp.Header.Get("X-Oni-Model"), body)
		}
	}
}
