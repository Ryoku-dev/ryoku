pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import "studio/editor" as Editor
import "studio/panels"
import "Singletons"

ShellRoot {
    id: root
    property int phase: 0
    readonly property var chat: assistant.session
    function assert(ok, reason) {
        if (!ok) {
            console.error("ASSISTANT-FAIL", reason);
            Qt.quit();
        }
    }
    Editor.Project { id: design }
    Editor.Library { id: library }
    FloatingWindow {
        implicitWidth: 355
        implicitHeight: 400
        StudioAssistant {
            id: assistant
            anchors.fill: parent
            project: design
            library: library
            canvas: null
        }
    }
    Component.onCompleted: {
        Quickshell.watchFiles = false;
        design.load(Quickshell.env("PROJECT_ID"), ok => root.assert(ok, "load"));
    }
    Timer {
        running: true
        interval: 40
        repeat: true
        onTriggered: {
            const chat = root.chat;
            if (root.phase === 0 && chat.ready) {
                root.assert(chat.models.length === 2 && chat.models[1].provider === "connected", "available model picker");
                root.assert(chat.send("Set the scene"), "send");
                root.phase++;
            } else if (root.phase === 1 && chat.proposal) {
                root.assert(!design.canUndo && !design.data.layers.length, "preview must not edit");
                root.assert(chat.history[1].text === "Night sky.", "streamed answer");
                root.assert(assistant.previewProject?.data.layers[0].text === "Halo", "preview without applying");
                root.assert(assistant.previewProject.data.card.scene.amount > 0 && assistant.previewProject.data.card.sticker.back, "animated defaults");
                assistant.original = true;
                root.assert(!assistant.previewProject, "original hides the proposal");
                assistant.original = false;
                root.assert(assistant.previewProject?.dir === design.dir, "preview uses this project's art");
                chat.apply();
                root.assert(!assistant.previewProject && design.canUndo && design.data.layers[0].text === "Halo", "apply");
                root.phase++;
            } else if (root.phase === 2 && !design.saving) {
                root.phase++;
                Changes.run(["ryoku-hub", "studio", "load", design.projectId], function(ok, out) {
                    const data = ok ? JSON.parse(out) : null;
                    root.assert(data?.card.scene?.night && data.card.sticker.enabled && data.layers[0].motion[0].preset === "float", "save");
                    design.undo();
                    root.assert(!design.canUndo && !design.data.layers.length, "one undo");
                    root.assert(chat.send("error"), "follow-up");
                    root.phase++;
                });
            } else if (root.phase === 4 && !chat.busy) {
                root.assert(chat.error === "Mock provider failure", "provider error");
                // The file watcher may still be verifying the poster after
                // autosave. A read must not block sending or invalidate edits.
                design.refreshVideo();
                root.assert(design.videoLoading && !design.busy, "background poster check");
                root.assert(chat.send("cancel"), "cancel send");
                root.phase++;
            } else if (root.phase === 5 && chat.answer === "Waiting") {
                chat.stop();
                root.phase++;
            } else if (root.phase === 6 && !chat.process.running) {
                root.assert(!chat.busy && !chat.proposal && !chat.answer, "cancel");
                root.assert(chat.send("Stale edit"), "last turn");
                design.setLoop(design.data.loop === 3 ? 4 : 3);
                root.phase++;
            } else if (root.phase === 7 && !chat.busy) {
                root.assert(!chat.proposal && chat.error !== "" && !design.data.layers.length, "stale reply");
                console.log("ASSISTANT-PASS");
                Qt.quit();
            }
        }
    }
    Timer {
        running: true
        interval: 12000
        onTriggered: root.assert(false, "timeout " + root.phase + " " + root.chat.error)
    }
}
