pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Widgets
import Lithic
import Ryoku.Ui.Singletons
import shell.modules.desktop.Singletons as WidgetStore
import shell.services as Services
import "../desktop/ContributedWidgets.js" as ContributedWidgets
import "../desktop/clock"
import "../desktop/calendar"
import "../desktop/music"
import "../desktop/aio"
import "../desktop/stats"
import "../desktop/weather"
import "../desktop/notes"
import "../desktop/dayprogress"
import "../desktop/shape"

// A catalogue row's picture: the widget itself, small, on a quiet plate. A
// widget that cannot be drawn before it is placed shows its glyph instead.
ClippingRectangle {
    id: root

    required property var provider
    property string widgetId: ""
    readonly property var store: WidgetStore.Config
    readonly property bool drawn: face.item !== null && face.item.implicitWidth > 1

    implicitWidth: 124
    implicitHeight: 72
    radius: Tokens.radius
    color: Tokens.paperLift
    // The row owns the pointer.
    enabled: false

    onWidgetIdChanged: face.load()

    function value(suffix) {
        return root.store.get(root.widgetId + suffix, root.provider.monitor);
    }

    Loader {
        id: face
        anchors.centerIn: parent
        asynchronous: true
        visible: root.drawn
        // Shrinking this far breaks thin strokes without mipmaps.
        layer.enabled: true
        layer.mipmap: true
        layer.smooth: true
        scale: root.drawn ? Math.min(1, (root.width - 12) / face.item.implicitWidth,
            (root.height - 12) / face.item.implicitHeight) : 1
        function load() {
            const builtin = ({
                clock: clock, calendar: calendar, music: music, aio: aio, stats: stats,
                weather: weather, notes: notes, dayprogress: dayprogress, shape: shape
            })[root.widgetId];
            const match = ContributedWidgets.find(
                Services.Shells.contributions("desktopWidgets"), root.widgetId);
            if (builtin)
                face.sourceComponent = builtin;
            else if (match && match.set.prepared === true && match.record.kind !== "canvas")
                face.setSource(match.set.widgetUrl, {
                    faceId: match.record.id, kind: match.record.kind,
                    prefix: root.widgetId, screen: root.provider._screen(), scaleCfg: 1,
                    sizeCfg: root.value("Size") || String((match.record.sizes || [])[0] || ""),
                    ryokuStyle: root.value("Style") === "ryoku", radiusCfg: root.value("Radius"),
                    optionOverrides: ContributedWidgets.options(root.value("Opts"))
                });
        }
    }
    // The widget inks itself for this plate rather than for the wallpaper.
    Binding {
        target: face.item
        property: "underL"
        value: Ink.lstar(root.color)
        when: face.item !== null && face.item.underL !== undefined
    }

    Glyph {
        anchors.centerIn: parent
        visible: !root.drawn
        name: root.provider.glyphFor(root.widgetId)
        size: 26
        ink: Tokens.ink
    }

    Component { id: clock; Clock { s: 1 } }
    Component { id: calendar; CalendarWidget { style: root.store.calendarStyle; weeks: root.store.calendarWeeks } }
    Component { id: music; MusicWidget { style: root.store.musicStyle; shape: root.store.musicShape; active: false } }
    Component { id: aio; AioWidget { style: root.store.aioStyle } }
    Component { id: stats; StatsWidget {} }
    Component { id: weather; WeatherWidget { design: root.store.weatherDesign } }
    Component { id: notes; NotesWidget { active: false; wLogical: root.value("Width"); hLogical: root.value("Height") } }
    Component { id: dayprogress; DayProgressWidget {} }
    Component { id: shape; ShapeWidget {} }
}
