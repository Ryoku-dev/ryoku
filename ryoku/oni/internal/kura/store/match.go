package store

import (
	"net"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"ryoku/oni/internal/hostrule"
)

// MatchHost finds the binding that lets item go with a request of method to
// rawURL. An allow binding wins over an ask binding. A URL with user
// information, dot segments, or an encoded slash under a path prefix never
// matches, and neither does TRACE or CONNECT.
func MatchHost(item Item, method, rawURL string) (Binding, bool) {
	u, err := url.Parse(rawURL)
	if err != nil || u.User != nil || u.Opaque != "" {
		return Binding{}, false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return Binding{}, false
	}
	target, ok := requestHost(u, scheme)
	if !ok {
		return Binding{}, false
	}
	method = strings.ToUpper(method)
	if method == "" {
		method = "GET"
	}
	if !slices.Contains(bindableMethods, method) {
		return Binding{}, false
	}
	requestPath := u.Path
	if requestPath == "" {
		requestPath = "/"
	}
	if hasDotSegment(requestPath) {
		return Binding{}, false
	}
	escaped := strings.ToLower(u.EscapedPath())
	encodedSlash := strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") || strings.Contains(requestPath, "\\")
	return pick(item.Bindings, func(b Binding) bool {
		if b.Kind != BindHost || (scheme == "http" && !b.AllowHTTP) {
			return false
		}
		if !hostrule.Allows([]string{b.Host}, target) {
			return false
		}
		if len(b.Methods) > 0 && !slices.Contains(b.Methods, method) {
			return false
		}
		if b.PathPrefix == "" {
			return true
		}
		return !encodedSlash && within(requestPath, b.PathPrefix)
	})
}

// requestHost writes the URL's host as host rules read it: lower case, with
// :port only when the port is not the scheme's own.
func requestHost(u *url.URL, scheme string) (string, bool) {
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" || strings.Contains(host, ":") {
		return "", false
	}
	port := u.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if port == "" {
		return host, true
	}
	return net.JoinHostPort(host, port), true
}

func within(requestPath, prefix string) bool {
	if !strings.HasPrefix(requestPath, prefix) {
		return false
	}
	return strings.HasSuffix(prefix, "/") || len(requestPath) == len(prefix) || requestPath[len(prefix)] == '/'
}

// MatchProgram finds the binding that lets item go into the environment of
// the program at path, compared as a cleaned absolute path.
func MatchProgram(item Item, path string) (Binding, bool) {
	if !filepath.IsAbs(path) {
		return Binding{}, false
	}
	clean := filepath.Clean(path)
	return pick(item.Bindings, func(b Binding) bool {
		return b.Kind == BindProgram && b.Program == clean
	})
}

// MatchWindow finds the binding that lets a login be typed into the window
// with appID whose title holds the binding's title, ignoring case.
func MatchWindow(item Item, appID, title string) (Binding, bool) {
	title = strings.ToLower(title)
	return pick(item.Bindings, func(b Binding) bool {
		return b.Kind == BindWindow && b.AppID == appID && strings.Contains(title, strings.ToLower(b.Title))
	})
}

// pick returns the first allow binding that matches, else the first ask
// binding that does.
func pick(bindings []Binding, matches func(Binding) bool) (Binding, bool) {
	var ask *Binding
	for i := range bindings {
		if !matches(bindings[i]) {
			continue
		}
		if bindings[i].Mode == ModeAllow {
			return cloneBindings(bindings[i : i+1])[0], true
		}
		if ask == nil {
			ask = &bindings[i]
		}
	}
	if ask == nil {
		return Binding{}, false
	}
	return cloneBindings([]Binding{*ask})[0], true
}
