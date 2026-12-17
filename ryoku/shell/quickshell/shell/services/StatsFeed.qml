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

    readonly property var gpus: gpuMonitor.gpus || []

    // Every GPU is read only while a per-GPU view is shown, so the bar's
    // reading never wakes a sleeping second card.
    property var allGpuOwners: []
    function setAllGpus(owner, on) {
        root.allGpuOwners = MenuPoll.setOwnership(root.allGpuOwners, owner, on);
    }

    property var gpuHistories: ({})

    function recordGpus(devices) {
        const next = {};
        for (const device of devices) {
            const history = root.gpuHistories[device.id] || [];
            next[device.id] = device.available
                ? history.slice(-59).concat(device.suspended ? 0 : device.percent / 100)
                : history;
        }
        root.gpuHistories = next;
    }

    property real downBps: monitor.networkRxBytesPerSec
    property real upBps: monitor.networkTxBytesPerSec
    property var netDownHist: monitor.networkRxHistory
    property var netUpHist: monitor.networkTxHistory

    property real diskUsedGiB: monitor.storageUsedGiB
    property real diskTotalGiB: monitor.storageTotalGiB
    property real fanRpm: monitor.fanRpm

    // Only GPU readers subscribe to this second sampler.
    readonly property alias graphics: gpuMonitor
    SystemMonitor {
        id: gpuMonitor
        samplePeriodMs: root.pollMs
        gpu: true
        allGpus: root.allGpuOwners.length > 0
        onSamplesChanged: root.recordGpus(gpuMonitor.gpus)
        onActiveChanged: if (!gpuMonitor.active) root.gpuHistories = ({})
        active: root.active && !Presence.dark
    }

    onActiveChanged: Sysinfo._setStatsActive(root.active)
    Component.onCompleted: Sysinfo._setStatsActive(root.active)
    Component.onDestruction: Sysinfo._setStatsActive(false)
}
