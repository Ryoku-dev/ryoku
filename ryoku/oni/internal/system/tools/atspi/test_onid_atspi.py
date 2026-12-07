# Tests for onid_atspi.py against a stand-in AT-SPI tree. Run with
# `python3 -m unittest test_onid_atspi` in this directory; the Go tests run
# them too.

import io
import json
import os
import subprocess
import sys
import types
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import onid_atspi as helper  # noqa: E402


class Rect:
    def __init__(self, x, y, w, h):
        self.x, self.y, self.width, self.height = x, y, w, h


class Selection:
    def __init__(self, start, end):
        self.start_offset, self.end_offset = start, end


class StateSet:
    def __init__(self, names):
        self.names = set(names)

    def contains(self, state):
        return state in self.names


def names(*items):
    return types.SimpleNamespace(**{n: n for n in items})


class Node:
    def __init__(self, role, name="", children=(), states=("ENABLED", "SENSITIVE", "SHOWING"), actions=(),
                 rect=None, text=None, editable=False, value=None, bounds=None, ident="", selection=False):
        self.role, self.name, self.ident = role, name, ident
        self.children = list(children)
        for child in self.children:
            child.parent = self
        self.parent = None
        self.states = set(states)
        if editable:
            self.states.add("EDITABLE")
        self.actions = list(actions)  # (name, callback)
        self.rect = rect
        self.text = text
        self.editable = editable
        self.value = value
        self.bounds = bounds
        self.caret = len(text) if text is not None else 0
        self.selections = []
        self.selection = selection
        self.pid, self.toolkit, self.toolkit_version = 0, "gtk", "3.24"
        self.done = []

    # Accessible
    def get_name(self):
        return self.name

    def get_role_name(self):
        return self.role

    def get_child_count(self):
        return len(self.children)

    def get_child_at_index(self, i):
        return self.children[i]

    def get_index_in_parent(self):
        return self.parent.children.index(self)

    def get_parent(self):
        return self.parent

    def get_process_id(self):
        return self.pid

    def get_accessible_id(self):
        return self.ident

    def get_state_set(self):
        return StateSet(self.states)

    def get_toolkit_name(self):
        return self.toolkit

    def get_toolkit_version(self):
        return self.toolkit_version

    def clear_cache(self):
        pass

    # Interfaces
    def get_component_iface(self):
        return self if self.rect is not None else None

    def is_text(self):
        return self.text is not None

    def get_text_iface(self):
        return self if self.text is not None else None

    def get_editable_text_iface(self):
        return self if self.editable else None

    def get_value_iface(self):
        return self if self.value is not None else None

    def get_selection_iface(self):
        return self if self.selection else None

    def get_n_actions(self):
        return len(self.actions)

    def get_action_name(self, i):
        return self.actions[i][0]

    def get_action_description(self, i):
        return ""

    def do_action(self, i):
        self.done.append(self.actions[i][0])
        callback = self.actions[i][1]
        if callback:
            callback(self)
        return True


class Component:
    @staticmethod
    def get_extents(node, coord):
        return node.rect

    @staticmethod
    def scroll_to(node, kind):
        return False


class Text:
    @staticmethod
    def get_character_count(node):
        return len(node.text)

    @staticmethod
    def get_text(node, a, b):
        return node.text[a:b]

    @staticmethod
    def get_caret_offset(node):
        return node.caret

    @staticmethod
    def set_caret_offset(node, caret):
        node.caret = caret
        return True

    @staticmethod
    def get_n_selections(node):
        return len(node.selections)

    @staticmethod
    def get_selection(node, i):
        return node.selections[i]


class EditableText:
    @staticmethod
    def set_text_contents(node, value):
        node.text = value
        return True

    @staticmethod
    def insert_text(node, position, value, length):
        node.text = node.text[:position] + value + node.text[position:]
        return True

    @staticmethod
    def delete_text(node, a, b):
        node.text = node.text[:a] + node.text[b:]
        node.selections = []
        return True


class Value:
    @staticmethod
    def get_current_value(node):
        return node.value

    @staticmethod
    def set_current_value(node, value):
        node.value = value
        return True

    @staticmethod
    def get_minimum_value(node):
        return node.bounds[0]

    @staticmethod
    def get_maximum_value(node):
        return node.bounds[1]


class SelectionIface:
    @staticmethod
    def clear_selection(node):
        return True

    @staticmethod
    def select_child(node, index):
        for child in node.children:
            child.states.discard("SELECTED")
        node.children[index].states.add("SELECTED")
        return True


def fake_atspi(desktop):
    return types.SimpleNamespace(
        StateType=names("ENABLED", "SENSITIVE", "FOCUSED", "SELECTED", "CHECKED", "PRESSED", "EDITABLE",
                        "EXPANDABLE", "EXPANDED", "ACTIVE", "SHOWING", "PROTECTED", "MULTISELECTABLE",
                        "VERTICAL", "HORIZONTAL"),
        CoordType=names("SCREEN", "WINDOW"),
        ScrollType=names("TOP_EDGE", "BOTTOM_EDGE", "LEFT_EDGE", "RIGHT_EDGE"),
        Component=Component, Text=Text, EditableText=EditableText, Value=Value, Selection=SelectionIface,
        get_desktop=lambda _i: desktop,
    )


def toggle_checked(node):
    if "CHECKED" in node.states:
        node.states.discard("CHECKED")
    else:
        node.states.add("CHECKED")


def editor():
    """A GTK 3 window whose frame has a 20 by 10 pixel shadow margin."""
    entry = Node("text", "Name", rect=Rect(20, 50, 300, 30), text="hello", editable=True,
                 states=("ENABLED", "SENSITIVE", "SHOWING", "FOCUSED"), actions=[("activate", None)])
    password = Node("password text", "", rect=Rect(20, 90, 300, 30), text="hunter2", editable=True)
    save = Node("push button", "Save", rect=Rect(20, 130, 80, 30), actions=[("click", None)])
    agree = Node("check box", "Agree", rect=Rect(20, 170, 80, 20), actions=[("click", toggle_checked)])
    off = Node("push button", "Send", rect=Rect(120, 130, 80, 30), actions=[("click", None)], states=("SHOWING",))
    zone = Node("drawing area", "Canvas", rect=Rect(20, 200, 200, 100))
    wrapper = Node("filler", "", rect=Rect(20, 50, 400, 260), children=[
        Node("panel", "", rect=Rect(20, 50, 300, 30), children=[entry]), password, save, agree, off, zone])
    header = Node("panel", "", rect=Rect(20, 10, 400, 40), children=[Node("label", "Editor", rect=Rect(150, 15, 80, 20))])
    window = Node("frame", "Editor", rect=Rect(0, 0, 440, 330), children=[header, wrapper],
                  states=("ENABLED", "SENSITIVE", "SHOWING", "ACTIVE"))
    app = Node("application", "gedit", children=[window])
    app.pid = 4242
    desktop = Node("desktop frame", "main", children=[app])
    return desktop, types.SimpleNamespace(app=app, window=window, entry=entry, password=password, save=save,
                                          agree=agree, off=off, zone=zone)


class HelperTest(unittest.TestCase):
    def setUp(self):
        self.desktop, self.n = editor()
        helper.Atspi = fake_atspi(self.desktop)

    def state(self, **extra):
        request = {"op": "state", "app": "gedit"}
        request.update(extra)
        return helper.handle(request)

    def element(self, reply, name):
        for item in reply["items"]:
            if item.get("name") == name:
                return {k: item[k] for k in ("path", "role", "name", "id", "actions")}
        raise AssertionError(name)

    def test_state_renders_a_compact_tree(self):
        reply = self.state()
        self.assertTrue(reply["ok"])
        texts = [i["text"] for i in reply["items"] if "text" in i]
        self.assertEqual(reply["window"]["content"], {"x": 20.0, "y": 10.0, "width": 400.0, "height": 300.0})
        self.assertEqual(reply["window"]["size"], {"width": 440.0, "height": 330.0})
        # The panel around the entry is an empty wrapper and is left out.
        self.assertFalse(any(i.get("role") == "panel" and i.get("path") == [0, 1, 0] for i in reply["items"]))
        self.assertIn("text (focused, editable) Name hello, Secondary Actions: activate", texts)
        self.assertIn("password text (editable), Value: [redacted]", texts)
        self.assertIn("push button (disabled) Send", texts)
        self.assertIn("push button Save", texts)
        save = [i for i in reply["items"] if i.get("name") == "Save"][0]
        self.assertEqual(save["frame"], {"x": 20.0, "y": 130.0, "width": 80.0, "height": 30.0})
        self.assertEqual(reply["focused"], "text Name")
        self.assertFalse(reply["truncation"]["truncated"])
        self.assertNotIn("hunter2", json.dumps(reply))

    def test_node_limit_leaves_a_marker(self):
        reply = self.state(max_nodes=4)
        self.assertTrue(reply["truncation"]["truncated"])
        markers = [i for i in reply["items"] if "more" in i]
        self.assertTrue(markers and markers[0]["more"] > 0)
        self.assertEqual(len([i for i in reply["items"] if "path" in i]), 4)

    def test_query_keeps_matches_with_their_ancestors(self):
        reply = self.state(query="agree")
        names = [i["name"] for i in reply["items"]]
        self.assertEqual(names, ["Editor", "", "Agree"])

    def test_password_managers_are_refused(self):
        self.n.app.name = "Bitwarden"
        with self.assertRaises(helper.Failure) as caught:
            helper.handle({"op": "state", "app": "bitwarden"})
        self.assertEqual(caught.exception.code, "app_blocked")
        listed = helper.handle({"op": "apps"})
        self.assertTrue(listed["apps"][0]["blocked"])

    def test_unknown_app(self):
        with self.assertRaises(helper.Failure) as caught:
            helper.handle({"op": "state", "app": "nothing"})
        self.assertEqual(caught.exception.code, "app_not_found")

    def test_click_uses_the_preferred_action_and_reads_the_toggle_back(self):
        agree = self.element(self.state(), "Agree")
        reply = helper.handle({"op": "click", "app": "pid:4242", "element": agree, "state": {}})
        self.assertEqual(self.n.agree.done, ["click"])
        self.assertEqual(reply["action"]["path"], "accessibility")
        self.assertEqual(reply["action"]["verification"], {"state": "verified", "property": "checked"})
        self.assertEqual(reply["action"]["delivery"], "background")
        self.assertIn("check box (checked) Agree", [i.get("text") for i in reply["state"]["items"]])

    def test_click_without_an_action_asks_for_the_pointer(self):
        zone = self.element(self.state(), "Canvas")
        reply = helper.handle({"op": "click", "app": "gedit", "element": zone, "state": {}})
        self.assertEqual(reply["pointer"], {"x": 120.0, "y": 250.0})
        self.assertNotIn("action", reply)

    def test_a_changed_element_is_not_touched(self):
        save = self.element(self.state(), "Save")
        self.n.save.name = "Delete"
        with self.assertRaises(helper.Failure) as caught:
            helper.handle({"op": "click", "app": "gedit", "element": save})
        self.assertEqual(caught.exception.code, "element_not_found")
        self.assertEqual(self.n.save.done, [])

    def test_disabled_element_is_refused(self):
        send = self.element(self.state(), "Send")
        with self.assertRaises(helper.Failure) as caught:
            helper.handle({"op": "click", "app": "gedit", "element": send})
        self.assertEqual(caught.exception.code, "element_not_enabled")
        self.assertEqual(self.n.off.done, [])

    def test_set_value_reads_back(self):
        entry = self.element(self.state(), "Name")
        reply = helper.handle({"op": "set_value", "app": "gedit", "element": entry, "value": "world"})
        self.assertEqual(self.n.entry.text, "world")
        self.assertEqual(reply["action"]["verification"], {"state": "verified", "property": "text"})
        self.assertEqual(self.n.entry.caret, 5)
        password = [dict(path=i["path"], role=i["role"], name=i["name"], id=i["id"], actions=i["actions"])
                    for i in self.state()["items"] if i.get("role") == "password text"][0]
        reply = helper.handle({"op": "set_value", "app": "gedit", "element": password, "value": "s3cret"})
        self.assertEqual(reply["action"]["verification"], {"state": "unverified", "reason": "readback_unsupported"})

    def test_insert_replaces_the_selection_and_reads_back(self):
        self.n.entry.selections = [Selection(0, 5)]
        reply = helper.handle({"op": "insert", "app": "gedit", "text": "bye"})
        self.assertEqual(self.n.entry.text, "bye")
        self.assertEqual(reply["action"]["verification"], {"state": "verified", "property": "focusedText"})

    def test_insert_without_an_editable_focus_falls_to_the_keyboard(self):
        self.n.entry.states.discard("FOCUSED")
        reply = helper.handle({"op": "insert", "app": "gedit", "text": "x"})
        self.assertTrue(reply["keyboard"])
        self.assertTrue(reply["wasActive"])

    def test_scroll_moves_a_scroll_bar_by_pages(self):
        bar = Node("scroll bar", "", rect=Rect(400, 0, 10, 100), value=0.0, bounds=(0.0, 1000.0),
                   states=("ENABLED", "SENSITIVE", "SHOWING", "VERTICAL"))
        rows = Node("list", "Rows", rect=Rect(20, 20, 380, 100), children=[Node("list item", "a", rect=Rect(20, 20, 380, 20))])
        view = Node("scroll pane", "", rect=Rect(20, 20, 390, 100), children=[rows, bar])
        self.n.window.children.append(view)
        view.parent = self.n.window
        target = self.element(self.state(), "Rows")
        reply = helper.handle({"op": "scroll", "app": "gedit", "element": target, "direction": "down", "pages": 2})
        self.assertEqual(bar.value, 200.0)
        self.assertEqual(reply["action"]["actionName"], "scrollBarValue")
        self.assertEqual(reply["action"]["verification"], {"state": "verified", "property": "value"})

    def test_many_browser_tabs_show_the_selected_one(self):
        tabs = [Node("page tab", "Tab %d" % i, rect=Rect(i * 10, 0, 10, 10), actions=[("click", None)],
                     states=("ENABLED", "SENSITIVE", "SHOWING") + (("SELECTED",) if i == 4 else ()))
                for i in range(12)]
        strip = Node("page tab list", "Tabs", rect=Rect(0, 0, 120, 10), children=tabs)
        self.n.window.children.append(strip)
        strip.parent = self.n.window
        self.n.app.name = "Firefox"
        reply = helper.handle({"op": "state", "app": "firefox"})
        tab_names = [i["name"] for i in reply["items"] if i.get("role") == "page tab"]
        self.assertEqual(tab_names, ["Tab 4"])
        self.assertTrue(any(i.get("tabs_omitted") == 11 for i in reply["items"]))

    def test_windows_lists_content_boxes(self):
        reply = helper.handle({"op": "windows", "app": "gedit"})
        self.assertEqual(reply["app"]["pid"], 4242)
        self.assertEqual(reply["windows"][0]["title"], "Editor")
        self.assertTrue(reply["windows"][0]["active"])


class MainTest(unittest.TestCase):
    def test_invalid_request_is_answered_by_code(self):
        program = os.path.join(os.path.dirname(os.path.abspath(__file__)), "onid_atspi.py")
        out = subprocess.run([sys.executable, program], input="not json", capture_output=True, text=True, timeout=20)
        self.assertEqual(json.loads(out.stdout), {"ok": False, "code": "invalid_request"})


if __name__ == "__main__":
    unittest.main()
