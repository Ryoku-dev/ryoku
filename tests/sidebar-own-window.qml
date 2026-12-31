import QtQuick
import "../ryoku/shell/quickshell/shell/modules/sidebar/ItemWindow.js" as ItemWindow

// A store sidebar that puts nothing in the sidebar draws a window of its own, so
// the sidebar must not grab the focus away from it (#1369). Loaded as
// Sidebar.qml loads them: stretched to the surface by the Loader.
Item {
    id: test
    width: 400
    height: 800

    // internet-angel, iris, valentines, gokko: 0 by 0, nothing visible inside
    Component {
        id: ownWindow
        Item {
            width: 0
            height: 0
            property bool open: true
            QtObject {}
            Loader { active: false }
        }
    }

    // every other store sidebar: a card drawn in the sidebar's surface
    Component {
        id: card
        Item {
            implicitWidth: 300
            Loader { anchors.fill: parent }
        }
    }

    Loader { id: a; anchors.fill: parent; sourceComponent: ownWindow }
    Loader { id: b; anchors.fill: parent; sourceComponent: card }

    Component.onCompleted: {
        const bad = [];
        if (ItemWindow.drawsItself(null)) bad.push("no item yet counts as drawing itself");
        if (!ItemWindow.drawsItself(a.item)) bad.push("an item with its own window is not seen");
        if (ItemWindow.drawsItself(b.item)) bad.push("a card in the sidebar counts as its own window");
        for (const line of bad)
            console.warn("FAIL: " + line);
        if (!bad.length)
            console.warn("PASS: sidebar own window");
        Qt.callLater(Qt.exit, bad.length);
    }
}
