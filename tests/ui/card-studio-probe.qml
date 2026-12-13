pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "components"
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
        rail.destinationTriggered(4, studio.sections[4]);
        check(flick.contentY === flick.originY && editor.tab === "words" && editor.shownView === "card", "navigation resets scroll and preview");
        const name = control(studio, "Name", "editingFinished");
        name.text = "Private fixture";
        name.editingFinished();
        check(ProfileStore.get("text.name", "") === "Private fixture", "name applied");
        editor.setHero({kind: "custom", style: "dither"}, "test picture");
        rail.destinationTriggered(3, studio.sections[3]);
        const ink = control(studio, "Ink the dark parts", "toggled");
        ink.click();
        check(ink.checked && ProfileStore.get("hero.invert", false), "invert ink");
        control(studio, "Frame", "select").select(1);
        check(ProfileStore.get("hero.fit", false), "whole picture");
        for (let i = 0; i < studio.sections.length; i++) {
            rail.destinationTriggered(i, studio.sections[i]);
            check(studio.section === studio.sections[i] && rail.currentIndex === i, "section " + i);
            check(editor.showing === (i > 1), "editor lifecycle " + i);
            if (i > 1)
                check(editor.tab === studio.section, "tab " + i);
        }
        rail.destinationTriggered(0, studio.sections[0]);
        studio.togglePreview();
        rail.destinationTriggered(5, studio.sections[5]);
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

        apply.outcome = {ok: true, pack: "/tmp/probe-pack"};
        Badge.job = "check";
        apply.wear();
        check(!apply.wearing && apply.failure !== "", "busy apply gets feedback");
        Badge.job = "";
        apply.wearAfter = true;
        apply.aboutToHide();
        check(!apply.wearAfter, "closed panel cancelled auto-apply");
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
            anchors.fill: parent
            readonly property Item overlayItem: host
            readonly property string sizeClass: "expanded"
            readonly property bool serviceDown: false
            readonly property bool wide: width > 900
            readonly property string lastSection: ""
            readonly property int noticeInset: 0
        }
        ProjectsPanel { id: projects; project: fakeProject }
        PublishPanel { id: apply }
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
