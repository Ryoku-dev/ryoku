pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import Lithic
import Ryoku.Ui
import Ryoku.Ui.Singletons

Scope {
    id: root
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
        root.close();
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
    NumberAnimation {
        id: entrance
        target: root
        property: "reveal"
        from: 0
        to: 1
        duration: Lithic.duration(340)
        easing.type: Easing.OutCubic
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
                GradientStop { position: 0.8; color: Lithic.gold }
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
        CutRect {
            x: root.guideRect ? root.guideRect.x : 0
            y: root.guideRect ? root.guideRect.y : 0
            width: root.guideRect ? root.guideRect.width : 0
            height: root.guideRect ? root.guideRect.height : 0
            fill: "transparent"; strokeColor: Lithic.gold; strokeWidth: 3; cut: LithicTokens.cut.mid
        }
    }
    PanelWindow {
        id: panel
        screen: root.screen
        visible: root.active
        color: "transparent"
        anchors.bottom: true
        margins.bottom: 28 - Math.round((1 - root.reveal) * 14)
        implicitWidth: Math.min(620, Math.max(280, (root.screen ? root.screen.width : 1280) - 32))
        implicitHeight: body.implicitHeight + 2 * LithicTokens.space.s3
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "oni-screen"
        WlrLayershell.keyboardFocus: root.active ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None
        CutRect { anchors.fill: parent; opacity: root.reveal; fill: Lithic.stone3; strokeColor: Lithic.vein; strokeWidth: LithicTokens.size.hairline; cut: LithicTokens.cut.mid }
        FocusScope {
            opacity: root.reveal
            anchors.fill: parent
            focus: root.active
            Keys.onEscapePressed: root.close()
            Column {
                id: body
                anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top
                anchors.margins: LithicTokens.space.s3
                spacing: LithicTokens.space.s2
                Row {
                    width: parent.width
                    Label {
                        width: Math.max(0, parent.width - closeButton.implicitWidth)
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("Ask Oni about your screen")
                        typeRole: "title"
                    }
                    Plaque { id: closeButton; glyph: "close"; accessibleName: I18n.tr("Close"); small: true; kind: "quiet"; onClicked: root.close() }
                }
                Row {
                    width: parent.width
                    spacing: LithicTokens.space.s2
                    Label {
                        width: Math.max(0, parent.width - review.implicitWidth - parent.spacing)
                        anchors.verticalCenter: parent.verticalCenter
                        text: root.message || (root.image ? I18n.tr("Ask sends this screen. Guide captures it again and sends accessible control names and prior steps.") : I18n.tr("Screen unavailable."))
                        typeRole: "detail"; inkRole: "fg2"; wrapMode: Text.Wrap; elide: Text.ElideNone
                    }
                    Plaque {
                        id: review
                        text: !root.image ? I18n.tr("Retry") : root.preview ? I18n.tr("Hide") : I18n.tr("Review")
                        small: true; kind: "quiet"; enabled: !root.pending && !root.voice
                        onClicked: { if (root.image) root.preview = !root.preview; else root.open(root.screen); }
                    }
                }
                Image {
                    visible: root.preview && !!root.image
                    width: parent.width
                    height: visible ? Math.min(180, width * 0.56) : 0
                    fillMode: Image.PreserveAspectFit
                    source: visible ? "data:image/png;base64," + root.image.data : ""
                    cache: false
                    asynchronous: true
                }
                Flickable {
                    visible: root.answer !== ""
                    width: parent.width; height: visible ? Math.min(response.implicitHeight, 220) : 0
                    contentWidth: width; contentHeight: response.implicitHeight; clip: true
                    OniAnswer { id: response; width: parent.width; content: root.answer }
                }
                Row {
                    width: parent.width
                    spacing: LithicTokens.space.s2
                    TextField {
                        id: question
                        width: Math.max(0, parent.width - microphone.implicitWidth - send.implicitWidth - guideButton.implicitWidth - parent.spacing * 3)
                        placeholderText: I18n.tr("Ask about this screen")
                        maximumLength: 500
                        enabled: !root.pending
                        onTextEdited: { if (root.guideSteps > 0) { guideExpiry.stop(); Bus.call("oni.guide.clear", {}); } root.guideSteps = 0; root.guideHistory = []; root.guideRect = null; }
                        onAccepted: root.ask()
                    }
                    Plaque { id: microphone; text: root.voiceStopping ? I18n.tr("Transcribing…") : root.voice ? I18n.tr("Stop") : I18n.tr("Speak"); small: true; kind: "quiet"; enabled: !root.pending && !root.voiceStopping; onClicked: root.toggleVoice() }
                    Plaque { id: guideButton; text: root.guideSteps > 0 ? I18n.tr("Next") : I18n.tr("Guide"); small: true; kind: "quiet"; enabled: !!root.image && question.text.trim().length > 0 && !root.pending && !root.voice && root.guideSteps < 12; onClicked: root.nextGuide() }
                    Plaque { id: send; text: root.pending ? I18n.tr("Thinking…") : I18n.tr("Ask"); small: true; enabled: !!root.image && question.text.trim().length > 0 && !root.pending && !root.voice; onClicked: root.ask() }
                }
            }
        }
    }
}
