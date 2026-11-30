"""Verify StyleRect's parent API and native live four-style rendering."""
import argparse
import json
from pathlib import Path
import shutil
import sys
import tempfile
import time


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--store-root", type=Path, required=True)
    args = parser.parse_args()
    core = Path(__file__).resolve().parents[2]
    sys.path.insert(0, str(args.store_root / "tools"))
    from ryostore_tools.desktop import Desktop
    from PIL import Image
    item = args.store_root / "barstyles/chroma"
    desktop = Desktop(core, item, geometry=(900, 400))
    short = Path("/home/nero/.cache/b")
    short.mkdir(exist_ok=True)
    desktop.runtime = Path(tempfile.mkdtemp(prefix="style-", dir=short))
    desktop.runtime.chmod(0o700)
    desktop.env["XDG_RUNTIME_DIR"] = str(desktop.runtime)
    result = {}
    with desktop:
        env = desktop.home("test")
        env["QML_DISABLE_DISK_CACHE"] = "1"
        case = Path(env["HOME"]).parent
        log = case / "qs.log"
        process = desktop.shell_process(["qs", "-p", str(core / "tests/ui/style-rect-probe.qml"), "--no-color"], log, env=env)
        try:
            desktop.wait(lambda: "STYLE_RECT_READY" in log.read_text(), process, str(log))
            signatures = []
            for design in ("lithic", "material", "adwaita", "fluent"):
                desktop.run(["qs", "ipc", "--pid", str(process.pid), "call", "style-rect-test", "style", design], env=env)
                time.sleep(.4)
                path = case / (design + ".png")
                desktop.screenshot(path)
                im = Image.open(path).convert("RGB")
                ground = im.getpixel((10, 10))
                assert im.getpixel((130, 100)) == (204, 102, 85), "Plain fill disappeared"
                assert im.getpixel((260, 30)) == (255, 255, 255), "Square corner/border disappeared"
                assert im.getpixel((370, 100)) != ground, "Gradient disappeared after a style change"
                assert im.getpixel((370, 100)) != im.getpixel((370, 220)), "Gradient became flat"
                assert im.getpixel((600, 130)) == (204, 102, 85), "Child fill or direct parent references failed"
                assert im.getpixel((735, 140)) == ground, "Clipped children overflowed the side"
                assert im.getpixel((740, 30)) == ground, "Clipped children overflowed the corner"
                assert im.getpixel((790, 120)) == (221, 187, 85), "Clipping removed the content"
                signatures.append(tuple(im.getpixel((x, y)) for x in range(30, 65) for y in range(30, 65)))
                result[design] = str(path)
            assert len(set(signatures)) == 4, "The four corner styles did not render differently"
            desktop.run(["qs", "ipc", "--pid", str(process.pid), "call", "style-rect-test", "quit"], env=env)
            process.wait(timeout=10)
        finally:
            desktop.stop(process)
        bad = [line for line in log.read_text().splitlines() if any(s in line for s in ("STYLE_RECT_FAIL", "ReferenceError:", "TypeError:", "Binding loop detected", "Cannot assign to"))]
        assert not bad, "\n".join(bad)
        (case / "result.json").write_text(json.dumps({"passed": True, "images": result, "scope": "StyleRect explicit design API; file preference integration is checked by item native_check.py"}, indent=2) + "\n")
        shutil.rmtree(Path(env["XDG_CACHE_HOME"]), ignore_errors=True)
        print("StyleRect PASS", case)


if __name__ == "__main__":
    main()
