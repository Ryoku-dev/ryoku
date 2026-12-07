//go:build !onipasshosts_e2e

package gate

import "testing"

// TestPassHostsAreFixed: a build without the test tag has no way to change
// where a harness's sign-in goes, whatever its environment says.
func TestPassHostsAreFixed(t *testing.T) {
	t.Setenv("ONI_E2E_PASS_HOSTS", "http://127.0.0.1:1")
	if passHostsOverride != nil {
		t.Fatal("a production build carries a pass-through host override")
	}
	want := passHosts{anthropic: "https://api.anthropic.com", chatgpt: "https://chatgpt.com/backend-api/codex", openai: "https://api.openai.com/v1"}
	if got := defaultPassHosts(); got != want {
		t.Fatalf("pass-through hosts %+v, want %+v", got, want)
	}
}
