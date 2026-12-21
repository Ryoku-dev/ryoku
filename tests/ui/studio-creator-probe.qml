pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import "components/about/scenes"
import "components/about" as About
import "studio"
import "studio/panels"

ShellRoot {
    id: probe
    function find(item, match) {
        if (!item.visible)
            return null;
        if (match(item))
            return item;
        const children = item.children;
        for (let i = 0; i < children.length; ++i) {
            const result = probe.find(children[i], match);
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
        property int mediaStep: 0
        onTriggered: {
            try {
                probe.check(++tries < 130, "timed out at " + step);
                const gallery = step < 5 ? probe.find(studio, it => it instanceof StudioCreate) : null;
                const preview = step < 5 ? probe.find(studio, it => it instanceof StudioPreview) : null;
                const stage = step === 5 || step === 9 ? probe.find(studio, it => "hitAt" in it && "footRoom" in it) : null;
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
                    const share = probe.find(studio, it => it.accessibleName === "Share" && "click" in it);
                    probe.check(share && share.enabled, "project Share button");
                    share.click();
                } else if (step >= 6 && step <= 8) {
                    const overlay = studio.Window.window.contentItem;
                    if (mediaStep === 1) {
                        const music = Array.from(studio.data).find(item => item instanceof MusicDialog);
                        if (!music?.opened || music.job)
                            return;
                        probe.check(music.returnToShare && music.free && !music.total, "music belongs to this share");
                        music.close();
                        ++mediaStep;
                        return;
                    }
                    if (mediaStep === 3) {
                        const movie = Array.from(studio.data).find(item => item instanceof VideoDialog);
                        if (!movie?.opened || movie.job)
                            return;
                        probe.check(movie.returnToShare && !movie.duration, "video belongs to this share");
                        movie.close();
                        ++mediaStep;
                        return;
                    }
                    const panel = probe.find(overlay, it => it instanceof About.ShareImages && it.projectTools);
                    if (!panel || panel.height <= 0)
                        return;
                    if (mediaStep === 0) {
                        const add = probe.find(overlay, it => it.accessibleName === "Add music" && "click" in it);
                        probe.check(add && add.enabled, "add music from Share");
                        add.click();
                        ++mediaStep;
                        return;
                    }
                    if (mediaStep === 2) {
                        const video = probe.find(overlay, it => it.accessibleName === "Add video" && "click" in it);
                        probe.check(video && video.enabled, "add video from Share");
                        video.click();
                        ++mediaStep;
                        return;
                    }
                    const scroll = probe.find(overlay, it => "cancelFlick" in it && probe.find(it, child => child === panel));
                    probe.check(panel.free && panel.exporter && scroll && scroll.height > 0 && scroll.height < studio.height, "compact Share dialog");
                    if (step === 6) {
                        probe.check(!panel.advanced && !panel.exporter.linked, "project starts with local sharing");
                        const save = probe.find(panel, it => it.accessibleName === "Save: Share PNG");
                        probe.check(save && save.enabled, "save local PNG");
                        save.click();
                        ++step;
                        return;
                    }
                    if (step === 7) {
                        probe.check(!panel.exporter.error, panel.exporter.detail || panel.exporter.error);
                        if (panel.exporter.job || !panel.exporter.message)
                            return;
                        probe.check(panel.exporter.signedImage && !panel.exporter.linked, "playable PNG without upload");
                        panel.advanced = true;
                        ++step;
                        return;
                    }
                    if (scroll.contentHeight <= scroll.height)
                        return;
                    const project = probe.find(panel.parent, it => it.accessibleName === "Save project");
                    probe.check(project && project.enabled, "project tools on the scrollable advanced panel");
                    const close = probe.find(overlay, it => it.accessibleName === "Close" && "click" in it);
                    probe.check(close, "share action at laptop height");
                    close.click();
                    studio.go("create");
                    studio.make("", "Photograph", true, "file://" + Quickshell.env("HOME") + "/Test%20picture.png");
                } else if (step === 9) {
                    if (!stage?.project.data?.layers?.length || stage.project.busy)
                        return;
                    const layer = stage.project.data.layers[0];
                    probe.check(layer.kind === "image" && layer.plane === "background" && layer.w > 1 && layer.h === 1, "picture fills new card");
                    probe.check(studio.inspecting && stage.project.selected[0] === layer.id, "immediate picture controls");
                    // Exercise layer creation after the Share modal and its
                    // dynamic controls have been torn down on a small display.
                    const spec = Object.create({opacity: 0});
                    Object.assign(spec, {kind: "image", src: layer.src, plane: "background"});
                    for (let i = 0; i < 64; ++i) {
                        const copy = stage.project.makeLayer(spec, stage.project.data);
                        probe.check(copy.src === layer.src && copy.opacity === 1, "fresh picture from own fields");
                    }
                    stage.project.flush(ok => {
                        if (!ok)
                            console.error("CREATOR-FAIL saving the imported picture", stage.project.error);
                        else
                            console.log("CREATOR-PASS preview, current card, GIF, interactive project, PNG to Binder, compact picture");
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
