pragma ComponentBehavior: Bound
import QtQuick
import shell.modules.desktop.Singletons
import Ryoku.Ui.Singletons
import shell.services as Services
import "ContributedWidgets.js" as ContributedWidgets
import "../stage/Singletons" as StageCfg
import "../visualizer/Singletons" as VizCfg
import stage.modules.common.functions as StageFunctions

// The rows of a desktop widget's right-click menu, one structure for the
// built-in widgets, hosted faces, visualizer instances and plugin tiles, drawn
// by DesktopPopupMenu: Settings… opens the widget's own sheet, Style and Size
// are checked submenus, Lock and the depth lift are toggles, then Edit desktop
// and Remove. A scope is a widget id, "visualizer[:<id>]" or "plugin:<id>".
QtObject {
    id: menu

    property var desktop: null

    // The looks each built-in offers from its Style submenu; stats and notes
    // have a single look and skip it.
    readonly property var designLists: ({
        clock: ["digital", "minimal", "grand", "column", "outline", "banner", "analog", "flip", "rings", "bighour", "metal", "goodnight"],
        calendar: ["glass", "paper"],
        music: ["cover", "glass"],
        aio: ["wide", "tall"],
        weather: ["compact", "full"],
        dayprogress: ["ring", "arc"],
        shape: ["dot", "ring", "diamond", "square"]
    })
    // clock faces persist as <scope>Design; the calendar, music, aio and day
    // progress persist their look as <scope>Style; shape as <scope>Kind.
    function designKey(scope) {
        if (["calendar", "music", "aio", "dayprogress"].indexOf(scope) >= 0)
            return scope + "Style";
        return scope === "shape" ? scope + "Kind" : scope + "Design";
    }
    function cap(s) { return s.length > 0 ? s.charAt(0).toUpperCase() + s.slice(1) : s; }
    function choice(value, current, write) {
        return { label: I18n.tr(menu.cap(value)), checked: value === current, run: () => write(value) };
    }

    function styleRows(scope, mon, vizId) {
        if (scope === "visualizer" || vizId !== "")
            return VizCfg.Config.knownStyles.map(k => menu.choice(k, VizCfg.Config.styleId,
                v => VizCfg.Config.setStyle(v)));
        const match = ContributedWidgets.find(Services.Shells.contributions("desktopWidgets"), scope);
        if (match) {
            const ryoku = Config.get(scope + "Style", mon) === "ryoku";
            const rows = [
                { label: "Ryoku", checked: ryoku, run: () => Config.set(scope + "Style", "ryoku") },
                { label: I18n.tr("Original"), checked: !ryoku, run: () => Config.set(scope + "Style", match.set.id) }
            ];
            const presets = Array.isArray(match.record.sizes) ? match.record.sizes : [];
            if (presets.length > 1) {
                const current = Config.get(scope + "Size", mon) || presets[0];
                rows.push({ divider: true });
                for (const p of presets)
                    rows.push(menu.choice(p, current, v => Config.set(scope + "Size", v)));
            }
            return rows;
        }
        const looks = menu.designLists[scope];
        if (!looks)
            return [];
        const key = menu.designKey(scope);
        return looks.map(k => menu.choice(k, Config.get(key, mon) ?? "", v => Config.set(key, v)));
    }

    function items(scope) {
        const d = menu.desktop;
        const mon = d.monitorName;
        const pid = scope.indexOf("plugin:") === 0 ? scope.slice(7) : "";
        const vizId = scope.indexOf("visualizer:") === 0 ? scope.slice(11) : "";
        const isViz = vizId !== "" || scope === "visualizer";
        if (vizId !== "")
            VizCfg.Config.setActive(vizId);
        const dw = pid !== "" ? d.pluginPlacement(pid) : null;
        const fallback = pid !== "" ? 0.85 : 1;
        const scale = pid !== "" ? (dw.scale || fallback) : (Config.get(scope + "Scale", mon) || fallback);
        const locked = pid !== "" ? dw.locked === true : Config.get(scope + "Locked", mon) === true;
        const setScale = v => pid !== "" ? d.placePlugin(pid, v, locked) : Config.setFor(mon, scope + "Scale", v);
        const smaller = StageFunctions.EditModeLogic.steppedScale(scale, -1);
        const larger = StageFunctions.EditModeLogic.steppedScale(scale, 1);
        const selectId = scope === "visualizer" ? "visualizer:" + VizCfg.Config.activeId : scope;
        const frontKey = pid !== "" ? pid : selectId;
        const front = StageCfg.Config.isFront(d.stageMode, frontKey);
        const styles = pid !== "" ? [] : menu.styleRows(scope, mon, vizId);

        const rows = [
            { label: I18n.tr("Settings…"), glyph: "tune", run: () => {
                if (pid !== "") {
                    StageCfg.StageSession.enterWidgets(mon);
                    d.stageOpenSettings(scope);
                } else {
                    d.openInspector(isViz ? "visualizer" : scope);
                }
            } }
        ];
        if (styles.length > 0)
            rows.push({ label: I18n.tr("Style"), glyph: "palette", shortcut: "›", sub: styles });
        if (!isViz) {
            rows.push({ label: I18n.tr("Size"), glyph: "aspect_ratio", shortcut: "›", sub: [
                { label: I18n.tr("Smaller"), glyph: "zoom_out", disabled: smaller === null, run: () => setScale(smaller) },
                { label: I18n.tr("Larger"), glyph: "zoom_in", disabled: larger === null, run: () => setScale(larger) },
                { divider: true },
                { label: I18n.tr("Reset"), glyph: "fit_screen", disabled: Math.abs(scale - fallback) < 0.001,
                  run: () => setScale(fallback) }
            ] });
            rows.push({ label: I18n.tr("Lock position"), glyph: "lock", checked: locked, toggle: true,
                run: () => pid !== "" ? d.placePlugin(pid, scale, !locked)
                    : Config.setFor(mon, scope + "Locked", !locked) });
        }
        if (d.stageCut)
            rows.push({ label: I18n.tr("In front of subject"), glyph: "flip_to_front", checked: front, toggle: true,
                run: () => StageCfg.Config.setFront(d.stageMode, frontKey, !front) });
        rows.push({ divider: true });
        if (!d.stageComposing)
            rows.push({ label: I18n.tr("Edit desktop"), glyph: "dashboard_customize", shortcut: "Super+Shift+D",
                run: () => {
                    StageCfg.StageSession.enterWidgets(mon);
                    StageCfg.StageSession.select(selectId);
                } });
        rows.push({ label: I18n.tr("Remove from desktop"), glyph: "remove_circle_outline", danger: true,
            run: () => pid !== "" ? d.hidePlugin(pid)
                : scope === "visualizer" ? VizCfg.Config.setEnabled(false)
                : d.stageRemoveWidget(scope) });
        return rows;
    }
}
