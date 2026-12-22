import QtQuick
import Quickshell
import qs

// Picks Ryoku's colours in the first-run tour. The runner reads what Ryogami was asked.
ShellRoot {
    Item {
        width: 1180
        height: 760
        Welcome {
            id: tour
            anchors.fill: parent
        }
    }
    Timer {
        interval: 1500
        running: true
        onTriggered: {
            tour.chooseColours("wallpaper");
            tour.chooseColours("ryoku");
            quit.start();
        }
    }
    Timer {
        id: quit
        interval: 800
        onTriggered: Qt.quit()
    }
}
