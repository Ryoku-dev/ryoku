pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons

// Tools' data: the installable and compressible files waiting in the Stash and
// Downloads, and the runs of the same stash helpers the file-manager menu uses.
// Scanning and running share one Process; a scan lists candidates, a run streams
// the helper's output back as the section's status.
Item {
    id: root

    property var memory: null
    property var downloads: null
    property bool active: false
    property bool current: false
    property bool searching: false
    property int revision: 0
    property var items: []
    property bool busy: false
    property string note: ""
    property string jobMode: ""
    property var collected: []
    property var pending: null

    readonly property var figure: ({ text: root.items.length ? I18n.tr("%1 ready").arg(root.items.length) : "", value: -1, tone: "" })
    readonly property var lit: root.busy ? ({ text: root.note, tone: "" }) : null
    signal ran(string text)
    function seen() { root.note = ""; }

    function searchAll(query) {
        const q = String(query || "").toLowerCase();
        return root.items.filter(item => !q || item.title.toLowerCase().includes(q) || item.subtitle.toLowerCase().includes(q)).map(item => ({
            id: item.id, glyph: item.kind === "install" ? "system-software-install" : "compress",
            title: item.title, subtitle: item.subtitle, trail: item.path, trailMono: true,
            open: { page: "", query: "", args: { tool: item.id } }
        }));
    }

    // kind \t size \t path for every installable/compressible file directly in
    // the Stash and Downloads; .min.* outputs are skipped so they don't re-list.
    readonly property string scanScript: 'stash="${STASH_DIR:-${XDG_DOWNLOAD_DIR:-$HOME/Downloads}/Stash}"; for d in "$stash" "$HOME/Downloads"; do [ -d "$d" ] || continue; for f in "$d"/*; do [ -f "$f" ] || continue; b=$(basename -- "$f"); case "$b" in *.min.*) continue ;; esac; case "${b,,}" in *.appimage|*.flatpak|*.deb|*.rpm|*.tar.gz|*.tgz|*.tar.xz|*.tar.bz2|*.tar.zst|*.tar) k=install ;; *.mp4|*.mkv|*.mov|*.webm|*.avi|*.m4v|*.jpg|*.jpeg|*.png|*.webp|*.bmp) k=compress ;; *) continue ;; esac; s=$(stat -c%s "$f" 2>/dev/null || echo 0); printf "%s\\t%s\\t%s\\n" "$k" "$s" "$f"; done; done'

    function human(bytes) {
        const units = ["B", "KB", "MB", "GB", "TB"];
        let value = Number(bytes) || 0, i = 0;
        while (value >= 1024 && i < units.length - 1) { value /= 1024; i++; }
        return (i === 0 ? String(value) : value.toFixed(1)) + " " + units[i];
    }

    function scan() {
        if (job.running)
            return;
        root.jobMode = "scan";
        root.collected = [];
        job.environment = Spawn.env;
        job.command = ["bash", "-c", root.scanScript];
        job.running = true;
    }

    function run(id, discord) {
        const item = root.items.find(entry => entry.id === id);
        if (!item || job.running)
            return;
        root.jobMode = "run";
        root.pending = item;
        root.busy = true;
        root.note = I18n.tr("Starting…");
        const helper = item.kind === "install" ? "stash-install.sh" : "stash-compress.sh";
        const args = item.kind === "compress" && discord ? ["--discord", item.path] : [item.path];
        job.environment = Object.assign({}, Spawn.env, item.kind === "install" ? { RYOKU_STASH_KEEP: "1" } : {});
        job.command = ["bash", "-c", 'h=$(command -v "$1" || echo "$HOME/.local/bin/$1"); shift; exec bash "$h" "$@"', "_", helper].concat(args);
        job.running = true;
    }

    function line(text) {
        if (root.jobMode === "scan") {
            const parts = String(text).split("\t");
            if (parts.length < 3)
                return;
            const path = parts.slice(2).join("\t");
            const name = path.slice(path.lastIndexOf("/") + 1);
            const kind = parts[0];
            root.collected.push({
                id: path, path: path, title: name, kind: kind,
                size: Number(parts[1]) || 0,
                subtitle: (kind === "install" ? I18n.tr("Install") : I18n.tr("Compress")) + " · " + root.human(parts[1]),
                group: kind === "install" ? I18n.tr("Install an app") : I18n.tr("Compress media")
            });
        } else if (String(text).trim()) {
            root.note = String(text);
        }
    }

    function exited(code) {
        if (root.jobMode === "scan") {
            const seen = ({});
            const unique = [];
            for (const item of root.collected) {
                if (seen[item.id])
                    continue;
                seen[item.id] = true;
                unique.push(item);
            }
            unique.sort((a, b) => a.kind === b.kind ? a.title.localeCompare(b.title) : (a.kind === "install" ? -1 : 1));
            root.items = unique;
            root.revision++;
        } else {
            root.busy = false;
            root.revision++;
            const ok = code === 0;
            root.ran(ok ? (root.note || I18n.tr("Done")) : I18n.tr("Failed: %1").arg(root.note));
            root.scan();
        }
        root.jobMode = "";
    }

    Process {
        id: job
        environment: Spawn.env
        stdout: SplitParser { onRead: line => root.line(line) }
        stderr: SplitParser { onRead: line => root.line(line) }
        onExited: (exitCode, exitStatus) => root.exited(exitCode)
    }

    onCurrentChanged: if (root.current) root.scan()
    onSearchingChanged: if (root.searching) root.scan()
    Component.onCompleted: if (root.current) root.scan()
}
