import QtQuick
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import ".."

// Adding a card file: ask for its QR, check the file with it, show the warning sheet, and only
// then add. The QR text holds the card's key: it goes to ryoku-hub on stdin, never argv, and is
// forgotten when this closes. Nothing here loads the card's QML. The card is drawn by the
// locked box and only its pictures are shown.
FocusScope {
    id: root

    // "", "qr", "check", "sheet" or "adding"
    property string step: ""
    property string file: ""
    property string error: ""
    property string qr: ""
    property var report: null
    readonly property bool open: root.step !== ""
    property Item overlayParent: null

    // the card that was added: the reply of `cardfile accept`
    signal added(var reply)

    visible: root.open
    anchors.fill: parent

    function begin(path) {
        root.file = String(path);
        root.qr = "";
        root.report = null;
        root.error = "";
        root.step = "qr";
        root.forceActiveFocus();
    }
    function close() {
        root.qr = "";
        root.report = null;
        root.step = "";
        root.error = "";
    }
    function takeQr(text) {
        const t = String(text || "").trim();
        if (!/^ryocard:2:[A-Za-z0-9_:-]{20,900}$/.test(t)) {
            root.error = I18n.tr("That is not the QR of a card file. It starts with ryocard.");
            return;
        }
        root.qr = t;
        root.error = "";
        root.check();
    }

    function readClipboard() {
        Changes.run(["wl-paste", "--no-newline"], (ok, out) => {
            if (!ok) {
                root.error = I18n.tr("The clipboard holds no text. Copy the QR text, then try again.");
                return;
            }
            root.takeQr(out);
        }, { timeout: 8000 });
    }
    function scan() {
        root.error = "";
        // the key goes from the screen to here, never through the clipboard and its saved history
        Changes.run(["ryoku-cmd-qr-scan", "--print"], (ok, out, err, code) => {
            if (code === 130)
                return;
            if (!ok) {
                root.error = code === 3 ? I18n.tr("No QR was found there. Select the whole QR, with its white edge.")
                    : I18n.tr("The screen scan did not finish. Try again, or choose a picture.");
                return;
            }
            root.takeQr(out);
        }, { timeout: 120000 });
    }
    function readPicture(path) {
        Changes.run(["ryoku-hub", "cardfile", "qr-read", path], (ok, out) => {
            try {
                if (ok) {
                    root.takeQr(JSON.parse(out).text);
                    return;
                }
            } catch (e) {}
            root.error = I18n.tr("No card QR was found in that picture.");
        }, { timeout: 40000 });
    }

    function check() {
        root.step = "check";
        checker.command = ["ryoku-hub", "cardfile", "check", root.file];
        checker.running = true;
    }
    function add(allowOlder) {
        if (!root.report || root.step !== "sheet")
            return;
        root.error = "";
        root.step = "adding";
        const argv = ["ryoku-hub", "cardfile", "accept", "--hash", String(root.report.sha256)];
        if (allowOlder)
            argv.push("--allow-older");
        argv.push(root.file);
        adder.command = argv;
        adder.running = true;
    }

    Process {
        id: checker
        stdinEnabled: true
        stdout: StdioCollector { id: checkOut }
        onStarted: { checker.write(root.qr + "\n"); checker.stdinEnabled = false; }
        onExited: code => {
            checker.stdinEnabled = true;
            try {
                const r = JSON.parse(checkOut.text);
                if (!Array.isArray(r.checks))
                    throw new Error("shape");
                root.report = r;
                root.step = "sheet";
            } catch (e) {
                root.step = "qr";
                root.error = I18n.tr("That file could not be read. Check that it is a card file, then try again.");
            }
        }
    }
    Process {
        id: adder
        stdinEnabled: true
        stdout: StdioCollector { id: addOut }
        stderr: StdioCollector { id: addErr }
        onStarted: { adder.write(root.qr + "\n"); adder.stdinEnabled = false; }
        onExited: code => {
            adder.stdinEnabled = true;
            let reply = null;
            try { reply = JSON.parse(addOut.text); } catch (e) {}
            if (code === 0 && reply && reply.ok === true) {
                root.close();
                root.added(reply);
                return;
            }
            root.step = "sheet";
            const e = String(addErr.text || "");
            root.error = /changed since/.test(e) ? I18n.tr("The file changed after it was checked. Cancel and add it again.")
                : /newer version/.test(e) ? I18n.tr("You already have a newer version. Add it again and tick the box.")
                : I18n.tr("The card could not be added. Check the free space and try again.");
        }
    }

    ImageChooser {
        id: picture
        overlayParent: root.overlayParent
        title: I18n.tr("Choose a picture of the QR")
        onAccepted: root.readPicture(picture.localPath(picture.selectedFile))
    }

    // the QR step
    Rectangle {
        anchors.fill: parent
        visible: root.step === "qr" || root.step === "check"
        color: Lithic.alpha(Lithic.ground, Lithic.dark ? 0.94 : 0.88)
        MouseArea { anchors.fill: parent; hoverEnabled: true }
        focus: visible
        Keys.onEscapePressed: root.close()
        CutRect {
            anchors.centerIn: parent
            width: Math.min(560, parent.width - 48)
            height: qrColumn.implicitHeight + 2 * LithicTokens.space.s5
            cut: LithicTokens.cut.large
            fill: Lithic.stone1
            strokeWidth: 1
            strokeColor: Lithic.alpha(Lithic.fg, 0.2)
            Column {
                id: qrColumn
                anchors.fill: parent
                anchors.margins: LithicTokens.space.s5
                spacing: LithicTokens.space.s4
                Label { width: parent.width; text: I18n.tr("This card file needs its QR"); typeRole: "title"; wrapMode: Text.Wrap; elide: Text.ElideNone }
                Label {
                    width: parent.width
                    text: I18n.tr("The file alone can't be opened. Whoever sent it also sent a QR. Scan it from your screen, paste its text, or choose a picture of it.")
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Label {
                    width: parent.width
                    text: root.file.split("/").pop()
                    textFormat: Text.PlainText
                    typeRole: "mono"
                    inkRole: "fg2"
                    elide: Text.ElideMiddle
                }
                Flow {
                    width: parent.width
                    spacing: LithicTokens.space.s2
                    Plaque { kind: "gold"; small: true; glyph: "qr_code_scanner"; text: I18n.tr("Scan the screen"); enabled: root.step === "qr"; onClicked: root.scan() }
                    Plaque { kind: "line"; small: true; glyph: "content_paste"; text: I18n.tr("Paste QR text"); enabled: root.step === "qr"; onClicked: root.readClipboard() }
                    Plaque { kind: "line"; small: true; glyph: "image"; text: I18n.tr("Choose a picture"); enabled: root.step === "qr"; onClicked: picture.open() }
                    Plaque { kind: "quiet"; small: true; text: I18n.tr("Cancel"); onClicked: root.close() }
                }
                Label {
                    width: parent.width
                    visible: root.step === "check" || root.error !== ""
                    text: root.step === "check" ? I18n.tr("Checking the card") : root.error
                    textFormat: Text.PlainText
                    typeRole: "detail"
                    ink: root.step === "check" ? Lithic.fg2 : Lithic.jasper
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
            }
        }
    }

    CardFileSheet {
        anchors.fill: parent
        visible: root.step === "sheet" || root.step === "adding"
        report: root.report
        busy: root.step === "adding"
        error: root.step === "sheet" ? root.error : ""
        onAccept: allowOlder => root.add(allowOlder)
        onCancel: root.close()
    }
}
