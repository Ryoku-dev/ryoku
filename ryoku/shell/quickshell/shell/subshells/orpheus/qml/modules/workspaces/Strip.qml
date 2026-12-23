pragma ComponentBehavior: Bound

import QtQuick
import Ryoku.Blobs
import shell.services
import Ryoku.Ui.Singletons
import "../../kit" as K
import "carousel.js" as Chase

Item {
    id: root

    property string style: "dots"
    // an array in the settings preview, a keyed list model on the bar
    property var model: []
    property var rows: Array.isArray(model) ? model : []
    property bool interactive: true
    property real unit: K.Style.barH
    property bool square: false
    // Fixed ends and a middle window that slides only when the active
    // workspace reaches either edge. carouselWidth is the strip's max width.
    property bool carousel: false
    property real carouselWidth: 0
    // the part of the strip a host shows; the pill stays inside it
    property real shownLeft: -Infinity
    property real shownRight: Infinity

    signal activated(var key)
    signal scrolled(int steps)
    signal overviewRequested()

    readonly property real previewScale: unit / Math.max(1, K.Style.barH)
    readonly property real u: K.Style.scale * previewScale
    // The label follows the same u as the marks: at the bar's own scale it is
    // the 12px it always was, and the Settings preview shrinks it with the mark
    // instead of setting a full-size 12px inside a 12px circle.
    readonly property int labelSize: Math.max(1, Math.round(K.Style.label * root.u))
    // number, kanji and greek marks carry a label, so their slot has to fit it;
    // dots, dashes and icons keep the fixed pitch they were designed around
    readonly property bool labeled: mode === "numbers" || mode === "kanji" || mode === "greek"
    readonly property real labelWidth: {
        if (!root.labeled)
            return 0;
        let widest = 0;
        for (let index = 0; index < root.rows.length; ++index)
            widest = Math.max(widest,
                labelMetrics.advanceWidth(root.labelTextFor(root.rows[index], index)));
        return widest;
    }
    // One size for every labeled mark, including the active one. Two digits need
    // more than a 16u circle, so the widest label sets the width and the mark
    // keeps a margin around the ink. A single digit grows with that same mark,
    // which is what keeps workspace 6 on the same centre as 1 and 11.
    readonly property real markHeight: root.labeled
        ? Math.max(20 * u, root.labelSize + 10 * u) : 16 * u
    readonly property real markWidth: root.labeled
        ? Math.max(root.markHeight, root.labelWidth + 16 * u) : 16 * u
    readonly property real pitch: root.labeled
        ? Math.max(26 * u, root.markWidth + 8 * u) : 26 * u
    readonly property real smoothing: square ? 3 : 8
    // Lithic cuts the corner. The round designs keep a radius: Material a pill,
    // Adwaita a card corner, Fluent a small one. Square form stays a short radius.
    readonly property bool chamfer: !root.square && K.Look.lithic

    property alias metrics: labelMetrics
    FontMetrics {
        id: labelMetrics
        font.family: root.mode === "kanji" ? Tokens.jp : K.Style.font
        font.pixelSize: root.labelSize
        font.weight: Font.Medium
        font.letterSpacing: K.Look.tracking
        font.features: root.mode === "numbers" ? K.Style.tabular : ({})
    }

    function cornerFor(width, height) {
        if (root.square)
            return Math.min(3 * u, height / 2);
        if (K.Look.material)
            return height / 2;
        const cut = K.Look.adwaita ? K.Look.cutMd : K.Look.cutSm;
        return K.Look.cornerAt(cut, width, height, root.u);
    }
    readonly property color occupiedColor: Theme.blend(K.Style.tint16, K.Style.base)
    readonly property string requestedMode: ["dots", "numbers", "kanji", "greek", "dashes", "icons"].indexOf(style) >= 0
        ? style : "dots"
    readonly property string mode: requestedMode === "kanji" && !UiPreferences.showJapaneseGloss ? "numbers" : requestedMode
    readonly property int activeIndex: {
        const rows = root.rows || [];
        for (let index = 0; index < rows.length; ++index) {
            if (rows[index].active === true)
                return index;
        }
        return -1;
    }
    readonly property int rowCount: rows ? rows.length : 0
    readonly property bool carouselOn: Chase.carouselOn(carousel, rowCount, carouselWidth, pitch)
    readonly property int middleSlots: Chase.middleSlots(carousel, rowCount, carouselWidth, pitch)
    readonly property var pinRows: {
        if (!carouselOn || rowCount < 2)
            return [];
        return [
            { row: rows[0], ordinal: 0 },
            { row: rows[rowCount - 1], ordinal: rowCount - 1 }
        ];
    }
    readonly property real middleSpan: middleSlots * pitch
    // The soft edge of a mark needs a little room inside the clip, and no
    // more than the gap before the fixed end's own mark.
    // Just enough that a mark sliding out is not sliced on a hard pixel. The
    // bleed used to reach the fixed end's own mark, which closed the gap.
    readonly property real clipBleed: carouselOn
        ? Math.min(2, Math.max(0, (pitch - markWidth) / 2)) : 0
    // Extra room on the inner side of each fixed end. The end mark is clipped
    // to its own box and the active pill is clipped to the window, so the
    // ordinary pitch already leaves the same gap the middles have.
    readonly property real endPad: 0
    readonly property real fullWidth: rowCount * pitch
    readonly property real shownWidth: carouselOn
        ? (2 + middleSlots) * pitch + 2 * endPad : fullWidth
    // Settled left edge of the middle window. windowShift follows it and is
    // the value the marks actually read, so the slide can ease.
    property real windowTarget: 0
    property real windowShift: 0
    property bool chaseReady: false

    readonly property real activeBaseWidth: mode === "dashes" ? 22 * u
        : root.labeled ? root.markWidth : 24 * u
    readonly property real activeHeight: mode === "dashes" ? 3 * u
        : root.labeled ? root.markHeight : 18 * u
    // windowShift is read here, in the binding. A read buried in markX() is
    // not a dependency, so the slide would change the value and the marks
    // would stay where they were first drawn.
    readonly property real activeX: edgeOrigin(Math.min(leftEdge, rightEdge), windowShift)
        + (pitch - activeBaseWidth) / 2
    readonly property real activeWidth: edgeOrigin(Math.max(leftEdge, rightEdge), windowShift)
        - edgeOrigin(Math.min(leftEdge, rightEdge), windowShift) + activeBaseWidth
    readonly property real shownActiveX: Math.max(shownLeft,
        Math.min(activeX, shownRight - activeBaseWidth))
    readonly property real shownActiveWidth: Math.max(activeBaseWidth,
        Math.min(activeX + activeWidth, shownRight) - shownActiveX)

    property real leftEdge: 0
    property real rightEdge: 0
    property int settledIndex: -1
    // Glide used when the selection moves onto or off a fixed end. The end's
    // slot does not move with the window, so snapping the pill there skips
    // the slide. glideT runs 0 to 1 with the window.
    property real glideFrom: 0
    property real glideTo: 0
    property real glideT: 1
    readonly property bool gliding: carouselOn && glideT < 0.999
    readonly property real glideOrigin: {
        const from = Chase.slotOrigin(glideFrom, rowCount, windowShift, pitch,
            carouselOn, middleSlots, endPad);
        const to = Chase.slotOrigin(glideTo, rowCount, windowShift, pitch,
            carouselOn, middleSlots, endPad);
        return from * (1 - glideT) + to * glideT;
    }
    readonly property real pillX: !carouselOn ? shownActiveX
        : gliding ? glideOrigin + (pitch - activeBaseWidth) / 2 : activeX
    readonly property real pillWidth: !carouselOn ? shownActiveWidth
        : gliding ? activeBaseWidth : activeWidth
    readonly property bool pillClipped: carouselOn && !gliding
        && activeIndex > 0 && activeIndex < rowCount - 1

    implicitWidth: shownWidth
    implicitHeight: unit
    width: implicitWidth
    height: implicitHeight

    function numberFor(data, fallback) {
        const parsed = Number(data && data.number);
        return isFinite(parsed) && parsed > 0 ? Math.floor(parsed) : fallback + 1;
    }

    function numberText(data, fallback) {
        const label = String((data && data.label) || "").trim();
        return /^\d+$/.test(label) ? label : String(numberFor(data, fallback));
    }

    function kanjiText(data, fallback) {
        const n = numberFor(data, fallback);
        const digit = ["", "一", "二", "三", "四", "五", "六", "七", "八", "九"];
        if (n < 10)
            return digit[n];
        if (n === 10)
            return "十";
        if (n < 20)
            return "十" + digit[n - 10];
        if (n < 100) {
            const tens = Math.floor(n / 10);
            const ones = n % 10;
            return digit[tens] + "十" + digit[ones];
        }
        return "百";
    }

    // the label this mode draws for one workspace, for the width measurement
    function labelTextFor(data, fallback) {
        if (root.mode === "numbers")
            return root.numberText(data, fallback);
        if (root.mode === "kanji")
            return root.kanjiText(data, fallback);
        if (root.mode === "greek")
            return root.greekText(data, fallback);
        return "";
    }

    function greekText(data, fallback) {
        const letters = ["α", "β", "γ", "δ", "ε", "ζ", "η", "θ", "ι", "κ", "λ", "μ",
            "ν", "ξ", "ο", "π", "ρ", "σ", "τ", "υ", "φ", "χ", "ψ", "ω"];
        return letters[(numberFor(data, fallback) - 1) % letters.length];
    }

    function windowCount(data) {
        const reported = Number(data && data.windowCount);
        if (isFinite(reported) && reported >= 0)
            return Math.floor(reported);
        return data && data.apps ? data.apps.length : 0;
    }

    function hintFor(data, fallback) {
        const count = windowCount(data);
        return count === 1 ? I18n.tr("Workspace %1, 1 window").arg(numberText(data, fallback))
            : I18n.tr("Workspace %1, %2 windows").arg(numberText(data, fallback)).arg(count);
    }

    function markX(index, shift) {
        return Chase.slotOrigin(index, rowCount, shift, pitch, carouselOn, middleSlots, endPad);
    }

    function edgeOrigin(edge, shift) {
        return Chase.slotOrigin(edge, rowCount, shift, pitch, carouselOn, middleSlots, endPad);
    }

    function atEnd(index) {
        return carouselOn && rowCount > 1 && (index <= 0 || index >= rowCount - 1);
    }

    // A move past either end of the middle window snaps the mark onto that
    // workspace. The window's own slide carries it in. A move onto or off a
    // fixed end does not: that mark has to glide, because the end slot stays
    // put while the window moves.
    function crossesEdge(next) {
        if (!carouselOn)
            return false;
        return Chase.chase(windowTarget, next, rowCount, middleSlots) !== windowTarget;
    }

    function settleGlide() {
        glideAnim.stop();
        glideT = 1;
    }

    function beginGlide(from, to) {
        leftAnimation.stop();
        rightAnimation.stop();
        glideFrom = from;
        glideTo = to;
        glideAnim.restart();
    }

    function syncWindow(index) {
        const active = index === undefined ? activeIndex : index;
        const next = Chase.chase(windowTarget, active, rowCount, middleSlots);
        const moved = next !== windowTarget;
        if (moved)
            windowTarget = next;
        // An in-window move must not write windowShift again, or a slide that
        // is already running restarts from the frame it has reached.
        if (!chaseReady || !carouselOn || moved)
            windowShift = windowTarget;
    }

    function moveIndicator(next) {
        if (next < 0) {
            settleGlide();
            settledIndex = -1;
            syncWindow(next);
            return;
        }
        if (carouselOn && !K.Style.still && settledIndex >= 0
                && (atEnd(settledIndex) || atEnd(next))) {
            beginGlide(settledIndex, next);
            leftEdge = next;
            rightEdge = next;
            settledIndex = next;
            syncWindow(next);
            return;
        }
        if (settledIndex < 0 || K.Style.still || crossesEdge(next)) {
            settleGlide();
            leftAnimation.stop();
            rightAnimation.stop();
            leftEdge = next;
            rightEdge = next;
            settledIndex = next;
            syncWindow(next);
            return;
        }

        const movingRight = next > settledIndex;
        // a glide toward the previous workspace must not keep owning the pill
        settleGlide();
        settledIndex = next;
        leftAnimation.stop();
        rightAnimation.stop();
        leftAnimation.from = leftEdge;
        leftAnimation.to = next;
        leftAnimation.duration = K.Style.ms(movingRight ? 380 : 200);
        rightAnimation.from = rightEdge;
        rightAnimation.to = next;
        rightAnimation.duration = K.Style.ms(movingRight ? 200 : 380);
        leftAnimation.restart();
        rightAnimation.restart();
        syncWindow(next);
    }

    onActiveIndexChanged: moveIndicator(activeIndex)
    onMiddleSlotsChanged: syncWindow()
    onRowCountChanged: syncWindow()
    onCarouselOnChanged: syncWindow()
    Component.onCompleted: {
        moveIndicator(activeIndex);
        chaseReady = true;
    }

    Behavior on windowShift {
        enabled: root.chaseReady && !K.Style.still && root.carouselOn
        NumberAnimation {
            duration: K.Style.spatialFast
            easing.bezierCurve: K.Style.spatialFastCurve
        }
    }

    NumberAnimation {
        id: leftAnimation
        target: root
        property: "leftEdge"
        easing.bezierCurve: K.Style.spatialFastCurve
    }

    NumberAnimation {
        id: rightAnimation
        target: root
        property: "rightEdge"
        easing.bezierCurve: K.Style.spatialFastCurve
    }

    NumberAnimation {
        id: glideAnim
        target: root
        property: "glideT"
        from: 0
        to: 1
        duration: K.Style.spatialFast
        easing.bezierCurve: K.Style.spatialFastCurve
    }


    BlobGroup {
        id: occupiedGroup
        color: root.occupiedColor
        smoothing: root.smoothing
        cutCorners: root.chamfer
        borderWidth: 0
        shadowStrength: 0
        shadowSize: 0
    }

    // Middles slide inside this clip. The fixed ends are drawn again outside
    // it, so a workspace leaving the window passes under the end instead of
    // across it.
    Item {
        id: middleClip
        x: root.carouselOn ? root.pitch + root.endPad - root.clipBleed : 0
        width: root.carouselOn ? root.middleSpan + 2 * root.clipBleed : root.fullWidth
        height: root.height
        clip: root.carouselOn

    Repeater {
        model: root.model || []

        delegate: BlobRect {
            id: occupiedDrop
            required property var modelData
            required property int index

            readonly property bool occupied: modelData.occupied === true
                || root.windowCount(modelData) > 0
            readonly property bool sliding: !root.carouselOn
                || (index > 0 && index < root.rowCount - 1)

            group: occupiedGroup
            visible: sliding
            x: root.markX(index, root.windowShift) - middleClip.x + (root.pitch - implicitWidth) / 2
            y: (root.height - implicitHeight) / 2
            // A hidden shape is still unioned by the group, so an end that is
            // drawn again outside the clip has to be zero here or it widens that copy.
            implicitWidth: sliding && occupied && root.mode !== "dashes" ? root.markWidth : 0
            implicitHeight: root.labeled ? root.markHeight : 16 * root.u
            opacity: implicitWidth > 0 ? 1 : 0
            topLeftRadius: root.cornerFor(implicitWidth, implicitHeight)
            topRightRadius: root.cornerFor(implicitWidth, implicitHeight)
            bottomLeftRadius: root.cornerFor(implicitWidth, implicitHeight)
            bottomRightRadius: root.cornerFor(implicitWidth, implicitHeight)
            deformScale: 0

            Behavior on implicitWidth {
                enabled: !K.Style.still
                NumberAnimation {
                    duration: K.Style.spatialFast
                    easing.bezierCurve: K.Style.spatialFastCurve
                }
            }
        }
    }

    BlobGroup {
        id: urgentGroup
        color: K.Style.alert
        smoothing: root.smoothing
        cutCorners: root.chamfer
        borderWidth: 0
        shadowStrength: 0
        shadowSize: 0
    }

    Repeater {
        model: root.model || []

        delegate: BlobRect {
            required property var modelData
            required property int index

            readonly property bool urgent: modelData.urgent === true
                && modelData.active !== true
            readonly property bool sliding: !root.carouselOn
                || (index > 0 && index < root.rowCount - 1)

            group: urgentGroup
            visible: sliding
            x: root.markX(index, root.windowShift) - middleClip.x + (root.pitch - implicitWidth) / 2
            y: (root.height - implicitHeight) / 2
            implicitWidth: sliding && urgent && root.mode !== "dashes" ? root.markWidth : 0
            implicitHeight: root.labeled ? root.markHeight : 16 * root.u
            opacity: implicitWidth > 0 ? 1 : 0
            topLeftRadius: root.cornerFor(implicitWidth, implicitHeight)
            topRightRadius: root.cornerFor(implicitWidth, implicitHeight)
            bottomLeftRadius: root.cornerFor(implicitWidth, implicitHeight)
            bottomRightRadius: root.cornerFor(implicitWidth, implicitHeight)
            deformScale: 0

            Behavior on implicitWidth {
                enabled: !K.Style.still
                NumberAnimation {
                    duration: K.Style.spatialFast
                    easing.bezierCurve: K.Style.spatialFastCurve
                }
            }
        }
    }

    }

    BlobGroup {
        id: activeGroup
        color: K.Style.accent
        smoothing: root.smoothing
        cutCorners: root.chamfer
        borderWidth: 0
        shadowStrength: 0
        shadowSize: 0
    }

    // One pill for the whole strip. While the selection stays in the window it
    // is clipped there, so it cannot run into a fixed end. A glide onto or off
    // an end drops that clip and the pill travels with the window. The pill
    // itself is not clipped to its box: the shape is drawn out to the item
    // edge, and a clip there cuts the right-hand corner off.
    Item {
        id: indicatorClip
        z: 1
        x: root.pillClipped ? root.pitch + root.endPad : 0
        width: root.pillClipped ? root.middleSpan : root.width
        height: root.height
        clip: root.pillClipped

        BlobRect {
            visible: root.activeIndex >= 0
            group: activeGroup
            x: root.pillX - indicatorClip.x
            y: (root.height - implicitHeight) / 2
            implicitWidth: root.pillWidth
            implicitHeight: root.activeHeight
            opacity: 1
            topLeftRadius: root.cornerFor(implicitWidth, implicitHeight)
            topRightRadius: root.cornerFor(implicitWidth, implicitHeight)
            bottomLeftRadius: root.cornerFor(implicitWidth, implicitHeight)
            bottomRightRadius: root.cornerFor(implicitWidth, implicitHeight)
            deformScale: 0
        }
    }

    Item {
        id: labelClip
        z: 2
        x: root.carouselOn ? root.pitch + root.endPad : 0
        width: root.carouselOn ? root.middleSpan : root.fullWidth
        height: root.height
        clip: root.carouselOn

        Repeater {
            model: root.model || []

            delegate: Slot {
                required property var modelData
                required property int index

                entry: modelData
                ordinal: index
                strip: root
                x: root.markX(index, root.windowShift) - labelClip.x
                visible: !root.carouselOn || (index > 0 && index < root.rowCount - 1)
            }
        }
    }

    // Own groups: a shared group would melt the end into the neighbour and
    // close the gap. The box clip drops the feather a neighbour would have eaten.
    BlobGroup {
        id: pinOccupiedGroup
        color: root.occupiedColor
        smoothing: root.smoothing
        cutCorners: root.chamfer
        borderWidth: 0
        shadowStrength: 0
        shadowSize: 0
    }

    BlobGroup {
        id: pinUrgentGroup
        color: K.Style.alert
        smoothing: root.smoothing
        cutCorners: root.chamfer
        borderWidth: 0
        shadowStrength: 0
        shadowSize: 0
    }

    // The ends are drawn again above the clip, so a workspace sliding out
    // passes under them. Each mark is clipped to its own box: the feather is
    // not eaten by a neighbour here, and left alone it fills the gap up to the
    // next number.
    Repeater {
        model: root.pinRows

        delegate: Item {
            required property var modelData

            readonly property var entry: modelData.row
            readonly property int ordinal: modelData.ordinal
            readonly property bool occupied: entry.occupied === true
                || root.windowCount(entry) > 0
            readonly property real boxWidth: occupied && root.mode !== "dashes" ? root.markWidth : 0
            readonly property real boxHeight: root.labeled ? root.markHeight : 16 * root.u

            x: root.markX(ordinal, root.windowShift) + (root.pitch - boxWidth) / 2
            y: (root.height - boxHeight) / 2
            width: boxWidth
            height: boxHeight
            clip: true

            BlobRect {
                anchors.fill: parent
                group: pinOccupiedGroup
                implicitWidth: parent.width
                implicitHeight: parent.height
                opacity: parent.width > 0 ? 1 : 0
                topLeftRadius: root.cornerFor(width, height)
                topRightRadius: root.cornerFor(width, height)
                bottomLeftRadius: root.cornerFor(width, height)
                bottomRightRadius: root.cornerFor(width, height)
                deformScale: 0
            }
        }
    }

    Repeater {
        model: root.pinRows

        delegate: Item {
            required property var modelData

            readonly property var entry: modelData.row
            readonly property int ordinal: modelData.ordinal
            readonly property bool urgent: entry.urgent === true && entry.active !== true
            readonly property real boxWidth: urgent && root.mode !== "dashes" ? root.markWidth : 0
            readonly property real boxHeight: root.labeled ? root.markHeight : 16 * root.u

            x: root.markX(ordinal, root.windowShift) + (root.pitch - boxWidth) / 2
            y: (root.height - boxHeight) / 2
            width: boxWidth
            height: boxHeight
            clip: true

            BlobRect {
                anchors.fill: parent
                group: pinUrgentGroup
                implicitWidth: parent.width
                implicitHeight: parent.height
                opacity: parent.width > 0 ? 1 : 0
                topLeftRadius: root.cornerFor(width, height)
                topRightRadius: root.cornerFor(width, height)
                bottomLeftRadius: root.cornerFor(width, height)
                bottomRightRadius: root.cornerFor(width, height)
                deformScale: 0
            }
        }
    }

    Repeater {
        model: root.pinRows

        delegate: Slot {
            required property var modelData
            required property int index

            z: 3
            entry: modelData.row
            ordinal: modelData.ordinal
            strip: root
            x: root.markX(modelData.ordinal, root.windowShift)
        }
    }
}
