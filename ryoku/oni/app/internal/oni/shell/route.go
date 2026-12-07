package shell

import (
	"strings"

	"ryoku/oni/app/internal/oni/pages"
)

// Route is a place in the app: a page and, inside it, a place of its own.
type Route struct {
	Page string
	Sub  string
}

// ParseRoute reads "page" or "page/sub". An empty route is the overview.
func ParseRoute(text string) Route {
	page, sub, _ := strings.Cut(strings.Trim(strings.TrimSpace(text), "/"), "/")
	if page == "" {
		page = pages.Overview
	}
	return Route{Page: page, Sub: sub}
}

func (r Route) String() string {
	if r.Sub == "" {
		return r.Page
	}
	return r.Page + "/" + r.Sub
}
