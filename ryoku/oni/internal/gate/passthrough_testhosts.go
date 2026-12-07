//go:build onipasshosts_e2e

package gate

import (
	"net"
	"net/url"
	"os"
	"strings"
)

// PassHostsVariable names a loopback address that stands in for every
// pass-through host. Only a binary built with the onipasshosts_e2e tag
// reads it: this file is not compiled into any other build, so a released
// onid has no way to send a harness's sign-in anywhere but the fixed
// hosts. The end-to-end tests build their own onid with the tag.
const PassHostsVariable = "ONI_E2E_PASS_HOSTS"

func init() {
	passHostsOverride = testPassHosts
}

// testPassHosts reads PassHostsVariable: http://127.0.0.1:<port> (or
// [::1], or localhost) with no path, query or user. Anything else keeps
// the fixed hosts.
func testPassHosts() (passHosts, bool) {
	raw := strings.TrimSpace(os.Getenv(PassHostsVariable))
	if raw == "" {
		return passHosts{}, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Trim(u.Path, "/") != "" {
		return passHosts{}, false
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return passHosts{}, false
	}
	base := "http://" + u.Host
	return passHosts{anthropic: base, chatgpt: base + "/backend-api/codex", openai: base + "/v1", private: true}, true
}
