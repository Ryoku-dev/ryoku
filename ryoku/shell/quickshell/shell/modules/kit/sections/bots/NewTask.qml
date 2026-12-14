import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

// A title, what to do if the title does not say it, and go.
CutRect {
    id: root

    property bool paused: false
    readonly property real unit: Lithic.scaleOf(root)
    readonly property real pad: LithicTokens.space.s3 * unit
    readonly property bool ready: title.text.trim().length > 0
    signal created(string title, string detail, bool start)
    signal closed()

    function takeFocus() {
        title.takeFocus();
    }

    function create(start) {
        if (!ready)
            return;
        created(title.text.trim(), detail.text.trim(), start);
        title.text = "";
        detail.text = "";
    }

    implicitHeight: form.implicitHeight + 2 * pad
    part: "card"
    fill: Lithic.style.look.rows === "ruled" ? "transparent" : Lithic.paint("card")
    strokeColor: Lithic.paint("cardStroke")
    strokeWidth: LithicTokens.size.hairline

    ColumnLayout {
        id: form
        x: root.pad
        y: root.pad
        width: parent.width - 2 * root.pad
        spacing: LithicTokens.space.s2 * root.unit

        DraftField {
            id: title
            Layout.fillWidth: true
            minHeight: (LithicTokens.space.s5 + LithicTokens.space.s1) * root.unit
            maxHeight: minHeight * 2
            inset: LithicTokens.space.s2 * root.unit
            submitOnEnter: true
            placeholderText: I18n.tr("What needs doing?")
            accessibleName: I18n.tr("Task title")
            onSubmitted: root.create(!root.paused)
        }
        DraftField {
            id: detail
            Layout.fillWidth: true
            minHeight: (LithicTokens.space.s6 + LithicTokens.space.s3) * root.unit
            maxHeight: minHeight * 2
            inset: LithicTokens.space.s2 * root.unit
            placeholderText: I18n.tr("Instructions (optional)")
            accessibleName: I18n.tr("Instructions")
        }
        RowLayout {
            Layout.fillWidth: true
            spacing: LithicTokens.space.s1 * root.unit

            Plaque {
                small: true
                kind: "quiet"
                text: I18n.tr("Cancel")
                onClicked: root.closed()
            }
            Item { Layout.fillWidth: true }
            Plaque {
                small: true
                kind: "tonal"
                enabled: root.ready
                text: I18n.tr("Create")
                onClicked: root.create(false)
            }
            Plaque {
                visible: !root.paused
                small: true
                enabled: root.ready
                glyph: "play_arrow"
                text: I18n.tr("Create and run")
                onClicked: root.create(true)
            }
        }
    }
}
