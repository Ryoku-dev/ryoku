//go:build onipasshosts_e2e

package gate

import "testing"

// TestTestPassHostsTakeOnlyLoopback: even the test build points the
// pass-through hosts at nothing but a bare loopback address.
func TestTestPassHostsTakeOnlyLoopback(t *testing.T) {
	for raw, want := range map[string]bool{
		"http://127.0.0.1:4100":       true,
		"http://[::1]:4100/":          true,
		"http://localhost:4100":       true,
		"":                            false,
		"https://127.0.0.1:4100":      false,
		"http://203.0.113.9:4100":     false,
		"http://chatgpt.com":          false,
		"http://127.0.0.1:4100/codex": false,
		"http://u:p@127.0.0.1:4100":   false,
		"http://127.0.0.1:4100/?a=b":  false,
	} {
		t.Setenv(PassHostsVariable, raw)
		hosts := defaultPassHosts()
		if got := hosts.private; got != want {
			t.Errorf("%q: stand-in %v, want %v (%+v)", raw, got, want, hosts)
		}
		if want && (hosts.chatgpt != hosts.anthropic+"/backend-api/codex" || hosts.openai != hosts.anthropic+"/v1") {
			t.Errorf("%q: %+v", raw, hosts)
		}
		if !want && hosts.chatgpt != chatgptCodexHost {
			t.Errorf("%q kept a stand-in: %+v", raw, hosts)
		}
	}
}
