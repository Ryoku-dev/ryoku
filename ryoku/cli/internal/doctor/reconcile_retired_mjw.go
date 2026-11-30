package doctor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ryoku-cli/internal/sys"

	i18n "ryoku-i18n"
)

// ---- reconciler: retired MJW desktop widgets ---------------------------------
//
// The MJW collection was a set of desktop widgets the store listed as plugins.
// The store no longer lists it, and an install it no longer lists is never
// updated or removed by it again. doctor removes what is left of each one: the
// installed tree with its store receipt, its placement and settings entry, and
// the state and cache it wrote.

// retiredMjwWidgets is the removal table: every plugin id the collection shipped.
var retiredMjwWidgets = []string{
	"mjw-battery",
	"mjw-calc",
	"mjw-calendar",
	"mjw-clipboard",
	"mjw-clock",
	"mjw-crypto",
	"mjw-git-dashboard",
	"mjw-habits",
	"mjw-image",
	"mjw-image-converter",
	"mjw-media",
	"mjw-network",
	"mjw-notes",
	"mjw-ping",
	"mjw-resources",
	"mjw-sticker",
	"mjw-storage-map",
	"mjw-text",
	"mjw-thermal",
	"mjw-timer",
	"mjw-todo",
	"mjw-usercard",
	"mjw-visualizer",
	"mjw-weather",
	"mjw-worldclock",
}

// Seams: the live box's answers, replaced in tests.
var (
	// removeRetiredPlugin removes the installed tree through the store, which
	// also drops its receipt. Without a receipt the store does not own the tree,
	// so the folder is removed directly.
	removeRetiredPlugin = func(id string) error {
		if _, err := os.Stat(retiredPluginReceipt(id)); errors.Is(err, os.ErrNotExist) {
			return os.RemoveAll(retiredPluginDir(id))
		}
		out, err := exec.Command("ryostore", "remove", "plugins", id).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	// forgetPluginPlacement drops the plugin's placement and settings entry. A
	// box without the shell's placement helper has no entry to drop.
	forgetPluginPlacement = func(id string) error {
		out, err := exec.Command("ryoku-plugins-place", id, "forget").CombinedOutput()
		if errors.Is(err, exec.ErrNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
)

func retiredPluginReceipt(id string) string {
	return filepath.Join(sys.Xdg("XDG_STATE_HOME", ".local/state"), "ryoku", "store", "plugins", id+".json")
}

func retiredPluginDir(id string) string {
	return filepath.Join(sys.Xdg("XDG_DATA_HOME", ".local/share"), "ryoku", "plugins", id)
}

func retiredPluginInstalled(id string) bool {
	if _, err := os.Lstat(retiredPluginReceipt(id)); err == nil {
		return true
	}
	_, err := os.Lstat(retiredPluginDir(id))
	return err == nil
}

// removeRetiredMjwWidget removes one widget and everything it left behind.
func removeRetiredMjwWidget(id string) error {
	if err := removeRetiredPlugin(id); err != nil {
		return err
	}
	if err := forgetPluginPlacement(id); err != nil {
		return err
	}
	for _, dir := range []string{
		filepath.Join(sys.Xdg("XDG_STATE_HOME", ".local/state"), "ryoku", "plugins", id),
		filepath.Join(sys.Xdg("XDG_CACHE_HOME", ".cache"), "ryoku", "plugins", id),
	} {
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	return nil
}

// reconcileRetiredMjw removes every installed widget of the retired MJW
// collection. One widget that cannot be removed is reported and the rest are
// still removed; a box without any stays quiet.
func reconcileRetiredMjw(checkOnly bool) recResult {
	var installed []string
	for _, id := range retiredMjwWidgets {
		if retiredPluginInstalled(id) {
			installed = append(installed, id)
		}
	}
	if len(installed) == 0 {
		return okRes(i18n.T("no retired MJW widgets are installed"))
	}
	if checkOnly {
		return wouldRes(i18n.T("%d retired MJW widgets are installed; remove them"), len(installed)).withFix("ryoku doctor")
	}
	var failed []string
	for _, id := range installed {
		if err := removeRetiredMjwWidget(id); err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", id, err))
		}
	}
	if len(failed) > 0 {
		return warnRes(i18n.T("removed %d of %d retired MJW widgets; could not remove %s"),
			len(installed)-len(failed), len(installed), strings.Join(failed, "; ")).withFix("ryoku doctor")
	}
	return fixedRes(i18n.T("removed %d retired MJW widgets"), len(installed))
}
