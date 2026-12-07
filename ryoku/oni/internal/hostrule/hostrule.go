// Package hostrule says where a stored credential may go: how hosts are
// written and read, which request hosts a pattern takes, and which names
// reach only this computer. Kura's bindings and the app read hosts through
// it alike.
package hostrule

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ryoku/oni/wire"
)

// MaxHosts is how many hosts one credential may go to.
const MaxHosts = 32

var labelRule = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// Split reads hosts as a person types them: commas, semicolons or white
// space between them, lower case, each once. It checks nothing.
func Split(text string) []string {
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
	})
	hosts := make([]string, 0, len(fields))
	for _, host := range fields {
		if !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	return hosts
}

// Check normalises where a credential may go: lower-case DNS names with an
// optional :port, or *.example.org for every name under one domain. A name
// without a port means the scheme's own port. A refusal is a wire error
// with the invalid code.
func Check(hosts []string) ([]string, error) {
	var out []string
	for _, raw := range hosts {
		host := strings.ToLower(strings.TrimSpace(raw))
		if host == "" {
			continue
		}
		if suffix := sharedWildcard(host); suffix != "" {
			return nil, wire.NewError(wire.CodeInvalid,
				fmt.Sprintf("%q would send the credential to every site under %s, which many people control; name the exact host instead.", raw, suffix))
		}
		if !Valid(host) {
			return nil, wire.NewError(wire.CodeInvalid,
				fmt.Sprintf("%q is not a host: write a name such as api.github.com, with :port when it needs one, or *.example.org.", raw))
		}
		if !slices.Contains(out, host) {
			out = append(out, host)
		}
	}
	if len(out) > MaxHosts {
		return nil, wire.NewError(wire.CodeInvalid, fmt.Sprintf("A credential may go to at most %d hosts.", MaxHosts))
	}
	return out, nil
}

// Valid reports a lower-case DNS name, with an optional :port and an
// optional leading *. for every name under a domain. A wildcard over a
// suffix many people register names under, such as *.github.io or
// *.co.uk, is not valid.
func Valid(host string) bool {
	name, port, hasPort := strings.Cut(host, ":")
	if hasPort {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return false
		}
	}
	wildcard := strings.HasPrefix(name, "*.")
	if wildcard {
		name = strings.TrimPrefix(name, "*.")
	}
	labels := strings.Split(name, ".")
	if len(name) > 253 || (wildcard && len(labels) < 2) {
		return false
	}
	for _, label := range labels {
		if !labelRule.MatchString(label) {
			return false
		}
	}
	return sharedWildcard(host) == ""
}

// sharedHosting are suffixes under which strangers get names of their own.
// Without a network or the full public suffix list, this table and the
// registry rule in sharedWildcard cover the suffixes a credential is likely
// to be bound under by mistake.
var sharedHosting = map[string]bool{
	"github.io": true, "githubusercontent.com": true, "gitlab.io": true,
	"amazonaws.com": true, "s3.amazonaws.com": true, "cloudfront.net": true, "elasticbeanstalk.com": true,
	"azurewebsites.net": true, "azureedge.net": true, "windows.net": true, "cloudapp.net": true,
	"herokuapp.com": true, "vercel.app": true, "netlify.app": true, "pages.dev": true, "workers.dev": true,
	"web.app": true, "firebaseapp.com": true, "appspot.com": true, "googleusercontent.com": true, "run.app": true,
	"fly.dev": true, "onrender.com": true, "railway.app": true, "repl.co": true, "replit.dev": true,
	"glitch.me": true, "ngrok.io": true, "ngrok-free.app": true, "trycloudflare.com": true,
	"blogspot.com": true, "wordpress.com": true, "myshopify.com": true, "digitaloceanspaces.com": true,
	"r2.dev": true, "supabase.co": true, "deno.dev": true, "surge.sh": true, "now.sh": true,
}

// registryLabels are the second-level labels country registries sell names
// under, as in co.uk, com.au and ne.jp.
var registryLabels = map[string]bool{
	"co": true, "com": true, "net": true, "org": true, "gov": true, "edu": true,
	"ac": true, "or": true, "ne": true, "go": true, "mil": true,
}

var countryLabel = regexp.MustCompile(`^[a-z]{2}$`)

// sharedWildcard returns the suffix a wildcard host pattern spans when other
// people can own names under it, and "" for an exact host or a wildcard
// over one owner's domain.
func sharedWildcard(host string) string {
	name, _, _ := strings.Cut(host, ":")
	base, wildcard := strings.CutPrefix(name, "*.")
	if !wildcard {
		return ""
	}
	labels := strings.Split(base, ".")
	switch {
	case len(labels) < 2:
		return base
	case sharedHosting[base]:
		return base
	case len(labels) == 2 && registryLabels[labels[0]] && countryLabel.MatchString(labels[1]):
		return base
	}
	return ""
}

// Allows reports whether a request host, as hostname with :port only when
// the port is not the scheme's own, may receive a credential limited to
// patterns. A *.example.org pattern takes every name under example.org but
// not example.org itself.
func Allows(patterns []string, host string) bool {
	host = strings.ToLower(host)
	for _, pattern := range patterns {
		if pattern == host {
			return true
		}
		suffix, wildcard := strings.CutPrefix(pattern, "*")
		if !wildcard {
			continue
		}
		patternName, patternPort, _ := strings.Cut(suffix, ":")
		hostName, hostPort, _ := strings.Cut(host, ":")
		if patternPort == hostPort && strings.HasSuffix(hostName, patternName) && len(hostName) > len(patternName) {
			return true
		}
	}
	return false
}

// IsLocal reports a name that reaches only this computer.
func IsLocal(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}
