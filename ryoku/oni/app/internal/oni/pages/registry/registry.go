// Package registry is the list of pages the window shows. It is the one
// place that knows every page package.
package registry

import (
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/pages/activity"
	"ryoku/oni/app/internal/oni/pages/approvals"
	"ryoku/oni/app/internal/oni/pages/gallery"
	"ryoku/oni/app/internal/oni/pages/harnesses"
	"ryoku/oni/app/internal/oni/pages/helper"
	"ryoku/oni/app/internal/oni/pages/knowledge"
	"ryoku/oni/app/internal/oni/pages/kura"
	"ryoku/oni/app/internal/oni/pages/models"
	"ryoku/oni/app/internal/oni/pages/overview"
)

// Rail returns a fresh set of the pages the rail lists, in its order.
func Rail() []pages.Page {
	return []pages.Page{
		overview.New(), harnesses.New(), models.New(), kura.New(), approvals.New(), activity.New(), knowledge.New(), helper.New(),
	}
}

// Hidden returns the pages a route can open that the rail does not list.
func Hidden() []pages.Page {
	return []pages.Page{gallery.New()}
}
