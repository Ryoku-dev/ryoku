#!/usr/bin/env python3
"""Exercise the real Hub controls against a private service and clipboard."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

HUB = Path(os.environ.get("RYOKU_TEST_HUB_QML", Path(__file__).resolve().parents[1] / "ryoku/hub/quickshell"))
HARNESS = """
import QtQuick
import Quickshell
import "__HUB__/Singletons" as Backend

ShellRoot {
    id: test
    property var page
    property int stage: 0
    property int attempts: 0
    property bool sawMasterBusy: false
    property bool sawBrowserBusy: false
    function fail(msg) { console.log("FAIL " + stage + " " + msg); Qt.quit(); }
    function control(id) {
        return page.children[0].rowItems["oni-" + id].rowControl;
    }
    Timer {
        interval: 100
        running: true
        repeat: true
        onTriggered: {
            if (++test.attempts > 100) { test.fail("timeout"); return; }
            if (!test.page) {
                Backend.Settings.apply({});
                var component = Qt.createComponent("__HUB__/pages/OniHelper.qml");
                if (component.status !== Component.Ready) { test.fail(component.errorString()); return; }
                var hub = {
                    wide: true, sizeClass: "expanded", noticeInset: 0, overlayItem: null,
                    gate: () => true, rowAvailable: () => true, pageAvailable: () => true,
                    providerRowsFor: () => [], unhonoredReason: () => "",
                    navigate: () => {}, confirm: (options, yes) => yes()
                };
                test.page = component.createObject(test, { width: 870, height: 920, hub: hub });
                return;
            }
            var p = test.page;
            if (p.busy) {
                // While a switch job runs, its row must say what is happening.
                if (p.job === "switch") {
                    var master = p.schema.rows.find(r => r.id === "oni-enabled");
                    var sel = p.schema.rows.find(r => r.id === "oni-selections");
                    if (test.stage === 2 && !test.sawMasterBusy) {
                        if (!master || master.detail !== "Turning on…") { test.fail("master detail while turning on: " + (master && master.detail)); return; }
                        test.sawMasterBusy = true;
                    }
                    if (test.stage === 3 && !test.sawBrowserBusy) {
                        if (!sel || sel.detail !== "Saving…") { test.fail("browser detail while saving: " + (sel && sel.detail)); return; }
                        test.sawBrowserBusy = true;
                    }
                }
                return;
            }
            if (!p.loaded || !p.children[0].layout.length)
                return;
            if (p.failure && test.stage !== 9) { test.fail(p.failure); return; }
            switch (test.stage++) {
            case 0:
                if (p.prefs) { test.fail("stopped service"); return; }
                test.control("start").activate();
                break;
            case 1:
                if (!p.prefs || p.prefs.enabled) { test.fail("saved preferences"); return; }
                test.control("enabled").activate();
                break;
            case 2:
                if (!p.prefs.enabled || p.prefs.browser) { test.fail("master switch"); return; }
                test.control("selections").activate();
                break;
            case 3:
                if (!p.active || p.browser.id !== "chromium") { test.fail("browser switch"); return; }
                test.control("install").activate();
                break;
            case 4:
                if (!p.browser.registered || p.live) { test.fail("registration is not a handshake"); return; }
                p.selectBrowser(1);
                break;
            case 5:
                if (!p.gecko || p.browser.registered) { test.fail("changed browser"); return; }
                test.control("path").activate();
                break;
            case 6:
                if (!p.notice) { test.fail("missing copy feedback"); return; }
                test.control("install").activate();
                break;
            case 7:
                if (!p.live || !p.gecko) { test.fail("wrong browser after reordering"); return; }
                test.control("install").activate();
                break;
            case 8:
                if (p.browser.registered || p.live) { test.fail("remove"); return; }
                test.control("open").activate();
                break;
            case 9:
                if (p.failure !== "Browser unavailable") { test.fail("error hidden"); return; }
                if (!test.sawMasterBusy || !test.sawBrowserBusy) { test.fail("busy detail never observed"); return; }
                console.log("PASS Oni Helper");
                Qt.quit();
            }
        }
    }
}
"""

COMMAND = """
import sys, json, time
from pathlib import Path
home = Path.home()
cmd = Path(sys.argv[0]).name
args = sys.argv[1:]
if cmd == 'ryoku-hub':
    print('{}')
    sys.exit()
with (home / 'calls').open('a') as f:
    print(json.dumps([cmd] + args), file=f)
if cmd == 'wl-copy':
    sys.exit()
if cmd == 'systemctl':
    (home / 'started').touch()
    sys.exit()
if args == ['browser', 'status']:
    if not (home / 'started').exists():
        sys.exit(1)
    print(json.dumps(dict(preferences=dict(enabled=(home / 'on').exists(), browser=(home / 'auto').exists()),
                          connected=dict(firefox=True))))
elif args == ['enable']:
    time.sleep(0.6)
    (home / 'on').touch()
elif args == ['browser', 'enable']:
    time.sleep(0.6)
    (home / 'auto').touch()
elif args[:2] == ['browser', 'open'] and not (home / 'firefox').exists():
    sys.exit('Browser unavailable')
else:
    if len(args) == 3:
        if args[1] == 'install':
            (home / args[2]).touch()
        elif args[1] == 'remove':
            (home / args[2]).unlink()
    ids = ['chromium', 'firefox']
    if (home / 'firefox').exists():
        ids.reverse()
    print(json.dumps(dict(browsers=[
        dict(id=i, name=i.title(), family=i, available=True, registered=(home / i).exists(),
             path='/a path/' + (i if i == 'chromium' else 'manifest.json'),
             page='about:debugging', automatic=i=='chromium', installed=False) for i in ids])))
"""


@unittest.skipUnless(shutil.which("qs") and shutil.which("dbus-run-session"), "needs Quickshell and DBus")
class OniPage(unittest.TestCase):
    def test_actions_stay_with_the_selected_browser(self):
        with tempfile.TemporaryDirectory(prefix="oni-page-") as directory:
            home = Path(directory)
            for command in ("oni-helper", "ryoku-hub", "wl-copy", "systemctl"):
                path = home / command
                path.write_text("#!" + sys.executable + "\n" + COMMAND)
                path.chmod(0o700)
            qml = home / "test.qml"
            qml.write_text(HARNESS.replace("__HUB__", HUB.as_uri()))
            env = dict(os.environ, QT_QPA_PLATFORM="offscreen", HOME=directory, XDG_RUNTIME_DIR=directory,
                       PATH=directory + ":" + os.environ["PATH"], XDG_CONFIG_HOME=str(home / "config"),
                       XDG_DATA_HOME=str(home / "data"), XDG_CACHE_HOME=str(home / "cache"))
            for key in ("WAYLAND_DISPLAY", "DISPLAY", "DBUS_SESSION_BUS_ADDRESS"):
                env.pop(key, None)
            proc = subprocess.run(["dbus-run-session", "--", "qs", "-n", "-p", str(qml)],
                                  env=env, capture_output=True, text=True, timeout=25)
            log = proc.stdout + proc.stderr
            self.assertIn("PASS Oni Helper", log, log[-3000:])
            self.assertNotRegex(log, r"FAIL |TypeError|ReferenceError|Binding loop|is read-only")
            calls = [json.loads(line) for line in (home / "calls").read_text().splitlines()]
            self.assertEqual([c for c in calls if c[-1] not in ("list", "status")], [
                ["systemctl", "--user", "enable", "--now", "oni-helper.service"],
                ["oni-helper", "enable"], ["oni-helper", "browser", "enable"],
                ["oni-helper", "browser", "install", "chromium"], ["wl-copy", "--", "/a path/manifest.json"],
                ["oni-helper", "browser", "install", "firefox"], ["wl-copy", "--", "/a path/manifest.json"],
                ["oni-helper", "browser", "open", "firefox"], ["oni-helper", "browser", "remove", "firefox"],
                ["oni-helper", "browser", "open", "firefox"]])


if __name__ == "__main__":
    unittest.main()
