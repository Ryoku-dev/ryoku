"""Load each scaffold entry independently in a private native desktop."""
import argparse
import json
from pathlib import Path
import re
import sys
import time


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--store-root", type=Path, required=True)
    parser.add_argument("--subshell-design", choices=("system", "original"), default="system")
    parser.add_argument("--ryoku-root", type=Path, default=Path(__file__).resolve().parents[2])
    args = parser.parse_args()
    store = args.store_root.resolve()
    sys.path.insert(0, str(store / "tools"))
    from ryostore_tools.desktop import Desktop
    item = store / "templates/subshell"
    with Desktop(args.ryoku_root, item, geometry=(1280, 800)) as desktop:
        print("Artifacts:", desktop.root, flush=True)
        baseline = len(desktop.layers())
        cases = [("bar", item / "qml/bar/Main.qml", "modelData: Quickshell.screens[0]"),
                 ("dock", item / "qml/dock/Main.qml", "screen: Quickshell.screens[0], surfaceVisible:true, stageEditing:false"),
                 ("launcher", item / "qml/launcher/Main.qml", ""),
                 ("preview", item / "qml/launcher/Preview.qml", ""),
                 ("barstyle", store / "templates/barstyle/qml/Scene.qml", "modelData: Quickshell.screens[0]")]
        for name, path, props in cases:
            work = desktop.root / name
            work.mkdir()
            qml = work / "probe.qml"
            qml.write_text('''import QtQuick
import Quickshell
ShellRoot {
    id: probe
    property var instance: null
    Component.onCompleted: {
        var c=Qt.createComponent(''' + json.dumps(path.as_uri()) + ''');
        if(c.status!==Component.Ready) throw new Error(c.errorString());
        instance=c.createObject(probe, {''' + props + '''});
        if(!instance) throw new Error(c.errorString());
        ''' + ('instance.show(Quickshell.screens[0].name);' if name == "launcher" else '') + '''
    }
    Timer {
        interval:900
        running:true
        onTriggered: {
            ''' + ('if(!probe.instance.shown) throw new Error("launcher did not show"); probe.instance.hide();' if name == "launcher" else '') + '''
            probe.instance.destroy();
            console.log("TEMPLATE-CONTRACT-PASS");
            finish.start();
        }
    }
    Timer { id:finish; interval:200; onTriggered:Qt.quit() }
}
''')
            env = desktop.home(name)
            config = Path(env["XDG_CONFIG_HOME"]) / "ryoku"
            config.mkdir(parents=True, exist_ok=True)
            (config / "shell.json").write_text(json.dumps({"theme": {"subshellDesign": args.subshell_design}}))
            process = desktop.shell_process(["qs", "-p", str(qml), "--no-color"], work / "qs.log", env=env)
            process.wait(timeout=20)
            log = (work / "qs.log").read_text()
            if "TEMPLATE-CONTRACT-PASS" not in log or re.search(r" ERROR|TypeError|ReferenceError|Unable to assign|not defined", log):
                raise RuntimeError(name + " failed:\n" + log[-5500:])
            deadline = time.monotonic() + 3
            while len(desktop.layers()) != baseline and time.monotonic() < deadline:
                time.sleep(.1)
            assert len(desktop.layers()) == baseline, name + " left a native layer"
            print(name + ": independent load/use/unload passed", flush=True)
    print("5 scaffold entries passed native checks")


if __name__ == "__main__":
    main()
