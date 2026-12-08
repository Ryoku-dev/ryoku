pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import Lithic
import Ryoku.Ui
import Ryoku.Ui.Singletons
import "helper"
import "helper/look"

// Ask Oni about the screen: the screen as it was when the panel opened, a
// question, and Guide, which finds the next control to use and outlines it.
// Built only while it is open (ShellBody); it says when it has closed.
Scope {
    id: root
    signal closed()
    property var screen: null
    property var image: null
    property bool active: false
    property bool scanning: false
    property bool pending: false
    property real reveal: 0
    property bool voice: false
    property bool voiceSeen: false
    property bool voiceStopping: false
    property bool preview: false
    property var guideRect: null
    property int guideSteps: 0
    property string guideTarget: ""
    property var guideHistory: []
    property string answer: ""
    property string message: ""
    property int generation: 0
    onActiveChanged: if (active) entrance.restart()

    function open(target) {
        root.reset();
        root.screen = target || (Quickshell.screens.length ? Quickshell.screens[0] : null);
        if (!root.screen) return;
        const request = ++root.generation;
        Bus.call("oni.screen.capture", { output: root.screen.name }, (ok, value, error) => {
            if (request !== root.generation) return;
            root.image = ok ? value : null;
            root.message = ok ? "" : String(error || I18n.tr("Could not capture the screen."));
            root.active = true;
            if (ok && !Lithic.reduceMotion) {
                root.scanning = true;
                scan.restart();
            }
            Qt.callLater(() => question.forceActiveFocus());
        });
    }
    function close() {
        root.reset();
        root.closed();
    }
    function reset() {
        entrance.stop();
        root.reveal = 0;
        ++root.generation;
        if (root.voice) Bus.call("oni.voice.cancel", {});
        if (root.pending) Bus.call("oni.cancel", {});
        Bus.call("oni.guide.clear", {});
        recapture.stop();
        resolveTarget.stop();
        guideExpiry.stop();
        root.active = false;
        root.scanning = false;
        scan.stop();
        root.pending = false;
        root.voice = false;
        root.voiceSeen = false;
        root.voiceStopping = false;
        root.preview = false;
        root.guideRect = null;
        root.guideSteps = 0;
        root.guideHistory = [];
        root.image = null;
        root.answer = "";
        root.message = "";
        question.text = "";
    }
    function ask() {
        const text = question.text.trim();
        if (!root.image || !text || root.pending || root.voice) return;
        guideExpiry.stop();
        root.guideRect = null;
        root.guideSteps = 0;
        root.guideHistory = [];
        Bus.call("oni.guide.clear", {});
        root.pending = true;
        root.answer = "";
        root.message = "";
        const request = ++root.generation;
        Bus.call("oni.action", { action: "describe_image", image: root.image, mode: "ask_image", subject: text }, (ok, value, error) => {
            if (request !== root.generation || !root.active) return;
            root.pending = false;
            root.answer = ok && value ? String(value.result || "") : "";
            root.message = ok ? "" : String(error || I18n.tr("Oni could not answer."));
        });
    }
    function submitGuide(controls, request) {
        root.active = true;
        root.message = I18n.tr("Thinking…");
        Bus.call("oni.action", { action: "describe_image", image: root.image, mode: "guide_screen", subject: question.text.trim(), controls: controls, history: root.guideHistory }, (ok, result, error) => {
            if (request !== root.generation || !root.active) return;
            if (!ok || !result) { root.pending = false; root.message = String(error || I18n.tr("Oni could not guide this step.")); return; }
            let step;
            try { step = JSON.parse(String(result.result || "")); } catch (_) { step = null; }
            if (!step || typeof step.instruction !== "string" || typeof step.target !== "string") {
                root.pending = false; root.message = I18n.tr("Oni returned an invalid step."); return;
            }
            root.answer = step.instruction;
            if (step.target === "none") {
                root.recordGuideStep();
                root.pending = false;
                root.message = I18n.tr("No reliable target was found.");
                return;
            }
            root.guideTarget = step.target;
            root.active = false;
            resolveTarget.restart();
        });
    }
    function recordGuideStep() {
        root.guideHistory = root.guideHistory.concat([root.answer.replace(/[\x00-\x1f\x7f]/g, " ").trim().slice(0, 100)]).slice(-4);
        root.guideSteps++;
    }
    function nextGuide() {
        if (!root.image || !question.text.trim() || root.pending || root.voice || root.guideSteps >= 12) return;
        guideExpiry.stop();
        root.pending = true;
        root.guideRect = null;
        root.answer = "";
        root.message = I18n.tr("Finding visible controls…");
        root.active = false;
        recapture.restart();
    }
    Timer {
        id: recapture
        interval: 180
        onTriggered: {
            const request = ++root.generation;
            Bus.call("oni.guide.prepare", { output: root.screen.name }, (ok, value, error) => {
                if (request !== root.generation) return;
                if (!ok || !value || !value.controls || !value.controls.length) {
                    root.active = true; root.pending = false;
                    root.message = String(error || I18n.tr("No safe accessible controls are available. You can still ask about the screen."));
                    return;
                }
                Bus.call("oni.screen.capture", { output: root.screen.name, guide: true }, (captured, image, failure) => {
                    if (request !== root.generation) return;
                    root.image = captured ? image : null;
                    if (!captured) {
                        root.active = true; root.pending = false;
                        root.message = String(failure || I18n.tr("Could not capture the screen."));
                        return;
                    }
                    root.submitGuide(value.controls, request);
                });
            });
        }
    }
    Timer {
        id: resolveTarget
        interval: 180
        onTriggered: {
            const request = root.generation;
            Bus.call("oni.guide.resolve", { id: root.guideTarget }, (resolved, rect) => {
                if (request !== root.generation) return;
                root.active = true;
                root.pending = false;
                root.guideRect = resolved ? rect : null;
                if (resolved) root.recordGuideStep();
                if (resolved) guideExpiry.restart();
                if (!resolved) root.answer = "";
                root.message = resolved ? I18n.tr("Highlight is approximate. Check the control label before selecting.") : I18n.tr("The screen changed; ask again before selecting a control.");
            });
        }
    }
    Timer {
        id: guideExpiry
        interval: 10000
        onTriggered: {
            if (!root.guideRect) return;
            root.guideRect = null;
            Bus.call("oni.guide.clear", {});
            root.message = I18n.tr("The highlight expired. Select Next to refresh it.");
        }
    }
    Connections {
        target: Wm
        function onFocusedWindowChanged() { root.checkGuideFocus(); }
        function onFocusedOutputChanged() { root.checkGuideFocus(); }
    }
    function checkGuideFocus() {
        if (!root.guideRect || !Wm.ready) return;
        const focused = Wm.focusedWindow;
        if (!focused || String(focused.id) !== String(root.guideRect.window) || Wm.focusedOutput !== root.guideRect.output) {
            root.guideRect = null;
            guideExpiry.stop();
            Bus.call("oni.guide.clear", {});
            root.answer = "";
            root.message = I18n.tr("The active window changed. Select Next to refresh.");
        }
    }
    function toggleVoice() {
        if (root.pending || root.voiceStopping) return;
        if (root.voice) {
            root.voiceStopping = true;
            const request = root.generation;
            Bus.call("oni.voice.stop", {}, (ok, value, error) => {
                if (!root.active || request !== root.generation || !root.voice) return;
                if (!ok) { root.voice = false; root.voiceStopping = false; root.message = String(error || I18n.tr("Could not stop voice capture.")); }
            });
            return;
        }
        root.voice = true;
        root.voiceSeen = false;
        const request = root.generation;
        root.message = I18n.tr("Preparing microphone…");
        Bus.call("oni.voice.start", {}, (ok, value, error) => {
            if (!root.active || request !== root.generation) return;
            if (!ok) { root.voice = false; root.message = String(error || I18n.tr("Could not start voice capture.")); }
        });
    }
    BusTopic {
        id: voiceTopic
        topic: "dictation"
        active: root.active && root.voice
        onUpdated: {
            const frame = voiceTopic.data || {};
            if (frame.state === "recording") { root.voiceSeen = true; root.message = I18n.tr("Listening… Select Stop when finished."); }
            if (root.voiceSeen && frame.text) {
                question.text = String(frame.text);
                root.voice = false;
                root.voiceStopping = false;
                root.message = "";
                question.forceActiveFocus();
            } else if (root.voiceSeen && frame.state === "idle") {
                root.voice = false;
                root.voiceStopping = false;
                root.message = I18n.tr("No speech detected. Try again.");
            } else if (root.voiceSeen && frame.error) {
                root.voice = false;
                root.voiceStopping = false;
                root.message = String(frame.error);
            }
        }
    }
    // the panel arrives from its edge: a short rise and the design's ease
    NumberAnimation {
        id: entrance
        target: root
        property: "reveal"
        from: 0
        to: 1
        duration: Look.dur(Look.unfoldMs)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Look.unfoldCurve
    }
    PanelWindow {
        id: scanWindow
        visible: root.scanning
        screen: root.screen
        color: "transparent"
        anchors.top: true; anchors.bottom: true; anchors.left: true; anchors.right: true
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "oni-screen-scan"
        WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
        mask: Region {}
        Rectangle {
            id: sweep
            width: parent.width
            height: Math.max(36, parent.height * 0.08)
            y: -height
            opacity: 0.32
            gradient: Gradient {
                GradientStop { position: 0; color: "transparent" }
                GradientStop { position: 0.8; color: Lithic.sel }
                GradientStop { position: 1; color: "transparent" }
            }
        }
        SequentialAnimation {
            id: scan
            NumberAnimation { target: sweep; property: "y"; from: -sweep.height; to: scanWindow.height; duration: 680; easing.type: Easing.OutCubic }
            ScriptAction { script: root.scanning = false }
        }
    }
    PanelWindow {
        screen: root.screen
        visible: root.active && !!root.guideRect
        color: "transparent"
        anchors.top: true; anchors.bottom: true; anchors.left: true; anchors.right: true
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "oni-guide-target"
        WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
        mask: Region {}
        Shape {
            x: root.guideRect ? root.guideRect.x : 0
            y: root.guideRect ? root.guideRect.y : 0
            width: root.guideRect ? root.guideRect.width : 0
            height: root.guideRect ? root.guideRect.height : 0
            cutSize: Look.cutRow
            strokeColor: Lithic.sel
            strokeWidth: 3
        }
    }
    PanelWindow {
        id: panel
        readonly property real us: Tokens.uiScaleFor(root.screen ? root.screen.name : "")
        readonly property real bleed: Math.round(Look.bleed * panel.us)
        screen: root.screen
        visible: root.active
        color: "transparent"
        anchors.bottom: true
        margins.bottom: Math.max(0, Math.round(28 * panel.us) - panel.bleed)
        implicitWidth: card.width + panel.bleed * 2
        implicitHeight: card.height + panel.bleed * 2
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "oni-screen"
        WlrLayershell.keyboardFocus: root.active ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None
        // only the card takes the pointer; the shadow's room passes it on
        mask: Region { x: card.x; y: card.y; width: card.width; height: card.height }

        Item {
            id: scaled
            anchors.fill: parent
            readonly property real lithicScale: panel.us
            Bubble {
                id: card
                readonly property real u: panel.us
                x: panel.bleed
                y: panel.bleed + Math.round((1 - root.reveal) * 14 * card.u)
                width: Math.min(Math.round(620 * card.u), Math.max(Math.round(320 * card.u), (root.screen ? root.screen.width : 1280) - Math.round(32 * card.u) - panel.bleed * 2))
                height: body.implicitHeight + Math.round(28 * card.u)
                opacity: Math.min(1, root.reveal * 1.4)
                transform: Scale {
                    origin.x: card.width / 2
                    origin.y: card.height
                    xScale: 0.96 + 0.04 * root.reveal
                    yScale: 0.96 + 0.04 * root.reveal
                }
                FocusScope {
                    anchors.fill: parent
                    focus: root.active
                    Keys.onEscapePressed: root.close()
                    Column {
                        id: body
                        x: Math.round(16 * card.u)
                        y: Math.round(10 * card.u)
                        width: card.width - Math.round(32 * card.u)
                        spacing: Math.round(10 * card.u)
                        // title and close
                        Item {
                            width: parent.width
                            height: Math.round(40 * card.u)
                            OniBadge { anchors.verticalCenter: parent.verticalCenter; box: 26 }
                            Text2 {
                                x: Math.round(36 * card.u)
                                anchors.verticalCenter: parent.verticalCenter
                                width: parent.width - x - closeButton.width - Math.round(8 * card.u)
                                text: I18n.tr("Ask Oni about your screen")
                                px: 15
                                w: Font.DemiBold
                            }
                            IconButton {
                                id: closeButton
                                anchors.right: parent.right
                                anchors.rightMargin: -Math.round(6 * card.u)
                                anchors.verticalCenter: parent.verticalCenter
                                box: 30
                                glyph: "close"
                                glyphSize: 18
                                label: I18n.tr("Close")
                                onClicked: root.close()
                            }
                        }
                        // what is sent, and a look at it
                        Shape {
                            width: parent.width
                            height: Math.max(Math.round(40 * card.u), note.implicitHeight + Math.round(16 * card.u))
                            cutSize: Look.cutRow
                            fill: Look.inset
                            strokeColor: Look.insetStroke
                            strokeWidth: Qt.colorEqual(Look.insetStroke, "transparent") ? 0 : 1
                            Symbol { id: noteGlyph; x: Math.round(10 * card.u); anchors.verticalCenter: parent.verticalCenter; name: root.image ? "desktop_windows" : "error"; size: 17; ink: root.image ? Lithic.fg3 : Lithic.jasper }
                            Text2 {
                                id: note
                                x: Math.round(36 * card.u)
                                anchors.verticalCenter: parent.verticalCenter
                                width: parent.width - x - review.width - Math.round(16 * card.u)
                                text: root.message || (root.image ? I18n.tr("Ask sends this screen. Guide captures it again and sends accessible control names and prior steps.") : I18n.tr("Screen unavailable."))
                                px: 13
                                color: Lithic.fg2
                                wrapMode: Text.Wrap
                                elide: Text.ElideNone
                            }
                            Chip {
                                id: review
                                anchors.right: parent.right
                                anchors.rightMargin: Math.round(6 * card.u)
                                anchors.verticalCenter: parent.verticalCenter
                                h: 28
                                px: 12
                                tier: "quiet"
                                glyph: !root.image ? "refresh" : root.preview ? "visibility_off" : "visibility"
                                text: !root.image ? I18n.tr("Retry") : root.preview ? I18n.tr("Hide") : I18n.tr("Review")
                                enabled: !root.pending && !root.voice
                                onClicked: { if (root.image) root.preview = !root.preview; else root.open(root.screen); }
                            }
                        }
                        Image {
                            visible: root.preview && !!root.image
                            width: parent.width
                            height: visible ? Math.min(Math.round(180 * card.u), width * 0.56) : 0
                            fillMode: Image.PreserveAspectFit
                            source: visible ? "data:image/png;base64," + root.image.data : ""
                            cache: false
                            asynchronous: true
                        }
                        Item {
                            visible: root.pending && root.answer === ""
                            width: parent.width
                            height: Math.round(24 * card.u)
                            Row {
                                anchors.verticalCenter: parent.verticalCenter
                                spacing: Math.round(8 * card.u)
                                Working { anchors.verticalCenter: parent.verticalCenter; active: parent.parent.visible; size: Math.round(15 * card.u) }
                                Text2 { anchors.verticalCenter: parent.verticalCenter; text: I18n.tr("Thinking…"); px: 12; color: Lithic.fg3 }
                            }
                        }
                        Flickable {
                            visible: root.answer !== ""
                            width: parent.width
                            height: visible ? Math.min(response.implicitHeight, Math.round(220 * card.u)) : 0
                            contentWidth: width
                            contentHeight: response.implicitHeight
                            clip: true
                            boundsBehavior: Flickable.StopAtBounds
                            AnswerText { id: response; width: parent.width; text: root.answer; onLink: url => Qt.openUrlExternally(url); onCopyCode: text => Quickshell.execDetached(["wl-copy", "--", text]) }
                        }
                        // the question, said or typed, and what to do with it
                        Item {
                            width: parent.width
                            height: Math.round(40 * card.u)
                            Shape {
                                id: well
                                width: parent.width - actions.width - Math.round(8 * card.u)
                                height: parent.height
                                cutSize: Look.cutField
                                fill: Look.well
                                strokeColor: question.activeFocus && Look.wellLined ? Lithic.sel : Look.wellStroke
                                strokeWidth: Look.wellLined ? 1 : 0
                                TextInput {
                                    id: question
                                    x: Math.round(14 * card.u)
                                    width: mic.x - x - Math.round(6 * card.u)
                                    anchors.verticalCenter: parent.verticalCenter
                                    focus: true
                                    maximumLength: 500
                                    enabled: !root.pending
                                    color: Lithic.fg
                                    selectionColor: Lithic.alpha(Lithic.sel, 0.35)
                                    selectedTextColor: Lithic.fg
                                    font.family: Look.sans
                                    font.pixelSize: Math.round(13 * card.u)
                                    renderType: Text.NativeRendering
                                    // the caret below is steady; focus turns the built-in blink
                                    // back on, so it goes off again once the focus event is through
                                    cursorVisible: false
                                    onCursorVisibleChanged: if (cursorVisible) cursorVisible = false
                                    onActiveFocusChanged: if (activeFocus) Qt.callLater(() => { question.cursorVisible = true; })
                                    clip: true
                                    Accessible.role: Accessible.EditableText
                                    Accessible.name: hint.text
                                    onTextEdited: { if (root.guideSteps > 0) { guideExpiry.stop(); Bus.call("oni.guide.clear", {}); } root.guideSteps = 0; root.guideHistory = []; root.guideRect = null; }
                                    onAccepted: root.ask()
                                    Text2 { id: hint; visible: question.text.length === 0; anchors.verticalCenter: parent.verticalCenter; text: I18n.tr("Ask about this screen"); px: 13; color: Lithic.fg3 }
                                    Rectangle {
                                        visible: question.activeFocus
                                        x: question.cursorRectangle.x
                                        y: (question.height - height) / 2
                                        width: Math.max(1, Math.round(2 * card.u))
                                        height: Math.round(17 * card.u)
                                        color: Lithic.sel
                                    }
                                }
                                IconButton {
                                    id: mic
                                    anchors.right: parent.right
                                    anchors.rightMargin: Math.round(4 * card.u)
                                    anchors.verticalCenter: parent.verticalCenter
                                    box: 32
                                    glyph: root.voice ? "stop" : "mic"
                                    glyphSize: 17
                                    chosen: root.voice
                                    label: root.voiceStopping ? I18n.tr("Transcribing…") : root.voice ? I18n.tr("Stop") : I18n.tr("Speak")
                                    enabled: !root.pending && !root.voiceStopping
                                    onClicked: root.toggleVoice()
                                }
                            }
                            Row {
                                id: actions
                                anchors.right: parent.right
                                anchors.verticalCenter: parent.verticalCenter
                                spacing: Math.round(6 * card.u)
                                Chip {
                                    anchors.verticalCenter: parent.verticalCenter
                                    glyph: "ads_click"
                                    text: root.guideSteps > 0 ? I18n.tr("Next") : I18n.tr("Guide")
                                    tier: "line"
                                    enabled: !!root.image && question.text.trim().length > 0 && !root.pending && !root.voice && root.guideSteps < 12
                                    onClicked: root.nextGuide()
                                }
                                Chip {
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: I18n.tr("Ask")
                                    keyHint: "Enter"
                                    tier: "accent"
                                    enabled: !!root.image && question.text.trim().length > 0 && !root.pending && !root.voice
                                    onClicked: root.ask()
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
