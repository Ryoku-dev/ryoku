package agentdesktop

import (
	_ "embed"
	"strings"
)

//go:embed guide.md
var prompt string

func guide() string { return strings.TrimSpace(prompt) }
