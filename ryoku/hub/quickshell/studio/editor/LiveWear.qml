import QtQuick
import Quickshell.Io
import "../../Singletons"

// the project this machine's own card wears live (`ryoku-hub studio wear`), drawn from the
// project's folder as it is now, so saving in Card Studio shows on the card at once. TradingCard
// loads this by URL and only for its own card: no other machine's card ever gets here
LiveDesign {
    id: root
    property string folder: ""

    library: Library {}
    project: QtObject {
        id: worn
        property var data: null
        readonly property string dir: root.folder
        readonly property var video: Badge.live?.dir === root.folder ? Badge.video : null
        readonly property bool videoLoading: Badge.videoLoading
        readonly property bool videoFailed: Badge.videoFailed
    }

    FileView {
        path: root.folder === "" ? "" : root.folder + "/project.json"
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: {
            try {
                var read = JSON.parse(text());
                worn.data = read && Array.isArray(read.layers) && read.card ? read : null;
            } catch (e) {
                worn.data = null;
            }
        }
        onLoadFailed: worn.data = null
    }
}
