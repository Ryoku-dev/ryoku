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

func TestBackendLeavesFirstLoginMarkerAsTargetUser(t *testing.T) {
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
	backend := func(choices ...string) string {
		cmd := exec.Command("bash", "-c", program)
		cmd.Env = append(os.Environ(), "RYOKU_REPO="+repo, "RYOKU_DRYRUN=1", "RYOKU_USERNAME=owner", "RYOKU_TARGET_CHROOT=chroot")
		cmd.Env = append(cmd.Env, choices...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("backend dry run: %v\n%s", err, out)
		}
		return string(out)
	}
	asOwner := "<chroot> </mnt> <runuser> <-u> <owner> <--> <env> <-i> <PATH=/usr/local/bin:/usr/bin:/bin>"
	marker := "/home/owner/.local/state/" + FirstLoginMarker("ryoni")
	out := backend("RYOKU_FIRST_LOGIN=ryoni")
	for _, want := range []string{
		asOwner + " <mkdir> <-p> <--> <" + filepath.Dir(marker) + ">",
		asOwner + " <touch> <--> <" + marker + ">",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in dry run:\n%s", want, out)
		}
	}
	if strings.Contains(out, "install-downloads") {
		t.Errorf("a first-login choice ran the download installer:\n%s", out)
	}
	if out := backend("RYOKU_OPTIONAL_DOWNLOADS=codex"); strings.Contains(out, "first-login") {
		t.Errorf("marker written without the choice:\n%s", out)
	}

	cmd := exec.Command("bash", "-c", `die() { printf '%s\n' "$*" >&2; exit 1; }; source ../backend/lib/downloads.sh; ryoku_downloads_preflight`)
	cmd.Env = append(os.Environ(), "RYOKU_REPO="+repo, "RYOKU_DRYRUN=1", "RYOKU_FIRST_LOGIN=ryoni,unknown")
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "Unknown first-login") {
		t.Fatalf("invalid first-login choice accepted: %v %s", err, out)
	}
}
