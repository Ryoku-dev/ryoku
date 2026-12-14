import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// the reader's own QML: as a layer, or drawing the whole card. It runs on this machine only;
// pictures and GIFs of the card show it, and a submission never carries it
Column {
    id: root
    property var project: null
    property Item overlayParent: null
    signal fileRequested()
    readonly property var files: Object.keys(root.project.data.qml || {}).sort()

    spacing: LithicTokens.space.s3

    Label {
        width: parent.width
        text: I18n.tr("Draw anything QML can: shaders, particles, live readings. It runs with your own rights on this machine, so add only files you wrote or have read. Friends get pictures of it, never the file.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Plaque {
        small: true
        kind: "line"
        glyph: "code"
        text: I18n.tr("Add a QML file as a layer")
        onClicked: root.fileRequested()
    }
    Picker {
        visible: root.files.length > 0
        width: parent.width
        label: I18n.tr("Who draws the card")
        options: [I18n.tr("Ryoku")].concat(root.files)
        overlayParent: root.overlayParent
        Binding on currentIndex {
            value: root.files.indexOf(root.project.data.face || "") + 1
        }
        onActivated: index => root.project.setFace(index === 0 ? "" : root.files[index - 1])
    }
    Label {
        width: parent.width
        text: I18n.tr("How to write one: ryoku-hub studio guide qml")
        typeRole: "caption"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
}
