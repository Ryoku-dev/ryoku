package route

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/local"
)

// plainDoer sends a request as it is, for a decider on loopback.
type plainDoer struct{}

func (plainDoer) Do(ctx context.Context, _ catalog.Provider, req *http.Request) (*http.Response, error) {
	return http.DefaultClient.Do(req.WithContext(ctx))
}

// TestLiveLocalDecider runs a real llama-server with a real decision model
// through the local decider runtime and the System One adapter, and reports
// the resident memory and each decision's time. It runs only when
// ONI_LIVE_DECIDER_SERVER (a llama-server) and ONI_LIVE_DECIDER_MODEL (a
// GGUF) are set.
func TestLiveLocalDecider(t *testing.T) {
	server, model := os.Getenv("ONI_LIVE_DECIDER_SERVER"), os.Getenv("ONI_LIVE_DECIDER_MODEL")
	if server == "" || model == "" {
		t.Skip("set ONI_LIVE_DECIDER_SERVER and ONI_LIVE_DECIDER_MODEL to run a real decider")
	}
	var rt local.DeciderRuntime
	defer rt.Stop()
	started := time.Now()
	url, err := rt.Start(context.Background(), local.DeciderConfig{Binary: server, Model: model})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("started at %s in %v, resident %d MB before the first decision", url, time.Since(started).Round(time.Millisecond), rt.Status().RSS>>20)
	d := SystemOne{DeciderEndpoint: DeciderEndpoint{Doer: plainDoer{}, Base: rt.URL, Model: local.DeciderAlias, Label: "live", OnThisComputer: true}}
	for _, text := range []string{
		"hi there",
		"Write a short title for this conversation about wifi drops.",
		"my build fails with error: undefined: foo in main.go, what is wrong?",
		"Compare raft and paxos for our metadata service and recommend one, weighing the trade-offs.",
		"Prove that the sum of two even numbers is even.",
	} {
		f := features(user(text), Plan{})
		ctx, cancel := context.WithTimeout(context.Background(), LocalTimeout)
		at := time.Now()
		need, err := d.Decide(ctx, f)
		cancel()
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		t.Logf("%-90q -> %-8s %.2f (%s) in %v; rules: %s", text, need.Tier, need.Conf, need.Reason, time.Since(at).Round(time.Millisecond), rules(f).Tier)
	}
	t.Logf("resident %d MB after the decisions", rt.Status().RSS>>20)
}
