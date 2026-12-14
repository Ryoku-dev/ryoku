pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls as Controls
import Lithic

FocusScope {
    id: root

    property alias text: area.text
    property alias placeholderText: area.placeholderText
    property string accessibleName
    property int minHeight
    property int maxHeight
    property bool submitOnEnter: false
    property bool animateHeight: false
    property real inset: LithicTokens.space.s3 * unit
    signal edited()
    signal submitted()

    readonly property real unit: Lithic.scaleOf(root)
    implicitHeight: Math.min(maxHeight, Math.max(minHeight, area.contentHeight + 2 * area.padding))

    ChiselNumberBehavior on implicitHeight {
        enabled: root.animateHeight
        duration: Lithic.style.motion.navigate
    }

    function takeFocus() {
        area.forceActiveFocus();
    }

    CutRect {
        anchors.fill: parent
        cut: LithicTokens.cut.mid
        fill: Lithic.field
        strokeColor: area.activeFocus ? Lithic.fg2 : Lithic.edge
        strokeWidth: LithicTokens.size.hairline
    }

    Flickable {
        id: scroll
        anchors.fill: parent
        clip: true
        boundsBehavior: Flickable.StopAtBounds

        Controls.TextArea.flickable: Controls.TextArea {
            id: area
            padding: root.inset
            placeholderTextColor: Lithic.fg3
            color: Lithic.fg
            selectionColor: Lithic.sel
            selectedTextColor: Lithic.onSel
            font.family: Lithic.type.body.family
            font.pixelSize: Math.round(Lithic.type.body.pixelSize * root.unit)
            textFormat: TextEdit.PlainText
            wrapMode: TextEdit.Wrap
            selectByMouse: true
            background: null
            Accessible.name: root.accessibleName
            Keys.onPressed: event => {
                if (root.submitOnEnter && (event.key === Qt.Key_Return || event.key === Qt.Key_Enter)
                        && !(event.modifiers & Qt.ShiftModifier) && !area.inputMethodComposing) {
                    event.accepted = true;
                    root.submitted();
                }
            }
            // Tab leaves the field, as it does everywhere else in Kit
            Keys.onTabPressed: area.nextItemInFocusChain(true).forceActiveFocus(Qt.TabFocusReason)
            Keys.onBacktabPressed: area.nextItemInFocusChain(false).forceActiveFocus(Qt.BacktabFocusReason)
            onTextChanged: root.edited()
        }
    }

    ScrollRail {
        anchors.top: scroll.top
        anchors.bottom: scroll.bottom
        anchors.right: scroll.right
        width: implicitWidth
        flickable: scroll
    }
}
