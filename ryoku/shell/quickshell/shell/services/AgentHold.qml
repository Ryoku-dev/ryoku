import QtQuick
import Ryoku.Ui.Singletons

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
    // a daemon that was restarted has forgotten it
    readonly property bool heard: Bus.connected
    onHeardChanged: if (hold.heard && hold.held) hold.tell(true)
    // a shell that was restarted takes back what the last one said
    Component.onCompleted: hold.tell(hold.held)
    Component.onDestruction: if (hold.held) hold.tell(false)
}
