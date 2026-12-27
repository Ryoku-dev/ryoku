#!/usr/bin/env python3
"""One change and one Undo of each setting Settings reads again before it undoes.

A value that comes back in another form, or a list with something left out, looks like a change
made elsewhere: the undo is refused or loses entries. Only a running window shows that.

Not part of the checks: it changes settings, so run it inside a nested session with a HOME of its
own (niri or Hyprland, ryoku-shell daemon started), never on your desktop:

    tests/settings-undo.py rows [PART PARTS]   every row, PARTS runs side by side
    tests/settings-undo.py lists [PAGE...]     the lists, in the form their pages write them
    --leave    leaves the page and comes back between the change and the Undo
    --busy     changes it again while the first write is still out, as behind a password prompt,
               and undoes both; writes take four seconds here

Needs qs, ryoku-hub and ryoku. Prints each setting with what became of it: "back" is right, "WRONG"
came back as something else or was refused, "not written here" needs hardware or a service.
"""
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import time

HUB = pathlib.Path(__file__).resolve().parent.parent / "ryoku/hub/quickshell"
HANDLER = """
    RyokuUi.BusIpcHandler {
        id: tries
        target: "tries"
        property var said: []
        property string read: ""
        function rows(): string {
            const again = b => ["desktop", "keyboard", "app-rules", "command"].indexOf(b.store) >= 0 || STORES.indexOf(b.store) >= 0;
            return JSON.stringify(desk.entries().filter(e => e.row && e.row.bind && again(e.row.bind)).map(e => ({
                page: e.id.split("/")[0], label: e.name, bind: e.row.bind, control: e.row.control || "",
                options: e.row.options || [], min: e.row.min ?? e.row.from, max: e.row.max ?? e.row.to, step: e.row.step })));
        }
        // values go in and out as {"v": value}: a bare list on qs ipc's command line loses its brackets
        function get(bind: string): string { return JSON.stringify({ v: Changes.value(JSON.parse(bind)) ?? null }); }
        function set(bind: string, value: string): string { Changes.set(JSON.parse(bind), JSON.parse(value).v, "Try", ""); return ""; }
        function preset(key: string): string { return JSON.stringify(Changes.pathGet(Changes.desktopDefaults, Changes.storePath(key)) ?? null); }
        function undo(): string { Changes.undo(""); return ""; }
        function again(bind: string): string { tries.read = ""; Changes.readAgain([JSON.parse(bind)], ok => tries.read = ok ? "read" : "failed"); return ""; }
        function state(bind: string): string {
            return JSON.stringify({ busy: Changes.unsettled || Changes.storeWrites > 0, undos: Changes.undoStack.length, error: Changes.error(JSON.parse(bind)), refused: tries.said.length, read: tries.read });
        }
        Component.onCompleted: Changes.spared.connect(labels => tries.said = tries.said.concat([labels]))
    }
}
"""
LEAVE, BUSY = (o in sys.argv for o in ("--leave", "--busy"))
sys.argv = [a for a in sys.argv if a not in ("--leave", "--busy")]
# every write in the copy under test starts four seconds late
SLOW = 'if (root.slowly || ["desktop save", "fastfetch save"].indexOf(argv.slice(1, 3).join(" ")) >= 0) argv = ["sh", "-c", "sleep 4; exec \\"$@\\"", "sh"].concat(argv);'
folder = pathlib.Path(tempfile.mkdtemp(prefix="settings-undo-")) / "hub"


def call(function, *args, target="tries"):
    r = subprocess.run(["qs", "ipc", "-p", str(folder), "call", target, function, *args], capture_output=True, text=True, timeout=20)
    if r.returncode:
        raise RuntimeError((r.stderr + r.stdout)[-300:])
    return r.stdout.strip()


def state(bind):
    return json.loads(call("state", json.dumps(bind)))


def settle(bind):
    """Until every write and undo is done, seen three times as one can start another."""
    time.sleep(0.6)  # some stores do not say that a write is still out
    calm, end = 0, time.time() + 30
    while calm < 3 and time.time() < end:
        time.sleep(0.15)
        calm = 0 if state(bind)["busy"] else calm + 1


def get(bind):
    return json.loads(call("get", json.dumps(bind)))["v"]


def put(bind, value):
    call("set", json.dumps(bind), json.dumps({"v": value}))
    settle(bind)


def form(value):
    return json.dumps(value, sort_keys=True)


def attempt_busy(name, bind, one, two):
    before, was = get(bind), state(bind)
    call("set", json.dumps(bind), json.dumps({"v": one}))
    first = get(bind)
    time.sleep(2.7)  # two changes closer than that are one drag, with one undo
    call("set", json.dumps(bind), json.dumps({"v": two}))
    second = get(bind)
    time.sleep(0.3)
    seen = []
    for _ in range(state(bind)["undos"] - was["undos"]):
        call("undo")
        settle(bind)
        seen.append(get(bind))
    now = state(bind)
    refused = now["refused"] > was["refused"]
    good = [form(v) for v in seen] == [form(first), form(before)] and not refused
    if now["error"]:
        verdict = "not written here: " + now["error"][:120]
    elif not seen or form(first) == form(before):
        verdict = "no change made"
    else:
        verdict = "back" if good else f"WRONG{' (refused)' if refused else ''}\n    before {form(before)}\n    first  {form(first)}\n    second {form(second)}\n    undone {form(seen)}"
    print(f"{name}: {verdict}", flush=True)
    return "WRONG" not in verdict


def attempt(name, bind, value, page):
    before, was = get(bind), state(bind)
    put(bind, value)
    now = state(bind)
    edited = get(bind)
    if now["error"]:
        verdict = "not written here: " + now["error"][:120]
    elif now["undos"] == was["undos"] and form(edited) == form(before):
        verdict = "no change made"
    else:
        if LEAVE:
            for there in ("sounds" if page != "sounds" else "style", page):
                call("open", there, target="nav")
                time.sleep(1.3)
            settle(bind)
        call("undo")
        settle(bind)
        back = get(bind)
        call("again", json.dumps(bind))
        while not state(bind)["read"]:
            time.sleep(0.1)
        refused = state(bind)["refused"] > was["refused"]
        good = form(back) == form(before) and form(get(bind)) == form(back) and not refused
        verdict = "back" if good else f"WRONG{' (refused)' if refused else ''}\n    before {form(before)}\n    edited {form(edited)}\n    back   {form(back)}\n    file   {form(get(bind))}"
    print(f"{name}: {verdict}", flush=True)
    return "WRONG" not in verdict


def other(row, value):
    """Another value the row takes, or None."""
    options = [o["value"] if isinstance(o, dict) else o for o in row["options"]]
    if options:
        return next((o for o in options if form(o) != form(value)), None)
    if row["control"] == "toggle" or isinstance(value, bool):
        return not value
    if isinstance(value, dict) and "enabled" in value:
        return {**value, "enabled": not value["enabled"]}
    if isinstance(value, (int, float)) or row["control"] in ("slider", "stepper"):
        value, step, top = value or row.get("min") or 0, row.get("step") or 1, row.get("max")
        return round(value + step if top is None or value + step <= top else value - step, 4)
    if row["control"] == "color":
        return "#336699" if value != "#336699" else "#993366"
    return (value or "") + "x" if row["control"] == "text" or isinstance(value, str) else None


def rows(part, parts):
    good, page = True, ""
    for row in sorted(json.loads(call("rows")), key=lambda r: r["page"])[part::parts]:
        if row["page"] != page:
            page = row["page"]
            call("open", page, target="nav")
            time.sleep(1.3)
        value = other(row, get(row["bind"]))
        name = f"{page}, {row['label']}"
        if value is None:
            print(f"{name}: no other value")
        elif BUSY:
            again = other(row, value)
            good &= attempt_busy(name, row["bind"], value, get(row["bind"]) if again is None else again)
        else:
            good &= attempt(name, row["bind"], value, page)
    return good


def lists():
    good = True

    def each(page, name, bind, *values):
        nonlocal good
        if sys.argv[2:] and page not in sys.argv[2:]:
            return
        call("open", page, target="nav")
        time.sleep(1.2)
        if BUSY:
            good &= attempt_busy(f"{page}, {name}", bind, *values[:2])
            return
        for i, value in enumerate(values, 1):
            good &= attempt(f"{page}, {name} {i}", bind, value, page)
            time.sleep(2.6)  # two changes closer than that are one drag, with one undo
            put(bind, value)
            time.sleep(2.6)

    def desktop(key):
        return {"store": "desktop", "key": key}

    foot, firefox = {"command": "foot"}, {"command": "firefox --new-window"}
    each("startup-apps", "apps", desktop("autostart"), [foot], [foot, firefox], [foot, {"command": "kitty"}], [])
    each("startup-apps", "variables", desktop("env"), [{"name": "A_B", "value": "1"}], [{"name": "A_B", "value": "2"}], [])
    key = {"keys": "SUPER + F9", "action": "exec", "value": "foot", "release": False}
    each("shortcuts", "own", desktop("keybinds"), [key], [{**key, "value": "kitty"}], [{**key, "release": True}],
         [key, {**key, "keys": "SUPER + F10", "action": "close", "value": ""}], [])
    each("shortcuts", "changed", desktop("keybindRebinds"), {"SUPER + Q": "SUPER + F8"}, {"SUPER + Q": "SUPER + F7", "SUPER + F": "SUPER + F6"}, {})
    each("shortcuts", "off", desktop("keybindDisabled"), ["SUPER + Q"], ["SUPER + Q", "SUPER + F"], [])
    foot, kitty = ({"windowRules": {"action": a, "class": c, "title": "", "value": ""}} for a, c in (("float", "foot"), ("tile", "kitty")))
    each("app-rules", "rules", {"store": "app-rules", "key": "rules"}, [foot], [foot, kitty], [kitty], [])
    each("keyboard", "layouts", desktop("input.kbLayout"), "us,de", "de,us")
    if os.environ.get("NIRI_SOCKET"):
        layer = {"namespace": "waybar", "opacity": -1, "cornerRadius": -1, "blur": "inherit", "shadow": "inherit", "blockOut": False, "babaIsFloat": False}
        each("app-rules", "layers", desktop("wm.niri.layerRules"), [layer], [{**layer, "opacity": 0.85}], [])
    if os.environ.get("HYPRLAND_INSTANCE_SIGNATURE"):
        swipe = {"enabled": True, "fingers": 3, "direction": "horizontal", "action": "workspace", "mode": "", "workspaceName": "", "zoomLevel": ""}
        each("mouse-touchpad", "gestures", desktop("input.gestures"), [swipe], [swipe, {**swipe, "fingers": 4, "direction": "up"}], [{**swipe, "enabled": False}], [])
        curve = {"name": "new", "x0": 0.25, "y0": 0.1, "x1": 0.25, "y1": 1}
        each("animations", "curves", desktop("anim.curves"), [curve], [{**curve, "x0": 0.333}], [])
        item = (json.loads(call("preset", "anim.items")) or [None])[0]
        if item:
            each("animations", "animations", desktop("anim.items"), [{**item, "speed": 3.5}], [{**item, "enabled": False}], [])
        each("hyprdrive", "keys", desktop("wm.hyprland.plugins.hyprdrive.chords.overview"), "SUPER + F5", "SUPER + F4")
    greeting = {"store": "terminal", "key": "ff.rows"}
    call("open", "terminal", target="nav")
    time.sleep(2)
    shown = get(greeting)
    if shown and len(shown) > 3:
        named = [{**r, "key": "CORE"} if i == 1 else r for i, r in enumerate(shown)]
        one, two = ([{**r, "enabled": i not in off} for i, r in enumerate(shown)] for off in ((0,), (0, 2)))
        each("terminal", "greeting lines", greeting, named, one, two, two[1:] + two[:1], two[:3])
    return good


def main():
    if len(sys.argv) < 2 or sys.argv[1] not in ("rows", "lists"):
        sys.exit(__doc__)
    if not os.environ.get("NIRI_SOCKET") and not os.environ.get("HYPRLAND_INSTANCE_SIGNATURE"):
        sys.exit("run this inside a nested niri or Hyprland session")
    if pathlib.Path.home() == pathlib.Path(__import__("pwd").getpwuid(os.getuid()).pw_dir):
        sys.exit("this changes settings: give it a HOME of its own")
    shutil.copytree(HUB, folder)
    body = folder / "ShellBody.qml"
    text = body.read_text().rstrip()
    # the stores of their own that an undo reads again
    stores = re.findall(r'"([a-z-]+)": "(.+?)"', (folder / "components/ask/desk.js").read_text().split("var STORES = {")[1].split("};")[0])
    again = [name for name, file in stores if "function reread(key, done)" in (folder / "components" / file).read_text()]
    body.write_text(text[:-1] + HANDLER.replace("STORES", json.dumps(again)))
    if BUSY:
        changes = folder / "Singletons/Changes.qml"
        head, start = "    function write(bind, v, label, page, settled) {", "    function run(argv, done, options) {"
        text = changes.read_text()
        assert text.count(head) == text.count(start) == 1
        changes.write_text(text.replace(head, "    property bool slowly: false\n" + head + """
        root.slowly = true;
        try { root.writeNow(bind, v, label, page, settled); } finally { root.slowly = false; }
    }
""" + head.replace("write(", "writeNow(")).replace(start, start + "\n        " + SLOW))
    window = subprocess.Popen(["qs", "-p", str(folder)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                              env={**os.environ, "QML_XHR_ALLOW_FILE_READ": "1"})
    try:
        for _ in range(100):
            try:
                if len(json.loads(call("rows"))) > 20:
                    break
            except (RuntimeError, ValueError):
                pass
            time.sleep(0.2)
        good = lists() if sys.argv[1] == "lists" else rows(*map(int, sys.argv[2:4] or (0, 1)))
    finally:
        window.terminate()
        window.wait()
        shutil.rmtree(folder.parent)
    sys.exit(0 if good else 1)


main()
