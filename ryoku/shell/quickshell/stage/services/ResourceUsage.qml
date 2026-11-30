pragma Singleton

import QtQuick
import Quickshell
import shell.services as Shell

// Reference-shaped resource readout for the adopted ii faces, backed by the
// shell's shared SystemMonitor. That sampler already stops while the session
// is dark, so nothing here reads /proc or forks. Units match the reference:
// memory and swap in KiB, disk in bytes, usage as a 0..1 fraction.
Singleton {
    id: root

    readonly property var monitor: Shell.Sysinfo.monitor
    readonly property real kibPerGiB: 1024 * 1024
    readonly property real bytesPerGiB: 1024 * 1024 * 1024

    readonly property real cpuUsage: Shell.Sysinfo.cpu
    readonly property real cpuTemp: Shell.Sysinfo.tempC

    readonly property real memoryTotal: Shell.Sysinfo.memTotalGiB * kibPerGiB
    readonly property real memoryUsed: Shell.Sysinfo.memUsedGiB * kibPerGiB
    readonly property real memoryUsedPercentage: Shell.Sysinfo.mem

    readonly property real swapTotal: monitor.swapTotalGiB * kibPerGiB
    readonly property real swapUsed: monitor.swapUsedGiB * kibPerGiB
    readonly property real swapUsedPercentage: monitor.swapTotalGiB > 0
        ? monitor.swapUsedGiB / monitor.swapTotalGiB : 0

    // The sampler reports used storage every second, and filesystem churn moves
    // it by fractions of a gigabyte; at 0.1 GiB a steady disk stays steady, so
    // the faces' fill animations do not restart on every sample.
    readonly property real _storageUsedGiB: Math.round(monitor.storageUsedGiB * 10) / 10
    readonly property real diskTotal: monitor.storageTotalGiB * bytesPerGiB
    readonly property real diskUsed: _storageUsedGiB * bytesPerGiB
    readonly property real diskUsedPercentage: monitor.storageTotalGiB > 0
        ? _storageUsedGiB / monitor.storageTotalGiB : 0

    readonly property real gpuUsage: monitor.gpuPercent / 100
    readonly property real gpuTemp: monitor.gpuTemp

    // A face referencing this singleton is what creates it, so holding the
    // sampler for the singleton's lifetime is holding it for its readers.
    Component.onCompleted: Shell.Sysinfo.setActive(root, true)
    Component.onDestruction: Shell.Sysinfo.setActive(root, false)
}
