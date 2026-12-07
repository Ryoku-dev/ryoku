package route

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"testing"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/llm"
)

// shown is a delta as a test compares it: its provider bytes and its text.
type shown struct {
	raw  string
	text string
}

func deltas(t *testing.T, r *Router) ([]shown, llm.Final) {
	t.Helper()
	stream, err := r.Stream(context.Background(), hello(), Plan{})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	var got []shown
	for {
		d, err := stream.Next()
		if errors.Is(err, io.EOF) {
			return got, stream.Final()
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, shown{string(d.Raw), d.Text})
	}
}

// Provider bytes with nothing to show wait for the first piece of content,
// then go out ahead of it in the order they came; after that each goes out
// as it comes, none dropped or merged.
func TestProviderBytesWaitForTheFirstPieceThenKeepTheirOrder(t *testing.T) {
	server := newUpstream(t, func(w http.ResponseWriter, _ *http.Request) {
		answerLines(w,
			line{Raw: "start"}, line{Raw: "ping"},
			line{Text: "hi", Raw: "delta-hi"},
			line{Raw: "block-stop"}, line{Raw: "end", Finish: llm.FinishStop},
		)
	})
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("p", server.URL, 10)}})
	got, final := deltas(t, r)
	want := []shown{{"start", ""}, {"ping", ""}, {"delta-hi", "hi"}, {"block-stop", ""}, {"end", ""}}
	if !slices.Equal(got, want) || final.Model != "p/chat" {
		t.Fatalf("got %v, want %v (%+v)", got, want, final)
	}
}

// A model that fails before showing anything takes its bytes with it: the
// caller sees only the answering model's.
func TestProviderBytesOfAFailedAttemptAreDropped(t *testing.T) {
	failing := newUpstream(t, func(w http.ResponseWriter, _ *http.Request) {
		answerLines(w, line{Raw: "a-start"}, line{Raw: "a-ping"}, line{Broken: true})
	})
	good := newUpstream(t, func(w http.ResponseWriter, _ *http.Request) {
		answerLines(w, line{Raw: "b-start"}, line{Text: "ok", Raw: "b-delta"}, line{Finish: llm.FinishStop})
	})
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("failing", failing.URL, 100), free("good", good.URL, 10)}})
	got, final := deltas(t, r)
	want := []shown{{"b-start", ""}, {"b-delta", "ok"}}
	if !slices.Equal(got, want) || final.Attempts != 2 {
		t.Fatalf("got %v, want %v after %d attempts", got, want, final.Attempts)
	}
}

// An answer of provider bytes alone is still an empty completion, and the
// next model is asked.
func TestProviderBytesAloneAreAnEmptyCompletion(t *testing.T) {
	empty := newUpstream(t, func(w http.ResponseWriter, _ *http.Request) {
		answerLines(w, line{Raw: "start"}, line{Raw: "end"})
	})
	good := newUpstream(t, says("ok"))
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("empty", empty.URL, 100), free("good", good.URL, 10)}})
	got, final := deltas(t, r)
	if !slices.Equal(got, []shown{{"", "ok"}}) || final.Reason != "failed over from empty/chat: upstream fault" {
		t.Fatalf("got %v, reason %q", got, final.Reason)
	}
}
