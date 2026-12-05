package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

var desktopPython = "python3"

// desktopActionMutates is deliberately fail-closed for unknown commands.
func desktopActionMutates(args []string) bool {
	return len(args) == 0 || (args[0] != "status" && args[0] != "list" && args[0] != "tree")
}

// desktopAction uses the session's AT-SPI accessibility bus. Paths are child
// indexes relative to an application, written as dot-separated decimal numbers;
// "root" names the application itself. Names and roles are checked again before
// an action so a stale index cannot silently target a different control.
func desktopAction(ctx context.Context, args []string) (any, error) {
	if len(args) == 0 {
		return nil, errors.New("usage: desktop list | tree <app-index> <app-name> [path] | action <app-index> <app-name> <path> <role> <name> <action-name> | text <app-index> <app-name> <path> <role> <name> <text>")
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return nil, errors.New("usage: desktop list")
		}
	case "tree":
		if len(args) != 3 && len(args) != 4 {
			return nil, errors.New("usage: desktop tree <app-index> <app-name> [path]")
		}
	case "action", "text":
		if len(args) != 7 {
			return nil, fmt.Errorf("usage: desktop %s <app-index> <app-name> <path> <role> <name> <%s>", args[0], map[bool]string{true: "action-name", false: "text"}[args[0] == "action"])
		}
	default:
		return nil, fmt.Errorf("unknown desktop operation %q", args[0])
	}
	if len(args) > 1 {
		if _, err := desktopIndex(args[1]); err != nil {
			return nil, fmt.Errorf("invalid application index: %w", err)
		}
		if args[2] == "" {
			return nil, errors.New("application name must not be empty")
		}
	}
	if len(args) > 3 {
		if err := desktopPath(args[3]); err != nil {
			return nil, err
		}
	}
	if (args[0] == "action" || args[0] == "text") && (args[4] == "" || (args[0] == "action" && args[6] == "")) {
		return nil, errors.New("role and action name must not be empty")
	}
	if args[0] == "text" && len(args[6]) > 16384 {
		return nil, errors.New("text exceeds 16384 bytes")
	}
	payload, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, desktopPython, "-c", desktopATSPIProgram)
	cmd.Stdin = bytes.NewReader(payload)
	var out, stderr limitedToolOutput
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		detail := strings.TrimSpace(stderr.buf.String())
		if strings.Contains(detail, "No module named 'gi'") || strings.Contains(detail, "Namespace Atspi not available") {
			return nil, fmt.Errorf("desktop accessibility requires Python with PyGObject and AT-SPI 2: %s", detail)
		}
		return nil, fmt.Errorf("desktop accessibility failed: %s (%w)", detail, err)
	}
	if out.truncated {
		return nil, errors.New("desktop accessibility response exceeded output limit")
	}
	var result any
	if err := json.Unmarshal(out.buf.Bytes(), &result); err != nil {
		return nil, fmt.Errorf("invalid desktop accessibility response: %w", err)
	}
	return result, nil
}

func desktopIndex(s string) (int, error) {
	if s == "" || len(s) > 6 {
		return 0, errors.New("expected a nonnegative decimal index")
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errors.New("expected a nonnegative decimal index")
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	return n, nil
}

func desktopPath(path string) error {
	if path == "root" {
		return nil
	}
	parts := strings.Split(path, ".")
	if len(parts) > 16 {
		return errors.New("desktop path exceeds 16 levels")
	}
	for _, p := range parts {
		if _, err := desktopIndex(p); err != nil {
			return fmt.Errorf("invalid desktop path: %w", err)
		}
	}
	return nil
}

// The helper exists only for the duration of a request. It reads names, roles
// and supported actions, never text contents, screenshots, or the clipboard.
const desktopATSPIProgram = `
import json, sys
try:
 import gi
 gi.require_version('Atspi', '2.0')
 from gi.repository import Atspi
 args = json.load(sys.stdin)
 Atspi.init()
 desktop = Atspi.get_desktop(0)
 if desktop is None:
  raise RuntimeError('AT-SPI desktop is unavailable')
 def clip(s):
  return (s or '')[:160]
 def child(obj, i):
  if i < 0 or i >= obj.get_child_count():
   raise RuntimeError('stale or invalid accessibility path')
  result = obj.get_child_at_index(i)
  if result is None:
   raise RuntimeError('accessibility object is unavailable')
  return result
 def desc(obj, path):
  role = obj.get_role_name() or ''
  name = obj.get_name() or ''
  # An abbreviated identity is not safe to feed back into a mutation.
  if len(role) > 160 or len(name) > 160:
   raise RuntimeError('accessibility identity exceeds 160 characters')
  actions = []
  a = obj.get_action_iface()
  if a:
   for i in range(min(a.get_n_actions(), 16)):
    actions.append(clip(a.get_action_name(i)))
  return {'path':path, 'role':role, 'name':name, 'actions':actions}
 if args[0] == 'list':
  apps = []
  count = desktop.get_child_count()
  for i in range(min(count, 50)):
   app = child(desktop, i)
   apps.append({'index':i, 'name':clip(app.get_name()), 'window_count':app.get_child_count()})
  result = {'applications':apps, 'truncated':count > 50}
 else:
  app = child(desktop, int(args[1]))
  if app.get_name() != args[2]:
   raise RuntimeError('application identity changed; list applications again')
  path = args[3] if len(args) > 3 else 'root'
  obj = app
  if path != 'root':
   for part in path.split('.'):
    obj = child(obj, int(part))
  if args[0] == 'tree':
   nodes = []
   pending = [(obj, path, 0)]
   truncated = False
   while pending and len(nodes) < 60:
    node, p, depth = pending.pop()
    item = desc(node, p)
    n = node.get_child_count()
    item['child_count'] = n
    nodes.append(item)
    if depth >= 4:
     truncated = truncated or n > 0
     continue
    take = min(n, 60 - len(nodes) - len(pending))
    truncated = truncated or take < n
    for i in range(take - 1, -1, -1):
     pending.append((child(node, i), str(i) if p == 'root' else p + '.' + str(i), depth + 1))
   result = {'nodes':nodes, 'truncated':truncated or bool(pending)}
  else:
   if obj.get_role_name() != args[4] or (obj.get_name() or '') != args[5]:
    raise RuntimeError('control identity changed; inspect the tree again')
   if args[0] == 'action':
    iface = obj.get_action_iface()
    if not iface:
     raise RuntimeError('control does not support accessible actions')
    matches = [i for i in range(iface.get_n_actions()) if iface.get_action_name(i) == args[6]]
    if len(matches) != 1:
     raise RuntimeError('action unavailable or ambiguous')
    if not iface.do_action(matches[0]):
     raise RuntimeError('application rejected the accessible action')
   else:
    iface = obj.get_editable_text_iface()
    if not iface:
     raise RuntimeError('control does not support accessible text editing')
    if not iface.set_text_contents(args[6]):
     raise RuntimeError('application rejected the text')
   result = {'ok':True}
 print(json.dumps(result, ensure_ascii=True))
except Exception as exc:
 print(str(exc), file=sys.stderr)
 sys.exit(1)
`
