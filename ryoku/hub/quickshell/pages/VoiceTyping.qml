import QtQuick
import QtQuick.Window
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/screen-capture"
import "../schema/voice-typing.js" as Schema
import "../components/shortcuts/binds.js" as Binds

// voice typing: on or off, which speech model listens, which computer runs it,
// and the microphone it records from
Item {
    id: root

    required property var hub
    property string pendingRow: ""
    property bool refreshDirty: false

    readonly property var store: Changes.stores["dictation"] || null
    readonly property bool loaded: root.store !== null && root.store.loaded
    readonly property bool installed: root.loaded && root.store.installed
    readonly property var current: root.store ? root.store.current : null
    readonly property bool usable: root.store !== null && root.store.usable
    readonly property var custom: root.store ? root.store.customModel : null
    readonly property bool customMissing: root.store !== null && root.store.customMissing
    // the model voice typing is using, by name; empty when none is in use
    readonly property string modelName: root.current ? I18n.tr(root.current.label)
        : root.custom !== null && root.custom.present === true ? I18n.tr("Custom (%1)").arg(root.custom.file)
        : ""
    readonly property var deviceBind: ({ store: "dictation", key: "device" })
    readonly property string deviceError: Changes.error(root.deviceBind)

    // the voice typing shortcut as it is now: its shipped chord, rebound or turned off on Keyboard shortcuts
    readonly property string voiceDef: "SUPER + grave"
    readonly property bool keyKnown: Changes.desktopReady
    readonly property bool keyOff: root.keyKnown && Binds.isOff(Changes.value({ store: "desktop", key: "keybindDisabled" }), root.voiceDef)
    readonly property string keyText: root.keyKnown
        ? Binds.shown(Binds.effective(Changes.value({ store: "desktop", key: "keybindRebinds" }), root.voiceDef), { "grave": "`" })
        : ""

    readonly property bool controlling: Changes.value({ store: "dictation", key: "action" }) === "control"
    // the first-run guide stands in for the Voice rows until voice is on with
    // a model; then the rows return and the state line says how to try it
    readonly property bool guiding: root.loaded && !(root.installed && root.usable && root.store.enabled)
    readonly property var mic: root.store ? root.store.mic : null
    readonly property string micVerdict: root.mic && root.mic.verdict ? root.mic.verdict : ""
    // one gold action in the guide, on the first step not done; a check that
    // cannot run at all does not hold back turning voice on
    readonly property bool micNext: root.usable && root.micVerdict !== "ok" && !(root.mic && root.mic.error)
    readonly property string micText: !root.store ? ""
        : root.store.micChecking ? I18n.tr("Listening for three seconds. Say a sentence.")
        : !root.mic ? I18n.tr("Press Check and say a sentence, as you would to dictate.")
        : root.mic.error ? root.mic.error
        : root.micVerdict === "loud" ? I18n.tr("Too loud: the sound breaks up, so speech turns into noise. Turn it down, then check again.")
        : root.micVerdict === "quiet" ? I18n.tr("Very quiet. Turn it up or move closer, then check again.")
        : root.micVerdict === "silent" ? I18n.tr("Nothing came through. Unmute it, or choose another microphone under Microphone and behaviour.")
        : root.micVerdict === "unclear" ? I18n.tr("No voice stood out from the background. Say a sentence while it listens, close to the computer.")
        : I18n.tr("Clear: your voice stood %1 dB above the background.").arg(root.mic.aboveDb)
    // the chord as words, or a plain name while the shortcuts are still loading or it is off
    readonly property string keyWords: root.keyText !== "" && !root.keyOff ? root.keyText : I18n.tr("the shortcut")

    readonly property string stateLine: !root.loaded ? ""
        : !root.installed ? I18n.tr("The Ryoku engine is not installed.")
        : root.customMissing ? I18n.tr("The configured model file %1 is missing. Choose or download a speech model below.").arg(root.custom.file)
        : !root.store.enabled ? I18n.tr("Off.")
        : !root.usable ? I18n.tr("Choose or download a speech model below to use voice typing.")
        : root.store.state === "recording" && root.modelName !== "" && root.store.activeBackend !== ""
            ? I18n.tr("Listening with %1 on %2.").arg(root.modelName).arg(root.store.activeBackend)
        : root.modelName !== "" && root.controlling ? I18n.tr("Voice control is on. Press %1 and say a command.").arg(root.keyWords)
        : root.modelName !== "" ? I18n.tr("Speech to text is on. Press %1 and speak, using %2.").arg(root.keyWords).arg(root.modelName)
        : I18n.tr("Off.")

    // model rows carry the accuracy and size that decide them, in mono because
    // the characters are the data
    function modelDetail(m) {
        var parts = [I18n.tr(m.language)];
        if (m.wer !== "")
            parts.push(m.wer);
        var busy = root.store.downloading === m.id;
        if (busy)
            parts.push(I18n.tr("Downloading"));
        else if (root.store.removing === m.id)
            parts.push(I18n.tr("Removing"));
        else
            parts.push(m.installed === true ? I18n.tr("Installed") : m.size);
        return parts.join(" · ") + "\n" + I18n.tr(m.detail);
    }

    function customDetail() {
        return root.custom.file + "\n" + (root.custom.present === true
            ? I18n.tr("A model file chosen outside Settings. Pick a model below to replace it.")
            : I18n.tr("The configured model file is missing, so voice typing cannot use it. Pick a model below to replace it."));
    }

    // "model@<id>" is one model row's way to choose the model: the same value as "model"
    function choiceBind(id) {
        return { store: "dictation", key: "model@" + id };
    }

    function choose(id) {
        var m = root.store.modelFor(id);
        if (!m || root.store.downloading !== "" || root.store.removing !== "")
            return;
        if (m.installed === true) {
            Changes.set(root.choiceBind(id), id, "Speech model", "voice-typing");
            return;
        }
        if (Number(m.sizeBytes || 0) > 1000000000) {
            root.hub.confirm({
                title: I18n.tr("Download %1?").arg(I18n.tr(m.label)),
                text: I18n.tr("This model is a %1 download. Voice typing keeps using the model it has until it finishes.").arg(m.size),
                actionText: I18n.tr("Download"),
                store: "dictation"
            }, function () { root.store.download(id); });
            return;
        }
        root.store.download(id);
    }

    function removeModel(id) {
        var m = root.store.modelFor(id);
        if (!m)
            return;
        root.hub.confirm({
            title: I18n.tr("Remove %1?").arg(I18n.tr(m.label)),
            text: I18n.tr("The model is deleted from this computer. You can download it again."),
            actionText: I18n.tr("Remove"),
            store: "dictation"
        }, function () { root.store.removeModel(id); });
    }

    function installEngine() {
        root.store.installEngine();
    }

    function removeEngine() {
        root.hub.confirm({
            title: I18n.tr("Remove voice typing?"),
            text: I18n.tr("This uninstalls the Ryoku engine. Your model choice and any downloaded models stay on disk."),
            actionText: I18n.tr("Remove"),
            store: "dictation"
        }, function () { root.store.removeEngine(); });
    }

    function sectionIndex(id) {
        for (var i = 0; i < page.layout.length; i++)
            if (page.layout[i].id === id)
                return i;
        return -1;
    }

    function focusRow(rowId) {
        if (!rowId)
            return;
        if (page.layout.length === 0 || !root.loaded) {
            root.pendingRow = rowId;
            return;
        }
        if (page.landingRow(rowId) !== "") {
            page.focusRow(rowId);
            return;
        }
        var row = Schema.rows.find(r => r.id === rowId);
        // a deep link may name a section rather than a row
        var at = root.sectionIndex(row ? row.section : rowId);
        if (at >= 0)
            page.chooseSection(at);
    }

    function revisited() {
        if (!root.store || root.store.downloading !== "" || root.store.removing !== "" || root.store.writing > 0)
            return;
        root.refreshDirty = false;
        root.store.reload();
        if (root.pendingRow !== "")
            Qt.callLater(root.focusRow, root.pendingRow);
    }

    // a terminal that installed or removed the engine hands focus back here
    readonly property bool windowActive: Window.active
    onWindowActiveChanged: {
        if (root.windowActive) {
            if (root.visible)
                root.revisited();
            else
                root.refreshDirty = true;
        }
    }

    Component.onCompleted: {
        var had = !!Changes.stores["dictation"];
        Changes.ensureStore("dictation", Qt.resolvedUrl("../components/voice-typing/DictationStore.qml"));
        if (had)
            root.revisited();
    }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "voice-typing"
        schema: root.schema
        stateLine: root.stateLine
        bodies: ({ voice: root.loaded ? null : loadingBody })
        slabBodies: ({ voice: root.guiding ? guideBody : null, control: root.controlling ? examplesBody : null })
        footers: ({
            model: root.store && (root.store.notice !== "" || root.store.modelError !== "") ? modelFooter : null,
            microphone: root.store && root.store.mode === "paste" ? pasteNote : null
        })
        controls: root.controls
        onLayoutChanged: {
            if (root.visible && root.pendingRow !== "") {
                var id = root.pendingRow;
                root.pendingRow = "";
                Qt.callLater(root.focusRow, id);
            }
        }
    }

    readonly property var schema: {
        var rows = Schema.rows.filter(r => r.template !== true
            && (r.id !== "vt-install" || (root.loaded && !root.installed))
            && (r.id !== "vt-remove" || root.installed)
            && !(root.guiding && ["vt-install", "vt-enabled", "vt-action", "vt-punctuation"].indexOf(r.id) >= 0)).map(function (r) {
                // the switch names the real chord and the model; the choice says what the chosen one does
                if (r.id === "vt-enabled")
                    return Object.assign({}, r, {
                        detail: I18n.tr("Press %1 and speak. Press it again, or pause, to finish.").arg(root.keyWords)
                            + (root.installed && root.modelName !== "" ? " " + I18n.tr("Using %1.").arg(root.modelName) : "")
                    });
                if (r.id === "vt-action")
                    return Object.assign({}, r, {
                        detail: root.controlling
                            ? I18n.tr("What you say runs as a command. Say \u201ctype\u201d first to write words instead.")
                            : I18n.tr("What you say is written into the app in front, like dictation on a phone.")
                    });
                if (r.id === "vt-mic-check" && (root.mic || root.store.micChecking))
                    return Object.assign({}, r, { detail: root.micText });
                return r;
            });
        if (root.store) {
            if (root.custom !== null) {
                rows.push({
                    id: "model-custom",
                    section: "model",
                    label: "Custom",
                    detail: root.customDetail(),
                    control: "custom"
                });
            }
            rows = rows.concat(root.store.models.map(m => ({
                id: "model-" + m.id,
                section: "model",
                label: m.label,
                detail: root.modelDetail(m),
                control: "custom",
                activatable: true,
                modelId: m.id,
                // one pack per language would bury the page: only installed ones stand out
                more: m.id.indexOf("tinyasr-") === 0 && m.installed !== true
            })));
        }
        return { title: Schema.title, lead: Schema.lead, sections: Schema.sections, rows: rows, related: Schema.related };
    }

    // each model row the catalogue reports takes the model control; the device
    // and behaviour rows are plain controls the frame draws itself
    readonly property var controls: {
        var c = { "vt-install": installControl, "vt-source": sourceControl, "vt-remove": removeControl, "vt-mic-check": micControl };
        if (root.store)
            root.store.models.forEach(m => c["model-" + m.id] = modelControl);
        c["model-custom"] = customControl;
        return c;
    }

    Component {
        id: loadingBody
        Column {
            spacing: LithicTokens.space.s2
            Row {
                visible: !root.store || root.store.readError === ""
                spacing: LithicTokens.space.s2
                Working {
                    anchors.verticalCenter: parent.verticalCenter
                    active: parent.visible
                }
                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("Reading voice typing.")
                    typeRole: "body"
                    inkRole: "fg2"
                }
            }
            Label {
                visible: root.store !== null && root.store.readError !== ""
                width: parent.width
                text: root.store ? root.store.readError : ""
                typeRole: "body"
                ink: Lithic.jasper
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Plaque {
                visible: root.store !== null && root.store.readError !== ""
                kind: "quiet"
                small: true
                glyph: "refresh"
                text: I18n.tr("Retry")
                onClicked: root.store.reload()
            }
        }
    }

    Component {
        id: installControl
        Plaque {
            property var row: null
            function activate() {
                root.installEngine();
            }
            visible: root.store !== null && !root.store.installed && root.store.packageAvailable
            kind: "gold"
            small: true
            glyph: "download"
            text: I18n.tr("Install")
            onClicked: activate()
        }
    }

    Component {
        id: modelControl
        Row {
            id: ctl
            property var row: null
            readonly property var model: row && root.store ? root.store.modelFor(row.modelId) : null
            readonly property bool busy: model !== null && root.store.downloading === model.id
            readonly property bool removing: model !== null && root.store.removing === model.id
            readonly property bool inUse: model !== null && root.store.activeId() === model.id
            readonly property bool ready: model !== null && model.installed === true
            function activate() {
                if (ctl.model && !ctl.busy && !ctl.inUse)
                    root.choose(ctl.model.id);
            }
            spacing: LithicTokens.space.s2

            Working {
                anchors.verticalCenter: parent.verticalCenter
                visible: ctl.busy || ctl.removing
                active: visible
            }
            BladeProgress {
                anchors.verticalCenter: parent.verticalCenter
                visible: ctl.busy && (root.store.percent >= 0 || downloadClock.slow)
                width: 96
                active: visible
                indeterminate: root.store.percent < 0
                value: Math.max(0, root.store.percent) / 100
            }
            Label {
                anchors.verticalCenter: parent.verticalCenter
                visible: ctl.busy && root.store.percent >= 0
                text: Math.round(root.store.percent) + "%"
                typeRole: "label"
                inkRole: "fg2"
                numeric: true
            }
            Plaque {
                visible: ctl.busy
                kind: "quiet"
                small: true
                enabled: !root.store.cancelRequested
                text: root.store.cancelRequested ? I18n.tr("Stopping") : I18n.tr("Cancel")
                onClicked: root.store.cancelDownload()
            }
            Label {
                anchors.verticalCenter: parent.verticalCenter
                visible: !ctl.busy && ctl.inUse
                text: I18n.tr("In use")
                typeRole: "label"
            }
            Plaque {
                visible: !ctl.busy && !ctl.inUse
                enabled: root.store.downloading === "" && root.store.removing === ""
                kind: "line"
                small: true
                glyph: ctl.ready ? "" : "download"
                text: ctl.ready ? I18n.tr("Use") : I18n.tr("Download")
                onClicked: ctl.activate()
            }
            IconPlaque {
                visible: !ctl.busy && ctl.model !== null && ctl.model.installed === true && ctl.model.removable === true
                enabled: root.store.downloading === "" && root.store.removing === ""
                kind: "quiet"
                small: true
                glyph: "delete"
                accessibleName: ctl.model ? I18n.tr("Remove %1").arg(I18n.tr(ctl.model.label)) : ""
                onClicked: root.removeModel(ctl.model.id)
            }
        }
    }

    Component {
        id: customControl
        Label {
            property var row: null
            text: root.customMissing ? I18n.tr("File missing") : I18n.tr("In use")
            typeRole: "label"
            ink: root.customMissing ? Lithic.jasper : Lithic.fg
        }
    }

    // the microphones PipeWire offers are only known at run time, so this row is
    // the page's own control rather than a static picker
    Component {
        id: sourceControl
        // an Item, not the Picker itself: the row writes "value" into a custom
        // control that has one, and the Picker's is its read-only label. Its
        // implicit width is the stock text control's; a Row here had none, so
        // the picker drew nothing
        Item {
            property var row: null
            implicitWidth: Lithic.style.size.settingsControlMax
            implicitHeight: sourceBox.implicitHeight
            Picker {
                id: sourceBox
                width: parent.width
                options: root.store ? root.store.sourceNames : []
                currentIndex: root.store ? Math.max(0, root.store.sources.findIndex(s => s.name === root.store.source) + 1) : 0
                overlayParent: root.hub ? root.hub.overlayItem : null
                Accessible.name: I18n.tr("Microphone")
                onActivated: index => Changes.set({ store: "dictation", key: "source" },
                                                  root.store.sourceNameAt(index),
                                                  "Microphone", "voice-typing")
            }
        }
    }

    // what voice control understands, a few phrases a group, so the first
    // try is not a guess; Ryoni's line only while it answers the rest
    Component {
        id: examplesBody
        Column {
            id: said
            readonly property var groups: Schema.examples.concat(
                Changes.value({ store: "dictation", key: "askRyoni" }) === false ? [] : [Schema.askExample])
            readonly property int columns: said.width >= 640 ? 2 : 1
            spacing: LithicTokens.space.s2
            Label {
                text: I18n.tr("What you can say")
                typeRole: "title"
            }
            Grid {
                width: parent.width
                columns: said.columns
                columnSpacing: LithicTokens.space.s4
                rowSpacing: LithicTokens.space.s3
                Repeater {
                    model: said.groups
                    delegate: Column {
                        id: group
                        required property var modelData
                        width: (said.width - (said.columns - 1) * LithicTokens.space.s4) / said.columns
                        spacing: LithicTokens.space.s1
                        Label {
                            text: I18n.tr(group.modelData.title)
                            typeRole: "label"
                            inkRole: "fg2"
                        }
                        Flow {
                            width: parent.width
                            spacing: LithicTokens.space.s3
                            Repeater {
                                model: group.modelData.say
                                delegate: Label {
                                    required property string modelData
                                    text: "\u201c" + modelData + "\u201d"
                                    typeRole: "body"
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    // Check records three seconds and judges them; the fix moves the volume of
    // the microphone voice typing uses, then checks again. Gold only as the
    // guide's next step: in its row it is a row action like the others
    Component {
        id: micControl
        Row {
            property var row: null
            property bool primary: false
            function activate() {
                root.store.checkMic();
            }
            spacing: LithicTokens.space.s2
            Working {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.store.micChecking
                active: visible
            }
            Plaque {
                visible: !root.store.micChecking && ["loud", "quiet", "silent"].indexOf(root.micVerdict) >= 0
                kind: parent.primary ? "gold" : "line"
                small: true
                text: root.micVerdict === "loud" ? I18n.tr("Turn it down")
                    : root.micVerdict === "quiet" ? I18n.tr("Turn it up") : I18n.tr("Unmute")
                onClicked: root.store.fixMic()
            }
            Plaque {
                visible: !root.store.micChecking
                // gold unless a fix button beside it is the step's action
                kind: parent.primary && ["loud", "quiet", "silent"].indexOf(root.micVerdict) < 0 ? "gold" : "line"
                small: true
                glyph: "mic"
                text: root.mic ? I18n.tr("Check again") : I18n.tr("Check")
                onClicked: root.store.checkMic()
            }
        }
    }

    // the guide's steps in the order they have to happen; each reads the
    // store, so a terminal or a download that finishes elsewhere ticks it off
    Component {
        id: guideBody
        Column {
            id: guide
            // the 0.6B, not the 110M: on a laptop mic's hiss the 110M heard
            // "voice" as "boys" where the 0.6B typed every word right
            readonly property var starter: root.store.modelFor("parakeet-v2")
            spacing: LithicTokens.space.s4

            component Step: Row {
                id: step
                property int n: 0
                property string title: ""
                property string detail: ""
                property bool done: false
                property bool ready: true
                default property alias tools: tools.data
                width: guide.width
                spacing: LithicTokens.space.s3
                Item {
                    id: marker
                    width: LithicTokens.size.iconPlaqueIcon
                    height: stepTitle.implicitHeight
                    Glyph {
                        anchors.centerIn: parent
                        visible: step.done
                        name: "check"
                        ink: Lithic.jade
                    }
                    Label {
                        anchors.centerIn: parent
                        visible: !step.done
                        text: step.n
                        typeRole: "label"
                        numeric: true
                        ink: step.ready ? Lithic.gold : Lithic.fg3
                    }
                }
                Column {
                    width: step.width - marker.width - step.spacing
                    spacing: LithicTokens.space.s1
                    Label {
                        id: stepTitle
                        text: step.title
                        typeRole: "label"
                        ink: step.ready || step.done ? Lithic.fg : Lithic.fg3
                    }
                    Label {
                        width: parent.width
                        visible: text !== ""
                        text: step.detail
                        typeRole: "detail"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    Row {
                        id: tools
                        topPadding: LithicTokens.space.s1
                        visible: step.ready && !step.done
                        spacing: LithicTokens.space.s2
                    }
                }
            }

            Label {
                text: I18n.tr("Get started")
                typeRole: "title"
            }
            Step {
                n: 1
                title: I18n.tr("Install the voice engine")
                done: root.installed
                detail: root.installed ? "" : root.store.packageAvailable
                    ? I18n.tr("Ryoku's own speech engine. It runs on this computer, so your voice never leaves it. A terminal asks for your password.")
                    : root.store.packageReason
                Plaque {
                    visible: root.store.packageAvailable
                    kind: "gold"
                    small: true
                    glyph: "download"
                    text: I18n.tr("Install")
                    onClicked: root.installEngine()
                }
            }
            Step {
                n: 2
                title: I18n.tr("Download a speech model")
                done: root.usable
                ready: root.installed
                detail: root.usable ? I18n.tr("Using %1.").arg(root.modelName)
                    : guide.starter ? I18n.tr("%1, %2. Accurate English, quick even without a graphics card. Smaller models and other languages are under Engine and model.")
                    .arg(I18n.tr(guide.starter.label)).arg(guide.starter.size) : ""
                Plaque {
                    visible: guide.starter !== null && root.store.downloading === ""
                    kind: "gold"
                    small: true
                    glyph: guide.starter && guide.starter.installed ? "" : "download"
                    text: guide.starter && guide.starter.installed ? I18n.tr("Use") : I18n.tr("Download")
                    onClicked: root.choose("parakeet-v2")
                }
                Working {
                    anchors.verticalCenter: parent.verticalCenter
                    visible: root.store.downloading !== ""
                    active: visible
                }
                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    visible: root.store.downloading !== "" && root.store.percent >= 0
                    text: Math.round(root.store.percent) + "%"
                    typeRole: "label"
                    inkRole: "fg2"
                    numeric: true
                }
            }
            Step {
                n: 3
                title: I18n.tr("Check your microphone")
                done: root.micVerdict === "ok"
                detail: root.micText
                Loader {
                    sourceComponent: micControl
                    onLoaded: item.primary = Qt.binding(() => root.micNext)
                }
            }
            Step {
                n: 4
                title: I18n.tr("Choose what your voice does")
                done: root.store.enabled
                ready: root.usable
                detail: (root.controlling
                    ? I18n.tr("Voice control runs what you say as a command, like \u201copen Firefox\u201d.")
                    : I18n.tr("Speech to text writes what you say into the app in front."))
                    + " " + I18n.tr("Then press %1 and speak.").arg(root.keyWords)
                Segmented {
                    model: [I18n.tr("Speech to text"), I18n.tr("Voice control")]
                    currentIndex: root.controlling ? 1 : 0
                    accessibleName: I18n.tr("Use your voice for")
                    onActivated: index => Changes.set({ store: "dictation", key: "action" },
                                                      index === 1 ? "control" : "type", "Use your voice for", "voice-typing")
                }
                Plaque {
                    anchors.verticalCenter: parent.verticalCenter
                    kind: root.micNext ? "line" : "gold"
                    small: true
                    text: I18n.tr("Turn on")
                    onClicked: Changes.set({ store: "dictation", key: "enabled" }, true, "Use your voice", "voice-typing")
                }
            }
        }
    }

    Component {
        id: removeControl
        Plaque {
            property var row: null
            function activate() {
                root.removeEngine();
            }
            visible: root.store !== null && root.store.installed && root.store.packageAvailable
            kind: "dangerLine"
            small: true
            glyph: "delete"
            text: I18n.tr("Remove")
            onClicked: activate()
        }
    }

    Component {
        id: modelFooter
        Row {
            id: modelNote
            spacing: LithicTokens.space.s3
            readonly property string error: root.store.modelError !== "" ? root.store.modelError : root.deviceError
            property bool revealDirty: false
            function revealError() {
                if (modelNote.error === "")
                    return;
                if (root.visible) {
                    modelNote.revealDirty = false;
                    revealLater.restart();
                } else {
                    modelNote.revealDirty = true;
                }
            }
            // the note sits below every model, so a new error is brought into view once it is placed
            onErrorChanged: modelNote.revealError()
            onVisibleChanged: if (visible && modelNote.revealDirty) modelNote.revealError()
            Component.onCompleted: modelNote.revealError()
            Timer {
                id: revealLater
                interval: 120
                onTriggered: {
                    if (root.visible)
                        page.reveal(modelNote);
                    else
                        modelNote.revealDirty = true;
                }
            }
            Label {
                anchors.verticalCenter: parent.verticalCenter
                width: Math.min(implicitWidth, parent.width - (retryModel.visible ? retryModel.width + LithicTokens.space.s3 : 0))
                text: parent.error !== "" ? parent.error : root.store.notice
                typeRole: "detail"
                ink: parent.error !== "" ? Lithic.jasper : Lithic.fg2
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Plaque {
                id: retryModel
                visible: parent.error !== ""
                kind: "quiet"
                small: true
                glyph: "refresh"
                text: I18n.tr("Retry")
                onClicked: {
                    var id = root.store.failedDownload !== "" ? root.store.failedDownload : root.store.failedRemove;
                    if (root.store.modelError !== "" && root.store.failedDownload !== "")
                        root.choose(root.store.failedDownload);
                    else if (root.store.modelError !== "" && root.store.failedRemove !== "")
                        root.store.removeModel(root.store.failedRemove);
                    else if (root.deviceError !== "")
                        Changes.retry(root.deviceBind);
                    else
                        root.store.reload();
                    if (id !== "" && page.rowItems["model-" + id])
                        page.reveal(page.rowItems["model-" + id]);
                }
            }
        }
    }

    Component {
        id: pasteNote
        Label {
            text: I18n.tr("Paste puts the words on the clipboard and pastes them, so the app cannot drop a character. Your clipboard is restored afterwards.")
            typeRole: "detail"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
    }

    BusyClock {
        id: downloadClock
        running: root.store !== null && root.store.downloading !== ""
    }
}
