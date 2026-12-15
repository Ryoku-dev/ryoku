import QtQuick
import QtQuick.Controls
import Quickshell
import Lithic
import Probe
import "style-faults.js" as Faults
import "modules/launcher" as Launchers
import "modules/launcher/shared/Singletons" as LauncherSingletons

// The launcher's own variants in the style the environment names, at rest and with results,
// for launcher-variants-probe.sh. Reports words that overlap, spill or leave their shape.
ShellRoot {
    id: probe

    readonly property var screen: Quickshell.screens[0]
    readonly property string pictures: Quickshell.env("SHELL_STYLE_PICTURES") || ""
    property int at: -1
    property int found: 0
    property string variant: ""

    readonly property var surfaces: [
        { name: "launcher-hero", variant: "hero" },
        { name: "launcher-hero-results", variant: "hero", query: "a" },
        { name: "launcher-main", variant: "main" },
        { name: "launcher-main-results", variant: "main", query: "a" },
        { name: "launcher-okshell", variant: "okshell" }
    ]

    LazyLoader {
        id: stage
        component: Component { Launchers.Launcher { screen: probe.screen; active: true } }
    }

    // a variant's own Launcher item holds the query
    function typed(text) {
        const seen = [];
        function visit(it) {
            if (!it || seen.indexOf(it) >= 0)
                return;
            seen.push(it);
            if (/^Launcher_QMLTYPE/.test(String(it)) && it.query !== undefined)
                it.query = text;
            for (let i = 0; i < it.children.length; i++)
                visit(it.children[i]);
        }
        Windows.open.forEach(window => visit(window.page));
    }

    Component.onCompleted: {
        Lithic.reduceMotion = true;
        // the first read writes launcher.json and reads it back, which would undo a pick made now
        LauncherSingletons.LauncherConfig.variant;
        begin.start();
    }
    Timer { id: begin; interval: 1200; onTriggered: probe.next() }

    function next() {
        stage.active = false;
        probe.at++;
        if (probe.at >= probe.surfaces.length) {
            console.log("STYLE-FAULTS-DONE " + Lithic.design + " " + probe.surfaces.length + " surfaces " + probe.found + " faults");
            Qt.quit();
            return;
        }
        console.log("STYLE-SURFACE " + probe.surfaces[probe.at].name);
        LauncherSingletons.LauncherConfig.variant = probe.surfaces[probe.at].variant;
        stage.active = true;
        opened.start();
    }

    Timer {
        id: opened
        interval: 1200
        onTriggered: {
            const query = probe.surfaces[probe.at].query;
            if (query)
                probe.typed(query);
            settle.start();
        }
    }

    Timer {
        id: settle
        interval: 1200
        onTriggered: {
            const entry = probe.surfaces[probe.at];
            const fault = words => { probe.found++; console.log("STYLE-FAULT " + [Lithic.design, entry.name].concat(words).join(" | ")); };
            let texts = 0, shots = 1, drawn = 0;
            Windows.open.filter(window => window.visible).forEach(window => {
                const report = Faults.faults(window.page);
                texts += report.texts;
                report.faults.forEach(each => fault([each.kind, each.words, each.at.join(","), each.where]));
                if (!probe.pictures || report.texts === 0)
                    return;
                shots++;
                window.posing = true;
                const file = probe.pictures + "/" + entry.name + (drawn++ || "") + ".png";
                window.view.grabToImage(shot => {
                    shot.saveToFile(file);
                    if (--shots === 0) probe.next();
                });
            });
            if (texts < 2)
                fault(["drew almost nothing", texts + " words"]);
            if (--shots === 0)
                Qt.callLater(probe.next);
        }
    }
}
