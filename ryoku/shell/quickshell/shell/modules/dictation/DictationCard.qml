import QtQuick
import Lithic as L
import Ryoku.Ui.Singletons
import shell.services

Item {
    id: root

    property real s: 1
    property string state: "idle"
    property bool live: false
    property bool busy: false
    property bool loading: false
    property bool failed: false
    property bool offNote: false
    property var levels: []
    property real levelDb: -120
    property string modelName: ""
    property string errorText: ""
    property bool control: false
    property bool working: false
    property string heard: ""
    property string reply: ""
    property bool replyOk: false
    readonly property bool answered: reply !== "" && !live && !working
    // listening again after an answer: the answer stays up while it listens
    readonly property bool followUp: reply !== "" && live && control
    readonly property bool wraps: failed || answered || working || followUp
    // the engine's live text while the person talks
    readonly property bool talking: live && heard !== ""
    implicitHeight: Math.ceil((wraps ? Math.max(120, proofLabel.implicitHeight + 56) : 120) * root.s)

    readonly property string word: offNote ? I18n.tr("Dictation is off")
        : answered ? (replyOk ? I18n.tr("Done") : I18n.tr("Voice command"))
        : working ? I18n.tr("Working on it")
        : failed ? I18n.tr("Dictation failed")
        : loading ? I18n.tr("Preparing the model")
        : followUp ? I18n.tr("Anything else?")
        : live && control ? I18n.tr("Listening for a command")
        : live ? I18n.tr("Listening")
        : state === "inserting" ? I18n.tr("Typing")
        : busy ? I18n.tr("Transcribing") : I18n.tr("Ready")
    readonly property string proof: offNote ? ""
        : answered ? reply
        : working ? "\u201c" + heard + "\u201d"
        : failed ? (errorText || I18n.tr("Open Voice typing in Settings"))
        : loading ? modelName
        : talking ? heard
        : followUp ? reply
        : live && control ? I18n.tr("Say a command, then Super+` to stop")
        : live ? I18n.tr("Speak, then Super+` to stop")
        : busy ? I18n.tr("Turning speech into text") : ""

    // Logical coordinates keep the library's type, cuts and spacing together
    // when the shell scales this surface for a particular output.
    Item {
        width: root.width / root.s
        height: root.height / root.s
        scale: root.s
        transformOrigin: Item.TopLeft

        L.Claim {
            id: claim
            x: 16
            y: 16
            tone: root.answered ? "idle" : root.working ? "becoming"
                : root.failed ? "failed" : root.live ? "alive"
                : root.busy || root.loading ? "becoming" : "idle"
            text: root.word
        }
        L.Working {
            anchors.right: parent.right
            anchors.rightMargin: 16
            y: 16
            active: visible
            visible: !root.live && !root.answered && (root.busy || root.loading || root.working)
        }
        L.Label {
            id: proofLabel
            x: 16
            y: 40
            width: parent.width - 32
            visible: !root.offNote
            text: root.proof
            typeRole: "detail"
            inkRole: root.talking ? "fg" : "fg2"
            wrapMode: root.wraps ? Text.Wrap : Text.NoWrap
            // one line keeps the newest words
            elide: root.talking && !root.wraps ? Text.ElideLeft : Text.ElideRight
            maximumLineCount: root.wraps ? 6 : 1
        }
        EngravedLevel {
            x: 16
            y: 68
            width: parent.width - 96
            height: 32
            visible: !root.offNote && !root.loading && !root.failed && !root.working && !root.answered
            levels: root.levels
            live: root.live
        }
        L.Label {
            anchors.right: parent.right
            anchors.rightMargin: 16
            y: 76
            width: 56
            visible: root.live
            text: (root.levelDb <= -60 ? "< -60" : Math.round(root.levelDb)) + " dB"
            typeRole: L.Lithic.style.look.engraved ? "monoSm" : "caption"
            inkRole: "fg3"
            numeric: true
            horizontalAlignment: Text.AlignRight
        }
    }
}
