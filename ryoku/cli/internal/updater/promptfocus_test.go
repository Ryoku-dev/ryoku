package updater

import (
	"os"
	"strings"
	"testing"
)

// Every question an update asks lists the answer that changes nothing last, so
// that is the one the Hub gives the keys to: Enter must not install.
func TestTheHubGivesTheKeysToTheAnswerThatChangesNothing(t *testing.T) {
	body, err := os.ReadFile("../../../hub/quickshell/components/updates/RunView.qml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `view.run.phase === "prompt" ? options.itemAt(options.count - 1)`) {
		t.Fatal("a question hands the keys to its first button, which is the one that acts")
	}
}
