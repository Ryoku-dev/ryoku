import QtQuick
import Quickshell
import qs

// Makes the first-run tour's choices. The runner reads what was asked, here and of Ryogami.
ShellRoot {
    Item {
        width: 1180
        height: 760
        Welcome {
            id: tour
            anchors.fill: parent
        }
    }
    Loader {
        id: tiles
        Component.onCompleted: tiles.setSource(Qt.resolvedUrl("pages/Wallpaper.qml"), { host: tour })
    }
    Loader {
        id: clip
        source: Qt.resolvedUrl("parts/Clip.qml")
        onLoaded: {
            clip.item.playing = true;
            clip.item.source = "file://" + Quickshell.env("PROBE_CLIP");
        }
    }
    Timer {
        interval: 1500
        running: true
        onTriggered: {
            tour.chooseColours("wallpaper");
            tour.chooseColours("ryoku");
            tour.chooseWallpaper("/pictures/one.webp");
            tour.chooseWallpaper(Quickshell.shellDir + "/art/farnese-atlas.webp");
            console.log("tiles: " + tiles.item.paths.map(tiles.item.stem).join(" "));
            console.log("kairos: " + tour.subshellCommand("kairos"));
            console.log("iris: " + tour.subshellCommand("iris"));
            quit.start();
        }
    }
    Timer {
        id: quit
        interval: 800
        onTriggered: {
            console.log("clip: " + (clip.status === Loader.Error ? "no multimedia" : clip.item._seen ? "plays" : "still"));
            Qt.quit();
        }
    }
}
