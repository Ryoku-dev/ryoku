package agentdesktop

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	wm "ryoku-wm"
)

var (
	desktopID  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,190}\.desktop$`)
	appID      = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,190}$`)
	targetName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:@+-]{0,190}$`)
	elementRef = regexp.MustCompile(`^e[0-9]{1,4}$`)
	identifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,79}(/[a-zA-Z0-9][a-zA-Z0-9_.-]{0,79})?$`)
)

func cleanLabel(text string) string {
	var out strings.Builder
	for _, r := range text {
		if out.Len() >= 240 {
			break
		}
		// "Send\nnow" is two words
		if r == '\n' || r == '\r' || r == '\t' {
			r = ' '
		}
		if !unicode.IsControl(r) && !unicode.In(r, unicode.Cf) {
			out.WriteRune(r)
		}
	}
	return strings.TrimSpace(out.String())
}

func (op operation) resolve(ctx context.Context, client *wm.Client, args []string) (preview, []string, error) {
	request := preview{Operation: op.ID, Label: op.Label, Access: op.Access, Target: "Ryoku desktop"}
	if len(args) != len(op.Arguments) {
		names := []string{op.ID}
		for _, param := range op.Arguments {
			names = append(names, "<"+param.Name+">")
		}
		return request, nil, fmt.Errorf("expected %s", strings.Join(names, " "))
	}

	var state wm.Snapshot
	if slices.ContainsFunc(op.Arguments, func(p parameter) bool {
		return p.Type == "window-id" || p.Type == "workspace-id" || p.Type == "output-name"
	}) {
		var err error
		state, err = client.StateContext(ctx)
		if err != nil {
			return request, nil, err
		}
	}
	argv := slices.Clone(args)
	var targets, detail []string
	for i, param := range op.Arguments {
		value, target, err := resolveParameter(param, argv[i], state)
		if err != nil {
			return request, nil, fmt.Errorf("%s: %w", param.Name, err)
		}
		argv[i] = value
		if target != "" {
			targets = append(targets, target)
		} else {
			detail = append(detail, param.Name+" = "+value)
		}
	}
	if len(targets) > 0 {
		request.Target = strings.Join(targets, " → ")
	}
	request.Detail = strings.Join(detail, " · ")
	if op.ID == "output.focus" || op.ID == "window.move-output" {
		index := len(argv) - 1
		active := slices.IndexFunc(state.Workspaces, func(workspace wm.Workspace) bool {
			return workspace.Output == argv[index] && workspace.Active
		})
		if active < 0 {
			return request, nil, fmt.Errorf("no active workspace on output %q", argv[index])
		}
		argv[index] = state.Workspaces[active].ID
		request.Detail = "Workspace " + argv[index]
	}
	if op.ID == "audio.volume" {
		argv[0] += "%"
	}
	if op.ID == "audio.mute" {
		if argv[0] == "on" {
			argv[0] = "1"
		} else {
			argv[0] = "0"
		}
	}
	return request, argv, nil
}

func resolveParameter(param parameter, value string, state wm.Snapshot) (string, string, error) {
	if value == "" || len(value) > 4096 || strings.ContainsFunc(value, unicode.IsControl) {
		return "", "", fmt.Errorf("enter a valid %s", param.Type)
	}
	switch param.Type {
	case "window-id":
		for _, window := range state.Windows {
			if window.ID == value {
				label := cleanLabel(window.Title)
				if label == "" {
					label = cleanLabel(window.AppID)
				}
				if label == "" {
					label = "Window"
				}
				return value, fmt.Sprintf("%s (%s)", label, value), nil
			}
		}
		return "", "", fmt.Errorf("no window with ID %q in current state", value)
	case "workspace-id":
		for _, space := range state.Workspaces {
			if space.ID == value {
				label := "Workspace " + value
				if name := cleanLabel(space.Name); name != "" && name != value {
					label = fmt.Sprintf("%s (%s)", name, label)
				}
				return value, label, nil
			}
		}
		return "", "", fmt.Errorf("no workspace with ID %q in current state", value)
	case "output-name":
		for _, output := range state.Outputs {
			if output.Name == value {
				return value, value, nil
			}
		}
		return "", "", fmt.Errorf("no output named %q in current state", value)
	case "choice":
		if !slices.Contains(param.Choices, value) {
			return "", "", fmt.Errorf("choose %s", strings.Join(param.Choices, ", "))
		}
	case "pid", "unix-ms":
		bits := 64
		if param.Type == "pid" {
			bits = 32
		}
		n, err := strconv.ParseInt(value, 10, bits)
		if err != nil || n <= 0 {
			return "", "", fmt.Errorf("enter a positive %s", param.Type)
		}
		return strconv.FormatInt(n, 10), "", nil
	case "name":
		if !targetName.MatchString(value) {
			return "", "", fmt.Errorf("use a name exactly as RyoManager lists it")
		}
		return value, value, nil
	case "nice":
		n, err := strconv.Atoi(value)
		if err != nil || n < -20 || n > 19 {
			return "", "", fmt.Errorf("enter a number from -20 to 19")
		}
		return strconv.Itoa(n), "", nil
	case "coordinate", "size", "percent":
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || (param.Type == "size" && n < 1) || (param.Type == "percent" && (n < 0 || n > 100)) {
			return "", "", fmt.Errorf("enter a valid %s", param.Type)
		}
		return strconv.FormatInt(n, 10), "", nil
	case "refresh-rate":
		hz, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(hz) || math.IsInf(hz, 0) || hz <= 0 {
			return "", "", fmt.Errorf("enter a positive refresh rate in Hz")
		}
		return strconv.FormatFloat(hz, 'f', -1, 64), "", nil
	case "desktop-id":
		if !desktopID.MatchString(value) {
			return "", "", fmt.Errorf("use a desktop ID from agent state apps")
		}
		return value, value, nil
	case "application-id":
		if !appID.MatchString(value) {
			return "", "", fmt.Errorf("use an application ID from the dock or desktop state")
		}
		return value, value, nil
	case "identifier":
		if !identifier.MatchString(value) {
			return "", "", fmt.Errorf("enter a valid desktop identifier")
		}
	case "count":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 50 {
			return "", "", fmt.Errorf("enter a count from 1 to 50")
		}
		return strconv.Itoa(n), "", nil
	case "keys":
		if len(value) > 64 {
			return "", "", fmt.Errorf("a shortcut is at most 64 characters")
		}
		return value, value, nil
	case "element":
		if !elementRef.MatchString(value) {
			return "", "", fmt.Errorf("use a ref such as e12 from ui.snapshot")
		}
		return value, value, nil
	case "text":
		return value, "", nil
	case "query":
		query := strings.TrimSpace(value)
		if query == "" || len(query) > 240 {
			return "", "", fmt.Errorf("enter a track or artist under 240 characters")
		}
		return query, query, nil
	case "absolute-path", "local-file":
		if !filepath.IsAbs(value) {
			return "", "", fmt.Errorf("use an absolute local path")
		}
		if param.Type == "local-file" {
			info, err := os.Stat(value)
			if err != nil || !info.Mode().IsRegular() {
				return "", "", fmt.Errorf("no regular file at %q", value)
			}
		}
		return value, value, nil
	}
	return value, "", nil
}
