pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import "components/about/scenes"
import "studio"
import "studio/panels"

ShellRoot {
    id: probe
    function find(item, match) {
        if (!item.visible)
            return null;
        if (match(item))
            return item;
        for (const child of item.children) {
            const result = probe.find(child, match);
            if (result)
                return result;
        }
        return null;
    }
    function check(value, name) {
        if (!value)
            throw new Error("CREATOR-FAIL " + name);
    }
    FloatingWindow {
        visible: true
        implicitWidth: 960
        implicitHeight: 540
        StudioWindow { id: studio; anchors.fill: parent }
    }
    Timer {
        interval: 95
        running: true
        repeat: true
        property int step: 0
        property int tries: 0
        onTriggered: {
            try {
                probe.check(++tries < 130, "timed out at " + step);
                const gallery = probe.find(studio, it => it instanceof StudioCreate);
                const preview = probe.find(studio, it => it instanceof StudioPreview);
                const stage = probe.find(studio, it => "hitAt" in it && "footRoom" in it);
                if (step === 0) {
                    if (!gallery || !preview?.card?.worldShown)
                        return;
                    probe.check(gallery.key === "dragon" && !studio.projectsStarted, "preview before creation");
                    gallery.category = 1;
                } else if (step === 1) {
                    if (!preview?.project?.data?.layers?.length)
                        return;
                    probe.check(gallery.key === "fox" && preview.project.data.layers.some(l => l.parentPart), "editable GIF rig");
                    gallery.category = 2;
                } else if (step === 2) {
                    if (!preview?.project?.data || preview.playing)
                        return;
                    probe.check(!preview.card.sticker, "still classic template");
                    studio.go("current");
                } else if (step === 3) {
                    if (!preview?.card?.worldShown)
                        return;
                    probe.check(preview.card.liveDesign.name === "My pond" && !studio.projectsStarted, "actual worn card");
                    studio.go("create");
                    galleryReset();
                } else if (step === 4) {
                    if (!preview?.card?.worldShown)
                        return;
                    gallery.build(gallery.key, "Dragon", true);
                } else if (step === 5) {
                    if (!stage?.project.data || stage.project.busy)
                        return;
                    probe.check(stage.playing && stage.project.data.card.scene.preset === "dragon", "play after create");
                    probe.check(stage.width > 425, "room to play on laptop");
                    studio.go("create");
                    studio.make("", "Photograph", true, "file://" + Quickshell.env("HOME") + "/Test%20picture.png");
                } else if (step === 6) {
                    if (!stage?.project.data?.layers?.length || stage.project.busy)
                        return;
                    const layer = stage.project.data.layers[0];
                    probe.check(layer.kind === "image" && layer.plane === "background" && layer.w > 1 && layer.h === 1, "picture fills new card");
                    probe.check(studio.inspecting && stage.project.selected[0] === layer.id, "immediate picture controls");
                    stage.project.flush(ok => {
                        if (ok)
                            console.log("CREATOR-PASS preview, current card, GIF, interactive project, compact picture");
                        Qt.quit();
                    });
                    running = false;
                }
                ++step;
            } catch (err) {
                console.error("CREATOR-FAIL", step, err);
                Qt.quit();
            }
        }
        function galleryReset() {
            probe.find(studio, it => it instanceof StudioCreate).category = 0;
        }
    }
}
