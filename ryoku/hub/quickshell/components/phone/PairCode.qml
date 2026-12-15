import QtQuick
import QtQuick.Layouts
import Quickshell.Io
import Ryoku.Ui.Singletons
import Lithic

GridLayout {
    id: root

    required property var store
    property bool copied: false
    property bool copyFailed: false
    columns: width >= 500 ? 2 : 1
    columnSpacing: LithicTokens.space.s5
    rowSpacing: LithicTokens.space.s3

    Process {
        id: encode
        command: ["sh", "-c", "qrencode -l M -s 6 -m 4 -o - | base64 -w0"]
        stdinEnabled: true
        stdout: StdioCollector { id: png }
        onStarted: {
            encode.write(root.store.link);
            encode.stdinEnabled = false;
        }
        Component.onCompleted: running = true
    }

    Process {
        id: copy
        command: ["wl-copy", "--sensitive", "--type", "text/plain"]
        onStarted: {
            copy.write(root.store.link);
            copy.stdinEnabled = false;
        }
        onExited: code => {
            root.copied = code === 0;
            root.copyFailed = !root.copied;
        }
    }

    Image {
        id: image
        Layout.preferredWidth: Math.min(root.width, 240)
        Layout.preferredHeight: Layout.preferredWidth
        Layout.alignment: Qt.AlignHCenter
        visible: status === Image.Ready
        source: png.text.length > 0 ? "data:image/png;base64," + png.text : ""
        fillMode: Image.PreserveAspectFit
        smooth: false
        cache: false
        Accessible.name: I18n.tr("Ryoku Hub pairing code")
    }

    Column {
        Layout.fillWidth: true
        spacing: LithicTokens.space.s3

        Label {
            width: parent.width
            text: !encode.running && image.status !== Image.Ready
                ? I18n.tr("Copy the link and paste it into Ryoku Hub on your phone.")
                : I18n.tr("Open Ryoku Hub on your phone and scan this code.")
            wrapMode: Text.Wrap
        }
        Label {
            width: parent.width
            typeRole: "detail"
            wrapMode: Text.Wrap
            text: I18n.tr("Only pair your own phone. PC control and Ryoni approvals start on. Change them in Super + K → Phone → Access.")
        }
        Label {
            width: parent.width
            typeRole: "detail"
            numeric: true
            ink: Lithic.fg
            text: I18n.tr("Expires in %1").arg(Math.floor(root.store.seconds / 60) + ":" + ("0" + root.store.seconds % 60).slice(-2))
        }
        Flow {
            width: parent.width
            spacing: LithicTokens.space.s2
            Plaque {
                kind: "line"
                small: true
                text: root.copied ? I18n.tr("Copied") : I18n.tr("Copy link")
                enabled: !copy.running
                onClicked: {
                    copy.stdinEnabled = true;
                    copy.running = true;
                }
            }
            Plaque {
                kind: "quiet"
                small: true
                text: I18n.tr("Cancel")
                onClicked: root.store.cancel()
            }
        }
        Label {
            width: parent.width
            visible: root.copyFailed
            ink: Lithic.jasper
            typeRole: "detail"
            text: I18n.tr("Could not copy the link.")
        }
    }
}
