pragma Singleton

import QtQuick
import Quickshell
import Ryoku.Blobs
import "../utils/menupoll.js" as MenuPoll

Singleton {
    id: root

    property var owners: []
    readonly property bool active: root.owners.length > 0
    function setActive(owner, on) {
        root.owners = MenuPoll.setOwnership(root.owners, owner, on);
    }

    readonly property int pollMs: 1500
    readonly property var monitor: Sysinfo.monitor

    property real gpuPct: gpuMonitor.gpuPercent
    property real gpuPowerW: gpuMonitor.gpuPowerWatts
    property real gpuTempC: gpuMonitor.gpuTemp
    property bool gpuAvailable: gpuMonitor.gpuAvailable || gpuMonitor.gpuTempAvailable

    property real downBps: monitor.networkRxBytesPerSec
    property real upBps: monitor.networkTxBytesPerSec
    property var netDownHist: monitor.networkRxHistory
    property var netUpHist: monitor.networkTxHistory

    property real diskUsedGiB: monitor.storageUsedGiB
    property real diskTotalGiB: monitor.storageTotalGiB
    property real fanRpm: monitor.fanRpm

    // the shared Sysinfo sampler keeps GPU off so the always-on readers never
    // load the vendor libraries; only a GPU reader on screen pays for them.
    SystemMonitor {
        id: gpuMonitor
        samplePeriodMs: root.pollMs
        gpu: true
        active: root.active && !Presence.dark
    }

    onActiveChanged: Sysinfo._setStatsActive(root.active)
    Component.onCompleted: Sysinfo._setStatsActive(root.active)
    Component.onDestruction: Sysinfo._setStatsActive(false)
}
