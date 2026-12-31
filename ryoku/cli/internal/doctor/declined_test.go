package doctor

import (
	"path/filepath"
	"testing"

	"ryoku-cli/internal/updater"
)

// A no to a package is kept in the ledger the manifest already respects.
func TestDeclinedPackageIsRemembered(t *testing.T) {
	old := provisionedFile
	path := filepath.Join(t.TempDir(), "provisioned")
	provisionedFile = func() string { return path }
	t.Cleanup(func() { provisionedFile = old })

	if updater.Declined("snap-pac") {
		t.Fatal("declined before anyone said no")
	}
	updater.Decline("snap-pac")
	if !updater.Declined("snap-pac") || !provisioned()["snap-pac"] {
		t.Error("the no did not reach the ledger")
	}
}
