package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func browserIdentify(ppid int, args []string) string {
	exe, _ := os.Readlink("/proc/" + strconv.Itoa(ppid) + "/exe")
	if id := browserIDFromExe(exe); id != "" {
		return id
	}
	for _, arg := range args {
		if strings.HasPrefix(arg, "chrome-extension://") {
			return "chromium"
		}
	}
	if len(args) >= 2 {
		return "firefox"
	}
	return "browser"
}

func browserIDFromExe(exe string) string {
	exe = strings.TrimSuffix(exe, " (deleted)")
	base := filepath.Base(exe)
	dir := strings.ToLower(filepath.Dir(exe))
	switch {
	case base == "librewolf" || strings.Contains(dir, "librewolf"):
		return "librewolf"
	case strings.HasPrefix(base, "zen") || strings.Contains(dir, "zen"):
		return "zen"
	case base == "firefox" || base == "firefox-bin" || base == "firefox-esr":
		return "firefox"
	case base == "brave" || strings.Contains(dir, "brave"):
		return "brave"
	case strings.HasPrefix(base, "vivaldi"):
		return "vivaldi"
	case base == "msedge" || strings.Contains(dir, "microsoft"):
		return "microsoft-edge"
	case base == "chrome" && strings.Contains(dir, "google"):
		return "google-chrome"
	case base == "chromium" || base == "chromium-browser" || base == "chrome":
		return "chromium"
	}
	return ""
}

func browserConnectionMark(browser string) string {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return ""
	}
	dir := filepath.Join(runtime, "ryoku", "browser", "browsers")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return ""
	}
	pid := strconv.Itoa(os.Getpid())
	path := filepath.Join(dir, browser+"-"+pid)
	if err := os.WriteFile(path, []byte(pid+"\n"), 0600); err != nil {
		return ""
	}
	return path
}
