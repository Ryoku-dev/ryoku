#!/usr/bin/env python3
# onid's desktop accessibility helper. onid runs it once per request with one
# JSON request on standard input; it prints one JSON reply and exits.
#
# Parts of this program are ported from Orca's Linux computer-use bridge
# (resources/computer-use-linux/runtime.py, https://github.com/stablyai/orca),
# Copyright (c) Stably AI, MIT licence: the tree rendering and its noise
# control (render_accessibility_tree, suppress_children, text summaries,
# browser tab compaction), element records and signatures, secure-field
# redaction and the password-manager blocklist, the preferred action and
# selection fallbacks, text insertion with readback, and scrolling without the
# pointer. The rest, and the reply shapes, are Oni's own.
#
# Replies are {"ok": true, ...} or {"ok": false, "code": <code>}. A code is
# one of CODES; onid owns every sentence a person or a model reads, so this
# program never sends text of its own for a failure it expected. Anything
# unexpected goes to standard error, which onid keeps in its own log only.

import json
import re
import sys
import time

# Set by main() from gi.repository, or by tests with a stand-in.
Atspi = None

MAX_NODES = 1200
MAX_DEPTH = 64
TEXT_LIMIT = 500
NAME_LIMIT = 2000
MAX_APPS = 50
QUERY_SCAN_FACTOR = 4
ATSPI_METHOD_TIMEOUT_MS = 800
ATSPI_STARTUP_TIMEOUT_MS = 15000
MAX_SCROLL_BAR_SIBLINGS = 8
MAX_SCROLL_PAGES = 10
SCROLL_SETTLE_SECONDS = 1.0
GEOMETRY_BUDGET_SECONDS = 3.0

# Password managers are never read or driven, whatever the person allowed.
BLOCKED_APP_FRAGMENTS = ("1password", "bitwarden", "dashlane", "lastpass", "nordpass", "proton pass", "keepass")

CODES = {
    "app_not_found", "app_blocked", "window_not_found", "element_not_found", "element_not_enabled",
    "action_not_supported", "value_not_settable", "text_not_insertable", "verification_failed",
    "bus_unavailable", "invalid_request",
}


class Failure(Exception):
    def __init__(self, code):
        Exception.__init__(self, code)
        self.code = code


def attempt(fn, fallback=None):
    try:
        value = fn()
        return fallback if value is None else value
    except Exception:
        return fallback


def children(node):
    count = int(attempt(node.get_child_count, 0) or 0)
    for index in range(count):
        child = attempt(lambda i=index: node.get_child_at_index(i))
        if child is not None:
            yield index, child


def name_of(node):
    return str(attempt(node.get_name, "") or "")


def role_of(node):
    return str(attempt(node.get_role_name, "") or "")


def pid_of(node):
    return int(attempt(node.get_process_id, 0) or 0)


def accessible_id(node):
    return str(attempt(node.get_accessible_id, "") or "")


def state_set_of(node):
    return attempt(node.get_state_set)


def has(state_set, name, default=False):
    state = getattr(Atspi.StateType, name, None)
    if state_set is None or state is None:
        return default
    return bool(attempt(lambda: state_set.contains(state), default))


def has_state(node, name):
    return has(state_set_of(node), name)


def toolkit_kind(app):
    name = str(attempt(app.get_toolkit_name, "") or "").lower()
    if name == "gtk":
        major = re.match(r"\d+", str(attempt(app.get_toolkit_version, "") or ""))
        return None if major is None else ("gtk3" if int(major.group()) < 4 else "gtk4")
    return name or None


# --- geometry ---------------------------------------------------------------

def extents(node, coord_type):
    component = attempt(node.get_component_iface)
    if component is None:
        return None
    rect = attempt(lambda: Atspi.Component.get_extents(component, coord_type))
    if rect is None or rect.width <= 0 or rect.height <= 0 or rect.x <= -(1 << 30) or rect.y <= -(1 << 30):
        return None
    return (float(rect.x), float(rect.y), float(rect.width), float(rect.height))


class Placement:
    """Frames relative to the window's own accessible frame.

    GTK 4 reports SCREEN extents of [0, 0, w, h] for nearly every node, so its
    frames come from WINDOW extents; other toolkits from SCREEN extents. Both
    are taken relative to the window's frame in the same coordinates, which is
    all onid needs: it places the window on screen from the window manager.
    """

    def __init__(self, app, window):
        self.window = window
        self.coord = Atspi.CoordType.WINDOW if toolkit_kind(app) == "gtk4" else Atspi.CoordType.SCREEN
        self.base = extents(window, self.coord)
        # Every frame is a round trip to the app; a slow app gets lines
        # without frames rather than a request that times out.
        self.deadline = time.monotonic() + GEOMETRY_BUDGET_SECONDS

    def frame(self, node):
        if self.base is None:
            return None
        if node is not self.window and time.monotonic() > self.deadline:
            return None
        rect = self.base if node is self.window else extents(node, self.coord)
        if rect is None:
            return None
        return {"x": rect[0] - self.base[0], "y": rect[1] - self.base[1], "width": rect[2], "height": rect[3]}

    def window_block(self):
        """The window's frame size and the box its direct children cover.

        A toolkit that draws its own decorations counts their shadow in the
        frame; the box the children cover is then what the window manager
        calls the window, and onid matches it by size.
        """
        size = None if self.base is None else {"width": self.base[2], "height": self.base[3]}
        box = None
        for _, child in children(self.window):
            rect = self.frame(child)
            if rect is None:
                continue
            if box is None:
                box = [rect["x"], rect["y"], rect["x"] + rect["width"], rect["y"] + rect["height"]]
            else:
                box = [min(box[0], rect["x"]), min(box[1], rect["y"]),
                       max(box[2], rect["x"] + rect["width"]), max(box[3], rect["y"] + rect["height"])]
        content = None if box is None else {"x": box[0], "y": box[1], "width": box[2] - box[0], "height": box[3] - box[1]}
        return size, content


# --- applications and windows ----------------------------------------------

def desktop_apps():
    desktop = Atspi.get_desktop(0)
    if desktop is None:
        raise Failure("bus_unavailable")
    for _, app in children(desktop):
        if name_of(app):
            yield app


def windows_for(app):
    result = []
    for index, child in children(app):
        role = role_of(child).lower()
        if role in ("frame", "window", "dialog", "alert", "file chooser") or extents(child, Atspi.CoordType.SCREEN) is not None:
            result.append((index, child))
    return result


def blocked(app):
    names = [name_of(app).lower()] + [name_of(window).lower() for _, window in windows_for(app)]
    return any(fragment in value for fragment in BLOCKED_APP_FRAGMENTS for value in names)


def app_matches(app, query):
    needle = str(query or "").strip().lower()
    if not needle:
        return False
    if needle.startswith("pid:"):
        return needle[4:].isdigit() and int(needle[4:]) > 0 and pid_of(app) == int(needle[4:])
    if name_of(app).lower() == needle:
        return True
    names = [name_of(app).lower()] + [name_of(window).lower() for _, window in windows_for(app)]
    return any(needle in value for value in names)


def find_app(query):
    """The app named by query: an exact name first, then a part of a name or title."""
    apps = list(desktop_apps())
    exact = [app for app in apps if name_of(app).lower() == str(query or "").strip().lower()]
    for app in exact + [app for app in apps if app not in exact]:
        if app_matches(app, query):
            if blocked(app):
                raise Failure("app_blocked")
            return app
    raise Failure("app_not_found")


def choose_window(app, index=None):
    windows = windows_for(app)
    if not windows:
        raise Failure("window_not_found")
    if index is not None:
        for item in windows:
            if item[0] == int(index):
                return item
        raise Failure("window_not_found")
    for name in ("ACTIVE", "SHOWING"):
        for item in windows:
            if has_state(item[1], name):
                return item
    return windows[0]


def app_json(app):
    return {"name": name_of(app)[:NAME_LIMIT], "pid": pid_of(app), "toolkit": toolkit_kind(app) or ""}


def window_json(app, index, window):
    placement = Placement(app, window)
    size, content = placement.window_block()
    states = state_set_of(window)
    return {
        "index": index,
        "role": role_of(window),
        "title": name_of(window)[:NAME_LIMIT],
        "size": size,
        "content": content,
        "active": has(states, "ACTIVE"),
        "showing": has(states, "SHOWING"),
    }


def apps_reply(_request):
    apps = []
    total = 0
    for app in desktop_apps():
        windows = windows_for(app)
        if not windows:
            continue
        total += 1
        if len(apps) < MAX_APPS:
            item = app_json(app)
            item["windows"] = len(windows)
            item["blocked"] = blocked(app)
            apps.append(item)
    return {"ok": True, "apps": apps, "truncated": total > MAX_APPS}


def windows_reply(request):
    app = find_app(request.get("app"))
    return {"ok": True, "app": app_json(app), "windows": [window_json(app, i, w) for i, w in windows_for(app)]}


# --- element records ---------------------------------------------------------

NOISY_ACTIONS = {"click", "press", "show default ui", "show alternate ui", "show menu", "scroll to visible", "raise"}
TEXT_ROLES = {"label", "static", "static text", "text", "link"}
WRAPPER_ROLES = {"panel", "filler", "unknown", "section"}
COMPACT_ROLES = {"button", "check box", "checkbox", "combo box", "heading", "link", "menu item", "page tab",
                 "push button", "radio button", "toggle button"}


def action_labels(node):
    labels = []
    count = int(attempt(node.get_n_actions, 0) or 0)
    for index in range(min(count, 32)):
        label = str(attempt(lambda i=index: node.get_action_name(i), "") or "")
        description = str(attempt(lambda i=index: node.get_action_description(i), "") or "")
        value = (label or description)[:80]
        if value and value not in labels:
            labels.append(value)
    return labels


def meaningful_actions(actions):
    return [action for action in actions if action.strip().lower() not in NOISY_ACTIONS]


def sanitize(value):
    return " ".join(str(value or "").replace("\r", " ").replace("\n", " ").split())


def text_iface(node):
    return attempt(node.get_text_iface)


def is_text_node(node):
    result = attempt(node.is_text)
    return bool(result) if result is not None else text_iface(node) is not None


def is_secure(node):
    role = role_of(node).lower()
    label = " ".join([role, name_of(node).lower(), accessible_id(node).lower()])
    terms = ("password", "passcode", "passphrase", "secret", "one-time code", "verification code", "security code")
    if any(term in label for term in terms) or re.search(r"(^|[^a-z0-9])pin([^a-z0-9]|$)", label):
        return True
    return has_state(node, "PROTECTED")


def string_value(node):
    if is_secure(node):
        return "[redacted]"
    if is_text_node(node):
        iface = text_iface(node)
        count = int(attempt(lambda: Atspi.Text.get_character_count(iface), 0) or 0) if iface is not None else 0
        if count > 0:
            value = str(attempt(lambda: Atspi.Text.get_text(iface, 0, min(count, TEXT_LIMIT)), "") or "")
            return value + ("..." if count > TEXT_LIMIT else "")
    value_iface = attempt(node.get_value_iface)
    if value_iface is not None:
        current = attempt(lambda: Atspi.Value.get_current_value(value_iface))
        if current is not None:
            return ("%g" % current) if isinstance(current, float) else str(current)
    return ""


def states_of(node):
    state_set = state_set_of(node)
    found = []
    # A toolkit sets ENABLED and SENSITIVE on usable nodes; one whose states
    # cannot be read is not called disabled.
    usable = [getattr(Atspi.StateType, name, None) for name in ("ENABLED", "SENSITIVE")]
    if state_set is not None and None not in usable and not any(has(state_set, name, True) for name in ("ENABLED", "SENSITIVE")):
        found.append("disabled")
    for name, word in (("FOCUSED", "focused"), ("SELECTED", "selected"), ("CHECKED", "checked"),
                       ("PRESSED", "pressed"), ("EDITABLE", "editable")):
        if has(state_set, name):
            found.append(word)
    if has(state_set, "EXPANDABLE"):
        found.append("expanded" if has(state_set, "EXPANDED") else "collapsed")
    return found


def record(node, path, depth):
    return {
        "path": list(path),
        "depth": depth,
        "role": role_of(node),
        "name": name_of(node)[:NAME_LIMIT],
        "id": accessible_id(node)[:NAME_LIMIT],
        "value": string_value(node),
        "states": states_of(node),
        "actions": action_labels(node),
        "frame": None,
    }


def formatted_value(role_key, title, value):
    clean = sanitize(value)
    if not clean or clean == title:
        return ""
    if role_key in {"label", "static", "static text", "text", "entry", "text entry"}:
        return " " + clean
    return ", Value: " + clean


def suppress_children(role_key, title, value):
    return bool(title or sanitize(value)) and role_key in COMPACT_ROLES


def text_snippets(node, limit=6, max_depth=3):
    values, seen = [], set()

    def collect(candidate, depth):
        if len(values) >= limit or depth > max_depth:
            return
        if role_of(candidate).lower() in TEXT_ROLES:
            for raw in (name_of(candidate), string_value(candidate)):
                value = sanitize(raw)
                if value and value not in seen:
                    seen.add(value)
                    values.append(value[:80])
                    if len(values) >= limit:
                        return
        for _, child in children(candidate):
            collect(child, depth + 1)
            if len(values) >= limit:
                return

    collect(node, 0)
    return values


def plain_text_subtree(node, max_depth=4):
    saw_text = [False]
    allowed = WRAPPER_ROLES | TEXT_ROLES | {"image"}

    def visit(candidate, depth):
        if depth > max_depth:
            return False
        role = role_of(candidate).lower()
        if role not in allowed:
            return False
        if role in TEXT_ROLES:
            saw_text[0] = True
        if meaningful_actions(action_labels(candidate)):
            return False
        return all(visit(child, depth + 1) for _, child in children(candidate))

    return visit(node, 0) and saw_text[0]


def line_text(item, summary):
    """Everything on an element's tree line after its index."""
    role_key = item["role"].lower()
    title = sanitize(item["name"] or item["id"])
    traits = " (" + ", ".join(item["states"]) + ")" if item["states"] else ""
    line = (item["role"] + traits + " " + title).rstrip()
    line += formatted_value(role_key, title, item["value"])
    if summary and summary != title:
        line += ", Text: " + sanitize(summary)
    actions = meaningful_actions(item["actions"])
    if actions:
        line += ", Secondary Actions: " + ", ".join(" ".join(a.replace("_", " ").split()) for a in actions)
    return line


def is_browser_app(app):
    tokens = set(re.split(r"[^a-z0-9]+", name_of(app).lower()))
    return not tokens.isdisjoint({"brave", "chrome", "chromium", "edge", "msedge", "firefox", "librewolf",
                                   "opera", "vivaldi", "zen", "floorp", "waterfox", "epiphany", "falkon"})


def render(root, root_path, placement, max_nodes, compact_tabs):
    """Walks the tree depth first into items: elements and "more" markers.

    An element is a record plus its line text; a marker says how many
    children of the element above it were cut by the node limit, so the
    reader can read that subtree on its own.
    """
    items = []
    count = [0]
    truncation = {"truncated": False, "maxNodes": max_nodes, "maxDepth": MAX_DEPTH, "maxDepthReached": False}

    def walk_children(child_items, depth, path):
        for position, (child_index, child) in enumerate(child_items):
            if count[0] >= max_nodes or depth > MAX_DEPTH:
                truncation["truncated"] = True
                if depth > MAX_DEPTH:
                    truncation["maxDepthReached"] = True
                items.append({"more": len(child_items) - position, "depth": depth})
                return
            walk(child, depth, path + [child_index])

    def walk(node, depth, path):
        item = record(node, path, depth)
        role_key = item["role"].lower()
        title = item["name"] or item["id"]
        suppressed = suppress_children(role_key, title, item["value"])
        child_items = [] if suppressed else list(children(node))
        summary = None
        if role_key in WRAPPER_ROLES and not item["name"] and not item["value"]:
            values = text_snippets(node, limit=8, max_depth=4)
            if len(values) >= 2 and plain_text_subtree(node):
                summary = " ".join(values)
        elif role_key in {"row", "table row", "list item"}:
            summary = " ".join(text_snippets(node)) or None
        # Empty wrappers with at most one child add a level and nothing else.
        if (role_key in WRAPPER_ROLES and not (item["name"] or item["id"] or item["value"])
                and not meaningful_actions(item["actions"]) and summary is None and len(child_items) <= 1
                and node is not root):
            walk_children(child_items, depth, path)
            return
        item["frame"] = placement.frame(node)
        item["text"] = line_text(item, summary)
        items.append(item)
        count[0] += 1
        if summary is not None and role_key in WRAPPER_ROLES or suppressed:
            return
        start = len(items)
        walk_children(child_items, depth + 1, path)
        if compact_tabs:
            compact_browser_tabs(items, start, depth + 1)

    walk(root, 0, root_path)
    return items, truncation


def compact_browser_tabs(items, start, depth):
    """Leaves only the selected tab when a browser shows ten or more."""
    tabs = [i for i in range(start, len(items))
            if items[i].get("depth") == depth and "path" in items[i]
            and items[i]["role"].lower() in ("page tab", "tab item", "tab")]
    if len(tabs) < 10:
        return
    active = [i for i in tabs if "selected" in items[i]["states"]]
    if not active:
        return
    omitted = [i for i in tabs if i not in active]
    # Each omitted tab takes its subtree with it.
    drop = set()
    for i in omitted:
        drop.add(i)
        j = i + 1
        while j < len(items) and items[j].get("depth", 0) > depth:
            drop.add(j)
            j += 1
    first = omitted[0]
    kept = [item for i, item in enumerate(items[start:], start) if i not in drop]
    marker_at = sum(1 for i in range(start, first) if i not in drop)
    kept.insert(marker_at, {"tabs_omitted": len(omitted), "depth": depth})
    items[start:] = kept


def filter_query(items, query, max_nodes):
    """Keeps elements whose line holds query, with their ancestors for context."""
    needle = query.lower()
    keep = set()
    stack = []
    for i, item in enumerate(items):
        if "path" not in item:
            continue
        while stack and items[stack[-1]]["depth"] >= item["depth"]:
            stack.pop()
        stack.append(i)
        if needle in item["text"].lower() or needle in sanitize(item["name"]).lower():
            keep.update(stack)
    kept = [items[i] for i in sorted(keep)]
    truncated = len(kept) > max_nodes
    return kept[:max_nodes], truncated


def first_descendant(root, predicate, limit=MAX_NODES):
    stack, seen = [(root, 0)], 0
    while stack and seen < limit:
        node, depth = stack.pop()
        seen += 1
        if predicate(node):
            return node
        if depth < MAX_DEPTH:
            for _, child in reversed(list(children(node))):
                stack.append((child, depth + 1))
    return None


def focused_node(window):
    return first_descendant(window, lambda candidate: has_state(candidate, "FOCUSED"))


def selected_text(node):
    iface = text_iface(node) if node is not None and is_text_node(node) else None
    if iface is None or is_secure(node):
        return None
    selections = attempt(lambda: Atspi.Text.get_n_selections(iface), 0) or 0
    if selections < 1:
        return None
    selection = attempt(lambda: Atspi.Text.get_selection(iface, 0))
    if selection is None or selection.end_offset <= selection.start_offset:
        return None
    end = min(selection.end_offset, selection.start_offset + TEXT_LIMIT)
    return attempt(lambda: Atspi.Text.get_text(iface, selection.start_offset, end))


def find_by_path(app, path):
    node = app
    for index in path or []:
        node = dict(children(node)).get(int(index))
        if node is None:
            return None
    return node


def same_signature(node, saved):
    return (role_of(node) == str(saved.get("role") or "")
            and name_of(node)[:NAME_LIMIT] == str(saved.get("name") or "")
            and accessible_id(node)[:NAME_LIMIT] == str(saved.get("id") or "")
            and action_labels(node) == [str(a) for a in saved.get("actions") or []])


def resolve(app, saved):
    """The element saved described, or element_not_found when it changed."""
    if not saved or not isinstance(saved.get("path"), list):
        raise Failure("invalid_request")
    node = find_by_path(app, saved["path"])
    if node is None or not same_signature(node, saved):
        raise Failure("element_not_found")
    return node


def state_reply(request, app=None):
    app = app or find_app(request.get("app"))
    window_index, window = choose_window(app, request.get("window"))
    placement = Placement(app, window)
    root, root_path = window, [window_index]
    if request.get("root"):
        root = resolve(app, request["root"])
        root_path = list(request["root"]["path"])
    max_nodes = int(request.get("max_nodes") or MAX_NODES)
    max_nodes = max(1, min(max_nodes, MAX_NODES))
    query = str(request.get("query") or "")
    scan = max_nodes * QUERY_SCAN_FACTOR if query else max_nodes
    items, truncation = render(root, root_path, placement, scan, is_browser_app(app))
    if query:
        items, cut = filter_query(items, query, max_nodes)
        truncation["truncated"] = truncation["truncated"] or cut
        truncation["maxNodes"] = max_nodes
    focused = focused_node(window)
    return {
        "ok": True,
        "app": app_json(app),
        "window": window_json(app, window_index, window),
        "items": items,
        "truncation": truncation,
        "focused": None if focused is None else sanitize(role_of(focused) + " " + name_of(focused))[:TEXT_LIMIT],
        "selectedText": selected_text(focused),
    }


# --- actions -----------------------------------------------------------------

def preferred_action(node):
    priority = {"click", "press", "activate", "invoke", "select", "toggle", "open", "jump"}
    fallback = None
    for index in range(int(attempt(node.get_n_actions, 0) or 0)):
        label = str(attempt(lambda i=index: node.get_action_name(i), "") or "").lower()
        if label in priority:
            return index, label
        if fallback is None and any(term in label for term in ("click", "press", "activate")):
            fallback = (index, label)
    return fallback


def select_in_parent(app, node):
    parent = attempt(node.get_parent)
    selection = attempt(parent.get_selection_iface) if parent is not None else None
    index = attempt(node.get_index_in_parent) if selection is not None else None
    if index is None or index < 0:
        return None
    # GTK 4 Selection counts item widgets, which can differ from its
    # accessible children; only toolkits known to agree are trusted.
    if toolkit_kind(app) not in ("gtk3", "qt", "chromium", "gecko"):
        return None
    if attempt(lambda: parent.get_child_at_index(index)) != node:
        raise Failure("element_not_found")
    if has_state(parent, "MULTISELECTABLE") and not attempt(lambda: Atspi.Selection.clear_selection(selection), False):
        return None
    if not attempt(lambda: Atspi.Selection.select_child(selection, index), False):
        return None
    attempt(node.clear_cache)
    verified = has_state(node, "SELECTED")
    return {"path": "accessibility", "actionName": "selectChild",
            "verification": {"state": "verified", "property": "selection"} if verified
            else {"state": "unverified", "reason": "accessibility_action_unasserted"}}


def toggle_verification(node, before):
    attempt(node.clear_cache)
    after = state_set_of(node)
    for name, prop in (("CHECKED", "checked"), ("PRESSED", "pressed"), ("EXPANDED", "expanded"), ("SELECTED", "selected")):
        if before is not None and has(before, name) != has(after, name):
            return {"state": "verified", "property": prop}
    return {"state": "unverified", "reason": "accessibility_action_unasserted"}


def require_enabled(node):
    if "disabled" in states_of(node):
        raise Failure("element_not_enabled")


def center(frame):
    return {"x": frame["x"] + frame["width"] / 2.0, "y": frame["y"] + frame["height"] / 2.0}


def click_op(request, app, window, placement):
    node = resolve(app, request.get("element"))
    require_enabled(node)
    simple = request.get("button", "left") == "left" and int(request.get("count") or 1) == 1
    if simple:
        preferred = preferred_action(node)
        if preferred is not None:
            before = state_set_of(node)
            if attempt(lambda: node.do_action(preferred[0]), False):
                return {"path": "accessibility", "actionName": preferred[1],
                        "verification": toggle_verification(node, before)}
        action = select_in_parent(app, node)
        if action is not None:
            return action
    frame = placement.frame(node)
    if frame is None:
        raise Failure("action_not_supported")
    return {"pointer": center(frame)}


def named_action_op(request, app):
    node = resolve(app, request.get("element"))
    require_enabled(node)
    wanted = str(request.get("name") or "").strip().lower()
    count = int(attempt(node.get_n_actions, 0) or 0)
    for index in range(count):
        label = str(attempt(lambda i=index: node.get_action_name(i), "") or "")
        description = str(attempt(lambda i=index: node.get_action_description(i), "") or "")
        if wanted and wanted in (label.lower(), description.lower()):
            before = state_set_of(node)
            if not attempt(lambda: node.do_action(index), False):
                raise Failure("action_not_supported")
            return {"path": "accessibility", "actionName": label or description,
                    "verification": toggle_verification(node, before)}
    raise Failure("action_not_supported")


def set_value_op(request, app):
    node = resolve(app, request.get("element"))
    require_enabled(node)
    value = str(request.get("value", ""))
    editable = attempt(node.get_editable_text_iface)
    if editable is not None and has_state(node, "EDITABLE"):
        if not attempt(lambda: Atspi.EditableText.set_text_contents(editable, value), False):
            raise Failure("value_not_settable")
        iface = text_iface(node)
        if iface is not None:
            # A later insert goes after the new text, as typing would.
            attempt(lambda: Atspi.Text.set_caret_offset(iface, len(value)), False)
        if iface is None or is_secure(node):
            return {"path": "accessibility", "actionName": "setText",
                    "verification": {"state": "unverified", "reason": "readback_unsupported"}}
        count = attempt(lambda: Atspi.Text.get_character_count(iface))
        readback = attempt(lambda: Atspi.Text.get_text(iface, 0, count)) if count is not None else None
        if readback is None:
            verification = {"state": "unverified", "reason": "readback_unsupported"}
        elif readback == value:
            verification = {"state": "verified", "property": "text"}
        else:
            raise Failure("verification_failed")
        return {"path": "accessibility", "actionName": "setText", "verification": verification}
    value_iface = attempt(node.get_value_iface)
    if value_iface is not None:
        try:
            number = float(value)
        except ValueError:
            raise Failure("value_not_settable")
        if not attempt(lambda: Atspi.Value.set_current_value(value_iface, number), False):
            raise Failure("value_not_settable")
        current = attempt(lambda: Atspi.Value.get_current_value(value_iface))
        if current is None:
            verification = {"state": "unverified", "reason": "readback_unsupported"}
        elif abs(float(current) - number) < 1e-6:
            verification = {"state": "verified", "property": "value"}
        else:
            raise Failure("verification_failed")
        return {"path": "accessibility", "actionName": "setValue", "verification": verification}
    raise Failure("value_not_settable")


def text_selection(text):
    start = end = int(attempt(lambda: Atspi.Text.get_caret_offset(text), -1))
    count = attempt(lambda: Atspi.Text.get_n_selections(text))
    if count not in (0, 1):
        return None
    if count == 1:
        selection = attempt(lambda: Atspi.Text.get_selection(text, 0))
        if selection is None or not 0 <= selection.start_offset < selection.end_offset:
            return None
        start, end = selection.start_offset, selection.end_offset
    total = attempt(lambda: Atspi.Text.get_character_count(text))
    if start < 0 or total is None or total < 0 or end > total:
        return None
    return start, end, total


def insert_text(node, value, prop):
    """Inserts value at the caret, replacing a selection, and reads it back.

    EditableText needs no window focus and works on Wayland, where synthetic
    keys go only to the focused window. None means this node cannot take it.
    """
    if node is None or not has_state(node, "EDITABLE"):
        return None
    editable = attempt(node.get_editable_text_iface)
    text = text_iface(node)
    if editable is None or text is None:
        return None
    selection = text_selection(text)
    if selection is None:
        return None
    start, end, total = selection
    original = None
    if end > start:
        original = attempt(lambda: Atspi.Text.get_text(text, 0, total))
        if original is None or len(original) != total:
            return None
    inserted = total + len(value)
    if (not attempt(lambda: Atspi.EditableText.insert_text(editable, end, value, len(value.encode("utf-8"))), False)
            or attempt(lambda: Atspi.Text.get_character_count(text)) != inserted
            or attempt(lambda: Atspi.Text.get_text(text, end, end + len(value))) != value):
        raise Failure("verification_failed")
    # Inserting before deleting leaves the selection whole if the insert fails.
    if end > start and (not attempt(lambda: Atspi.EditableText.delete_text(editable, start, end), False)
                        or attempt(lambda: Atspi.Text.get_text(text, 0, inserted - (end - start)))
                        != original[:start] + value + original[end:]):
        raise Failure("verification_failed")
    caret = start + len(value)
    if attempt(lambda: Atspi.Text.get_caret_offset(text)) != caret:
        attempt(lambda: Atspi.Text.set_caret_offset(text, caret), False)
    if is_secure(node):
        return {"path": "accessibility", "actionName": "insertText",
                "verification": {"state": "unverified", "reason": "readback_unsupported"}}
    readback = attempt(lambda: Atspi.Text.get_text(text, start, caret))
    verification = ({"state": "verified", "property": prop} if readback == value
                    else {"state": "unverified", "reason": "readback_unsupported" if readback is None
                          else "accessibility_action_unasserted"})
    return {"path": "accessibility", "actionName": "insertText", "verification": verification}


def insert_op(request, app, window):
    value = str(request.get("text") or "")
    if not value:
        raise Failure("invalid_request")
    if request.get("element"):
        node = resolve(app, request["element"])
        require_enabled(node)
        action = insert_text(node, value, "elementText")
        if action is None:
            raise Failure("text_not_insertable")
        return action
    action = insert_text(focused_node(window), value, "focusedText")
    if action is None:
        # Keys go to whatever has focus, so onid sends them only to an
        # active window; it decides from this answer.
        return {"keyboard": True}
    return action


SCROLL_DIRECTIONS = {"up": ("vertical", -1), "down": ("vertical", 1), "left": ("horizontal", -1), "right": ("horizontal", 1)}
DOCUMENT_ROLES = {"document web", "document frame", "scroll pane"}


def ancestors_to(node, window):
    found, current = [], node
    for _ in range(MAX_DEPTH):
        if current is None:
            break
        found.append(current)
        if current == window:
            break
        current = attempt(current.get_parent)
    return found


def node_at(window, placement, x, y):
    """The deepest node whose frame holds the point, later siblings first."""
    node, budget = window, MAX_NODES
    for _ in range(MAX_DEPTH):
        hit = None
        count = int(attempt(node.get_child_count, 0) or 0)
        for index in range(count - 1, -1, -1):
            budget -= 1
            if budget < 0:
                return node
            child = attempt(lambda i=index: node.get_child_at_index(i))
            frame = placement.frame(child) if child is not None else None
            if frame and frame["x"] <= x < frame["x"] + frame["width"] and frame["y"] <= y < frame["y"] + frame["height"]:
                hit = child
                break
        if hit is None:
            return node
        node = hit
    return node


def scroll_bar(container, axis):
    if int(attempt(container.get_child_count, 0) or 0) > MAX_SCROLL_BAR_SIBLINGS:
        return None
    for _, child in children(container):
        if role_of(child).lower() != "scroll bar":
            continue
        if has_state(child, "VERTICAL"):
            matches = axis == "vertical"
        elif has_state(child, "HORIZONTAL"):
            matches = axis == "horizontal"
        else:
            rect = extents(child, Atspi.CoordType.SCREEN)
            matches = rect is not None and (rect[3] > rect[2]) == (axis == "vertical")
        value = attempt(child.get_value_iface) if matches else None
        if value is None:
            continue
        low = attempt(lambda: Atspi.Value.get_minimum_value(value))
        high = attempt(lambda: Atspi.Value.get_maximum_value(value))
        current = attempt(lambda: Atspi.Value.get_current_value(value))
        if None not in (low, high, current) and high > low:
            return value, float(low), float(high), float(current)
    return None


def write_scroll_bar(container, placement, bar, axis, sign, pages):
    value, low, high, current = bar
    viewport = placement.frame(container)
    if viewport is None:
        return None
    page = viewport["height"] if axis == "vertical" else viewport["width"]
    wanted = min(high, max(low, current + sign * pages * page))
    action = {"path": "accessibility", "actionName": "scrollBarValue"}
    if abs(wanted - current) < 0.5:
        action["verification"] = {"state": "unverified", "reason": "suspected_noop"}
        return action
    if not attempt(lambda: Atspi.Value.set_current_value(value, wanted), False):
        return None
    readback = attempt(lambda: Atspi.Value.get_current_value(value))
    action["verification"] = ({"state": "verified", "property": "value"}
                              if readback is not None and abs(float(readback) - wanted) < 0.5
                              else {"state": "unverified", "reason": "value_mismatch"})
    return action


def item_past_edge(node, placement, axis, sign, start, end, depth, budget):
    if depth <= 0:
        return None
    edge = end if sign > 0 else start
    count = int(attempt(node.get_child_count, 0) or 0)
    for index in (range(count) if sign > 0 else range(count - 1, -1, -1)):
        budget[0] -= 1
        if budget[0] < 0:
            return None
        child = attempt(lambda i=index: node.get_child_at_index(i))
        frame = placement.frame(child) if child is not None else None
        if frame is None:
            continue
        lo, hi = (frame["y"], frame["y"] + frame["height"]) if axis == "vertical" else (frame["x"], frame["x"] + frame["width"])
        if (lo >= edge - 1) if sign > 0 else (hi <= edge + 1):
            return child
        if lo < edge < hi:
            inner = item_past_edge(child, placement, axis, sign, start, end, depth - 1, budget)
            leads = lo > start + 1 if sign > 0 else hi < end - 1
            if inner is not None or leads:
                return inner if inner is not None else child
    return None


def scroll_to_pages(container, placement, axis, sign, pages, budget):
    edges = {("vertical", 1): "TOP_EDGE", ("vertical", -1): "BOTTOM_EDGE",
             ("horizontal", 1): "LEFT_EDGE", ("horizontal", -1): "RIGHT_EDGE"}
    scroll_type = getattr(getattr(Atspi, "ScrollType", None), edges[(axis, sign)], None)
    if scroll_type is None:
        return None
    moved = accepted = 0
    at_end = False
    for _ in range(min(pages, MAX_SCROLL_PAGES)):
        viewport = placement.frame(container)
        if viewport is None:
            break
        lo, length = (viewport["y"], viewport["height"]) if axis == "vertical" else (viewport["x"], viewport["width"])
        item = item_past_edge(container, placement, axis, sign, lo, lo + length, MAX_DEPTH, budget)
        at_end = item is None and budget[0] >= 0
        component = attempt(item.get_component_iface) if item is not None else None
        before = placement.frame(item) if component is not None else None
        if before is None or not attempt(lambda: Atspi.Component.scroll_to(component, scroll_type), False):
            break
        accepted += 1
        was = before["y"] if axis == "vertical" else before["x"]
        deadline = time.monotonic() + SCROLL_SETTLE_SECONDS
        while True:
            frame = placement.frame(item)
            now = None if frame is None else (frame["y"] if axis == "vertical" else frame["x"])
            if now is not None and abs(now - was) > 1:
                moved += 1
                break
            if time.monotonic() >= deadline:
                break
            time.sleep(0.05)
        if moved < accepted:
            break
    if not accepted:
        if at_end and role_of(container).lower() in DOCUMENT_ROLES:
            return {"path": "accessibility", "actionName": "scrollTo",
                    "verification": {"state": "unverified", "reason": "suspected_noop"}}
        return None
    return {"path": "accessibility", "actionName": "scrollTo",
            "verification": {"state": "unverified", "reason": "accessibility_action_unasserted" if moved else "suspected_noop"}}


def scroll_op(request, app, window, placement):
    direction = SCROLL_DIRECTIONS.get(str(request.get("direction") or ""))
    if direction is None:
        raise Failure("invalid_request")
    axis, sign = direction
    pages = int(request.get("pages") or 1)
    if request.get("element"):
        node = resolve(app, request["element"])
    elif request.get("point"):
        node = node_at(window, placement, float(request["point"]["x"]), float(request["point"]["y"]))
    else:
        raise Failure("invalid_request")
    at_limit, budget = None, [MAX_NODES]
    # The nearest view that can move takes the scroll, as a wheel would.
    for container in ancestors_to(node, window):
        bar = scroll_bar(container, axis)
        action = (write_scroll_bar(container, placement, bar, axis, sign, pages) if bar is not None
                  else scroll_to_pages(container, placement, axis, sign, pages, budget))
        if action is not None and action["verification"].get("reason") != "suspected_noop":
            return action
        at_limit = at_limit or action
    if at_limit is not None:
        return at_limit
    frame = placement.frame(node)
    if frame is None:
        raise Failure("action_not_supported")
    return {"pointer": center(frame)}


def element_op(request, app, placement):
    """The element's frame, for pointer input onid sends itself."""
    node = resolve(app, request.get("element"))
    require_enabled(node)
    frame = placement.frame(node)
    if frame is None:
        raise Failure("action_not_supported")
    return {"pointer": center(frame)}


ACTIONS = {"click", "action", "set_value", "insert", "scroll", "element", "focus"}


def act_reply(request):
    op = request.get("op")
    app = find_app(request.get("app"))
    window_index, window = choose_window(app, request.get("window"))
    placement = Placement(app, window)
    was_active = has_state(window, "ACTIVE")
    if op == "click":
        result = click_op(request, app, window, placement)
    elif op == "action":
        result = named_action_op(request, app)
    elif op == "set_value":
        result = set_value_op(request, app)
    elif op == "insert":
        result = insert_op(request, app, window)
    elif op == "scroll":
        result = scroll_op(request, app, window, placement)
    elif op == "element":
        result = element_op(request, app, placement)
    else:
        result = {}
    reply = {"ok": True, "app": app_json(app), "window": window_json(app, window_index, window), "wasActive": was_active}
    if "pointer" in result or "keyboard" in result or op == "focus":
        # Nothing was done yet: onid sends the input and asks for state after.
        reply.update(result)
        return reply
    attempt(window.clear_cache)
    took = not was_active and has_state(window, "ACTIVE")
    result["delivery"] = "background" if not took else "foreground"
    reply["action"] = result
    if request.get("state") is not None:
        state_request = dict(request["state"])
        state_request["window"] = window_index
        reply["state"] = state_reply(state_request, app)
    return reply


def handle(request):
    op = request.get("op")
    if op == "apps":
        return apps_reply(request)
    if op == "windows":
        return windows_reply(request)
    if op == "state":
        return state_reply(request)
    if op in ACTIONS:
        return act_reply(request)
    raise Failure("invalid_request")


BUS_DOWN = "bus_unavailable"


def check_bus(Gio):
    """libatspi aborts the whole process when its bus refuses a connection,
    which would leave a core dump for every request, so the bus is tried
    first with plain D-Bus."""
    import os
    address = os.environ.get("AT_SPI_BUS_ADDRESS")
    if not address:
        session = Gio.bus_get_sync(Gio.BusType.SESSION, None)
        address = session.call_sync("org.a11y.Bus", "/org/a11y/bus", "org.a11y.Bus", "GetAddress", None, None,
                                    Gio.DBusCallFlags.NONE, 3000, None).unpack()[0]
    flags = Gio.DBusConnectionFlags.AUTHENTICATION_CLIENT | Gio.DBusConnectionFlags.MESSAGE_BUS_CONNECTION
    Gio.DBusConnection.new_for_address_sync(address, flags, None, None).close_sync(None)


def main():
    global Atspi
    try:
        request = json.load(sys.stdin)
        if not isinstance(request, dict):
            raise Failure("invalid_request")
    except (ValueError, Failure):
        print(json.dumps({"ok": False, "code": "invalid_request"}))
        return 0
    try:
        import gi
        gi.require_version("Atspi", "2.0")
        from gi.repository import Atspi as module, Gio
    except (ImportError, ValueError) as error:
        print("accessibility modules unavailable: %s" % error, file=sys.stderr)
        return 3
    try:
        check_bus(Gio)
    except Exception as error:
        print("accessibility bus refused: %s" % error, file=sys.stderr)
        print(json.dumps({"ok": False, "code": BUS_DOWN}))
        return 0
    Atspi = module
    Atspi.init()
    Atspi.set_timeout(ATSPI_METHOD_TIMEOUT_MS, ATSPI_STARTUP_TIMEOUT_MS)
    try:
        reply = handle(request)
    except Failure as failure:
        reply = {"ok": False, "code": failure.code}
    print(json.dumps(reply, ensure_ascii=True, separators=(",", ":")))
    return 0


if __name__ == "__main__":
    sys.exit(main())
