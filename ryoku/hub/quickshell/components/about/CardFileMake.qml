import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import ".."

// Share a Card Studio project as a card file: make and seal it, show the author the same checks
// the person who adds it will see, then the QR. The file and the QR travel together; either one
// alone opens nothing. The QR text holds the card's key, so it is only handed to wl-copy and
// qrencode on stdin and is dropped when this is reset.
Column {
    id: root

    required property string projectId
    property string projectName: ""
    property bool busy: false
    property string error: ""
    property string note: ""
    // the reply of `studio card-file`
    property var made: null
    property string qrText: ""
    property string qrPicture: ""
    readonly property string scratch: Quickshell.env("XDG_RUNTIME_DIR") || "/tmp"
    readonly property bool done: !!root.made && root.made.ok === true

    spacing: LithicTokens.space.s3

    function reset() {
        if (root.qrPicture !== "")
            Changes.run(["rm", "-f", "--", root.qrPicture]);
        root.qrPicture = "";
        root.qrText = "";
        root.made = null;
        root.error = "";
        root.note = "";
        root.busy = false;
    }
    Component.onDestruction: root.reset()

    function slug() {
        const s = String(root.projectName || "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 32);
        return s || "card";
    }
    function make() {
        if (root.busy)
            return;
        root.reset();
        root.busy = true;
        const out = Paths.picturesDir + "/ryoku-" + root.slug() + "-" + Qt.formatDateTime(new Date(), "yyyyMMdd-HHmmss") + ".ryocard";
        Changes.run(["ryoku-hub", "studio", "card-file", root.projectId, out], (ok, text, err, code) => {
            root.busy = false;
            let reply = null;
            try { reply = JSON.parse(text); } catch (e) {}
            if (!reply) {
                root.error = code === -1 ? I18n.tr("That took too long. Try again.")
                    : I18n.tr("The card file could not be made. Update Ryoku, then try again.");
                return;
            }
            if (reply.error && !reply.checks) {
                root.error = String(reply.error);
                return;
            }
            root.made = reply;
            if (reply.ok === true) {
                root.qrText = String(reply.qr || "");
                root.drawQr();
            } else {
                root.error = String(reply.error || I18n.tr("The card did not pass its checks, so no file was written."));
            }
        }, { timeout: 8 * 60 * 1000 });
    }

    function drawQr() {
        Changes.run(["mktemp", "--suffix=.png", root.scratch + "/ryoku-cardqr-XXXXXXXX"], (ok, out) => {
            if (!ok || !out.trim()) {
                root.error = I18n.tr("The QR picture could not be drawn. Check the free space and try again.");
                return;
            }
            root.qrPicture = out.trim();
            qrDraw.command = ["ryoku-hub", "cardfile", "qr", root.qrPicture];
            qrDraw.running = true;
        });
    }
    property string qrShown: ""
    Process {
        id: qrDraw
        stdinEnabled: true
        onStarted: { qrDraw.write(root.qrText + "\n"); qrDraw.stdinEnabled = false; }
        onExited: code => {
            qrDraw.stdinEnabled = true;
            if (code === 0)
                root.qrShown = root.qrPicture + "?" + Date.now();
            else
                root.error = I18n.tr("The QR picture could not be drawn.");
        }
    }
    Process {
        id: copyText
        command: ["wl-copy", "--sensitive", "--type", "text/plain"]
        stdinEnabled: true
        onStarted: { copyText.write(root.qrText); copyText.stdinEnabled = false; }
        onExited: code => {
            copyText.stdinEnabled = true;
            root.note = code === 0 ? I18n.tr("QR text copied") : I18n.tr("The QR text could not be copied.");
        }
    }
    Process {
        id: saveQr
        stdinEnabled: true
        property string target: ""
        onStarted: { saveQr.write(root.qrText + "\n"); saveQr.stdinEnabled = false; }
        onExited: code => {
            saveQr.stdinEnabled = true;
            root.note = code === 0 ? I18n.tr("QR picture saved to %1").arg(saveQr.target) : I18n.tr("The QR picture could not be saved.");
        }
    }
    function saveQrPicture() {
        saveQr.target = String(root.made.path || "").replace(/\.ryocard$/, "") + "-qr.png";
        saveQr.command = ["ryoku-hub", "cardfile", "qr", saveQr.target];
        saveQr.running = true;
    }

    Slab {
        width: parent.width
        SettingRow {
            width: parent.width
            first: true
            stacked: width > 0 && width < 400
            title: I18n.tr("Card file")
            detail: I18n.tr("One file that holds your whole card, with your own QML if you wrote some. It opens only with its QR.")
            Plaque {
                small: true
                kind: root.done ? "line" : "gold"
                glyph: "package_2"
                text: root.done ? I18n.tr("Make it again") : I18n.tr("Make a card file")
                busy: root.busy
                enabled: !root.busy
                onClicked: root.make()
            }
        }
    }
    Label {
        width: parent.width
        visible: root.busy
        text: I18n.tr("Drawing the card, checking it and sealing it. This can take a minute.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Label {
        width: parent.width
        visible: root.error !== ""
        text: root.error
        textFormat: Text.PlainText
        typeRole: "detail"
        ink: Lithic.jasper
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Column {
        width: parent.width
        spacing: LithicTokens.space.s3
        visible: !!root.made && !root.busy
        Label {
            width: parent.width
            visible: root.done
            text: I18n.tr("Saved to %1").arg(String(root.made ? root.made.path || "" : "").replace(Quickshell.env("HOME") || "\u0000", "~"))
            textFormat: Text.PlainText
            typeRole: "detail"
            inkRole: "fg2"
            wrapMode: Text.WrapAnywhere
            elide: Text.ElideNone
        }
        Label {
            width: parent.width
            text: I18n.tr("What the person who adds it will see")
            typeRole: "label"
            font.weight: Font.DemiBold
        }
        CardChecks { width: parent.width; checks: root.made ? root.made.checks || [] : [] }
        Column {
            width: parent.width
            visible: root.done
            spacing: LithicTokens.space.s3
            Rectangle {
                anchors.horizontalCenter: parent.horizontalCenter
                width: Math.min(parent.width, 300)
                height: width
                color: "white"
                Image {
                    anchors.fill: parent
                    anchors.margins: 6
                    source: root.qrShown !== "" ? "file://" + root.qrShown : ""
                    fillMode: Image.PreserveAspectFit
                    smooth: false
                    cache: false
                    Accessible.name: I18n.tr("QR of the card file")
                }
            }
            Flow {
                width: parent.width
                spacing: LithicTokens.space.s2
                Plaque { small: true; kind: "line"; glyph: "content_copy"; text: I18n.tr("Copy QR text"); onClicked: copyText.running = true }
                Plaque { small: true; kind: "line"; glyph: "download"; text: I18n.tr("Save QR picture"); onClicked: root.saveQrPicture() }
            }
            Label {
                width: parent.width
                visible: root.note !== ""
                text: root.note
                textFormat: Text.PlainText
                typeRole: "detail"
                inkRole: "fg2"
                wrapMode: Text.WrapAnywhere
                elide: Text.ElideNone
            }
            Label {
                width: parent.width
                text: I18n.tr("Send the file and the QR. Whoever has both can open the card.")
                typeRole: "body"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }
    }
}
