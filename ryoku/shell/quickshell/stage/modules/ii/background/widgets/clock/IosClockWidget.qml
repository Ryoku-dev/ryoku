pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import stage
import stage.services
import stage.modules.common
import stage.modules.common.widgets
import stage.modules.common.widgets.widgetCanvas
import stage.modules.ii.background.widgets
AbstractBackgroundWidget {
    id: root

    configEntryName: "clock_ios"

    // The box hugs the rendered text instead of a fixed 240x240 slot — the
    // grip still scales the whole item, but there is no dead space around it.
    resizeMaxScale: 5

    implicitWidth: Math.max(clockRow.implicitWidth, dateText.visible ? dateText.implicitWidth : 0) + root.padding * 2
    implicitHeight: root.padding * 2 + clockRow.implicitHeight
        + (dateText.visible ? Math.max(0, dateText.implicitHeight + root.dateSpacing) : 0)

    visibleWhenLocked: root.lockBehavior === "keep" || root.lockBehavior === "custom" || root.lockBehavior === "center" || root.lockBehavior === "lockOnly"
    opacity: {
        if (root.lockBehavior === "lockOnly") return GlobalStates.screenLocked ? 1 : 0;
        if (GlobalStates.screenLocked && !visibleWhenLocked) return 0;
        return 1;
    }

    // ── Config ────────────────────────────────────────────────────────────────
    readonly property var opts: Config.options.background.widgets.clock_ios
    readonly property bool showDate: opts?.showDate ?? true
    readonly property real dateSpacing: opts?.dateSpacing ?? 0
    readonly property string clockVariant: opts?.clockFontVariant ?? "bold"
    readonly property string dateVariant: opts?.dateFontVariant ?? "medium"
    readonly property string timeFormat: opts?.timeFormat ?? "system"

    // ── Font variants ─────────────────────────────────────────────────────────
    // Each variant is a weight of the theme's display family.
    readonly property var fontVariantWeights: ({
            "regular": Font.Normal,
            "medium": Font.Medium,
            "semibold": Font.DemiBold,
            "bold": Font.Bold,
            "heavy": Font.ExtraBold,
            "black": Font.Black,
            "light": Font.Light,
            "thin": Font.Thin,
            "ultralight": Font.ExtraLight
        })

    function variantWeight(variant) {
        return root.fontVariantWeights[variant] ?? Font.Bold;
    }

    readonly property int clockWeight: root.variantWeight(root.clockVariant)
    readonly property int dateWeight: root.variantWeight(root.dateVariant)
    readonly property string clockFamily: Appearance.font.family.title
    readonly property string dateFamily: Appearance.font.family.main

    // ── Time & date ──────────────────────────────────────────────────────────
    readonly property bool use12h: timeFormat === "12h"
        || (timeFormat === "system" && DateTime.use12HourClock)
    readonly property string displayHour: {
        if (timeFormat === "system")
            return DateTime.hours;
        const rawHour = DateTime.clock.hours;
        return use12h ? (rawHour % 12 || 12).toString() : rawHour.toString().padStart(2, "0");
    }
    readonly property string timeString: displayHour + ":" + DateTime.minutes
    readonly property string meridiemString: use12h ? DateTime.meridiem : ""
    readonly property string dateString: DateTime.longDate

    // Fit: measure at a fixed reference size and shrink only when the current
    // text would overflow the design width, so "9:41" and "10:24" render at
    // the same size. Font sizes are design constants, never derived from the
    // widget box — that would make the implicit sizes a binding loop.
    readonly property real referencePixelSize: 100
    readonly property real clockBasePixelSize: 72
    readonly property real designContentWidth: 208
    readonly property real fittedPixelSize: {
        const target = Math.max(1, designContentWidth * (meridiemString !== "" ? 0.86 : 1));
        const refWidth = Math.max(1, clockMetrics.advanceWidth);
        return Math.min(clockBasePixelSize, referencePixelSize * target / refWidth);
    }
    readonly property real datePixelSize: 20
    readonly property int padding: 12

    TextMetrics {
        id: clockMetrics
        font.family: root.clockFamily
        font.pixelSize: root.referencePixelSize
        font.letterSpacing: -0.02 * root.referencePixelSize
        font.weight: root.clockWeight
        text: root.timeString
    }

    // ── Colors (widget color scheme, not the shell theme) ────────────────────
    // The widget transparency system (tintOpacityEnabled / tintOpacity) only
    // multiplies surface alpha, so the text applies the same factor itself —
    // otherwise the clock stays fully opaque on translucent setups.
    function tintedText(c) {
        const t = WidgetColorScheme.backgroundTintOpacity;
        return t === 1 ? c : Qt.rgba(c.r, c.g, c.b, c.a * t);
    }
    readonly property color colMainText: root.tintedText(WidgetColorScheme.textColorOnBg)
    readonly property color colSubText: root.tintedText(WidgetColorScheme.subtextColorOnBg)

    // ── Content ───────────────────────────────────────────────────────────────
    Column {
        id: content
        anchors.centerIn: parent
        spacing: root.dateSpacing

        StyledText {
            id: dateText
            visible: root.showDate && root.dateString.length > 0
            anchors.horizontalCenter: parent.horizontalCenter
            text: root.dateString
            color: root.colSubText
            font.family: root.dateFamily
            font.pixelSize: root.datePixelSize
            font.weight: root.dateWeight
        }

        Item {
            id: clockRow
            anchors.horizontalCenter: parent.horizontalCenter
            readonly property real meridiemGap: Math.round(root.fittedPixelSize * 0.12)
            implicitWidth: timeText.implicitWidth + (meridiemText.visible ? meridiemGap + meridiemText.implicitWidth : 0)
            implicitHeight: timeText.implicitHeight
            width: implicitWidth
            height: implicitHeight

            Text {
                id: timeText
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                text: root.timeString
                color: root.colMainText
                font.family: root.clockFamily
                font.pixelSize: root.fittedPixelSize
                font.weight: root.clockWeight
                font.letterSpacing: -0.02 * root.fittedPixelSize
                renderType: Text.QtRendering
            }

            Text {
                id: meridiemText
                visible: root.meridiemString !== ""
                anchors.left: timeText.right
                anchors.leftMargin: clockRow.meridiemGap
                anchors.baseline: timeText.baseline
                text: root.meridiemString
                color: root.colSubText
                font.family: root.clockFamily
                font.pixelSize: root.fittedPixelSize * 0.38
                font.weight: root.clockWeight
                font.letterSpacing: 0.06 * root.fittedPixelSize
                renderType: Text.QtRendering
            }
        }
    }

    // The time sits inside the centred column, so the shadow takes its place
    // in this item's coordinates rather than the column's.
    StyledDropShadow {
        target: clockRow
        x: content.x + clockRow.x
        y: content.y + clockRow.y
        visible: Config.options.background.widgets.enableShadows ?? false
    }
}
