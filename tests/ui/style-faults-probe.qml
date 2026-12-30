import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "registry/registry.js" as Registry
import "style-faults.js" as Faults

// Opens every page of Settings in the style the environment names and reports words that
// overlap, spill or leave their shape.
ShellRoot {
    id: probe

    property var queue: []
    property string page: ""
    property int pages: 0
    property int found: 0
    property var dialog: null

    FloatingWindow {
        implicitWidth: Number(Quickshell.env("STYLE_FAULTS_WIDTH") || 1280)
        implicitHeight: 2600
        Hub {
            id: hub
            anchors.fill: parent
            focus: true
            LayoutMirroring.enabled: I18n.rtl
            LayoutMirroring.childrenInherit: true
        }
    }

    Component.onCompleted: {
        Lithic.reduceMotion = true;
        Lithic.translator = s => I18n.tr(s);
        probe.queue = ["home"].concat(Registry.allPageIds().filter(id => {
            const entry = Registry.page(id);
            return entry && !entry.handoff && entry.file;
        }));
        begin.start();
    }

    Timer { id: begin; interval: 1500; onTriggered: probe.next() }

    function next() {
        if (probe.queue.length === 0) {
            console.log("STYLE-FAULTS-DONE " + Lithic.design + " " + probe.pages + " pages " + probe.found + " faults");
            Qt.quit();
            return;
        }
        probe.page = probe.queue.shift();
        if (probe.page === "home")
            hub.goHome();
        else
            hub.navigate(probe.page, "", true);
        settle.start();
    }

    Timer {
        id: settle
        interval: 700
        onTriggered: {
            const report = Faults.faults(hub);
            probe.pages++;
            probe.found += report.faults.length;
            if (Quickshell.env("STYLE_LANG") === "pseudo")
                Faults.untranslated(hub).forEach(words => console.log("STYLE-UNTRANSLATED | " + probe.page + " | " + words));
            report.faults.forEach(fault => console.log("STYLE-FAULT " + [Lithic.design, probe.page, fault.kind,
                fault.words, fault.at.join(","), fault.where].join(" | ")));
            if (report.texts < 10)
                console.log("STYLE-FAULT " + [Lithic.design, probe.page, "drew almost nothing"].join(" | "));
            // The Remove Ryoni dialog sits in the page's resources, not its children, so
            // the page's own report never sees it. Open it and report it separately.
            if (probe.page === "ryoku-apps") {
                probe.dialog = findDialog(hub);
                if (probe.dialog) {
                    probe.dialog.open();
                    dialogSettle.start();
                    return;
                }
                probe.reportDialog(null);
            }
            probe.next();
        }
    }

    Timer { id: dialogSettle; interval: 300; onTriggered: { probe.reportDialog(probe.dialog); probe.next(); } }

    function reportDialog(dialog) {
        const label = "ryoku-apps > Remove Ryoni";
        if (!dialog || !dialog.visible) {
            console.log("STYLE-FAULT " + [Lithic.design, label, "did not open"].join(" | "));
            return;
        }
        const report = Faults.faults(dialog.contentItem.parent);
        probe.found += report.faults.length;
        report.faults.forEach(fault => console.log("STYLE-FAULT " + [Lithic.design, label, fault.kind,
            fault.words, fault.at.join(","), fault.where].join(" | ")));
        dialog.close();
    }

    function findDialog(item) {
        if (!item)
            return null;
        if (typeof item.open === "function" && item.modal !== undefined
                && item.title === I18n.tr("Remove Ryoni?"))
            return item;
        for (const child of [...(item.children || []), ...(item.resources || [])]) {
            const hit = findDialog(child);
            if (hit)
                return hit;
        }
        return null;
    }
}
