import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Wayland
import Lithic
import Ryoku.Ui.Singletons
import "../components/about"
import "editor" as Editor
import "editor/Studio.js" as Studio

// one drawing job from backend/studiorender.go, named in RYOKU_STUDIO_JOB: a still of the card or
// of one plane, the moving card as a GIF, or a bake. Its answer is a JSON file; then it quits
Scope {
    id: root

    readonly property var job: JSON.parse(Quickshell.env("RYOKU_STUDIO_JOB") || "{}")
    property bool answered: false

    function answer(what) {
        if (root.answered)
            return;
        root.answered = true;
        out.setText(JSON.stringify(what));
    }
    function fail(why) { root.answer({ error: String(why || "").trim() || "the card could not be drawn" }); }

    // QML that did not load is left out of the picture, so the answer says why
    function drew(problems) {
        root.answer(problems.length > 0 ? { file: root.job.out, problems: problems } : { file: root.job.out });
    }

    FileView {
        id: out
        path: root.job.answer || ""
        preload: false
        printErrors: true
        onSaved: Qt.quit()
        onSaveFailed: Qt.exit(1)
    }

    Component.onCompleted: Lithic.translator = s => I18n.tr(s);

    // grabbing needs a window, so there is one of a single clear pixel that takes no input. A
    // desktop without layer shell gets an ordinary window
    LazyLoader {
        active: Quickshell.env("RYOKU_STUDIO_SURFACE") !== "window"
        PanelWindow {
            implicitWidth: 1
            implicitHeight: 1
            exclusionMode: ExclusionMode.Ignore
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.namespace: "ryoku-card-render"
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
            color: "transparent"
            mask: Region {}
            Drawing {}
        }
    }
    LazyLoader {
        active: Quickshell.env("RYOKU_STUDIO_SURFACE") === "window"
        FloatingWindow {
            implicitWidth: 64
            implicitHeight: 64
            Drawing {}
        }
    }

    component Drawing: Loader {
        anchors.fill: parent
        clip: true
        sourceComponent: !root.job.card ? studio : root.job.card === "own" ? owner : traded
        Component { id: studio; StudioDrawing {} }
        Component {
            id: owner
            Item {
                CardShare {
                    id: own
                    hub: null
                    output: root.job.out
                    scratch: root.job.answer.slice(0, root.job.answer.lastIndexOf("/"))
                    forceMoving: root.job.action === "moving"
                    onErrorChanged: if (own.error !== "") root.fail(own.detail || own.error)
                    onMessageChanged: if (own.message !== "") root.drew([])
                    // the sync still lands in a private temp file, owned by whoever asked for it
                    onCaptured: path => sync.copy(path)
                    onCaptureFailed: reason => root.fail(reason)
                    Component.onCompleted: own.take(root.job.action === "sync" ? "sync" : "save", !own.forceMoving)
                }
                Process {
                    id: sync
                    property string from: ""
                    function copy(path) {
                        from = path;
                        running = true;
                    }
                    command: ["cp", "--", sync.from, root.job.out]
                    onExited: code => code === 0 ? root.drew([])
                        : root.fail("the card picture could not be written")
                }
            }
        }
        Component {
            id: traded
            Item {
                FileView {
                    id: entry
                    path: root.job.card
                    blockLoading: true
                    onLoadFailed: root.fail("the binder card could not be read")
                }
                TradingCard {
                    id: friend
                    traded: JSON.parse(entry.text())
                    cardsStoreRoot: (Quickshell.env("XDG_DATA_HOME") || (Quickshell.env("HOME") + "/.local/share")) + "/ryoku/cards"
                }
                Timer {
                    interval: 80
                    running: true
                    repeat: true
                    property int tries: 0
                    onTriggered: {
                        if (!friend.traded) {
                            stop();
                            root.fail("the binder entry is unreadable");
                            return;
                        }
                        if (!friend.captureReady && ++tries < 150)
                            return;
                        stop();
                        if (!friend.captureReady || !friend.grabToImage(shot => shot.saveToFile(root.job.out) ? root.drew([]) : root.fail("the picture could not be written")))
                            root.fail("the binder card could not be drawn");
                    }
                }
            }
        }
    }

    component StudioDrawing: Item {
        id: drawing

        Editor.Project { id: project }
        Editor.Library {
            id: library
            onReadyChanged: if (library.ready) drawing.open()
        }
        Editor.Canvas {
            id: stage
            width: 630
            height: 880
            project: project
            library: library
        }
        Editor.Baker {
            id: baker
            preparedFrames: root.job.frames || ""
            project: project
            canvas: stage
            onDone: result => root.answer(result)
            onFailed: message => baker.result && baker.result.planes ? root.answer(baker.result) : root.fail(message)
        }
        CardShare {
            id: share
            frontCode: !!root.job.front
            hub: null
            host: stage.design
            output: root.job.out || ""
            forceMoving: root.job.action === "moving"
            onErrorChanged: if (share.error !== "") root.fail(share.detail || share.error)
            onMessageChanged: if (share.message !== "") root.drew(stage.problems)
        }

        function open() {
            if (library.error !== "") {
                root.fail(library.error);
                return;
            }
            // Saves may land while this draws, so a checked render refuses
            // any revision other than the one studiorender.go checked.
            project.load(root.job.project, ok => !ok ? root.fail(project.error)
                : root.job.base && project.diskSum !== root.job.base ? root.fail("changed") : drawing.draw());
        }
        function draw() {
            var loop = project.data.loop;
            stage.renderAt((root.job.at || 0) % loop);
            if (root.job.action === "bake")
                baker.bake();
            else if (root.job.action === "loop")
                looper.begin();
            else if (root.job.plane === "sticker")
                share.take("save", true, true);
            else if (root.job.plane)
                plane.restart();
            else
                share.take("save", root.job.action === "still", false, root.job.linked === true);
        }
        // one loop of the face, the front or one plane, a PNG per frame for the backend to encode
        Timer {
            id: looper
            property int frame: 0
            property int count: 1
            property int tries: 0
            property size size: Qt.size(630, 880)
            // each frame settles a moment: faces own images and animations lag the clock
            interval: looper.tries > 0 ? 50 : 60

            function begin() {
                var s = root.job.plane ? Studio.bakedSize(root.job.plane, true) : null;
                looper.size = s ? Qt.size(s.width, s.height) : Qt.size(630, 880);
                looper.count = Studio.framesFor(project.data.loop);
                // the whole front is drawn bare: no sticker, no pin or seal, no code rulers
                stage.cardItem.omitExportSticker = true;
                stage.cardItem.sealed = false;
                looper.frame = 0;
                looper.pose();
            }
            function pose() {
                stage.renderAt(looper.frame / Studio.FPS);
                looper.tries = 0;
                looper.restart();
            }
            onTriggered: {
                var card = stage.cardItem;
                var face = !root.job.plane && card.faceItem.active;
                var item = root.job.plane ? stage.planeItem(root.job.plane) : face ? card.faceItem : card;
                var ready = !!item && item.captureReady !== false && card.captureReady !== false
                    && !(face && card.faceItem.status === Loader.Loading);
                if (!ready && ++looper.tries < 80) {
                    looper.restart();
                    return;
                }
                if (!ready) {
                    root.fail("the card's pictures could not be loaded in time");
                    return;
                }
                var path = root.job.frames + "/" + ("000" + looper.frame).slice(-4) + ".png";
                var grabbed = item.grabToImage(shot => {
                    if (!shot.saveToFile(path)) {
                        root.fail("a frame could not be written");
                        return;
                    }
                    if (++looper.frame < looper.count)
                        looper.pose();
                    else
                        root.answer({ frames: looper.count, width: looper.size.width, height: looper.size.height, loop: looper.count / Studio.FPS, problems: stage.problems });
                }, looper.size);
                if (!grabbed)
                    root.fail("the card could not be drawn");
            }
        }
        Timer {
            id: plane
            property int tries: 0
            interval: 60
            onTriggered: {
                var item = stage.planeItem(root.job.plane);
                if (item && !item.captureReady && ++plane.tries < 100) {
                    plane.restart();
                    return;
                }
                var size = Studio.planeSize(root.job.plane);
                if (!item || !item.grabToImage(shot => shot.saveToFile(root.job.out) ? root.drew(stage.problems) : root.fail("the picture could not be written"), Qt.size(size.width, size.height)))
                    root.fail("the plane could not be drawn");
            }
        }
    }
}
