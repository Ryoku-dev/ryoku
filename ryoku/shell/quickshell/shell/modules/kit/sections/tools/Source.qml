pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons

// Tools' data: installable and compressible files in the Stash and Downloads,
// preview art for the selected file, and the runs of the same stash helpers the
// file-manager menu uses. A run streams its output back as a live progress card.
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
    property var progress: []
    property bool lastOk: true
    property string previewPath: ""
    property bool previewBusy: false
    property string previewForId: ""
    property string jobMode: ""
    property var collected: []
    property var pending: null

    readonly property int installCount: root.items.filter(item => item.kind === "install").length
    readonly property int compressCount: root.items.filter(item => item.kind === "compress").length
    readonly property var figure: ({ text: root.items.length ? I18n.tr("%1 ready").arg(root.items.length) : "", value: -1, tone: "" })
    readonly property var lit: root.busy ? ({ text: root.note, tone: root.lastOk ? "" : "bad" }) : null
    signal ran(string text)
    signal picked(string id, string kind)
    function seen() { root.note = ""; }

    function searchAll(query) {
        const q = String(query || "").toLowerCase();
        return root.items.filter(item => !q || item.title.toLowerCase().includes(q) || item.subtitle.toLowerCase().includes(q)).map(item => ({
            id: item.id, glyph: item.kind === "install" ? "install_desktop" : "compress",
            title: item.title, subtitle: item.subtitle, trail: item.path, trailMono: true,
            open: { page: item.kind, query: "", args: { tool: item.id } }
        }));
    }

    readonly property string scanScript: 'stash="${STASH_DIR:-${XDG_DOWNLOAD_DIR:-$HOME/Downloads}/Stash}"; for d in "$stash" "$HOME/Downloads"; do [ -d "$d" ] || continue; for f in "$d"/*; do [ -f "$f" ] || continue; b=$(basename -- "$f"); case "$b" in *.min.*) continue ;; esac; case "${b,,}" in *.appimage|*.flatpak|*.deb|*.rpm|*.tar.gz|*.tgz|*.tar.xz|*.tar.bz2|*.tar.zst|*.tar) k=install ;; *.mp4|*.mkv|*.mov|*.webm|*.avi|*.m4v|*.jpg|*.jpeg|*.png|*.webp|*.bmp) k=compress ;; *) continue ;; esac; s=$(stat -c%s "$f" 2>/dev/null || echo 0); printf "%s\\t%s\\t%s\\n" "$k" "$s" "$f"; done; done'

    function human(bytes) {
        const units = ["B", "KB", "MB", "GB", "TB"];
        let value = Number(bytes) || 0, i = 0;
        while (value >= 1024 && i < units.length - 1) { value /= 1024; i++; }
        return (i === 0 ? String(value) : value.toFixed(1)) + " " + units[i];
    }

    function isVideo(path) { return /\.(mp4|mkv|mov|webm|avi|m4v)$/i.test(path); }
    function isImage(path) { return /\.(jpg|jpeg|png|webp|bmp)$/i.test(path); }

    // browse opens a manual file picker so any file can be chosen, not only the
    // ones auto-detected in Downloads and the Stash.
    function browse(mode) {
        if (browseJob.running)
            return;
        const compress = mode === "compress";
        const filter = compress
            ? "Media | *.mp4 *.mkv *.mov *.webm *.avi *.m4v *.jpg *.jpeg *.png *.webp *.bmp"
            : "Installers | *.appimage *.AppImage *.flatpak *.deb *.rpm *.tar.gz *.tgz *.tar.xz *.tar.bz2 *.tar.zst *.tar";
        browseJob.environment = Spawn.env;
        browseJob.command = ["zenity", "--file-selection", "--title", compress ? I18n.tr("Choose media to compress") : I18n.tr("Choose an app to install"), "--file-filter", filter];
        browseJob.running = true;
    }

    function addPicked(path) {
        const trimmed = String(path).trim();
        if (!trimmed)
            return;
        const lower = trimmed.toLowerCase();
        let kind = "";
        if (/\.(appimage|flatpak|deb|rpm|tar\.gz|tgz|tar\.xz|tar\.bz2|tar\.zst|tar)$/.test(lower))
            kind = "install";
        else if (/\.(mp4|mkv|mov|webm|avi|m4v|jpg|jpeg|png|webp|bmp)$/.test(lower))
            kind = "compress";
        if (!kind)
            return;
        const name = trimmed.slice(trimmed.lastIndexOf("/") + 1);
        const size = 0;
        const item = { id: trimmed, path: trimmed, title: name, kind: kind, size: size,
            subtitle: (kind === "install" ? I18n.tr("Install") : I18n.tr("Compress")) + " · " + I18n.tr("chosen"),
            group: kind === "install" ? I18n.tr("Install an app") : I18n.tr("Compress media") };
        const next = root.items.filter(entry => entry.id !== trimmed).concat([item]);
        root.items = next;
        root.revision++;
        root.picked(trimmed, kind);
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

    // previewFor lazily makes art for the selected file: an image is shown as-is,
    // a video gets a grabbed frame, an installer a extracted icon when it has one.
    function previewFor(item) {
        if (!item) { root.previewPath = ""; root.previewForId = ""; return; }
        if (root.previewForId === item.id)
            return;
        root.previewForId = item.id;
        root.previewPath = "";
        if (item.kind === "compress" && root.isImage(item.path)) {
            root.previewPath = item.path;
            return;
        }
        if (previewJob.running)
            return;
        root.previewBusy = true;
        const out = "/tmp/ryoku-tools-preview-" + Qt.md5(item.id) + ".png";
        previewJob.environment = Spawn.env;
        if (item.kind === "compress" && root.isVideo(item.path)) {
            previewJob.command = ["bash", "-c", 'ffmpeg -nostdin -hide_banner -loglevel error -y -i "$1" -vf "thumbnail,scale=480:-2" -frames:v 1 "$2" 2>/dev/null && [ -s "$2" ] && echo "$2"', "_", item.path, out];
        } else if (/\.appimage$/i.test(item.path)) {
            previewJob.command = ["bash", "-c", 't=$(mktemp -d); (cd "$t" && "$1" --appimage-extract >/dev/null 2>&1); ic=$(find "$t/squashfs-root" -maxdepth 2 \( -name "*.png" -o -name "*.svg" \) 2>/dev/null | head -n1); [ -z "$ic" ] && [ -f "$t/squashfs-root/.DirIcon" ] && ic="$t/squashfs-root/.DirIcon"; if [ -n "$ic" ]; then cp -f "$ic" "$2" 2>/dev/null && echo "$2"; fi; rm -rf "$t"', "_", item.path, out];
        } else {
            root.previewBusy = false;
            return;
        }
        previewJob.running = true;
    }

    function run(id, discord) {
        const item = root.items.find(entry => entry.id === id);
        if (!item || job.running)
            return;
        root.jobMode = "run";
        root.pending = item;
        root.busy = true;
        root.lastOk = true;
        root.progress = [];
        root.note = item.kind === "install" ? I18n.tr("Installing %1…").arg(item.title) : (discord ? I18n.tr("Compressing %1 for Discord…").arg(item.title) : I18n.tr("Compressing %1…").arg(item.title));
        const helper = item.kind === "install" ? "stash-install.sh" : "stash-compress.sh";
        const args = item.kind === "compress" && discord ? ["--discord", item.path] : [item.path];
        job.environment = Object.assign({}, Spawn.env, item.kind === "install" ? { RYOKU_STASH_KEEP: "1" } : {});
        job.command = ["bash", "-c", 'h=$(command -v "$1" || echo "$HOME/.local/bin/$1"); shift; exec bash "$h" "$@"', "_", helper].concat(args);
        job.running = true;
    }

    function line(text) {
        const trimmed = String(text).trim();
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
        } else if (trimmed) {
            root.note = trimmed;
            const next = root.progress.concat([trimmed]);
            root.progress = next.slice(-8);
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
            root.lastOk = code === 0;
            root.revision++;
            root.ran(code === 0 ? (root.note || I18n.tr("Done")) : I18n.tr("Failed: %1").arg(root.note));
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

    Process {
        id: previewJob
        environment: Spawn.env
        stdout: SplitParser {
            onRead: line => {
                const path = String(line).trim();
                if (path)
                    root.previewPath = path;
            }
        }
        onExited: (exitCode, exitStatus) => { root.previewBusy = false; }
    }

    Process {
        id: browseJob
        environment: Spawn.env
        stdout: SplitParser { onRead: line => root.addPicked(line) }
    }

    onCurrentChanged: if (root.current) root.scan()
    onSearchingChanged: if (root.searching) root.scan()
    Component.onCompleted: if (root.current) root.scan()
}
