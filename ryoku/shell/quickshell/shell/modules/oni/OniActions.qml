pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import Lithic
import Ryoku.Ui.Singletons
import "placement.js" as Placement
import "taps.js" as Taps

Scope {
    id: root
    property var screen: null
    property var pointer: null
    property var taps: []
    property bool selectionReady: false
    property bool pointerReady: false
    property bool active: false
    property string selection: ""
    property string source: ""
    property var image: null
    property string imageSubject: ""
    property bool imageNeedsReview: false
    property string result: ""
    property string message: ""
    property string state: "actions"
    property string lastAction: ""
    property string language: ""
    property int targetID: 0
    property int generation: 0
    property int pointRequest: 0
    property var pointScreen: null


    function focusableActions() {
        let controls;
        if (root.state === "actions") {
            controls = [translate, rewrite, grammar, continueWriting, highlighted, copied];
        } else if (root.state === "imageReview") {
            controls = [imageQuestion, askImage, describeImage, readImage, countImage, cancelImage];
        } else if (root.state === "imageCount") {
            controls = [objectName, submitCount, countBack];
        } else if (root.state === "language") {
            controls = [];
            for (let i = 0; i < languages.count; ++i)
                controls.push(languages.itemAt(i));
            controls.push(languageBack);
        } else {
            controls = [cancel, replaceResult, rerun, copyResult, retry, resultBack];
        }
        return controls.filter(item => item && item.visible && item.enabled);
    }
    function focusAction(step) {
        const controls = root.focusableActions();
        if (!controls.length) return;
        let index = controls.findIndex(item => item.activeFocus);
        index = index < 0 ? (step < 0 ? controls.length - 1 : 0)
                          : (index + step + controls.length) % controls.length;
        controls[index].forceActiveFocus(Qt.TabFocusReason);
    }
    onStateChanged: if (root.active) Qt.callLater(() => root.focusAction(0))
    function tap(targetScreen) {
        const next = Taps.tap(root.taps, Date.now());
        root.taps = next.times;
        if (next.open) {
            Bus.ipc("ryoshot-oni", "analyze", [], (ok, value) => {
                if (!ok || String(value) !== "started") root.open(targetScreen);
            }, "ryoshot");
        }
    }
    function showWhenReady() {
        if (!root.selectionReady || !root.pointerReady) return;
        root.active = true;
        if (root.image) {
            root.state = "imageReview";
            root.message = root.imageNeedsReview ? I18n.tr("Review the image before sending. Anything covering it is included.") : "";
        }
        Qt.callLater(() => root.focusAction(0));
    }
    function open(targetScreen) {
        root.close();
        root.screen = targetScreen || (Quickshell.screens.length ? Quickshell.screens[0] : null);
        root.pointer = null;
        root.selectionReady = false;
        root.pointerReady = false;
        const request = ++root.generation;
        Wm.locatePointer(position => {
            if (request !== root.generation) return;
            let output = null;
            if (position) {
                for (const screen of Quickshell.screens)
                    if (screen.name === position.output) output = screen;
            }
            if (output) {
                root.screen = output;
                root.pointer = position;
                root.pointerReady = true;
                root.showWhenReady();
            } else {
                pointerProbe.start();
            }
        });
        Bus.call("oni.selection", { copied: false }, (ok, value, error) => {
            if (request !== root.generation) return;
            root.selection = ok && value ? String(value.text || "") : "";
            root.source = ok && value ? String(value.source || "") : "";
            root.targetID = ok && value ? Number(value.target || 0) : 0;
            root.message = !ok ? String(error || I18n.tr("Copy text, then choose Use copied text."))
                : root.source === "field" && !root.selection ? I18n.tr("This writing field is empty.")
                : root.source === "clipboard" ? I18n.tr("Check this selection before choosing an action.") : "";
            root.selectionReady = true;
            root.showWhenReady();
        });
    }
    function pointAt(targetScreen, output, x, y, request) {
        Bus.call("oni.image.point", { output: output, x: Math.round(x), y: Math.round(y) }, (ok, value) => {
            if (request !== root.generation) {
                if (ok && value && value.path) Bus.call("oni.image.read", { path: String(value.path) });
                return;
            }
            if (ok && value && value.path) root.openImage(targetScreen, String(value.path), true);
            else root.open(targetScreen);
        });
    }
    function openPoint(targetScreen) {
        root.close();
        const request = ++root.generation;
        Wm.locatePointer(position => {
            if (request !== root.generation) return;
            if (position && position.output) {
                root.pointAt(targetScreen, position.output, position.x, position.y, request);
            } else {
                root.pointRequest = request;
                root.pointScreen = targetScreen;
                pointerProbe.start();
            }
        });
    }
    function openImage(targetScreen, path, needsReview) {
        root.close();
        root.imageNeedsReview = !!needsReview;
        root.screen = targetScreen || (Quickshell.screens.length ? Quickshell.screens[0] : null);
        root.pointer = null;
        root.selectionReady = false;
        root.pointerReady = false;
        const request = ++root.generation;
        Wm.locatePointer(position => {
            if (request !== root.generation) return;
            let output = null;
            if (position) {
                for (const screen of Quickshell.screens)
                    if (screen.name === position.output) output = screen;
            }
            if (output) {
                root.screen = output;
                root.pointer = position;
                root.pointerReady = true;
                root.showWhenReady();
            } else {
                pointerProbe.start();
            }
        });
        Bus.call("oni.image.read", { path: path }, (ok, value, error) => {
            if (request !== root.generation) return;
            root.image = ok && value ? value : null;
            root.source = root.image ? "image" : "";
            root.message = root.image ? "" : String(error || I18n.tr("Could not read the selected image."));
            root.selectionReady = true;
            root.showWhenReady();
        });
    }
    function close() {
        ++root.generation;
        root.pointRequest = 0;
        root.pointScreen = null;
        replaceTimer.stop();
        if (root.targetID)
            Bus.call("oni.clear", { target: root.targetID });
        root.targetID = 0;
        Bus.call("oni.cancel", {});
        root.active = false;
        root.selection = "";
        root.source = "";
        root.image = null;
        root.imageSubject = "";
        objectName.text = "";
        imageQuestion.text = "";
        root.imageNeedsReview = false;
        root.result = "";
        root.message = "";
        root.state = "actions";
        root.lastAction = "";
        root.language = "";
        root.pointer = null;
        pointerProbe.stop();
    }
    function copiedSelection() {
        const request = ++root.generation;
        Bus.call("oni.selection", { copied: true }, (ok, value, error) => {
            if (request !== root.generation || !root.active) return;
            root.selection = ok && value ? String(value.text || "") : "";
            root.targetID = 0;
            root.source = ok ? "clipboard" : "";
            root.message = root.selection ? I18n.tr("Check the selection before choosing an action.") : String(error || I18n.tr("Copy some text first."));
            Qt.callLater(() => root.focusAction(0));
        });
    }
    function highlightedSelection() {
        const request = ++root.generation;
        Bus.call("oni.selection", { primary: true }, (ok, value, error) => {
            if (request !== root.generation || !root.active) return;
            root.selection = ok && value ? String(value.text || "") : "";
            root.source = ok ? "clipboard" : "";
            root.targetID = 0;
            root.message = root.selection ? I18n.tr("Check the selection before choosing an action.") : String(error || I18n.tr("Highlight some text first."));
            Qt.callLater(() => root.focusAction(0));
        });
    }
    function invoke(action, target) {
        if ((!root.selection && !root.image) || root.state === "pending") return;
        root.lastAction = action;
        root.language = target || "";
        root.result = "";
        root.message = "";
        root.state = "pending";
        const request = ++root.generation;
        const payload = root.image ? { action: "describe_image", image: root.image, mode: root.language || "describe" } : { action: action, language: root.language, text: root.selection };
        if (root.image && (root.language === "count_objects" || root.language === "ask_image")) payload.subject = root.imageSubject;
        Bus.call("oni.action", payload, (ok, value, error) => {
            if (request !== root.generation || !root.active) return;
            root.result = ok && value ? String(value.result || "") : "";
            root.message = ok ? "" : String(error || I18n.tr("Oni could not complete the action."));
            root.state = ok ? "result" : "error";
            if (ok && !root.targetID && !root.image)
                root.message = I18n.tr("This text cannot be replaced here. You can copy the result.");
        });
    }
    function replaceResultText() {
        if (root.state !== "result" || !root.targetID || !root.result) return;
        root.active = false;
        replaceTimer.request = root.generation;
        replaceTimer.start();
    }
    function cancelAction() {
        if (root.image) { root.close(); return; }
        ++root.generation;
        Bus.call("oni.cancel", {});
        root.state = "actions";
        root.message = I18n.tr("Canceled.");
    }

    Timer {
        id: replaceTimer
        property int request: 0
        interval: 150
        onTriggered: {
            const request = replaceTimer.request;
            Bus.call("oni.replace", { target: root.targetID, text: root.result, append: root.lastAction === "continue" }, (ok, value, error) => {
                if (request !== root.generation) return;
                if (ok) {
                    root.close();
                } else {
                    root.targetID = 0;
                    root.message = String(error || I18n.tr("Could not safely replace this text. Copy the result instead."));
                    root.state = "result";
                    root.active = true;
                    Qt.callLater(() => root.focusAction(0));
                }
            });
        }
    }

    OniPointerProbe {
        id: pointerProbe
        onFinished: (screen, x, y) => {
            if (root.pointRequest) {
                const request = root.pointRequest;
                const target = root.pointScreen;
                root.pointRequest = 0;
                root.pointScreen = null;
                if (screen) root.pointAt(target, screen.name, x, y, request);
                else root.open(target);
                return;
            }
            if (screen) {
                root.screen = screen;
                root.pointer = { x: x, y: y };
            }
            root.pointerReady = true;
            root.showWhenReady();
        }
    }

    PanelWindow {
        id: window
        visible: root.active
        screen: root.screen
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        exclusiveZone: 0
        anchors.top: true
        anchors.left: true
        readonly property real outputWidth: root.screen ? root.screen.width : 1280
        readonly property real outputHeight: root.screen ? root.screen.height : 800
        readonly property var placement: root.pointer
            ? Placement.place(root.pointer.x, root.pointer.y, implicitWidth, implicitHeight, outputWidth, outputHeight)
            : { x: Math.max(0, (outputWidth - implicitWidth) / 2), y: Math.max(0, (outputHeight - implicitHeight) / 2) }
        margins.left: Math.round(placement.x)
        margins.top: Math.round(placement.y)
        implicitWidth: Math.min(460, (root.screen ? root.screen.width : 1280) - 24)
        implicitHeight: body.implicitHeight + 2 * LithicTokens.space.s3
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "oni-actions"
        WlrLayershell.keyboardFocus: root.active ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None

        CutRect {
            anchors.fill: parent
            fill: Lithic.stone3
            strokeColor: Lithic.vein
            strokeWidth: LithicTokens.size.hairline
            cut: LithicTokens.cut.mid
        }
        FocusScope {
            id: keyboard
            anchors.fill: parent
            focus: root.active
            Keys.onEscapePressed: root.close()
            Keys.onPressed: event => {
                if (event.key === Qt.Key_Left || event.key === Qt.Key_Up) {
                    root.focusAction(-1);
                    event.accepted = true;
                } else if (event.key === Qt.Key_Right || event.key === Qt.Key_Down) {
                    root.focusAction(1);
                    event.accepted = true;
                }
            }
            Column {
                id: body
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: parent.top
                anchors.margins: LithicTokens.space.s3
                spacing: LithicTokens.space.s2
                Label {
                    width: parent.width
                    text: root.image ? I18n.tr("Selected image") : root.selection ? (root.source === "field" ? I18n.tr("Writing field: ") : "") + root.selection.replace(/\s+/g, " ") : I18n.tr("No text")
                    typeRole: "body"
                    maximumLineCount: 1
                    elide: Text.ElideRight
                }
                Image {
                    visible: !!root.image
                    width: parent.width
                    height: visible ? Math.min(160, implicitHeight) : 0
                    source: root.image ? "data:image/png;base64," + root.image.data : ""
                    fillMode: Image.PreserveAspectFit
                }
                Label {
                    visible: root.message !== ""
                    width: parent.width
                    text: root.message
                    typeRole: "detail"
                    inkRole: "fg2"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Label {
                    visible: root.state === "pending"
                    width: parent.width
                    text: I18n.tr("Working…")
                    typeRole: "detail"
                    inkRole: "fg2"
                }
                Flickable {
                    visible: root.state === "result"
                    width: parent.width
                    height: visible ? Math.min(output.implicitHeight, 240) : 0
                    contentWidth: width
                    contentHeight: output.implicitHeight
                    clip: true
                    OniAnswer { id: output; width: parent.width; content: root.result }
                }
                Flow {
                    width: parent.width
                    spacing: LithicTokens.space.s1
                    visible: root.state === "actions"
                    Plaque { id: translate; text: I18n.tr("Translate"); small: true; kind: "quiet"; enabled: !!root.selection; onClicked: root.state = "language" }
                    Plaque { id: rewrite; text: I18n.tr("Rewrite"); small: true; kind: "quiet"; enabled: !!root.selection; onClicked: root.invoke("rewrite", "") }
                    Plaque { id: grammar; text: I18n.tr("Fix grammar"); small: true; kind: "quiet"; enabled: !!root.selection; onClicked: root.invoke("grammar", "") }
                    Plaque { id: continueWriting; text: I18n.tr("Continue writing"); small: true; kind: "quiet"; enabled: !!root.selection; onClicked: root.invoke("continue", "") }
                    Plaque { id: highlighted; text: I18n.tr("Use highlighted text"); small: true; kind: "quiet"; visible: !root.selection; onClicked: root.highlightedSelection() }
                    Plaque { id: copied; text: I18n.tr("Use copied text"); small: true; kind: "quiet"; onClicked: root.copiedSelection() }
                }
                Flow {
                    width: parent.width
                    spacing: LithicTokens.space.s1
                    visible: root.state === "imageReview"
                    Plaque { id: describeImage; text: I18n.tr("Describe"); small: true; kind: "quiet"; onClicked: root.invoke("describe_image", "describe") }
                    Plaque { id: readImage; text: I18n.tr("Read text"); small: true; kind: "quiet"; onClicked: root.invoke("describe_image", "read_text") }
                    Plaque { id: countImage; text: I18n.tr("Count objects"); small: true; kind: "quiet"; onClicked: { root.message = ""; root.state = "imageCount"; } }
                    Plaque { id: cancelImage; text: I18n.tr("Cancel"); small: true; kind: "quiet"; onClicked: root.close() }
                }
                Row {
                    width: parent.width
                    spacing: LithicTokens.space.s2
                    visible: root.state === "imageReview"
                    TextField {
                        id: imageQuestion
                        width: Math.max(0, parent.width - askImage.implicitWidth - parent.spacing)
                        placeholderText: I18n.tr("Ask about this image")
                        maximumLength: 500
                        onAccepted: if (askImage.enabled) askImage.clicked()
                    }
                    Plaque { id: askImage; text: I18n.tr("Ask"); small: true; enabled: imageQuestion.text.trim().length > 0; onClicked: { root.imageSubject = imageQuestion.text.trim(); root.invoke("describe_image", "ask_image"); } }
                }
                Column {
                    width: parent.width
                    spacing: LithicTokens.space.s2
                    visible: root.state === "imageCount"
                    TextField {
                        id: objectName
                        width: parent.width
                        placeholderText: I18n.tr("What should Oni count? e.g. cars")
                        maximumLength: 100
                        onAccepted: if (submitCount.enabled) submitCount.clicked()
                    }
                    Label { width: parent.width; text: I18n.tr("Counts are estimates and may miss obscured objects."); typeRole: "detail"; inkRole: "fg2"; wrapMode: Text.Wrap }
                    Flow {
                        width: parent.width
                        spacing: LithicTokens.space.s1
                        Plaque { id: submitCount; text: I18n.tr("Count"); small: true; kind: "quiet"; enabled: objectName.text.trim().length > 0; onClicked: { root.imageSubject = objectName.text.trim(); root.invoke("describe_image", "count_objects"); } }
                        Plaque { id: countBack; text: I18n.tr("Back"); small: true; kind: "quiet"; onClicked: root.state = "imageReview" }
                    }
                }
                Flow {
                    width: parent.width
                    spacing: LithicTokens.space.s1
                    visible: root.state === "language"
                    Repeater {
                        id: languages
                        model: ["English", "Spanish", "French", "German", "Portuguese", "Japanese", "Korean", "Chinese"]
                        Plaque {
                            required property string modelData
                            text: I18n.tr(modelData)
                            small: true
                            kind: "quiet"
                            onClicked: root.invoke("translate", modelData)
                        }
                    }
                    Plaque { id: languageBack; text: I18n.tr("Back"); small: true; kind: "quiet"; onClicked: root.state = "actions" }
                }
                Flow {
                    width: parent.width
                    spacing: LithicTokens.space.s1
                    visible: root.state === "pending" || root.state === "result" || root.state === "error"
                    Plaque { id: cancel; visible: root.state === "pending"; text: I18n.tr("Cancel"); small: true; kind: "quiet"; onClicked: root.cancelAction() }
                    Plaque { id: replaceResult; visible: root.state === "result" && !root.image; text: root.lastAction === "continue" ? I18n.tr("Insert") : I18n.tr("Replace"); small: true; kind: "quiet"; enabled: !!root.targetID; onClicked: root.replaceResultText() }
                    Plaque { id: rerun; visible: root.state === "result"; glyph: "refresh"; accessibleName: I18n.tr("Run again"); small: true; kind: "quiet"; onClicked: root.invoke(root.lastAction, root.language) }
                    Plaque { id: copyResult; visible: root.state === "result"; text: I18n.tr("Copy result"); small: true; kind: "quiet"; onClicked: Bus.call("oni.copy", { text: root.result }, (ok, value, error) => { if (ok) root.close(); else root.message = String(error || I18n.tr("Could not copy.")); }) }
                    Plaque { id: retry; visible: root.state === "error"; text: I18n.tr("Retry"); small: true; kind: "quiet"; onClicked: root.invoke(root.lastAction, root.language) }
                    Plaque { id: resultBack; visible: root.state !== "pending"; text: I18n.tr("Back"); small: true; kind: "quiet"; onClicked: { root.state = root.image ? "imageReview" : "actions"; root.result = ""; root.message = ""; } }
                }
            }
        }
    }
}
