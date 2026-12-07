package tools

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"ryoku/oni/wire"
)

const (
	maxToolApps    = 200
	maxDesktopFile = 64 << 10
	maxToolScan    = 10000
)

type toolApp struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Comment string `json:"comment,omitempty"`
	path    string
	command string
}

type toolApps struct {
	Apps      []toolApp `json:"apps"`
	Truncated bool      `json:"truncated"`
}

// Execute runs one tool operation. Callers enforce the Oni switch and cancel
// ctx when it is turned off. An operation that needs approval asks env's
// authorizer before it starts anything.
func Execute(ctx context.Context, args []string, env Env) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(args) < 2 {
		return nil, invalid("expected apps, browser, system, desktop, or exec operation")
	}
	cwd := ""
	if filepath.IsAbs(env.Cwd) {
		cwd = filepath.Clean(env.Cwd)
	}
	shielded := env.Requester.Shielded
	var hidden []string
	if shielded {
		hidden = hiddenForms(env.Hidden)
	}
	if args[0] == "exec" && args[1] == "" {
		return nil, invalid("usage: exec <program> [args...]")
	}
	if ask, ok := approvalFor(args, cwd, shielded); ok {
		ask.Requester = env.Requester
		if err := authorize(ctx, env.Authorizer, ask); err != nil {
			return nil, err
		}
	}
	switch args[0] {
	case "exec":
		// exec is how the person lets even a shielded harness act outside its
		// workspace, so it runs outside the Shield, as the user, once that
		// exact command was approved.
		return toolExec(ctx, args[1], args[2:], cwd)
	case "apps":
		switch args[1] {
		case "list":
			if len(args) != 2 {
				return nil, invalid("usage: apps list")
			}
			return listToolApps(ctx, "", hidden)
		case "find":
			if len(args) < 3 {
				return nil, invalid("usage: apps find <query>")
			}
			query := strings.TrimSpace(strings.Join(args[2:], " "))
			if query == "" || len(query) > 512 {
				return nil, invalid("invalid app search query")
			}
			return listToolApps(ctx, query, hidden)
		case "inspect":
			if len(args) != 3 {
				return nil, invalid("usage: apps inspect <desktop-id>")
			}
			return inspectAppInterfaces(ctx, args[2], hidden)
		case "open":
			if len(args) != 3 || !validToolAppID(args[2]) {
				return nil, invalid("usage: apps open <desktop-id>")
			}
			id := args[2]
			if !strings.HasSuffix(id, ".desktop") {
				id += ".desktop"
			}
			app, err := findToolApp(ctx, id, hidden)
			if err != nil {
				return nil, err
			}
			if err := runToolProgram(ctx, "gio", "launch", app.path); err != nil {
				return nil, fmt.Errorf("open app %q: %w", id, err)
			}
			return map[string]any{"launch_started": id}, nil
		case "close":
			if len(args) != 3 || strings.TrimSpace(args[2]) == "" {
				return nil, invalid("usage: apps close <name-or-desktop-id>")
			}
			return closeToolApp(ctx, args[2], hidden)
		}
	case "browser":
		if args[1] == "open" {
			if len(args) != 3 && len(args) != 5 {
				return nil, invalid("usage: browser open [--browser <desktop-id>] <http-or-https-url>")
			}
			url := args[len(args)-1]
			if !validToolURL(url) {
				return nil, invalid("invalid browser URL")
			}
			if len(args) == 3 {
				if err := runToolProgram(ctx, "xdg-open", url); err != nil {
					return nil, fmt.Errorf("open browser: %w", err)
				}
			} else {
				if args[2] != "--browser" || !validToolAppID(args[3]) {
					return nil, invalid("invalid browser desktop ID")
				}
				id := args[3]
				if !strings.HasSuffix(id, ".desktop") {
					id += ".desktop"
				}
				app, err := findToolApp(ctx, id, hidden)
				if err != nil {
					return nil, err
				}
				if err := runToolProgram(ctx, "gio", "launch", app.path, url); err != nil {
					return nil, fmt.Errorf("open browser %q: %w", id, err)
				}
			}
			return map[string]any{"launch_started": url}, nil
		}
	case "system":
		switch args[1] {
		case "memory":
			if len(args) != 2 {
				return nil, invalid("usage: system memory")
			}
			return toolMemory(ctx, "/proc/meminfo")
		case "disk":
			if len(args) != 2 {
				return nil, invalid("usage: system disk")
			}
			return toolDisk(ctx, "/")
		case "disk-usage":
			var path string
			if len(args) == 2 {
				var err error
				path, err = os.UserHomeDir()
				if err != nil {
					return nil, fmt.Errorf("home directory: %w", err)
				}
			} else if len(args) == 3 && args[2] != "" && !strings.HasPrefix(args[2], "-") {
				path = args[2]
			} else if len(args) == 4 && args[2] == "--" && args[3] != "" {
				path = args[3]
			} else {
				return nil, invalid("usage: system disk-usage [--] [path]")
			}
			if !filepath.IsAbs(path) && cwd != "" {
				path = filepath.Join(cwd, path)
			}
			if !filepath.IsAbs(path) {
				return nil, invalid("disk usage path must be absolute")
			}
			if path = filepath.Clean(path); underHidden(path, hidden) {
				return nil, wire.NewError(wire.CodeDenied, "Oni cannot measure this folder for a shielded session, because the shield hides it.")
			}
			return toolDiskUsage(ctx, path, hidden)
		}
	case "desktop":
		if args[1] == "status" && len(args) == 2 {
			return map[string]any{"desktop": os.Getenv("XDG_CURRENT_DESKTOP"), "session_type": os.Getenv("XDG_SESSION_TYPE"), "wayland": os.Getenv("WAYLAND_DISPLAY") != "", "x11": os.Getenv("DISPLAY") != ""}, nil
		}
		if desktopVisualHandles(args[1:]) {
			return desktopVisualAction(ctx, args[1:])
		}
		return desktopAction(ctx, args[1:])
	}
	return nil, invalid(fmt.Sprintf("unsupported tool operation: %s", strings.Join(args[:2], " ")))
}

// ClientArgs resolves a relative disk-usage path against the caller's working
// directory before the request reaches the long-lived daemon.
func ClientArgs(args []string) ([]string, error) {
	if len(args) < 3 || args[0] != "system" || args[1] != "disk-usage" {
		return args, nil
	}
	index := 2
	if args[index] == "--" {
		index++
	}
	if index != len(args)-1 || args[index] == "" || (index == 2 && strings.HasPrefix(args[index], "-")) {
		return args, nil
	}
	path := args[index]
	if len(path) > 4096 || strings.IndexByte(path, 0) >= 0 {
		return nil, errors.New("invalid disk usage path")
	}
	if filepath.IsAbs(path) {
		return args, nil
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("disk usage path: %w", err)
	}
	if len(absolute) > 4096 {
		return nil, errors.New("invalid disk usage path")
	}
	resolved := append([]string(nil), args...)
	resolved[index] = absolute
	return resolved, nil
}

func validToolAppID(id string) bool {
	if id == "" || len(id) > 255 || id[0] == '-' || id[0] == '.' {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

func validToolURL(raw string) bool {
	if len(raw) == 0 || len(raw) > 4096 || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.Opaque == ""
}

func toolApplicationDirs() []string {
	var dirs []string
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(h, ".local", "share")
		}
	}
	if filepath.IsAbs(home) {
		dirs = append(dirs, filepath.Join(home, "applications"))
	}
	system := os.Getenv("XDG_DATA_DIRS")
	if system == "" {
		system = "/usr/local/share:/usr/share"
	}
	for _, dir := range filepath.SplitList(system) {
		if filepath.IsAbs(dir) {
			dirs = append(dirs, filepath.Join(dir, "applications"))
		}
	}
	return dirs
}

// scanToolApps observes XDG directory priority, including hidden entries that
// mask a lower-priority desktop file with the same ID. Nothing under a path
// in hidden is read, nor a desktop file whose link points into one.
func scanToolApps(ctx context.Context, hidden []string, visit func(toolApp) bool) (bool, error) {
	seen := make(map[string]bool)
	count := 0
	stopped := false
	for _, root := range toolApplicationDirs() {
		// Resolve only the application root: profile-managed roots may be
		// symlinks, but following directory entries would permit cycles.
		resolved, err := filepath.EvalSymlinks(root)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return false, fmt.Errorf("scan applications: %w", err)
		}
		if underHidden(root, hidden) || underHidden(resolved, hidden) {
			continue
		}
		root = resolved
		err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if walkErr != nil {
				if os.IsNotExist(walkErr) {
					return nil
				}
				return walkErr
			}
			if underHidden(path, hidden) {
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if entry.IsDir() {
				return nil
			}
			if entry.Type()&os.ModeSymlink != 0 && len(hidden) > 0 {
				if target, err := filepath.EvalSymlinks(path); err != nil || underHidden(target, hidden) {
					return nil
				}
			}
			if !(entry.Type().IsRegular() || entry.Type()&os.ModeSymlink != 0) || !strings.HasSuffix(entry.Name(), ".desktop") {
				return nil
			}
			count++
			if count > maxToolScan {
				stopped = true
				return filepath.SkipAll
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			id := strings.ReplaceAll(rel, string(filepath.Separator), "-")
			if !validToolAppID(id) || seen[id] {
				return nil
			}
			seen[id] = true
			app, ok := readToolDesktop(path, id)
			if ok && !visit(app) {
				stopped = true
				return filepath.SkipAll
			}
			return nil
		})
		if err != nil {
			return false, fmt.Errorf("scan applications: %w", err)
		}
		if stopped {
			break
		}
	}
	return stopped, nil
}

func readToolDesktop(path, id string) (toolApp, bool) {
	app := toolApp{ID: id, path: path}
	// Nonblocking open prevents a symlink to a FIFO or device from hanging
	// discovery; only regular files are ever read.
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return app, false
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxDesktopFile {
		return app, false
	}
	data, err := io.ReadAll(io.LimitReader(f, maxDesktopFile+1))
	if err != nil || len(data) > maxDesktopFile {
		return app, false
	}
	s := bufio.NewScanner(bytes.NewReader(data))
	inEntry, hidden, noDisplay, appType := false, false, false, ""
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if !inEntry || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "Name":
			app.Name = value
		case "Comment":
			app.Comment = value
		case "Exec":
			app.command = value
		case "Type":
			appType = value
		case "Hidden":
			hidden = strings.EqualFold(value, "true")
		case "NoDisplay":
			noDisplay = strings.EqualFold(value, "true")
		}
	}
	return app, s.Err() == nil && appType == "Application" && !hidden && !noDisplay && app.Name != ""
}

func listToolApps(ctx context.Context, query string, hidden []string) (toolApps, error) {
	result := toolApps{Apps: []toolApp{}}
	query = strings.ToLower(query)
	stopped, err := scanToolApps(ctx, hidden, func(app toolApp) bool {
		if query != "" && !strings.Contains(strings.ToLower(app.Name+" "+app.ID+" "+app.Comment), query) {
			return true
		}
		if len(result.Apps) == maxToolApps {
			return false
		}
		result.Apps = append(result.Apps, app)
		return true
	})
	if err != nil {
		return result, err
	}
	result.Truncated = stopped
	sort.Slice(result.Apps, func(i, j int) bool {
		return strings.ToLower(result.Apps[i].Name) < strings.ToLower(result.Apps[j].Name)
	})
	return result, nil
}

func findToolApp(ctx context.Context, id string, hidden []string) (toolApp, error) {
	var found toolApp
	stopped, err := scanToolApps(ctx, hidden, func(app toolApp) bool {
		if app.ID == id {
			found = app
			return false
		}
		return true
	})
	if err != nil {
		return found, err
	}
	if found.ID == "" {
		if stopped {
			return found, tooLarge("application scan limit exceeded")
		}
		return found, notFound(fmt.Sprintf("application %q not found", id))
	}
	return found, nil
}

func runToolProgram(ctx context.Context, name string, args ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// A desktop opener may itself become the application. Do not tie its
	// lifetime to the request or retain its output pipes after it starts.
	cmd := exec.Command(name, args...)
	cmd.Env = childEnv()
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func toolMemory(ctx context.Context, path string) (any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read memory: %w", err)
	}
	defer f.Close()
	values := map[string]uint64{}
	s := bufio.NewScanner(io.LimitReader(f, 64<<10))
	for s.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fields := strings.Fields(s.Text())
		if len(fields) < 3 || fields[2] != "kB" {
			continue
		}
		if fields[0] != "MemTotal:" && fields[0] != "MemAvailable:" {
			continue
		}
		n, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil || n > ^uint64(0)/1024 {
			return nil, errors.New("invalid memory information")
		}
		values[fields[0]] = n * 1024
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("read memory: %w", err)
	}
	total, okTotal := values["MemTotal:"]
	available, okAvailable := values["MemAvailable:"]
	if !okTotal || !okAvailable {
		return nil, errors.New("memory information unavailable")
	}
	return map[string]any{"total_bytes": total, "available_bytes": available}, nil
}

func toolDisk(ctx context.Context, path string) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return nil, fmt.Errorf("read disk: %w", err)
	}
	return map[string]any{"path": path, "total_bytes": stat.Blocks * uint64(stat.Bsize), "available_bytes": stat.Bavail * uint64(stat.Bsize)}, nil
}

type toolDiskEntry struct {
	Name  string `json:"name"`
	Bytes uint64 `json:"bytes"`
}

type toolDiskUsageResult struct {
	Path      string          `json:"path"`
	Entries   []toolDiskEntry `json:"entries"`
	Partial   bool            `json:"partial"`
	Reason    string          `json:"reason,omitempty"`
	Truncated bool            `json:"truncated"`
	Measure   string          `json:"measure"`
}

// toolDiskUsage leaves out every entry under a hidden path: it is neither
// listed nor counted in its parent's size.
func toolDiskUsage(ctx context.Context, path string, hidden []string) (any, error) {
	if len(path) > 4096 || strings.IndexByte(path, 0) >= 0 {
		return nil, invalid("invalid disk usage path")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// Open each component relative to its already-open parent so a concurrent
	// rename cannot replace a checked component with a followed symlink.
	const oPath = 0x200000 // Linux O_PATH
	fd, err := syscall.Open(string(filepath.Separator), oPath|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, diskPathError(err)
	}
	for _, component := range strings.Split(strings.TrimPrefix(absolute, string(filepath.Separator)), string(filepath.Separator)) {
		if component == "" {
			continue
		}
		next, openErr := syscall.Openat(fd, component, oPath|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		syscall.Close(fd)
		if openErr != nil {
			return nil, diskPathError(openErr)
		}
		fd = next
	}
	readFD, err := syscall.Openat(fd, ".", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	syscall.Close(fd)
	if err != nil {
		return nil, diskPathError(err)
	}
	root := os.NewFile(uintptr(readFD), absolute)
	defer root.Close()
	scanCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	result := toolDiskUsageResult{Path: absolute, Entries: []toolDiskEntry{}, Measure: "logical file bytes; symlinks excluded; hard links counted per entry"}
	count := 0
	markPartial := func(reason string) {
		result.Partial = true
		if result.Reason == "" {
			if len(reason) > 512 {
				reason = reason[:512]
			}
			result.Reason = reason
		}
	}
	var walk func(*os.File, string, os.DirEntry, int) (uint64, bool)
	walk = func(parent *os.File, at string, entry os.DirEntry, depth int) (uint64, bool) {
		if underHidden(at, hidden) {
			return 0, false
		}
		if scanCtx.Err() != nil {
			markPartial("scan deadline reached")
			return 0, true
		}
		count++
		if count > 10000 {
			markPartial("scan entry limit reached")
			return 0, true
		}
		fd, err := syscall.Openat(int(parent.Fd()), entry.Name(), oPath|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if err != nil {
			markPartial(partialReason(err))
			return 0, true
		}
		defer syscall.Close(fd)
		var stat syscall.Stat_t
		if err := syscall.Fstat(fd, &stat); err != nil {
			markPartial(partialReason(err))
			return 0, true
		}
		switch stat.Mode & syscall.S_IFMT {
		case syscall.S_IFLNK:
			return 0, false
		case syscall.S_IFREG:
			return uint64(stat.Size), true
		case syscall.S_IFDIR:
		default:
			return 0, true
		}
		if depth >= 128 {
			markPartial("scan depth limit reached")
			return 0, true
		}
		readFD, err := syscall.Openat(fd, ".", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
		if err != nil {
			markPartial(partialReason(err))
			return 0, true
		}
		dir := os.NewFile(uintptr(readFD), entry.Name())
		defer dir.Close()
		var size uint64
		for {
			if scanCtx.Err() != nil {
				markPartial("scan deadline reached")
				break
			}
			children, readErr := dir.ReadDir(128)
			for _, child := range children {
				childSize, _ := walk(dir, filepath.Join(at, child.Name()), child, depth+1)
				size += childSize
				if count > 10000 || scanCtx.Err() != nil {
					break
				}
			}
			if count > 10000 || scanCtx.Err() != nil {
				break
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				markPartial(partialReason(readErr))
				break
			}
		}
		return size, true
	}
	for {
		if scanCtx.Err() != nil {
			markPartial("scan deadline reached")
			break
		}
		children, readErr := root.ReadDir(128)
		for _, child := range children {
			size, include := walk(root, filepath.Join(absolute, child.Name()), child, 0)
			if include {
				result.Entries = append(result.Entries, toolDiskEntry{Name: child.Name(), Bytes: size})
			}
			if count > 10000 || scanCtx.Err() != nil {
				break
			}
		}
		if count > 10000 || scanCtx.Err() != nil {
			break
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			markPartial(partialReason(readErr))
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sort.Slice(result.Entries, func(i, j int) bool {
		if result.Entries[i].Bytes == result.Entries[j].Bytes {
			return result.Entries[i].Name < result.Entries[j].Name
		}
		return result.Entries[i].Bytes > result.Entries[j].Bytes
	})
	if len(result.Entries) > 20 {
		result.Entries = result.Entries[:20]
		result.Truncated = true
	}
	return result, nil
}
