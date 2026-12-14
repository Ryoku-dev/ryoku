import QtQuick

Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property bool active: false
    property bool compact: false
    property real _sweepProgress: 0

    implicitWidth: root._s.size.listMedium
    implicitHeight: compact
        ? root._s.size.tabletHeightCompact
        : root._s.size.tabletHeight

    component Bone: Item {
        clip: true
        height: root._s.size.skeletonBarHeight

        CutRect {
            anchors.fill: parent
            fill: root._s.look.layer ? Lithic.alpha(Lithic.fg, 0.1) : Lithic.stone3
            part: "progress"
        }

        Hatch {
            visible: root.active && !Lithic.reduceMotion && root._s.look.engraved
            x: -width + root._sweepProgress * (parent.width + width)
            width: parent.width * root._s.size.bladeIndeterminateFraction
            height: parent.height
        }
    }

    CutRect {
        anchors.fill: parent
        fill: root._s.look.layer ? Lithic.paint("card", root._s) : Lithic.stone2
        part: root._s.look.layer ? "card" : ""
    }

    // where nothing is hatched the whole block breathes while it waits
    Column {
        opacity: !root.active || Lithic.reduceMotion || root._s.look.engraved ? 1
            : 0.5 + 0.5 * Math.abs(1 - root._sweepProgress * 2)
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.leftMargin: root._s.size.skeletonInset
        anchors.rightMargin: root._s.size.skeletonInset
        anchors.verticalCenter: parent.verticalCenter
        spacing: root._s.size.skeletonBarGap

        Bone {
            width: parent.width * root._s.size.skeletonBarLongFraction
        }
        Bone {
            width: parent.width * root._s.size.skeletonBarShortFraction
        }
    }

    NumberAnimation on _sweepProgress {
        from: 0
        to: 1
        duration: Lithic.duration(Lithic.style.motion.sweep)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Lithic.curve
        loops: Animation.Infinite
        running: root.active && !Lithic.reduceMotion && root.visible
    }
}
