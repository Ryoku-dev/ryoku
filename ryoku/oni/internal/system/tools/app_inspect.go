package tools

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// appInterfaces lists likely command-line companions, not an exhaustive list
// of an application's interfaces. It never executes the discovered programs.
type appInterfaces struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Launcher  string   `json:"launcher,omitempty"`
	Commands  []string `json:"commands"`
	Truncated bool     `json:"truncated"`
}

// inspectAppInterfaces looks for companions only in PATH folders outside
// hidden, after following their links, and finds the application itself the
// same way apps list does.
func inspectAppInterfaces(ctx context.Context, id string, hidden []string) (appInterfaces, error) {
	result := appInterfaces{Commands: []string{}}
	if !validToolAppID(id) {
		return result, fmt.Errorf("invalid application ID")
	}
	if !strings.HasSuffix(id, ".desktop") {
		id += ".desktop"
	}
	app, err := findToolApp(ctx, id, hidden)
	if err != nil {
		return result, err
	}
	result.ID, result.Name = app.ID, app.Name
	words := strings.Fields(app.command)
	stems := []string{strings.TrimSuffix(app.ID, ".desktop")}
	if suffix := filepath.Ext(stems[0]); len(suffix) > 3 {
		stems = append(stems, strings.TrimPrefix(suffix, "."))
	}
	if len(words) != 0 {
		name := filepath.Base(strings.Trim(words[0], `"`))
		if validToolAppID(name) && !strings.Contains(name, "%") {
			result.Launcher = name
			switch name {
			case "env", "sh", "bash", "dash", "zsh", "flatpak", "snap", "gio", "gtk-launch":
			default:
				stems = append(stems, name)
			}
		}
	}
	seen, dirs := make(map[string]bool), make(map[string]bool)
	count := 0
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) || dirs[dir] {
			continue
		}
		dirs[dir] = true
		if len(hidden) > 0 {
			resolved, err := filepath.EvalSymlinks(dir)
			if err != nil || underHidden(dir, hidden) || underHidden(resolved, hidden) {
				continue
			}
		}
		fd, err := syscall.Open(dir, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
		if err != nil {
			continue
		}
		f := os.NewFile(uintptr(fd), dir)
		for {
			if err := ctx.Err(); err != nil {
				f.Close()
				return result, err
			}
			names, readErr := f.Readdirnames(256)
			for _, name := range names {
				count++
				if count > maxToolScan*10 {
					result.Truncated = true
					break
				}
				if seen[name] || !relatedAppCommand(name, stems) {
					continue
				}
				info, err := os.Stat(filepath.Join(dir, name))
				if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
					continue
				}
				seen[name] = true
				if len(result.Commands) == maxToolApps {
					result.Truncated = true
					break
				}
				result.Commands = append(result.Commands, name)
			}
			if result.Truncated || readErr != nil {
				f.Close()
				if readErr != nil && readErr != io.EOF {
					return result, fmt.Errorf("inspect application commands: %w", readErr)
				}
				break
			}
		}
		if result.Truncated {
			break
		}
	}
	sort.Strings(result.Commands)
	return result, nil
}

func relatedAppCommand(name string, stems []string) bool {
	name = strings.ToLower(name)
	for _, stem := range stems {
		stem = strings.ToLower(stem)
		if name == stem || (strings.HasPrefix(name, stem) && len(name) > len(stem) && strings.ContainsRune("-_.", rune(name[len(stem)]))) {
			return true
		}
	}
	return false
}
