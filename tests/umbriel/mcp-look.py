#!/usr/bin/env python3
"""Run in agent-computer-use.sh's box: one `ryoku agent mcp` session reads a
GTK 4 window with look, ticks its check box by ref while another window covers
it, and is stopped by Esc twice from a pretend keyboard (argument 1, a fifo)."""

import json
import os
import struct
import subprocess
import sys
import time

APP = """
import gi, sys
gi.require_version("Gtk", "4.0")
from gi.repository import Gtk
def show(app):
    for title in ("probe-check", "probe-cover"):
        window = Gtk.ApplicationWindow(application=app, title=title, default_width=500, default_height=300)
        if title == "probe-check":
            box = Gtk.CheckButton(label="Newsletter")
            box.connect("toggled", lambda b: print("ticked", b.get_active(), flush=True))
            window.set_child(box)
        window.present()
app = Gtk.Application(application_id="dev.ryoku.probe")
app.connect("activate", show)
app.run()
"""

keyboard = os.open(sys.argv[1], os.O_RDWR)
app = subprocess.Popen([sys.executable, "-Ic", APP], stdout=subprocess.PIPE, text=True)
mcp = subprocess.Popen(["ryoku", "agent", "mcp"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
sent = 0


def ask(method, params):
    global sent
    sent += 1
    mcp.stdin.write(json.dumps({"jsonrpc": "2.0", "id": sent, "method": method, "params": params}) + "\n")
    mcp.stdin.flush()
    for line in mcp.stdout:
        reply = json.loads(line)
        if reply.get("id") == sent:
            return reply["result"]
    raise SystemExit("the server ended")


def tool(name, **arguments):
    result = ask("tools/call", {"name": name, "arguments": arguments})
    return "".join(part.get("text", "") for part in result["content"]), bool(result.get("isError"))


try:
    ask("initialize", {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "t", "version": "1"}})
    window = None
    for _ in range(60):
        look = json.loads(tool("look")[0])
        window = next((w["id"] for w in look["windows"] if w.get("title") == "probe-check"), None)
        if window and any(w.get("title") == "probe-cover" for w in look["windows"]):
            break
        time.sleep(0.1)
    look = json.loads(tool("look", window=window, settle=True)[0])
    box = next(c for c in look["controls"] if c.get("name") == "Newsletter")
    said, failed = tool("ui_act", ref=box["ref"], do="click")
    ticked = app.stdout.readline().strip()
    assert ticked == "ticked True", f"{ticked!r} after {said}"
    print("ok   look lists a covered window, and a click by ref ticks its check box")

    for value in (1, 0, 1, 0):
        os.write(keyboard, struct.pack("qqHHi", 0, 0, 1, 1, value))
        time.sleep(0.05)
    time.sleep(0.2)
    said, failed = tool("ui_act", ref=box["ref"], do="click")
    assert failed and "stopped computer use" in said, said
    print("ok   Esc twice stops an agent at work")
finally:
    mcp.kill()
    app.kill()
