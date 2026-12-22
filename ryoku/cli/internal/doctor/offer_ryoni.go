package doctor

import (
	"bufio"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ryoku-cli/internal/ryokuapps"

	i18n "ryoku-i18n"
)

// Seams: the live box's answers, replaced in tests.
var (
	// ryoniDownload is the size in MB of the package the [ryoku] repository
	// serves. Any system or live image that cannot install it has no answer.
	ryoniDownload = func() (int, bool) {
		cmd := exec.Command("pacman", "-Si", "ryoku/ryoni")
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		out, err := cmd.Output()
		if err != nil {
			return 0, false
		}
		return parseDownloadSize(string(out))
	}
	liveImage = func() bool {
		_, err := os.Stat("/run/archiso")
		return err == nil
	}
	// The desktop may still be starting at login, so a notification nobody
	// takes yet is tried again for a minute.
	offerRetry = 2 * time.Second
)

func parseDownloadSize(info string) (int, bool) {
	for _, line := range strings.Split(info, "\n") {
		if key, value, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(key) == "Download Size" {
			number, isMiB := strings.CutSuffix(strings.TrimSpace(value), " MiB")
			size, err := strconv.ParseFloat(number, 64)
			return int(math.Round(size)), isMiB && err == nil
		}
	}
	return 0, false
}

// ryoniOffer is the whole rule for telling someone about Ryoni once. The
// ledger is the installer's: it holds "ryoni" when the person unticked it
// there, and from here on when it was offered or was ever installed.
func ryoniOffer() (size int, offer bool) {
	if !hasPacman() || liveImage() || provisioned()["ryoni"] {
		return 0, false
	}
	if _, held := ryokuapps.Held("ryoni"); held {
		return 0, false
	}
	// A copy from Ryoni's own installer is not a package.
	_, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".local/bin/ryoku-ryoni"))
	if appInstalled("ryoni") || err == nil {
		recordProvisioned("ryoni")
		return 0, false
	}
	return ryoniDownload()
}

// OfferRyoni tells an account from before the installer carried Ryoni that it
// exists: one notification, once. It installs nothing.
func OfferRyoni() error {
	size, offer := ryoniOffer()
	for try := 0; offer && try < 30; try++ {
		cmd := exec.Command("notify-send", "--print-id", "-a", "Ryoku", "-A", "open="+i18n.T("Open Ryoku apps"),
			i18n.T("New in Ryoku apps: Ryoni"),
			i18n.Tf("Chat with AI agents, run bots and schedule work. The app is free, a %d MB download.", size))
		out, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		// The id comes once the desktop has taken it (0 when nobody did), the
		// answer when it closes.
		lines := bufio.NewScanner(out)
		if lines.Scan() && lines.Text() != "0" {
			recordProvisioned("ryoni")
			open := lines.Scan() && lines.Text() == "open"
			_ = cmd.Wait()
			if open {
				return exec.Command("ryoku-shell", "hub", "open", "ryoku-apps").Run()
			}
			return nil
		}
		_ = cmd.Wait()
		time.Sleep(offerRetry)
	}
	return nil
}
