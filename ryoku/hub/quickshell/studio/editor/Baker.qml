import QtQuick
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../../Singletons"
import "Studio.js" as Studio

// bakes the project into a design pack: every plane with visible layers is drawn at the size
// Studio.bakePlan gives it, frame by frame when it moves, and `ryoku-hub studio bake` packs the frames
Item {
    id: root

    property var project
    property var canvas
    property bool running: false
    property real progress: 0
    property var result: null

    signal done(var result)
    signal failed(string message)

    property var plan: []
    property int planeIndex: 0
    property int frame: 0
    property int drawn: 0
    property int total: 1
    // A headless pack holds its own lease and finishes encoding in Go.
    property string preparedFrames: ""
    property string framesDir: ""
    property string projectId: ""
    property bool wasPlaying: false
    property real wasTime: 0

    readonly property size thumbSize: Qt.size(315, 440)

    function explain(lead, out, err) {
        var why = "";
        try {
            var o = JSON.parse(out);
            why = o && o.error ? String(o.error) : "";
        } catch (e) {
        }
        if (why === "")
            why = String(err || "").trim();
        return why === "" ? lead : lead + " " + why;
    }

    function bake() {
        if (root.running || !root.project || !root.project.data || root.project.projectId === "" || !root.canvas)
            return;
        root.running = true;
        root.progress = 0;
        root.result = null;
        root.projectId = root.project.projectId;
        root.plan = Studio.bakePlan(root.project.data);
        // every frame, the thumbnail and the packing
        root.total = root.plan.reduce((n, p) => n + p.frames, 0) + 2;
        root.drawn = 0;
        root.wasPlaying = root.canvas.playing;
        root.wasTime = root.canvas.time;
        // the backend reads the palette, words and badge from project.json
        root.project.flush(function (ok) {
            if (!ok) {
                root.stop(I18n.tr("Your changes could not be saved, so the design was not baked. Try again."));
                return;
            }
            if (root.preparedFrames !== "") {
                root.drawFrames(root.preparedFrames);
                return;
            }
            Changes.run(["ryoku-hub", "studio", "frames", root.projectId], function (ok, out, err) {
                var dir = "";
                try {
                    dir = ok ? String(JSON.parse(out).dir || "") : "";
                } catch (e) {
                    dir = "";
                }
                if (dir === "") {
                    root.stop(root.explain(I18n.tr("A folder for the frames could not be made. Check the free space and try again."), out, err));
                    return;
                }
                root.drawFrames(dir);
            }, { timeout: 30000 });
        });
    }

    function drawFrames(dir) {
        root.framesDir = dir;
        if (root.plan.length === 0) {
            root.thumb();
            return;
        }
        Changes.run(["mkdir", "-p", "--"].concat(root.plan.map(p => dir + "/" + p.name)), function (ok, out, err) {
            if (!ok) {
                root.stop(root.explain(I18n.tr("A folder for the frames could not be made. Check the free space and try again."), out, err));
                return;
            }
            root.planeIndex = 0;
            root.frame = 0;
            root.pose();
        }, { timeout: 10000 });
    }

    function pose() {
        root.canvas.renderAt(root.frame / Studio.FPS);
        settle.tries = 0;
        settle.restart();
    }

    // a frame is grabbed once the plane's pictures have loaded and stepped to it; the first
    // frame of a plane gives them a moment to start loading
    Timer {
        id: settle
        property int tries: 0
        interval: settle.tries > 0 ? 50 : (root.frame === 0 ? 60 : 0)
        onTriggered: {
            var step = root.plan[root.planeIndex];
            var item = step.world ? root.canvas.cardItem.reviewBackdrop : root.canvas.planeItem(step.name);
            var ready = !!item && item.captureReady !== false;
            if (!ready && ++settle.tries < 80) {
                settle.restart();
                return;
            }
            if (!ready) {
                root.stop(I18n.tr("The design's pictures could not be loaded, so it was not baked. Try again."));
                return;
            }
            var path = root.framesDir + "/" + step.name + "/" + ("000" + root.frame).slice(-4) + ".png";
            var grabbed = item.grabToImage(function (shot) {
                if (!shot.saveToFile(path)) {
                    root.stop(I18n.tr("A frame of the design could not be written. Check the free space and try again."));
                    return;
                }
                root.drawn++;
                root.progress = root.drawn / root.total;
                root.next();
            }, Qt.size(step.width, step.height));
            if (!grabbed)
                root.stop(I18n.tr("The design could not be drawn. Try again."));
        }
    }

    function next() {
        if (++root.frame < root.plan[root.planeIndex].frames) {
            root.pose();
            return;
        }
        root.frame = 0;
        if (++root.planeIndex < root.plan.length) {
            root.pose();
            return;
        }
        root.thumb();
    }

    function thumb() {
        root.canvas.renderAt(0);
        thumbSettle.tries = 0;
        thumbSettle.restart();
    }

    // the project list shows this picture; without it the project still bakes
    Timer {
        id: thumbSettle
        property int tries: 0
        interval: 60
        onTriggered: {
            var card = root.canvas.cardItem;
            if (card && card.captureReady === false && ++thumbSettle.tries < 40) {
                thumbSettle.restart();
                return;
            }
            var path = root.framesDir.replace(/\/frames\/?$/, "") + "/thumb.png";
            var grabbed = !!card && card.grabToImage(function (shot) {
                shot.saveToFile(path);
                root.thumbDone();
            }, root.thumbSize);
            if (!grabbed)
                root.thumbDone();
        }
    }

    function thumbDone() {
        root.drawn++;
        root.progress = root.drawn / root.total;
        root.writePlan();
    }

    function writePlan() {
        var planes = {};
        for (var i = 0; i < root.plan.length; i++)
            planes[root.plan[i].name] = { frames: root.plan[i].frames, width: root.plan[i].width, height: root.plan[i].height };
        // a fresh view each bake: one that already holds identical text would skip the write,
        // and studio frames has emptied the folder since
        var view = bakeFile.createObject(root, { path: root.framesDir + "/bake.json" });
        view.saved.connect(function () {
            view.destroy();
            root.pack();
        });
        view.saveFailed.connect(function (error) {
            view.destroy();
            root.stop(I18n.tr("The bake plan could not be written. Check the free space and try again."));
        });
        view.setText(JSON.stringify({ fps: Studio.FPS, planes: planes }));
    }

    Component {
        id: bakeFile
        FileView {
            preload: false
            printErrors: false
        }
    }

    function pack() {
        if (root.preparedFrames !== "") {
            root.restore();
            root.done({ ok: true });
            return;
        }
        Changes.run(["ryoku-hub", "studio", "bake", root.projectId], function (ok, out, err) {
            var res = null;
            try {
                res = JSON.parse(out);
            } catch (e) {
                res = null;
            }
            root.result = res;
            if (!ok || !res || !res.ok) {
                root.stop(res && res.error ? String(res.error) : root.explain(I18n.tr("The design could not be packed."), out, err));
                return;
            }
            root.progress = 1;
            root.restore();
            root.done(res);
        }, { timeout: 300000 });
    }

    function restore() {
        root.running = false;
        root.canvas.renderAt(-1);
        root.canvas.time = root.wasTime;
        root.canvas.playing = root.wasPlaying;
    }

    function stop(message) {
        settle.stop();
        thumbSettle.stop();
        root.restore();
        root.failed(message);
    }
}
