pragma ComponentBehavior: Bound

import QtQuick
import QtTest as Testing
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "components"
import "components/about" as About
// The probe loads through qs: rather than Studio’s file: URL. Let Quickshell
// discover the types normally resolved by SceneView’s relative file imports.
import "components/about/scenes" as Scenes
import "studio"
import "studio/panels"

ShellRoot {
    id: probe

    readonly property bool reopen: Quickshell.env("CARD_PROBE_REOPEN") === "1"

    function check(value, name) {
        if (!value)
            throw new Error("CARD-STUDIO-FAIL " + name);
    }
    function find(item, test) {
        if (test(item))
            return item;
        for (const child of item.children) {
            const got = find(child, test);
            if (got)
                return got;
        }
        return null;
    }
    function control(parent, label, prop) {
        const found = find(parent, it => it.visible && (prop !== "toggled" || it instanceof Toggle) && prop in it && it.Accessible.name === label);
        check(found, "missing " + label);
        return found;
    }
    Component {
        id: traded
        About.TradingCard {
            sceneFocused: true
            showPrint: true
            wearsLive: false
            cardsStoreRoot: Quickshell.env("HOME")
        }
    }
    Component {
        id: pocket
        About.BinderCard {
            width: 248
            cardsStoreRoot: Quickshell.env("HOME")
            showPrint: true
        }
    }
    function checkPrint(studio) {
        const sticker = { enabled:true, back:false, pinMoved:true, pinX:.1, pinY:.1, pinStyle:"halo" };
        const scene = { preset:"print", sticker, reveal:"none", pinAccent:"#ffae34" };
        const badge = { role:"tester" };
        const entry = { id:"0011223344556677", printRev:"abcde0123456", hero:{}, hw:{ threads:4, ramGb:8, refresh:60, width:1920 },
            name:"Test", epithet:"", scene, levels:[[0],[1],[2]], badge, signed:true, verified:true, badgeCheck:"ok", style:"stand" };
        const card = traded.createObject(studio, { traded:entry });
        check(card.posterOnly && !card.stickerItem.visible && !card.badgePinItem, "poster contains its code and cannot borrow a signed record's badge");
        card.traded = Object.assign({}, entry, { scene:Object.assign({}, scene, { loopMs:2000 }), scenePin:badge });
        check(!card.posterOnly && card.stickerItem.visible && card.classic, "animated print restores the front code independently of the signed style");
        check(card.badgePinItem && !card.badgePinItem.sample && card.pinBadge.role === "tester", "device-verified print gets its pin");
        check(card.badgePinItem.badgeSpec.accent === scene.pinAccent, "the pin keeps the maker's colour");
        const thumb = pocket.createObject(studio, { entry: card.traded });
        const poster = find(thumb, it => it instanceof About.TradingCard);
        check(thumb.rim > 0 && poster.badgePinItem && !poster.portableScene, "grid frames a verified print and keeps its pin without running a scene");
        thumb.showPrint = false;
        check(thumb.rim === 0 && !poster.badgePinItem, "classic cards keep their own frame");
        thumb.destroy();
        card.traded = Object.assign({}, entry, { scene:Object.assign({}, scene, { sticker:Object.assign({}, sticker, { back:true }), loopMs:2000 }) });
        check(!card.badgePinItem && !card.stickerItem.visible, "switching editions clears the pin and respects the back");
        card.destroy();
    }
    // the canvas as a pointer and the keys drive it, on a design of its own
    function canvas(studio) {
        const stage = find(studio, it => "penPoints" in it && "hitAt" in it);
        const project = stage.project;
        const at = (x, y) => Qt.point(stage.width / 2 + x, stage.height * 0.3 + y);
        const drag = (a, b, keys) => {
            stage.press(a, Qt.LeftButton, keys || 0);
            stage.drag(Qt.point((a.x + b.x) / 2, (a.y + b.y) / 2), keys || 0);
            stage.drag(b, keys || 0);
            stage.release(b, keys || 0);
        };
        const centre = id => {
            const c = stage.cornersOf(id);
            return Qt.point((c[0].x + c[2].x) / 2, (c[0].y + c[2].y) / 2);
        };
        project.projectId = "0123456789ab";
        project.data = {
            version: 1, name: "Probe", loop: 2, planes: {}, assets: {}, layers: [],
            card: { palette: { ink: "#ffffff", accent: "#ff7a1a", plate: "#101010", rim: "#333333" }, effects: [], words: { tagline: "", epithet: "" }, badge: { title: "", kanji: "", accent: "#ff7a1a" } }
        };
        stage.tool = "shape";
        drag(at(-90, -30), at(-30, 30));
        const first = project.selected[0];
        check(first && stage.tool === "select" && project.layer(first).plane === "art0", "a shape is drawn out");
        stage.tool = "draw";
        drag(at(30, -20), at(90, 20));
        const second = project.selected[0];
        check(project.layer(second).kind === "path" && project.layer(second).path.length > 4, "a line is drawn by hand");

        drag(at(-140, -60), at(140, 60));
        check(project.selected.length === 2, "a marquee takes what it touches");
        stage.press(at(-140, -60), Qt.LeftButton, 0);
        stage.release(at(-140, -60), 0);
        check(project.selected.length === 0, "a press on nothing lets go");

        const was = centre(first);
        drag(was, Qt.point(was.x + 25, was.y + 12), Qt.ControlModifier);
        check(Math.abs(centre(first).x - was.x - 25) < 1 && Math.abs(centre(first).y - was.y - 12) < 1, "a layer follows the pointer");
        project.undo();
        check(Math.abs(centre(first).x - was.x) < 1, "one drag is one Undo step");

        project.select([first]);
        const held = stage.marks.held, wide = project.layer(first).w;
        stage.grabHandle(1, 1, held[2]);
        stage.dragHandle(Qt.point(held[2].x + 30, held[2].y + 30), 0);
        stage.release(held[2], 0);
        check(project.layer(first).w > wide * 1.2 && Math.abs(stage.cornersOf(first)[0].x - held[0].x) < 1, "a corner grows it from the other corner");

        project.order([first], "front");
        check(project.data.layers[1].id === first, "order to the front");
        check(project.pasteLayers([project.layer(first)]) === 1 && project.data.layers.length === 3, "layers paste");
        drag(centre(second), Qt.point(centre(second).x, centre(second).y + 40), Qt.AltModifier);
        check(project.data.layers.length === 4 && Math.abs(centre(second).y - centre(project.selected[0]).y + 40) < 6, "Alt drags a copy away");

        stage.tool = "pen";
        [at(-60, 40), at(0, 80), at(60, 40), at(-60, 40)].forEach(p => {
            stage.press(p, Qt.LeftButton, 0);
            stage.release(p, 0);
        });
        check(/Z$/.test(project.layer(project.selected[0]).path), "the pen closes on its first point");
        project.setPalette({ ink: "#eeeeee", accent: "#00ff88", plate: "#101010", rim: "#333333" });
        check(project.layer(first).color === "#00ff88", "layers in the card's accent follow it");
        check(control(studio, "Use on my card", "put").enabled, "the design can be worn");
    }
    function preview(studio) {
        const stage = find(studio, it => "penPoints" in it && "hitAt" in it);
        const project = stage.project;
        const original = project.data;
        project.setCard({ sticker: { enabled: true, back: true, details: false, large: false, finish: "orbit" }, scene: { preset: "mesh" } }, "");
        const selection = project.selected.join();
        const before = JSON.stringify(project.data);
        stage.playing = false;
        stage.focusPlane = "art0";
        studio.togglePreview();
        const card = find(studio, it => it.visible && it.enabled && it.worldShown && "navigateScene" in it);
        check(card && stage.playing && !studio.editing, "Preview exposes an interactive whole card");
        const view = find(card, it => "meshEdited" in it && "pan" in it);
        check(view && view.interactive, "Preview accepts scene gestures");
        check(events.keyClick(Qt.Key_Right, 0, 1) && view.pan > 0, "Preview arrows turn the camera");
        const previousTool = stage.tool;
        events.keyClick(Qt.Key_Space, 0, 1);
        events.keyClick(Qt.Key_T, 0, 1);
        events.keyClick(Qt.Key_A, Qt.ControlModifier, 1);
        check(stage.playing && stage.tool === previousTool && !project.selected.length, "Preview ignores editor shortcuts");
        const moved = view.mesh.points.slice();
        if (view.fallback) {
            // The software renderer uses a still. Exercise the same release
            // signal without pretending the still has draggable handles.
            moved[0] = view.mesh.shift(moved[0], .1, .1);
            view.mesh.local = moved;
            view.meshEdited(moved);
        } else {
            const pan = view.pan;
            const drag = (x, y, dx, dy) => {
                events.mousePress(view, x, y, Qt.LeftButton, 0, 1);
                events.mouseMove(view, x + dx, y + dy, 10, Qt.LeftButton, 0);
                events.mouseRelease(view, x + dx, y + dy, Qt.LeftButton, 0, 1);
            };
            drag(view.width / 2, view.height / 2, 70, 85);
            events.mouseWheel(view, view.width / 2, view.height / 2, 0, 0, 0, 120, 1);
            check(view.pan !== pan && view.pinch > 1, "Preview receives camera drag and zoom");
            const p = view.mesh.projected[0];
            drag(p.x * view.width, p.y * view.height, 60, 35);
            check(view.mesh.local && view.mesh.local[0].x !== moved[0].x, "Preview receives mesh gestures");
            moved[0] = view.mesh.local[0];
        }
        check(JSON.stringify(project.data) === before, "Preview mesh drag left the design untouched");
        studio.togglePreview();
        check(!stage.playing && stage.focusPlane === "art0" && project.selected.join() === selection,
            "Preview restores selection, playback and plane focus");
        stage.focusPlane = "";
        stage.playing = true;
        const editView = find(stage.cardItem, it => "meshEdited" in it && "pan" in it);
        check(editView && !editView.mesh.local && editView.pan === 0, "Preview leaves no temporary camera or mesh state");
        editView.meshEdited(moved);
        check(project.data.card.scene.mesh[0].x === moved[0].x, "editing a mesh still updates its design");
        stage.playing = false;
        project.data = original;
    }
    property int sizeIndex: 0
    function run() {
        const studio = windowBody.item;
        check(Changes.stores.card, "card store was never registered");
        check(ProfileStore.get("keep", "") === "fixture", "unrelated profile fields preserved");
        if (reopen) {
            const toggle = control(studio, "Show card on Home", "toggled");
            check(studio.cardView && toggle.checked, "persisted Home setting");
            const sizes = [420, 640, 920, 1280];
            if (sizeIndex > 0) {
                const width = sizes[sizeIndex - 1];
                const card = find(studio, it => "scaleTo" in it && "crown" in it);
                check(card && card.visible && card.width > 0 && card.x >= 0 && card.x + card.width <= width + 1, "card bounds at " + width);
                const world = find(card, it => "pan" in it && "tap" in it);
                const rim = find(card, it => it.part === "card" && it.visible && it.strokeWidth > 0);
                check(world && world.preset === "pond" && world.interactive, "Home accepts scene input before ambient playback at " + width);
                check(rim && rim.width === card.width && rim.height === card.height, "Home fits the frame to the scene at " + width);
                check(toggle.x >= 0, "toggle bounds at " + width);
            }
            if (sizeIndex < sizes.length) {
                studio.width = sizes[sizeIndex++];
                return true;
            }
            toggle.click();
            check(!studio.cardView && !toggle.checked, "Home turned off");
            Changes.undo("");
            check(studio.cardView && toggle.checked, "Home undo");
            check(ProfileStore.get("text.name", "") === "Private fixture", "name survived restart");
            check(ProfileStore.get("hero.invert", false), "ink survived restart");
            console.log("CARD-STUDIO-PASS Home restart");
            return;
        }
        const editorItem = find(studio, it => "editor" in it && it.editor && "matchesPreset" in it.editor);
        check(editorItem && editorItem.visible, "direct launch");
        const editor = editorItem.editor;
        const rail = find(studio, it => "destinations" in it && "destinationTriggered" in it);
        check(rail && !studio.projectsStarted, "card-only startup");
        check(editor.tab === "layout" && editor.shownView === "home", "layout preview");
        const homeChoice = control(studio, "Home shows", "select");
        check(homeChoice.currentIndex === 1, "saved layout");
        homeChoice.select(0);
        check(ProfileStore.get("homeView", "") === "plate", "layout changed");
        const live = control(studio, "Live readings", "toggled");
        const preset = control(studio, "Show", "select");
        check(!live.checked && preset.currentIndex === -1, "custom preset");
        preset.select(0);
        check(live.checked && ProfileStore.get("blocks.telemetry", false), "reapply full preset");
        live.click();
        check(!live.checked && !ProfileStore.get("blocks.telemetry", true), "direct switch");
        studio.undo();
        check(live.checked, "undo switch");
        preset.select(1);
        check(!live.checked && !ProfileStore.get("blocks.epithets", true), "minimal preset");
        homeChoice.select(1);
        check(ProfileStore.get("homeView", "") === "card", "card restored");
        const flick = find(studio, it => "contentY" in it && "cancelFlick" in it && probe.find(it, child => child === homeChoice));
        check(flick, "section scrolling");
        flick.contentY = 90;
        studio.go("words");
        check(flick.contentY === flick.originY && editor.tab === "words" && editor.shownView === "card", "navigation resets scroll and preview");
        const name = control(studio, "Name", "editingFinished");
        name.text = "Private fixture";
        name.editingFinished();
        check(ProfileStore.get("text.name", "") === "Private fixture", "name applied");
        editor.setHero({kind: "custom", style: "dither"}, "test picture");
        studio.go("adjust");
        const originalWidth = studio.width;
        studio.width = 960;
        for (const [label, prop] of [["Look", "select"], ["Frame", "select"], ["Zoom", "from"]]) {
            const choice = control(studio, label, prop);
            const row = find(studio, it => it.visible && it instanceof SettingRow && it.title === label);
            const start = choice.mapToItem(row, 0, 0).x;
            check(row && start >= 0 && start + choice.width <= row.width + 1, label + " fits the picture panel at laptop width");
        }
        Badge.live = { id:"0123456789ab", dir:Quickshell.env("HOME") };
        const classic = find(studio, it => it.visible && it instanceof About.TradingCard);
        check(editor.covered && classic && !classic.wearsLive && !classic.design, "a worn design cannot hide the picture being adjusted");
        studio.go("current");
        const active = find(studio, it => it.visible && it instanceof About.TradingCard);
        check(active && active.wearsLive && active.sceneInteractive && !studio.projectsStarted, "current shows the Home card without loading an unrelated project");
        studio.go("adjust");
        Badge.live = null;
        studio.width = originalWidth;
        const ink = control(studio, "Ink the dark parts", "toggled");
        ink.click();
        check(ink.checked && ProfileStore.get("hero.invert", false), "invert ink");
        control(studio, "Frame", "select").select(1);
        check(ProfileStore.get("hero.fit", false), "whole picture");
        studio.sections.forEach(name => {
            studio.go(name);
            const place = studio.places.findIndex(p => p.sections.indexOf(name) >= 0);
            check(studio.section === name && rail.currentIndex === place, "section " + name);
            const editing = ["picture", "adjust", "words", "layout", "badge", "share", "submit"].includes(name);
            check(editor.showing === editing, "editor lifecycle " + name);
            if (editing)
                check(editor.tab === name, "tab " + name);
            if (name === "share") {
                const panel = find(studio, it => it.visible && it instanceof About.ShareImages);
                check(panel && panel.exporter && panel.exporter.forceMoving, "Share uses the card renderer even for still designs");
                const choices = () => ["Share PNG", "Share GIF", "Hosted PNG", "Hosted GIF", "Legacy sticker"]
                    .filter(label => find(panel, it => it.visible && it instanceof SettingRow && it.title === label));
                check(choices().join() === "Share PNG,Share GIF", "only two local image formats on Share");
                panel.free = true;
                control(panel, "Advanced", "clicked").click();
                check(choices().length === 5, "hosting and the standalone sticker stay under Advanced");
                control(panel, "Copy: Hosted PNG", "clicked").click();
                const confirm = find(studio, it => it instanceof Confirm && it.actionText === "Upload and copy");
                check(confirm && confirm.yes && !panel.exporter.job, "hosting waits for new consent");
                confirm.cancelled();
                confirm.close();
                check(!confirm.yes && !panel.exporter.job && !panel.exporter.linked, "cancelling never enables hosting");
                panel.advanced = false;
            }
        });
        function visit(section) {
            rail.destinationTriggered(studio.places.findIndex(p => p.sections[0] === section), null);
        }
        visit("current");
        check(studio.section === "current" && !editor.showing, "Your card always opens the active card");
        visit("design");
        check(studio.section === "design", "Design opens on the canvas");
        visit("share");
        check(studio.section === "submit", "another place opens where it was left");
        studio.go("nowhere/else");
        check(studio.section === "submit", "unknown sections change nothing");
        studio.go("design");
        checkPrint(studio);
        canvas(studio);
        preview(studio);
        studio.togglePreview();
        studio.go("layout");
        check(!studio.previewing && editor.shownView === "home", "left preview");
        studio.publishToFriends("/tmp/probe-pack");
        const submit = find(studio, it => "submissionPath" in it && "chooseDesign" in it);
        check(editor.tab === "submit" && submit && submit.submissionPath === "/tmp/probe-pack" && !submit.rights, "review before sharing");
        check(!Changes.failures().length, "writes succeeded");

        let removed = false;
        projects.switchTo("next", () => removed = true);
        check(!removed && !fakeProject.loadCalled && projects.error === fakeProject.error, "refused save kept original project");
        fakeProject.saveOk = true;
        projects.switchTo("next", () => removed = true);
        check(!removed && fakeProject.loadCalled && !projects.switching, "failed load prevented delete");

        console.log("CARD-STUDIO-PASS Studio settings");
    }

    QtObject {
        id: fakeProject
        property string projectId: "current"
        property string error: "fixture save failed"
        property bool saveOk: false
        property bool loadCalled: false
        function flush(done) { done(saveOk); }
        function load(id, done) {
            loadCalled = true;
            error = "fixture load failed";
            done(false);
        }
    }

    FloatingWindow {
        visible: true
        implicitWidth: 1100
        implicitHeight: 720

        Item {
            id: host
            Testing.TestEvent { id: events }
            anchors.fill: parent
            readonly property Item overlayItem: host
            readonly property string sizeClass: "expanded"
            readonly property bool serviceDown: false
            readonly property bool wide: width > 900
            readonly property string lastSection: ""
            readonly property int noticeInset: 0
        }
        ProjectsPanel { id: projects; project: fakeProject }
        Loader {
            id: windowBody
            height: parent.height
            width: parent.width
            sourceComponent: probe.reopen ? homePage : studioPage
        }
    }
    Component { id: studioPage; StudioWindow { section: "layout" } }
    Component { id: homePage; Home { hub: host } }
    Timer {
        id: runner
        running: true
        interval: 800
        onTriggered: {
            try {
                if (probe.run()) {
                    runner.interval = 100;
                    runner.restart();
                    return;
                }
            }
            catch (err) { console.error(err, err.stack); }
            Qt.quit();
        }
    }
}
