pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../editor/Studio.js" as Studio

Column {
    id: root
    required property var project
    required property var picture
    property var marks: []
    property bool tracing: false
    onTracingChanged: root.marks = []
    function trace(px, py) {
        if (root.marks.length >= (root.tracing ? 512 : 32))
            return;
        root.marks = root.marks.concat([{ x: Math.max(0, Math.min(1, px)), y: Math.max(0, Math.min(1, py)), keep: root.include }]);
    }
    property bool include: true
    property string status: ""
    property bool waiting: false
    spacing: LithicTokens.space.s2

    onPictureChanged: root.marks = []
    function run(mode) {
        var id = root.project.projectId;
        var args = ["ryoku-hub", "studio", "depth"];
        args = mode === "install" ? args.concat(["install"]) : args.concat([id, picture.id, mode],
            root.marks.map(p => [p.x, p.y, p.keep ? 1 : 0].join(",")), ["--patch"]);
        root.waiting = true;
        root.status = mode === "install" ? I18n.tr("Checking model files…") : I18n.tr("Separating layers on this device…");
        root.project.flush(ok => {
            if (!ok) {
                root.waiting = false;
                root.status = root.project.error;
                return;
            }
            Changes.run(args, (saved, out, err) => {
                root.waiting = false;
                if (!saved) {
                    root.status = root.project.backendReason(out, err);
                    return;
                }
                if (mode !== "install" && !root.project.applyPatch(id, out)) {
                    root.status = I18n.tr("The design changed while the layers were made. Try again.");
                    return;
                }
                root.status = mode === "install" ? I18n.tr("Local models ready.") : I18n.tr("New layers added. The original is hidden.");
            }, { timeout: 310000 });
        });
    }
    Label {
        width: root.width
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
        text: root.tracing ? I18n.tr("Draw around the subject or tap each corner. The last point joins the first.") : I18n.tr("Tap the subject. Mark anything to leave out. With no marks, the centre is selected. Your picture stays here.")
    }
    Segmented {
        width: root.width
        accessibleName: I18n.tr("Selection method")
        model: [I18n.tr("Local models"), I18n.tr("Lasso")]
        Binding on currentIndex { value: root.tracing ? 1 : 0 }
        onActivated: i => root.tracing = i === 1
    }
    Image {
        id: preview
        width: root.width
        height: Math.min(250, width * sourceSize.height / Math.max(1, sourceSize.width))
        fillMode: Image.PreserveAspectFit
        source: Studio.sourceUrl(root.project, root.picture)
        Item {
            anchors.centerIn: parent
            width: preview.paintedWidth
            height: preview.paintedHeight
            Repeater {
                model: root.marks
                delegate: Rectangle {
                    required property var modelData
                    width: root.tracing ? 4 : 10
                    height: width
                    radius: 5
                    x: modelData.x * preview.paintedWidth - width / 2
                    y: modelData.y * preview.paintedHeight - height / 2
                    border.width: root.tracing ? 0 : 2
                    border.color: Lithic.ground
                    color: modelData.keep ? Lithic.gold : Lithic.fg
                }
            }
            MouseArea {
                anchors.fill: parent
                enabled: !root.waiting
                preventStealing: root.tracing
                onPressed: event => root.trace(event.x / width, event.y / height)
                onPositionChanged: event => {
                    if (pressed && root.tracing) {
                        var prev = root.marks[root.marks.length - 1];
                        if (!prev || Math.hypot(event.x - prev.x * width, event.y - prev.y * height) > 2)
                            root.trace(event.x / width, event.y / height);
                    }
                }
            }
        }
    }
    Segmented {
        width: root.width
        visible: !root.tracing
        model: [I18n.tr("Keep"), I18n.tr("Remove"), I18n.tr("Reset")]
        accessibleName: I18n.tr("Subject marks")
        Binding on currentIndex { value: root.include ? 0 : 1 }
        onActivated: i => {
            if (i === 2)
                root.marks = [];
            root.include = i !== 1;
        }
    }
    Flow {
        width: root.width
        visible: root.tracing
        enabled: !root.waiting
        spacing: LithicTokens.space.s1
        Plaque { kind: "line"; small: true; text: I18n.tr("Trace cutout"); enabled: root.marks.length >= 3; onClicked: root.run("lasso") }
        Plaque { kind: "quiet"; small: true; text: I18n.tr("Reset"); onClicked: root.marks = [] }
    }
    Flow {
        visible: !root.tracing
        width: root.width
        enabled: !root.waiting
        spacing: LithicTokens.space.s1
        Plaque { kind: "line"; small: true; text: I18n.tr("Cut out"); onClicked: root.run("cutout") }
        Plaque { kind: "line"; small: true; text: I18n.tr("Parallax"); onClicked: root.run("parallax") }
        Plaque { kind: "line"; small: true; text: I18n.tr("Depth map"); onClicked: root.run("map") }
        Plaque { kind: "quiet"; small: true; text: I18n.tr("Get models · 40 MB"); onClicked: root.run("install") }
    }
    Label {
        width: root.width
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
        textFormat: Text.PlainText
        visible: !root.tracing || root.status !== ""
        text: root.status || I18n.tr("Optional CPU tools use Depth Anything V2 and SlimSAM from Hugging Face. Python setup is in the Studio guide.")
    }
}
