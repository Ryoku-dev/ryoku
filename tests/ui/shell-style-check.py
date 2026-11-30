"""Check the shell's public theme roles across live reader style changes."""
import itertools
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[2]


def main():
    with tempfile.TemporaryDirectory(prefix="ryoku-style-") as work:
        home = Path(work)
        config = home / "config/ryoku"
        config.mkdir(parents=True)
        cache = home / "cache/ryoku"
        cache.mkdir(parents=True)
        imports = home / "imports/qml"
        (imports / "Ryoku").mkdir(parents=True)
        (imports / "Ryoku/Ui").symlink_to(ROOT / "ryoku/ui")
        (imports / "Lithic").symlink_to(ROOT / "docs/lithic/library/qml/Lithic")
        (imports.parent / "go").symlink_to(ROOT / "docs/lithic/library/go")
        (cache / "colors.json").write_text(json.dumps({"surface": "#10131d", "onSurface": "#ecebff", "primary": "#bdacff", "onPrimary": "#191025"}))
        env = {k: v for k, v in os.environ.items() if not k.startswith(("LITHIC_", "RYOKU_", "RYOSTORE_"))}
        env.update(HOME=work, XDG_CONFIG_HOME=str(home / "config"), XDG_CACHE_HOME=str(home / "cache"),
                   XDG_DATA_HOME=str(home / "data"), XDG_STATE_HOME=str(home / "state"),
                   QT_QPA_PLATFORM="offscreen", QML_XHR_ALLOW_FILE_READ="1", DBUS_SESSION_BUS_ADDRESS="unix:path=" + work + "/no-bus",
                   DBUS_SYSTEM_BUS_ADDRESS="unix:path=" + work + "/no-system-bus",
                   QML_IMPORT_PATH=str(imports) + ":" + str(ROOT / "ryoku/shell/quickshell") + ":" + str(Path.home() / ".local/lib/qt6/qml"))
        env["QML2_IMPORT_PATH"] = env["QML_IMPORT_PATH"]
        log = home / "shell.log"
        with log.open("w") as output:
            process = subprocess.Popen(["qs", "-p", str(Path(__file__).with_name("shell-style-contract.qml")), "--no-color"], env=env, stdout=output, stderr=subprocess.STDOUT)
            try:
                for design, colours, contrast, tint, mode in itertools.product(
                        ("lithic", "material", "adwaita", "fluent"), ("ryoku", "wallpaper"),
                        ("standard", "high"), ("off", "low", "medium"), ("dark", "light")):
                    look = dict(design=design, colours=colours, contrast=contrast, tint=tint)
                    (config / "matugen.json").write_text(json.dumps({"mode": mode}))
                    wallpaper = {"surface": "#f5f0ff" if mode == "light" else "#10131d", "onSurface": "#201c30" if mode == "light" else "#ecebff", "primary": "#7050a0", "onPrimary": "#ffffff"}
                    (cache / "colors.json").write_text(json.dumps(wallpaper))
                    offset = log.stat().st_size
                    temporary = config / "shell.next"
                    temporary.write_text(json.dumps({"theme": look}))
                    temporary.replace(config / "shell.json")
                    deadline = time.monotonic() + 8
                    while time.monotonic() < deadline and process.poll() is None:
                        for line in log.read_text()[offset:].splitlines():
                            if "STYLE_CONTRACT " not in line:
                                continue
                            state = json.loads(line.split("STYLE_CONTRACT ", 1)[1])
                            if all(state.get(key) == value for key, value in look.items()) and state.get("dark") == (mode == "dark") and state.get("paletteReady"):
                                assert state.get("uiDesign") == design, state
                                assert all(state.get(key) for key in ("surfaceMatches", "inkMatches", "accentMatches", "uiPaletteMatches", "fullOwnershipFollowsSetting")), state
                                break
                        else:
                            time.sleep(.1)
                            continue
                        break
                    else:
                        raise RuntimeError(str(look) + " " + mode + " did not follow the live settings:\n" + log.read_text()[-5000:])
                print("96 live style/colour/contrast/tint/mode combinations passed")
            finally:
                process.terminate()
                process.wait(timeout=10)


if __name__ == "__main__":
    main()
