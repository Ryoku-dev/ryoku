import QtQuick

Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property string name: ""
    property string proof: ""
    property string note: ""
    property var traits: []
    property var actions: []
    property Component mark: null
    property Component below: null

    signal actionTriggered(int index)

    implicitWidth: root._s.size.settingsMediumMax
    implicitHeight: root._s.size.headerTop + belowLoader.y
        + (belowLoader.active ? belowLoader.implicitHeight : 0)
        + root._s.size.headerBottom

    Item {
        id: content
        x: root._s.size.headerSide
        y: root._s.size.headerTop
        width: root.width - root._s.size.headerSide * 2
        height: root.height - y - root._s.size.headerBottom

        Item {
            id: identity
            anchors.left: parent.left
            anchors.right: parent.right
            height: Math.max(root._s.size.headerMark, nameLabel.implicitHeight)

            Loader {
                id: markLoader
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                width: root._s.size.headerMark
                height: root._s.size.headerMark
                sourceComponent: root.mark
            }

            Label {
                id: nameLabel
                anchors.left: markLoader.right
                anchors.leftMargin: root._s.size.headerMarkGap
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                text: root.name
                typeRole: root.width < root._s.size.headerNameCompactAt
                    ? "sentence"
                    : "name"
                maximumLineCount: 1
            }
        }

        Label {
            id: proofLabel
            visible: root.proof !== ""
            anchors.left: parent.left
            anchors.right: parent.right
            y: identity.y + identity.height + root._s.size.headerProofGap
            text: root.proof
            typeRole: "proof"
            inkRole: "fg2"
            wrapMode: Text.Wrap
        }

        Label {
            id: noteLabel
            visible: root.note !== ""
            anchors.left: parent.left
            anchors.right: parent.right
            y: (proofLabel.visible ? proofLabel.y + proofLabel.implicitHeight
                                   : identity.y + identity.height)
               + root._s.size.headerNoteGap
            text: root.note
            typeRole: "body"
            inkRole: "fg3"
            wrapMode: Text.Wrap
        }

        Marks {
            id: marks
            visible: root.traits.length > 0
            y: (noteLabel.visible ? noteLabel.y + noteLabel.implicitHeight
                                  : proofLabel.visible
                                    ? proofLabel.y + proofLabel.implicitHeight
                                    : identity.y + identity.height)
               + root._s.size.headerMarksGap
            width: parent.width
            maximumWidth: width
            traits: root.traits
        }

        Row {
            id: actionRow
            visible: root.actions.length > 0
            y: (marks.visible ? marks.y + marks.implicitHeight
                              : noteLabel.visible
                                ? noteLabel.y + noteLabel.implicitHeight
                                : proofLabel.visible
                                  ? proofLabel.y + proofLabel.implicitHeight
                                  : identity.y + identity.height)
               + root._s.size.headerActionsGap
            spacing: LithicTokens.space.s2

            Repeater {
                model: root.actions
                delegate: Plaque {
                    required property var modelData
                    required property int index
                    text: modelData.text || ""
                    kind: modelData.kind || (index === 0 ? "gold" : "line")
                    glyph: modelData.glyph || ""
                    busy: modelData.busy || false
                    enabled: modelData.enabled === undefined || modelData.enabled
                    onClicked: root.actionTriggered(index)
                }
            }
        }

        Loader {
            id: belowLoader
            active: root.below !== null
            sourceComponent: root.below
            anchors.left: parent.left
            anchors.right: parent.right
            y: (actionRow.visible ? actionRow.y + actionRow.implicitHeight
                                  : marks.visible
                                    ? marks.y + marks.implicitHeight
                                    : noteLabel.visible
                                      ? noteLabel.y + noteLabel.implicitHeight
                                      : proofLabel.visible
                                        ? proofLabel.y + proofLabel.implicitHeight
                                        : identity.y + identity.height)
               + (active ? root._s.size.headerContentGap : 0)
        }
    }
}
