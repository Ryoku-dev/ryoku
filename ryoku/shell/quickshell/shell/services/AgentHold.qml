import QtQuick
import Ryoku.Bus

// While a layer has the keyboard, agents neither type nor click: the
// compositor still names the window behind it as the focused one.
QtObject {
    id: hold

    required property string name
    property bool held: false

    function tell(on: bool): void {
        Bus.call("agent.secure", { on: on, name: hold.name });
    }
    onHeldChanged: hold.tell(hold.held)
    // a shell that was restarted takes back what the last one said
    Component.onCompleted: hold.tell(hold.held)
    Component.onDestruction: if (hold.held) hold.tell(false)
}
