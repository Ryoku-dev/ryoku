pragma Singleton
import QtQuick
import Quickshell
import shell.services

Singleton {
    id: root
    property int references: 0
    property var series: [[], [], [], []]
    Timer {
        running: root.references > 0
        repeat: true
        interval: 1200
        triggeredOnStart: true
        onTriggered: {
            const point = [Sysinfo.cpu, Sysinfo.mem, Network.downBps, Sysinfo.hasTemp ? Sysinfo.tempC : null];
            root.series = root.series.map((arr, i) => point[i] === null ? [] : arr.concat(point[i]).slice(-48));
        }
    }
}
