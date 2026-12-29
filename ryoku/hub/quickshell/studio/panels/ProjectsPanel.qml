pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../editor/Studio.js" as Studio

// the studio's designs: each one a project ryoku-hub keeps under card-studio/projects. Opens the
// last one edited when the studio starts; with none yet it stays open on the ready-made ones
Dialog {
    id: root

    property var project: null
    property var canvas: null
    // the studio's host, for its confirmations
    property var host: null

    property var projects: []
    // ready-made designs to start from: {id, name, moves, thumb}
    property var templates: []
    // a design named from outside, to open instead of the last one
    property string wanted: ""
    property string error: ""
    property string working: ""
    property bool switching: false
    property string renaming: ""

    readonly property string studioDir: (Quickshell.env("XDG_DATA_HOME") || (Quickshell.env("HOME") + "/.local/share")) + "/ryoku/card-studio"

    title: I18n.tr("Designs")
    dialogWidth: 960
    actions: [{ text: I18n.tr("Close"), kind: "quiet" }]
    onAboutToShow: {
        root.renaming = "";
        root.keepThumbnail(() => root.refresh());
        root.showTemplates();
    }

    // ryoku-hub's answer, or null with the error set in the reader's words
    function parsed(ok, out, err) {
        var answer = null;
        try { answer = JSON.parse(out); } catch (e) { answer = null; }
        if (ok && answer && !answer.error)
            return answer;
        var said = answer && answer.error ? answer.error : String(err || "").trim().replace(/^ryoku-hub:\s*/, "");
        root.error = said !== "" ? I18n.tr("Card Studio could not finish: %1").replace("%1", said)
                                 : I18n.tr("Card Studio could not finish. Try again.");
        return null;
    }
    function studio(args, done) {
        root.working = args[0];
        root.error = "";
        Changes.run(["ryoku-hub", "studio"].concat(args), function (ok, out, err) {
            root.working = "";
            var answer = root.parsed(ok, out, err);
            if (answer && done)
                done(answer);
        }, { timeout: args.includes("--picture") ? 120000 : 30000 });
    }
    function refresh(then) {
        root.studio(["list"], function (list) {
            root.projects = (Array.isArray(list) ? list : []).map(p => p.name ? p : Object.assign(p, { name: I18n.tr("My card") }));
            if (then)
                then();
        });
    }

    // the design the studio last had open, else the newest, else a new blank one
    function start() {
        root.refresh(function () {
            var last = root.wanted || state.lastProject;
            root.wanted = "";
            var whole = root.projects.filter(p => !p.damaged);
            if (whole.some(p => p.id === last))
                root.openProject(last);
            else if (whole.length > 0)
                root.openProject(whole[0].id);
            else
                root.create([], () => root.open());
        });
    }
    function showTemplates() {
        if (root.templates.length > 0)
            return;
        Changes.run(["ryoku-hub", "studio", "templates"], function (ok, out) {
            try { root.templates = ok ? JSON.parse(out) : []; } catch (e) { root.templates = []; }
        }, { timeout: 15000 });
    }
    function openProject(id) {
        var damaged = root.projects.find(p => p.id === id && p.damaged);
        if (damaged) {
            root.error = I18n.tr("This design cannot open, because its project file is damaged. What is left of it is in %1").replace("%1", damaged.dir);
            return;
        }
        root.switchTo(id, () => root.close());
    }
    // the open design is on disk before another one opens; then() runs once it has
    function switchTo(id, then) {
        if (root.switching)
            return;
        if (root.project.projectId === id) {
            if (then)
                then();
            return;
        }
        root.switching = true;
        // drawn before the next design is on the canvas, or this tile would show that one
        root.keepThumbnail(() => root.project.flush(function (ok) {
            if (!ok) {
                root.switching = false;
                root.error = root.project.error;
                return;
            }
            root.project.load(id, function (loaded) {
                root.switching = false;
                if (!loaded) {
                    root.error = root.project.error;
                    if (/unknown (picture|QML file) "/.test(root.error))
                        root.offerCopy(id);
                    return;
                }
                state.lastProject = id;
                stateFile.writeAdapter();
                if (then)
                    then();
            });
        }));
    }
    // a design that lost a file never opens again as it is, but the rest of it is still there
    function offerCopy(id) {
        root.host.confirm({
            title: I18n.tr("A file of this design is missing"),
            text: I18n.tr("The design cannot open as it is. A copy opens with everything that is left, and the old one stays in Designs."),
            actionText: I18n.tr("Open a copy in Design"),
            destructive: false
        }, () => root.refresh(() => {
            var lost = root.projects.find(p => p.id === id);
            var name = Studio.freshName(lost ? lost.name : I18n.tr("My card"), root.projects.map(p => p.name));
            root.studio(["rescue", id, name], made => root.openProject(made.id));
        }));
    }
    // args: [] for a blank design, ["--from-worn"], ["--template", id] or ["--picture", file]
    function create(args, then, name) {
        root.refresh(() => root.studio(["create", "--name", Studio.freshName(name || I18n.tr("My card"), root.projects.map(p => p.name))].concat(args), function (made) {
            root.refresh();
            root.switchTo(made.id, function () {
                root.close();
                if (then)
                    then(made);
            });
        }));
    }
    // the open design is named through the editor, so an autosave never writes the old name back
    function rename(id, name) {
        root.renaming = "";
        var n = String(name).trim().slice(0, 24);
        if (n === "")
            return;
        if (root.project.projectId === id) {
            root.project.setName(n);
            root.project.flush(function () { root.refresh(); });
        } else {
            root.studio(["rename", id, n], function () { root.refresh(); });
        }
    }
    function duplicate(id) {
        root.studio(["duplicate", id], function () { root.refresh(); });
    }
    // the open design is left for another before it goes, so no autosave brings it back
    function remove(entry) {
        root.host.confirm({
            title: I18n.tr("Delete %1?").replace("%1", entry.name),
            text: I18n.tr("The design and the pictures you added to it go to the Trash, and you can take them back from there. A design you wear stays as it is."),
            actionText: I18n.tr("Delete")
        }, function () {
            var gone = () => root.studio(["delete", entry.id], function () { root.refresh(); });
            if (root.project.projectId !== entry.id) {
                gone();
                return;
            }
            var other = root.projects.find(p => p.id !== entry.id && !p.damaged);
            if (other)
                root.switchTo(other.id, gone);
            else
                root.create([], gone);
        });
    }
    // the open design's tile shows it as it is now; then() runs once the picture is on disk. Off
    // view the canvas has none of its pictures, so the tile keeps the one from the last save. A
    // window nobody sees draws no frame, so nothing waits on it for longer than a second
    property var waiting: []
    function keepThumbnail(then) {
        var once = () => {
            var next = then;
            then = null;
            if (next)
                next();
        };
        if (root.project.projectId === "" || !root.canvas || !root.canvas.visible) {
            once();
            return;
        }
        root.waiting = root.waiting.concat([once]);
        overdue.restart();
        root.canvas.thumbnail(root.studioDir + "/projects/" + root.project.projectId + "/thumb.png", once);
    }
    Timer {
        id: overdue
        interval: 1000
        onTriggered: {
            var late = root.waiting;
            root.waiting = [];
            late.forEach(once => once());
        }
    }

    FileView {
        id: stateFile
        path: root.studioDir + "/state.json"
        blockLoading: true
        printErrors: false
        JsonAdapter {
            id: state
            property string lastProject: ""
        }
    }

    Column {
        enabled: !root.switching
        width: parent.width
        spacing: LithicTokens.space.s4

        Flow {
            width: parent.width
            spacing: LithicTokens.space.s2
            Plaque {
                kind: "gold"
                glyph: "add"
                text: I18n.tr("New blank design")
                busy: root.working === "create"
                enabled: root.working === ""
                onClicked: root.create([])
            }
            Plaque {
                kind: "line"
                glyph: "style"
                text: I18n.tr("Start from my card")
                enabled: root.working === ""
                onClicked: root.create(["--from-worn"])
            }
        }
        Label {
            width: parent.width
            visible: root.error !== ""
            text: root.error
            typeRole: "detail"
            ink: Lithic.jasper
            textFormat: Text.PlainText
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }

        Item {
            width: parent.width
            height: shelf.height

            Flickable {
                id: shelf
                width: parent.width
                height: Math.min(contentHeight, 520)
                contentHeight: shelves.implicitHeight
                boundsBehavior: Flickable.StopAtBounds
                clip: true

                Column {
                    id: shelves
                    width: shelf.width - LithicTokens.space.s4
                    spacing: LithicTokens.space.s4
                    Label {
                        visible: root.projects.length > 0
                        text: I18n.tr("Yours")
                        typeRole: "group"
                        inkRole: "fg2"
                    }
                    Flow {
                        id: tiles
                        width: parent.width
                        spacing: LithicTokens.space.s4
                        Repeater {
                            model: root.projects
                            delegate: Column {
                                id: tile
                                required property var modelData
                                readonly property bool current: root.project && root.project.projectId === tile.modelData.id
                                width: 150
                                spacing: LithicTokens.space.s1

                                Item {
                                    width: tile.width
                                    height: Math.round(tile.width * 440 / 315)
                                    Accessible.role: Accessible.Button
                                    Accessible.name: I18n.tr("Open %1").replace("%1", tile.modelData.name)
                                    activeFocusOnTab: true
                                    Keys.onReturnPressed: root.openProject(tile.modelData.id)
                                    Keys.onSpacePressed: root.openProject(tile.modelData.id)

                                    FocusRing {
                                        x: -outset
                                        y: -outset
                                        width: parent.width + outset * 2
                                        height: parent.height + outset * 2
                                        cut: LithicTokens.cut.small
                                        keyboardFocusVisible: parent.activeFocus
                                    }
                                    CutRect {
                                        anchors.fill: parent
                                        cut: LithicTokens.cut.small
                                        fill: tile.current ? Tone.chosen : open.hovered ? Lithic.hoverPlane(Lithic.field) : Lithic.field
                                        strokeColor: Lithic.vein
                                        strokeWidth: tile.current ? 0 : Lithic.style.size.hairline
                                        Image {
                                            anchors.fill: parent
                                            anchors.margins: LithicTokens.space.s1
                                            visible: tile.modelData.thumb !== ""
                                            source: tile.modelData.thumb !== "" ? "file://" + tile.modelData.thumb + "?v=" + tile.modelData.updated : ""
                                            sourceSize.width: 315
                                            sourceSize.height: 440
                                            fillMode: Image.PreserveAspectFit
                                            asynchronous: true
                                            cache: false
                                        }
                                        Glyph {
                                            anchors.centerIn: parent
                                            visible: tile.modelData.thumb === ""
                                            name: "style"
                                            size: 28
                                            ink: tile.current ? Tone.chosenInk : Lithic.fg3
                                        }
                                    }
                                    HoverHandler {
                                        id: open
                                        cursorShape: Qt.PointingHandCursor
                                    }
                                    TapHandler {
                                        onTapped: root.openProject(tile.modelData.id)
                                    }
                                }

                                Label {
                                    width: tile.width
                                    visible: root.renaming !== tile.modelData.id
                                    text: tile.modelData.name
                                    typeRole: "label"
                                    textFormat: Text.PlainText
                                    elide: Text.ElideRight
                                }
                                TextField {
                                    id: nameField
                                    width: tile.width
                                    visible: root.renaming === tile.modelData.id
                                    text: tile.modelData.name
                                    maximumLength: 24
                                    Accessible.name: I18n.tr("Design name")
                                    onVisibleChanged: if (visible) { forceActiveFocus(); selectAll(); }
                                    onAccepted: root.rename(tile.modelData.id, text)
                                    Keys.onEscapePressed: root.renaming = ""
                                }
                                Label {
                                    width: tile.width
                                    text: tile.modelData.damaged ? I18n.tr("Its project file is damaged") : new Date(tile.modelData.updated * 1000).toLocaleDateString(Qt.locale(), Locale.ShortFormat)
                                    typeRole: "caption"
                                    inkRole: tile.modelData.damaged ? "fg1" : "fg3"
                                    wrapMode: tile.modelData.damaged ? Text.Wrap : Text.NoWrap
                                    elide: tile.modelData.damaged ? Text.ElideNone : Text.ElideRight
                                }
                                Row {
                                    spacing: LithicTokens.space.s1
                                    IconPlaque {
                                        small: true
                                        kind: "quiet"
                                        glyph: "edit"
                                        accessibleName: I18n.tr("Rename")
                                        enabled: root.working === "" && !tile.modelData.damaged
                                        onClicked: root.renaming = tile.modelData.id
                                    }
                                    IconPlaque {
                                        small: true
                                        kind: "quiet"
                                        glyph: "content_copy"
                                        accessibleName: I18n.tr("Duplicate")
                                        enabled: root.working === "" && !tile.modelData.damaged
                                        onClicked: root.duplicate(tile.modelData.id)
                                    }
                                    IconPlaque {
                                        small: true
                                        kind: "quiet"
                                        glyph: "delete"
                                        accessibleName: I18n.tr("Delete")
                                        enabled: root.working === "" && !!root.host
                                        onClicked: root.remove(tile.modelData)
                                    }
                                }
                            }
                        }
                    }
                    Label {
                        visible: root.templates.length > 0
                        text: I18n.tr("Ready-made, yours to change")
                        typeRole: "group"
                        inkRole: "fg2"
                    }
                    Flow {
                        width: parent.width
                        spacing: LithicTokens.space.s3
                        Repeater {
                            model: root.templates
                            delegate: TemplateTile {
                                required property var modelData
                                template: modelData
                                enabled: root.working === ""
                                onPicked: root.create(["--template", modelData.id], null, I18n.tr(modelData.name))
                            }
                        }
                    }
                }
            }

            ScrollRail {
                flickable: shelf
                anchors.top: shelf.top
                anchors.bottom: shelf.bottom
                anchors.right: shelf.right
            }
        }
    }
}
