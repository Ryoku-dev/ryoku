import QtQuick
import Quickshell
import "modules/desktop" as Desk
import "modules/stage/Singletons" as Stage
import "modules/visualizer" as Views
import "modules/visualizer/Singletons" as Viz

// widget-depth-lift-probe: the per-widget "In front of subject" menu row
// (built-in widgets, plugin tiles, and the visualiser's scope) lifts the named
// widget above Stage cut-outs and persists the choice.
// Loads the real shell components against the mirrored shell tree, the way
// center-popout-probe does. Commit nothing.
ShellRoot {
    id: root

    property int failures: 0
    readonly property int visualizerCount: Viz.Config.count
    function check(name, ok) {
        console.log((ok ? "ok  " : "FAIL ") + name);
        if (!ok)
            failures++;
    }

    readonly property string wall: "/tmp/ryoku-probe-wall.png"
    readonly property string other: "/tmp/ryoku-probe-plain.png"
    readonly property string spatialWall: "/tmp/ryoku-probe-spatial.png"

    // Feed StageBackend the frame the daemon would publish for this wallpaper:
    // depth effect, one subject layer behind the widgets.
    function armStage() {
        var walls = {};
        walls[wall] = {
            effect: "depth", subject: "/tmp/ryoku-probe-sub.png",
            background: "", rev: 1,
            layers: [{ out: "/tmp/ryoku-probe-sub.png", label: "Subject",
                       enabled: true, front: false, depth: 0.5 }]
        };
        walls[spatialWall] = {
            effect: "spatial", subject: "", background: "",
            depth: "/tmp/ryoku-probe-depth.png", rev: 1, layers: []
        };
        Stage.StageBackend.apply({
            current: wall, job: null, last: null, walls: walls
        });
    }

    // The menu reads the desktop's monitor, cut state and plugin placement;
    // the cut state comes from the real StageBackend for the current wall.
    QtObject {
        id: desk
        property string wallpaperPath: root.wall
        readonly property string monitorName: "probe"
        readonly property string stageMode: Stage.StageBackend.effectFor(desk.wallpaperPath)
        readonly property bool stageCut: desk.stageMode === "depth" || desk.stageMode === "parallax"
        function pluginPlacement(pid) { return { scale: 0.85, locked: false }; }
    }
    Desk.WidgetMenu { id: widgetMenu; desktop: desk }
    Item {
        width: 1200
        height: 720
        Views.InlineVisualizer {
            id: views
            demo: true
            depthFor: id => Stage.Config.isFront("depth", "visualizer:" + id) ? 5 : 1.5
        }
    }

    function frontRow(scope) {
        return widgetMenu.items(scope).find(r => r.label === "In front of subject") || null;
    }

    function run() {
        armStage();
        check("backend active for the cut wall",
            Stage.StageBackend.isActiveFor(wall) === true);
        check("backend recognizes a cut mode",
            Stage.StageBackend.isCutModeFor(wall) === true);
        check("backend inactive for a plain wall",
            Stage.StageBackend.isActiveFor(other) === false);

        Stage.Config.setFront("depth", "clock", true);
        check("isFront after lift",
            Stage.Config.isFront("depth", "clock") === true);
        Stage.Config.setFront("depth", "clock", true);
        check("lift is idempotent",
            Stage.Config.frontList("depth").length === 1);
        Stage.Config.setFront("parallax", "calendar", true);
        check("parallax list stays separate",
            Stage.Config.isFront("parallax", "clock") === false
            && Stage.Config.isFront("depth", "calendar") === false);

        // The row exists only while the wall cuts, and toggles its own scope.
        var row = frontRow("clock");
        check("widget menu builds the front row", row !== null);
        check("lifted row reads checked", row && row.checked === true);
        row.run();
        check("trigger unlifts", Stage.Config.isFront("depth", "clock") === false);
        check("row follows", frontRow("clock").checked === false);
        frontRow("clock").run();
        check("trigger re-lifts", Stage.Config.isFront("depth", "clock") === true);
        desk.wallpaperPath = other;
        check("row hides without a cut", frontRow("clock") === null);
        desk.wallpaperPath = spatialWall;
        check("row hides for Spatial", frontRow("clock") === null);
        desk.wallpaperPath = wall;

        // Plugin tiles key the lift off the tile id.
        var prow = frontRow("plugin:probe.tile");
        check("plugin menu builds the front row", prow !== null);
        prow.run();
        check("plugin trigger lifts the tile id",
            Stage.Config.isFront("depth", "probe.tile") === true);

        const primary = "visualizer:" + Viz.Config.activeId;
        var vrow = frontRow("visualizer");
        check("visualiser menu builds the front row", vrow !== null);
        vrow.run();
        check("visualiser trigger lifts the look",
            Stage.Config.isFront("depth", "visualizer") === true);
        frontRow("visualizer").run();
        check("second trigger drops it back",
            Stage.Config.isFront("depth", "visualizer") === false);

        Viz.Config.setEnabled(true);
        Viz.Config.setStyle("helix");
        const second = "visualizer:" + Viz.Config.addVisualizer();
        Viz.Config.setStyle("petals");
        Viz.Config.setBars(8);
        frontRow(second).run();
        check("only the second visualizer is lifted",
            Stage.Config.isFront("depth", second) && !Stage.Config.isFront("depth", primary));
        frontRow(primary).run();
        check("both instances can be lifted", Stage.Config.isFront("depth", primary)
            && Stage.Config.isFront("depth", second));
        frontRow(primary).run();
        check("returning the first behind the cut leaves the second in front",
            !Stage.Config.isFront("depth", primary) && Stage.Config.isFront("depth", second));

        // Final state: clock, tile and second visualizer lifted. The coalesced
        // write is asynchronous, so the harness checks the file after exit.
        console.log(failures === 0 ? "PROBE-CHECKS-PASS" : "PROBE-CHECKS-FAIL " + failures);
        finish.restart();
    }

    function checkSavedFront() {
        check("Depth lifts are restored after restart",
            Stage.Config.isFront("depth", "clock")
            && Stage.Config.isFront("depth", "probe.tile")
            && !Stage.Config.isFront("depth", "visualizer:" + Viz.Config.idAt(0))
            && visualizerCount === 2
            && Stage.Config.isFront("depth", "visualizer:" + Viz.Config.idAt(1)));
        const first = views.itemAt(0);
        const second = views.itemAt(1);
        check("the views render on opposite sides of the subject",
            first && second && first.z === 1.5 && second.z === 5);
        // a delegate is the look's seat; its settings are on the view it holds
        const cfgOf = seat => seat?.children.find(c => c.cfg !== undefined)?.cfg;
        check("both looks and the petal count survived the restart",
            cfgOf(first)?.styleId === "helix"
            && cfgOf(second)?.styleId === "petals" && cfgOf(second)?.bars === 8);
        Viz.Config.setActive(1);
        Viz.Config.setStyle("sparks");
        check("switching to Sparks restores the band minimum",
            cfgOf(second)?.styleId === "sparks" && cfgOf(second)?.bars >= 16);
        check("Parallax keeps its own list after restart",
            Stage.Config.isFront("parallax", "calendar")
            && !Stage.Config.isFront("parallax", "clock")
            && !Stage.Config.isFront("depth", "calendar"));

        Stage.Config.setFront("depth", "clock", false);
        check("unlifting a restored widget keeps the other lifts",
            !Stage.Config.isFront("depth", "clock")
            && Stage.Config.isFront("depth", "probe.tile")
            && Stage.Config.isFront("parallax", "calendar"));
        finish.restart();
    }
    Timer {
        id: finish
        interval: 800
        onTriggered: {
            console.log(failures === 0
                ? "WIDGET-DEPTH-LIFT-PROBE-PASS"
                : "WIDGET-DEPTH-LIFT-PROBE-FAIL " + failures);
            Qt.exit(failures === 0 ? 0 : 1);
        }
    }

    // Let the watched FileViews (stage.json seed, visualizer.json) settle
    // before the probe starts mutating, so the first setFront lands on top of
    // the loaded adapter rather than racing its load.
    Timer {
        interval: 500
        running: true
        onTriggered: {
            if (Quickshell.env("RYOKU_PROBE_RESTART") === "1")
                root.checkSavedFront();
            else
                root.run();
        }
    }
}
