pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../registry/rarity.js" as Rarity

// The rulers carry the owner's machine as well as their words and figure.
Singleton {
    id: root

    property var code: null
    property string distro: ""
    // os-release has been read: a code read before it says the distro is unknown
    property bool distroRead: false
    readonly property bool ready: root.distroRead && root.code !== null && !reader.running && !settle.running
    function num(re, s) { var m = re.exec(String(s || "")); return m ? parseInt(m[1]) : 0; }
    readonly property int threads: root.num(/(\d+)\s*T/, SysInfo.sysCpuCores) || root.num(/(\d+)/, SysInfo.sysCpuCores)
    readonly property int ramGb: root.num(/\/\s*(\d+)/, SysInfo.sysRam) || 2 * Math.ceil(SysInfo.memoryKb / 2097152)
    property var displays: []
    readonly property var bestDisplay: Rarity.displayStats({ displays: root.displays }).best
    readonly property int refreshRate: root.displays.length ? Math.round(Number(root.bestDisplay.refresh) || 0) : root.num(/(\d+)/, SysInfo.sysRefresh)
    readonly property int displayWidth: root.displays.length ? Number(root.bestDisplay.width) || 0 : root.num(/^(\d+)/, SysInfo.sysResolution)
    function updateDisplays() {
        if (!displayReader.running)
            displayReader.running = true;
    }
    Process {
        id: displayReader
        running: true
        command: ["ryoku-hub", "outputs"]
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    var rows = JSON.parse(text);
                    if (Array.isArray(rows))
                        root.displays = rows.filter(o => o && !o.disabled && Number(o.width) > 0 && Number(o.height) > 0);
                } catch (e) {
                    root.displays = [];
                }
            }
        }
    }
    readonly property string strongestGpu: Rarity.strongest([SysInfo.sysGpu, SysInfo.sysGpu2])
    readonly property int graphicsClass: Rarity.gpuClass(root.strongestGpu)
    readonly property bool builtInBeside: Rarity.bothGraphics([SysInfo.sysGpu, SysInfo.sysGpu2])
    readonly property string gpu: root.strongestGpu.replace(/NVIDIA |GeForce |AMD |Radeon |Intel | Laptop GPU| Max-Q/gi, "").trim()
    readonly property var argv: ["ryoku-hub", "profile", "code", "--threads", String(root.threads), "--ram", String(root.ramGb),
        "--refresh", String(root.refreshRate), "--width", String(root.displayWidth), "--gpu-class", String(root.graphicsClass),
        "--igpu=" + String(root.builtInBeside),
        "--gpu", root.gpu, "--distro", root.distro, "--wm", Settings.provider || ""]
    onArgvChanged: { root.refresh(); Badge.scheduleSync(); }
    // a card wearing a design shows the design's art in its window, so its code says own
    // picture and a friend's binder keeps that art from the shared picture. Only the rulers
    // carry it: the published record (Badge's sync, argv's hardware flags) stays as it was
    // dressing: Card Studio draws a project that is not worn yet
    property bool dressing: false
    readonly property bool designed: root.dressing || Badge.dressed
    onDesignedChanged: root.refresh()

    function refresh() { settle.restart(); }
    Connections {
        target: ProfileStore
        function onDataChanged() { root.refresh(); }
    }
    Timer {
        id: settle
        interval: 400
        onTriggered: {
            if (reader.running)
                settle.restart();
            else
                reader.running = true;
        }
    }
    Process {
        running: true
        command: ["cat", "/etc/os-release"]
        stdout: StdioCollector {
            onStreamFinished: {
                var match = /^ID=(.*)$/m.exec(text);
                root.distro = match ? match[1].replace(/^["']|["']$/g, "").trim() : "";
                root.distroRead = true;
                root.refresh();
            }
        }
    }
    Process {
        id: reader
        command: root.designed ? root.argv.concat(["--design"]) : root.argv
        stdout: StdioCollector {
            onStreamFinished: {
                try { root.code = JSON.parse(text); }
                catch (e) { root.code = null; }
            }
        }
        onExited: (exitCode, exitStatus) => { if (exitCode !== 0) root.code = null; }
    }
}
