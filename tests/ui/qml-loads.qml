import QtQuick
import Quickshell
import Quickshell.Io

// Compiles every file named in the list at QML_LOADS_LIST without creating any of them, and says
// why when one cannot load.
ShellRoot {
    FileView { id: list; path: Quickshell.env("QML_LOADS_LIST"); blockLoading: true }

    // quit() is heard only once the shell is up, so the work waits one turn
    Timer {
        interval: 1
        running: true
        onTriggered: check()
    }

    function check() {
        const files = list.text().split("\n").filter(file => file.length > 0);
        const seen = {};
        for (const file of files) {
            const component = Qt.createComponent("file://" + file);
            if (component.status === Component.Error) {
                // the last line is the cause; those above it are the files that import it
                const cause = component.errorString().trim().split("\n").pop().trim();
                if (!seen[cause]) console.log("QML-LOADS-FAULT " + cause);
                seen[cause] = true;
            }
            component.destroy();
        }
        console.log("QML-LOADS-DONE " + files.length);
        Qt.quit();
    }
}
