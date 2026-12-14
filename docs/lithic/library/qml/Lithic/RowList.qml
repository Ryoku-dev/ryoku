import QtQuick
import QtQuick.Templates as T

T.Control {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property alias model: view.model
    property alias delegate: view.delegate
    property alias currentIndex: view.currentIndex
    property alias contentY: view.contentY
    property string previewState: ""
    readonly property alias listView: view

    implicitWidth: root._s.size.listMedium
    implicitHeight: root._s.size.listMedium
    focusPolicy: Qt.StrongFocus
    Accessible.role: Accessible.List

    function select(index) {
        if (index >= 0 && index < view.count) {
            view.currentIndex = index;
            view.positionViewAtIndex(index, ListView.Contain);
        }
    }

    function scrollByNotch(delta) {
        var maximum = Math.max(0, view.contentHeight - view.height);
        var direction = delta > 0 ? -1 : 1;
        wheelAnimation.stop();
        wheelAnimation.from = view.contentY;
        wheelAnimation.to = Math.max(0, Math.min(maximum,
            view.contentY + direction * root._s.size.rowListWheelNotch));
        wheelAnimation.start();
    }

    contentItem: ListView {
        id: view
        clip: true
        spacing: root._s.size.rowListGap
        boundsBehavior: Flickable.StopAtBounds
        // the mark glides by itself, the view only keeps it in sight
        highlightFollowsCurrentItem: false
        highlightRangeMode: ListView.ApplyRange
        keyNavigationEnabled: true
        activeFocusOnTab: false

        highlight: LiquidMark {
            key: view.currentIndex
            targetX: view.currentItem ? view.currentItem.x : 0
            targetY: view.currentItem ? view.currentItem.y : 0
            targetWidth: view.currentItem ? view.currentItem.width : 0
            targetHeight: view.currentItem ? view.currentItem.height : 0
            fill: Lithic.paint("rowOn", root._s)
            part: "row"
            z: -1
        }

        Keys.onUpPressed: root.select(Math.max(0, currentIndex - 1))
        Keys.onDownPressed: root.select(Math.min(count - 1, currentIndex + 1))
        Keys.onPressed: function(event) {
            if (event.key === Qt.Key_Home) {
                root.select(0);
                event.accepted = true;
            } else if (event.key === Qt.Key_End) {
                root.select(count - 1);
                event.accepted = true;
            }
        }
    }

    WheelHandler {
        target: null
        onWheel: function(event) {
            if (event.pixelDelta.y !== 0) {
                wheelAnimation.stop();
                var maximum = Math.max(0, view.contentHeight - view.height);
                view.contentY = Math.max(0, Math.min(maximum,
                    view.contentY - event.pixelDelta.y));
            } else {
                root.scrollByNotch(event.angleDelta.y);
            }
            event.accepted = true;
        }
    }

    NumberAnimation {
        id: wheelAnimation
        target: view
        property: "contentY"
        duration: Lithic.duration(Lithic.style.motion.wheel)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Lithic.curve
    }

    CutRect {
        visible: view.contentHeight > view.height
        anchors.right: parent.right
        width: root._s.size.scrollThumb
        height: Math.max(root._s.size.scrollThumbMin,
                         view.height * view.height / view.contentHeight)
        y: view.contentHeight <= view.height
            ? 0
            : view.contentY * (view.height - height)
              / (view.contentHeight - view.height)
        anchors.rightMargin: root._s.size.scrollThumbInset
        fill: root._s.look.layer ? Lithic.paint("thumb", root._s) : Lithic.vein
        part: "thumb"
        cutTopRight: root._s.look.layer ? cut : 0
        cutBottomRight: cutTopRight
    }

    FocusRing {
        x: -outset
        y: -outset
        width: root.width + outset * 2
        height: root.height + outset * 2
        keyboardFocusVisible: root.visualFocus || root.previewState === "focus"
        cut: LithicTokens.cut.mid
    }
}
