#!/usr/bin/env python3
"""The Oni Helper page is one row that opens Ryoni's own Oni Helper page."""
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
    property int attempts: 0
    property var navigated: []
    function fail(msg) { console.log("FAIL " + msg); Qt.quit(); }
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
                    navigate: (id, row) => { test.navigated = test.navigated.concat(id); },
                    confirm: (options, yes) => yes()
                };
                test.page = component.createObject(test, { width: 870, height: 920, hub: hub });
                return;
            }
            var p = test.page;
            if (!p.loaded || !p.children[0].layout.length)
                return;
            var rows = p.schema.rows;
            if (rows.length !== 1) { test.fail("rows: " + rows.length); return; }
            var row = rows[0];
            console.log("ROW " + row.id + " " + row.control + " " + row.actionText);
            var item = p.children[0].rowItems[row.id];
            if (!item || !item.rowControl.ready) return;
            item.rowControl.activate();
            Qt.callLater(function() {
                console.log("NAV " + test.navigated.join(","));
                console.log("PASS Oni Helper");
                Qt.quit();
            });
        }
    }
}
"""

STUB = """
import sys, json
from pathlib import Path
home = Path.home()
cmd = Path(sys.argv[0]).name
with (home / 'calls').open('a') as f:
    print(json.dumps([cmd] + sys.argv[1:]), file=f)
"""


def run_page(names):
    with tempfile.TemporaryDirectory(prefix="oni-page-") as directory:
        home = Path(directory)
        bin_dir = home / "bin"
        bin_dir.mkdir()
        for command in tuple(names) + ("ryoku-host", "ryoku-hub"):
            path = bin_dir / command
            path.write_text("#!" + sys.executable + "\n" + STUB)
            path.chmod(0o700)
        # PATH is this folder alone, so the installed Ryoni in /usr/bin cannot stand in for a stub
        for tool in ("sh", "env", "qs", "dbus-run-session", "dbus-daemon"):
            if shutil.which(tool):
                (bin_dir / tool).symlink_to(shutil.which(tool))
        qml = home / "test.qml"
        qml.write_text(HARNESS.replace("__HUB__", HUB.as_uri()))
        env = dict(os.environ, QT_QPA_PLATFORM="offscreen", HOME=directory, XDG_RUNTIME_DIR=directory,
                   PATH=str(bin_dir),
                   XDG_CONFIG_HOME=str(home / "config"), XDG_DATA_HOME=str(home / "data"), XDG_CACHE_HOME=str(home / "cache"))
        for key in ("WAYLAND_DISPLAY", "DISPLAY", "DBUS_SESSION_BUS_ADDRESS"):
            env.pop(key, None)
        proc = subprocess.run([str(bin_dir / "dbus-run-session"), "--", "qs", "-n", "-p", str(qml)],
                              env=env, capture_output=True, text=True, timeout=25)
        log = proc.stdout + proc.stderr
        calls = home / "calls"
        return log, [json.loads(l) for l in calls.read_text().splitlines()] if calls.exists() else []


@unittest.skipUnless(shutil.which("qs") and shutil.which("dbus-run-session"), "needs Quickshell and DBus")
class OniPage(unittest.TestCase):
    def test_one_row_opens_ryoni(self):
        log, calls = run_page(("oni-helper", "ryoku-ryoni"))
        self.assertIn("PASS Oni Helper", log, log[-3000:])
        self.assertIn("ROW oni-settings action Open in Ryoni", log)
        self.assertNotRegex(log, r"FAIL |TypeError|ReferenceError|Binding loop|is read-only")
        self.assertEqual([c for c in calls if c[0] != "ryoku-hub"],
                         [["ryoku-host", "app", "--label", "ryoku-ryoni", "--", "ryoku-ryoni", "--oni-helper-settings"]])
        self.assertIn("NAV \n", log + "\n")

    # Ryoni installs Oni Helper on its own, so Ryoni without it yet still opens the page
    def test_ryoni_without_oni_helper_still_opens_ryoni(self):
        log, calls = run_page(("ryoku-ryoni",))
        self.assertIn("PASS Oni Helper", log, log[-3000:])
        self.assertIn("ROW oni-settings action Open in Ryoni", log)
        self.assertEqual([c for c in calls if c[0] != "ryoku-hub"],
                         [["ryoku-host", "app", "--label", "ryoku-ryoni", "--", "ryoku-ryoni", "--oni-helper-settings"]])

    def test_missing_ryoni_offers_the_install(self):
        log, calls = run_page(("oni-helper",))
        self.assertIn("PASS Oni Helper", log, log[-3000:])
        self.assertIn("ROW oni-settings link Install Ryoni", log)
        self.assertIn("NAV ryoku-apps", log)
        self.assertNotRegex(log, r"FAIL |TypeError|ReferenceError")
        self.assertEqual([c for c in calls if c[0] != "ryoku-hub"], [])

    def test_search_still_finds_the_page(self):
        script = (
            "import fs from 'node:fs';import vm from 'node:vm';"
            "const s=vm.createContext({});"
            "vm.runInContext(fs.readFileSync(process.argv[1],'utf8').replace(/^\\.pragma .*$/gm,''),s);"
            "console.log(JSON.stringify(s.rows.map(r=>r.keywords)));"
        )
        out = subprocess.run(["node", "--input-type=module", "-e", script, str(HUB / "schema/oni-helper.js")],
                             capture_output=True, text=True, timeout=20)
        for term in ("browser extension", "ember", "model", "pi", "omp", "selection"):
            self.assertIn(term, out.stdout)


if __name__ == "__main__":
    unittest.main()
