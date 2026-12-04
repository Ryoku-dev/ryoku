package ui

import (
	"gioui.org/text"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/fonts"
)

var appShaper = text.NewShaper(text.WithCollection(fonts.Collection()))
