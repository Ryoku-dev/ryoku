package agentdesktop

import (
	"os"
	"testing"

	"ryoku-cli/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m))
}
