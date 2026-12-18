package installerplan

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackendDryRunPassesChoicesAsTargetUser(t *testing.T) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	program := `set -euo pipefail
log() { printf 'LOG: '; printf "$@"; printf '\n'; }
run() { printf 'DRYRUN:'; printf ' <%s>' "$@"; printf '\n'; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }
source ../backend/lib/downloads.sh
ryoku_downloads_preflight
ryoku_install_downloads`
	cmd := exec.Command("bash", "-c", program)
	cmd.Env = append(os.Environ(), "RYOKU_REPO="+repo, "RYOKU_DRYRUN=1", "RYOKU_USERNAME=owner", "RYOKU_OPTIONAL_DOWNLOADS=valen,codex")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("backend dry run: %v\n%s", err, out)
	}
	for _, word := range []string{"<runuser>", "<owner>", "<valen>", "<codex>", "restore"} {
		if !strings.Contains(string(out), word) {
			t.Errorf("missing %q in dry run: %s", word, out)
		}
	}
	// arch-chroot mounts fresh /tmp, /run and /dev in the target, hiding a
	// helper staged there from the chroot that runs it (#1156).
	for _, shadowed := range []string{"/mnt/tmp/", "/mnt/run/", "/mnt/dev/"} {
		if strings.Contains(string(out), shadowed) {
			t.Errorf("helper staged under %s, which arch-chroot hides: %s", shadowed, out)
		}
	}
}

func TestBackendRejectsUnknownDownloadBeforeInstall(t *testing.T) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	program := `die() { printf '%s\n' "$*" >&2; exit 1; }; source ../backend/lib/downloads.sh; ryoku_downloads_preflight`
	cmd := exec.Command("bash", "-c", program)
	cmd.Env = append(os.Environ(), "RYOKU_REPO="+repo, "RYOKU_DRYRUN=1", "RYOKU_OPTIONAL_DOWNLOADS=codex,unknown")
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "Unknown optional") {
		t.Fatalf("invalid selection accepted: %v %s", err, out)
	}
}
