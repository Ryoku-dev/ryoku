package agentdesktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Electron and Chromium ignore the accessibility bus on Linux and only build
// a tree when started with this flag. Arch's launchers read it from
// ~/.config/<name>-flags.conf, so web-apps adds or removes that one line and
// leaves the rest of each file alone. It costs some speed, so it is its own
// opt-in, read by apps the next time they start.
const renderFlag = "--force-renderer-accessibility"

func flagFiles() []string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*-flags.conf"))
	wanted := []string{filepath.Join(dir, "electron-flags.conf")}
	if _, err := exec.LookPath("chromium"); err == nil {
		wanted = append(wanted, filepath.Join(dir, "chromium-flags.conf"))
	}
	for _, file := range wanted {
		if !slices.Contains(files, file) {
			files = append(files, file)
		}
	}
	return files
}

func webAppsReadable() bool {
	body, err := os.ReadFile(flagFiles()[0])
	return err == nil && slices.Contains(strings.Split(string(body), "\n"), renderFlag)
}

func setWebAppsReadable(on bool) error {
	for _, file := range flagFiles() {
		body, err := os.ReadFile(file)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		lines := slices.DeleteFunc(strings.Split(strings.TrimRight(string(body), "\n"), "\n"), func(line string) bool {
			return line == renderFlag
		})
		if len(lines) == 1 && lines[0] == "" {
			lines = nil
		}
		if on {
			lines = append(lines, renderFlag)
		}
		if body == nil && !on {
			continue
		}
		text := strings.Join(lines, "\n")
		if text != "" {
			text += "\n"
		}
		if err := os.WriteFile(file+".tmp", []byte(text), 0o644); err != nil {
			return err
		}
		if err := os.Rename(file+".tmp", file); err != nil {
			return err
		}
	}
	return nil
}
