import QtQuick

// An item's wallpaper change is loaded for a change only, told both pictures, and gone afterwards,
// also when the item that declared it is unloaded. Plain QtQuick, so CI can run it without Quickshell.
Item {
    id: test

    property int failed: 0
    property var subshell: null

    function check(ok: bool, what: string): void {
        if (ok)
            return;
        failed++;
        console.warn("FAIL: " + what);
    }

    // stands in for services/Shells.qml
    QtObject {
        id: shells
        property Component wallpaperOverlay: null
    }

    // a subshell: its overlay is declared inside it, so it dies with it
    Component {
        id: item
        Item {
            Component {
                id: change
                Item {
                    readonly property string seen: `${parent.from} ${parent.to} ${parent.fit} ${parent.screenName}`
                }
            }
            Binding {
                target: shells
                property: "wallpaperOverlay"
                value: change
            }
        }
    }

    Loader {
        id: host
        Component.onCompleted: setSource(Qt.resolvedUrl(Qt.application.arguments[Qt.application.arguments.length - 1]), {
            fit: "Cover",
            screenName: "A"
        })
        onLoaded: {
            const o = host.item;
            o.overlay = Qt.binding(() => shells.wallpaperOverlay);
            o.url = "file:///one.png";
            o.url = "file:///two.png";
            test.check(!o.active && o.item === null, "nothing is loaded while no item sets an overlay");
            test.subshell = item.createObject(test);
            test.check(!o.active, "setting the overlay alone loads nothing");
            o.url = "file:///three.png";
            test.check(o.item?.seen === "file:///two.png file:///three.png Cover A", "the overlay is told the change: " + o.item?.seen);
            test.check(!o.enabled, "it takes no input");
            o.item.parent.done();
            test.check(o.item === null, "done unloads it");
            o.allowed = false;
            o.url = "file:///four.png";
            test.check(o.item === null, "a video, live, stage or laid out wallpaper is left alone");
            o.allowed = true;
            o.url = "file:///five.png";
            test.check(o.item !== null, "the next change plays again");
            o.url = "file:///six.png?v=1";
            const playing = o.item;
            o.url = "file:///six.png?v=2";
            test.check(playing !== null && o.item === playing && String(o.from) === "file:///five.png",
                       "a new revision of the same file is not a new change: from " + o.from);
            test.subshell.destroy();
            unloaded.start();
        }
    }

    Timer {
        id: unloaded
        interval: 100
        onTriggered: {
            test.check(shells.wallpaperOverlay === null && host.item.item === null, "unloading the subshell unloads the overlay");
            if (test.failed === 0)
                console.warn("PASS: wallpaper overlay");
            Qt.exit(test.failed);
        }
    }
}
