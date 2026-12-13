pragma ComponentBehavior: Bound
import QtQuick
import Quickshell

Item {
    id: root

    property var runtime: null
    Binding { target: Host; property: "runtime"; value: root.runtime }

    function launchpadOpen(name) {
        for (const session of sessions.instances)
            if (session.output === name) return session.launchpadOpen
        return false
    }

    function surfaceFor(name) {
        for (const session of sessions.instances) {
            if (session.output === name)
                return session.surface
        }
        return null
    }

    Variants {
        id: sessions
        model: !root.runtime ? [] : Quickshell.screens.filter(screen => !root.runtime.dock?.monitor || screen.name === root.runtime.dock.monitor)
        delegate: Scene {}
    }

    Component.onDestruction: Chronometer.stop()
}
