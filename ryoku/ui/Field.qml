import QtQuick
import Lithic as L

Item {
    id: field

    property alias text: input.text
    property string placeholder: ""
    property bool tabular: false      // mono for what a config file would hold
    property bool toolbar: false      // the taller field of a toolbar
    property bool readOnly: false     // shows a value the screen does not own
    property bool secret: false       // masked, for a password
    property bool clearOnEscape: true
    readonly property bool focused: input.activeFocus
    signal committed(string value)
    signal edited(string value)
    signal accepted()
    signal escaped()

    implicitWidth: input.implicitWidth
    implicitHeight: input.implicitHeight

    function clear() { input.text = "" }
    function grabFocus() { input.forceActiveFocus() }

    // a field in a sheet is as dense as one in a setting row
    readonly property bool lithicRow: !toolbar

    L.TextField {
        id: input
        anchors { left: parent.left; right: parent.right; verticalCenter: parent.verticalCenter }
        placeholderText: field.placeholder
        mono: field.tabular
        secret: field.secret
        readOnly: field.readOnly
        selectByMouse: true
        onTextEdited: field.edited(text)
        onEditingFinished: field.committed(text)
        onAccepted: field.accepted()
        Keys.onEscapePressed: {
            if (field.clearOnEscape) {
                text = "";
                field.edited("");
            }
            field.escaped();
        }
    }
}
