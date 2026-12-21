# The QML half of the fx check (parity.mjs runs it).
#   render: draws a QML file as the Hub's scene graph does and saves the window (grabWindow, since
#           grabToImage misses ShaderEffect textures). Only inside a sandbox box on its own weston.
#   compare: the web shot against the QML one, cell by cell, and a side by side: web, QML, and
#           their difference four times over.
import json
import os
import sys


def render(scene, out):
    # wl-box is the box's weston (scripts/sandbox.mjs): run by hand anywhere else, the window
    # would open on that desktop, or through a fallback to X11
    if os.environ.get("WAYLAND_DISPLAY") != "wl-box":
        sys.exit("qml.py render draws only on a sandbox box's own weston: run parity.mjs")
    os.environ["QT_QPA_PLATFORM"] = "wayland"
    from PySide6.QtCore import QTimer, QUrl
    from PySide6.QtGui import QGuiApplication
    from PySide6.QtQuick import QQuickView

    app = QGuiApplication(sys.argv[:1])
    view = QQuickView()
    view.setResizeMode(QQuickView.ResizeMode.SizeViewToRootObject)
    view.setSource(QUrl.fromLocalFile(scene))
    if view.status() != QQuickView.Status.Ready:
        sys.exit("\n".join(error.toString() for error in view.errors()))
    done = []

    def grab():
        if not done:
            done.append(view.grabWindow().save(out))
            app.exit(0 if done[0] else 1)

    view.frameSwapped.connect(lambda: QTimer.singleShot(300, grab))
    QTimer.singleShot(20000, lambda: app.exit(2))
    view.show()
    sys.exit(app.exec())


def compare(web, qml, side, edges):
    import numpy
    from PIL import Image

    a = numpy.asarray(Image.open(web).convert("RGB")).astype(int)
    b = numpy.asarray(Image.open(qml).convert("RGB")).astype(int)
    if a.shape != b.shape:
        sys.exit(f"compare: the shots differ in size, {a.shape} and {b.shape}")
    diff = numpy.abs(a - b)
    cells = []
    for left, right in zip(edges, edges[1:]):
        cell = diff[:, left:right].max(axis=2)
        cells.append({"mean": round(float(cell.mean()), 3), "p99": int(numpy.percentile(cell, 99)),
                      "max": int(cell.max()), "over8": round(float((cell > 8).mean()) * 100, 3)})
    stack = numpy.concatenate([a, b, numpy.minimum(diff * 4, 255)]).astype(numpy.uint8)
    Image.fromarray(stack).save(side)
    print(json.dumps(cells))


if __name__ == "__main__":
    if sys.argv[1:2] == ["render"] and len(sys.argv) == 4:
        render(*sys.argv[2:])
    elif sys.argv[1:2] == ["compare"] and len(sys.argv) == 6:
        compare(*sys.argv[2:5], [int(x) for x in sys.argv[5].split(",")])
    else:
        sys.exit("usage: qml.py render <scene.qml> <out.png> | compare <web.png> <qml.png> <side.png> <x0,x1,...>")
