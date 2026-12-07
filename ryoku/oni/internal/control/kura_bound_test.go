package control

import "testing"

// boundTo reads kura.names hosts the way the keeper matches a binding, so
// the Gate's providers say unbound exactly when Kura would refuse them.
func TestBoundToReadsHostsAsTheKeeperMatchesThem(t *testing.T) {
	cases := []struct {
		hosts   []string
		address string
		want    bool
	}{
		{[]string{"api.free.ai"}, "https://api.free.ai/v1", true},
		{[]string{"api.free.ai"}, "https://API.free.ai:443/v1/chat/completions", true},
		{[]string{"api.free.ai/"}, "https://api.free.ai/v1", true},
		{[]string{"api.free.ai/v1"}, "https://api.free.ai/v1/chat/completions", true},
		{[]string{"api.free.ai/v1"}, "https://api.free.ai/v10", false},
		{[]string{"api.free.ai/v1/"}, "https://api.free.ai/v2/models", false},
		{[]string{"*.free.ai"}, "https://api.free.ai/v1", true},
		{[]string{"*.free.ai"}, "https://free.ai/v1", false},
		{[]string{"api.typesafe.ai"}, "https://api.free.ai/v1", false},
		{[]string{"127.0.0.1:8080"}, "http://127.0.0.1:8080/v1", true},
		{[]string{"127.0.0.1"}, "http://127.0.0.1:8080/v1", false},
		{nil, "https://api.free.ai/v1", false},
		{[]string{"api.free.ai"}, "not a url", false},
	}
	for _, c := range cases {
		if got := boundTo(c.hosts, c.address); got != c.want {
			t.Errorf("boundTo(%q, %q) = %v, want %v", c.hosts, c.address, got, c.want)
		}
	}
}
