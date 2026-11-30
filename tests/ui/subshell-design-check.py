"""Check original shell geometry independently of the application style and palette."""
import argparse
import json
from pathlib import Path
import sys
import time


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--store-root", type=Path, required=True)
    args = parser.parse_args()
    core = Path(__file__).resolve().parents[2]
    sys.path.insert(0, str(args.store_root / "tools"))
    from ryostore_tools.desktop import Desktop
    from PIL import Image

    records = []
    with Desktop(core, args.store_root / "barstyles/chroma", geometry=(800, 320)) as desktop:
        env = desktop.home("design")
        env["QML_DISABLE_DISK_CACHE"] = "1"
        case = Path(env["HOME"]).parent
        config = Path(env["XDG_CONFIG_HOME"]) / "ryoku/shell.json"
        config.parent.mkdir(parents=True, exist_ok=True)
        config.write_text(json.dumps({"theme": {"design": "lithic", "colours": "ryoku"}}))
        log = case / "qs.log"
        process = desktop.shell_process(["qs", "-p", str(Path(__file__).with_name("subshell-design-probe.qml")), "--no-color"], log, env=env)
        signatures = {}
        try:
            desktop.wait(lambda: "SUBSHELL_DESIGN_READY" in log.read_text(), process, str(log))
            for design, source in [("lithic", None), ("lithic", "original"), ("material", "original"),
                                   ("adwaita", "original"), ("fluent", "original"),
                                   ("fluent", "system"), ("material", "system"),
                                   ("adwaita", "system"), ("lithic", "system"), ("lithic", "unknown")]:
                theme = dict(design=design, colours="wallpaper", contrast="high")
                if source is not None:
                    theme["subshellDesign"] = source
                temporary = config.with_suffix(".next")
                temporary.write_text(json.dumps({"theme": theme}))
                temporary.replace(config)
                expected = "original" if source == "original" else "system"
                state = {}
                deadline = time.monotonic() + 10
                while time.monotonic() < deadline:
                    response = desktop.run(["qs", "ipc", "--pid", str(process.pid), "call", "subshell-design-test", "state"], env=env).stdout.strip()
                    state = json.loads(response)
                    if state.get("source") == expected and state.get("appDesign") == design:
                        break
                    time.sleep(.1)
                else:
                    raise AssertionError(f"Live source did not follow {theme}: {state}")
                original = expected == "original"
                assert state["original"] == original and state["desktopDesign"] == ("native" if original else ""), state
                assert state["overrideDesign"] == "lithic" and state["paletteMatches"] and state["directParent"], state
                assert state["authoredRadius"] == (18 if original else 7), state
                assert state["authoredFont"] == ("monospace" if original else state["sharedFont"]), state
                time.sleep(.35)
                path = case / f'{len(records):02d}-{design}-{expected}.png'
                desktop.screenshot(path)
                im = Image.open(path).convert("RGB")
                ground = im.getpixel((10, 10))
                assert im.getpixel((130, 120)) == (204, 102, 85), "Fill lost during source change"
                assert im.getpixel((260, 30)) != ground, "Authored square gradient corner was rounded"
                assert im.getpixel((370, 80)) != im.getpixel((370, 170)), "Gradient lost"
                assert im.getpixel((485, 100)) == ground and im.getpixel((490, 30)) == ground, "Child clipping lost"
                assert im.getpixel((550, 100)) == (221, 187, 85), "Clipped child disappeared"
                assert im.getpixel((33, 233)) == (68, 51, 170), "Original mode bypassed an explicit DesignScope"
                signature = tuple(im.getpixel((x, y)) for x in range(30, 64) for y in range(30, 64))
                if original:
                    signatures[design] = signature
                records.append(dict(design=design, source=source, state=state, image=str(path)))
            assert len(set(signatures.values())) == 1, "Original geometry changed with the application style"
            desktop.run(["qs", "ipc", "--pid", str(process.pid), "call", "subshell-design-test", "quit"], env=env)
            process.wait(timeout=10)
        finally:
            desktop.stop(process)
        errors = [line for line in log.read_text().splitlines() if any(s in line for s in ("TypeError:", "ReferenceError:", "Binding loop detected", "Cannot assign to"))]
        assert not errors, "\n".join(errors)
        (case / "result.json").write_text(json.dumps(dict(passed=True, cases=records), indent=2) + "\n")
        print("Subshell design PASS: 10 live changes with native rendering, clipping, gradients, palette and app-style isolation", case)


if __name__ == "__main__":
    main()
