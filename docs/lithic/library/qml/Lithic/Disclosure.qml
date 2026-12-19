import QtQuick
import QtQuick.Templates as T

T.Control {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property bool open: false
    property string text: ""
    property string glyph: open ? "expand_less" : "expand_more"
    property string previewState: ""
    property string accessibleName: text
    default property alias disclosureContent: contentHost.data

    signal toggled(bool open)

    implicitWidth: trigger.implicitWidth
    implicitHeight: trigger.implicitHeight
                    + (contentHost.height > 0 ? LithicTokens.space.s2 + contentHost.height : 0)
    opacity: enabled ? 1 : Lithic.disabledOpacity

    Accessible.role: Accessible.Grouping
    Accessible.name: accessibleName
    // The expanded accessibility state only exists on Qt 6.12; Void ships
    // 6.11, where a direct binding stops the component loading. A Binding
    // only warns when the property is missing.
    Binding {
        target: root.Accessible
        property: "expanded"
        value: root.open
    }

    contentItem: Item {
        implicitWidth: trigger.implicitWidth
        implicitHeight: root.implicitHeight

        Plaque {
            id: trigger
            // a quiet plaque draws no edge at rest, so its mark lines up with what is under it
            x: root._s.look.layer ? -trigger.sideInset : 0
            kind: "quiet"
            text: root.text
            glyph: root.glyph
            previewState: root.previewState
            accessibleName: root.accessibleName
            enabled: root.enabled
            onClicked: {
                root.open = !root.open;
                root.toggled(root.open);
            }
        }

        Column {
            id: contentHost
            x: 0
            y: trigger.height + LithicTokens.space.s2
            width: root.width
            height: root.open ? implicitHeight : 0
            opacity: root.open ? 1 : 0
            // clipped only while it folds or unfolds, so a focus ring at its edge stays whole at rest
            clip: height < implicitHeight - 0.5
            enabled: root.open
            Accessible.ignored: !root.open

            ChiselNumberBehavior on height { duration: Lithic.style.motion.unfold }
            ChiselNumberBehavior on opacity { duration: Lithic.style.motion.unfold }
        }
    }
}
