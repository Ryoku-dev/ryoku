pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Io

// where the installer's pictures live, what their licences ask for and where the callouts
// lock on them, and which Ryoku this is. Every URL is an absolute file:// one: a relative URL
// out of the config root falls into Quickshell's qrc and loads nothing
Singleton {
    id: root

    // SHINKIGEN_REPO wins; otherwise the GUI sits at <repo>/installation/shinkigen/gui, the
    // same in the checkout and on the ISO, where the repo is baked at /usr/share/ryoku
    readonly property string repo: root._normalize(Quickshell.env("SHINKIGEN_REPO")
        || (Quickshell.shellDir + "/../../.."))
    readonly property string guiDir: root._normalize(Quickshell.shellDir)
    readonly property string artDir: root.repo + "/ryoku/shell/quickshell/welcome/art"

    // the release: VERSION and CODENAME at the repo root, SHINKIGEN_VERSION and
    // SHINKIGEN_CODENAME win. The ISO is always Shinkigen, 新紀元; this is the Ryoku it installs
    readonly property string version: root._first(Quickshell.env("SHINKIGEN_VERSION"), root._versionText, "0")
    readonly property string major: String(root.version).split(".")[0] || "0"
    readonly property string codename: root._first(Quickshell.env("SHINKIGEN_CODENAME"), root._codenameText, "")
    readonly property string product: "Ryoku " + root.major + (root.codename.length > 0 ? " " + root.codename : "")
    readonly property string isoName: "Shinkigen"
    readonly property string isoKanji: "新紀元"

    // lite: the cheap film, for slow graphics (llvmpipe in a virtual machine, the software
    // renderer). SHINKIGEN_LITE=1 (the session sets it in VMs and on its software retry), Qt's
    // software backend, or the frame reporting a software scene graph. Under lite nothing
    // moves on its own: no ambient life, no pointer swells or live lenses, the intro's cheap
    // path; motion the reader starts (a pan, a hover) stays
    readonly property bool lite: Quickshell.env("SHINKIGEN_LITE") === "1"
        || Quickshell.env("QT_QUICK_BACKEND") === "software"
        || root.softwareRenderer
    // written by the frame from GraphicsInfo (a singleton has no scene graph of its own)
    property bool softwareRenderer: false
    property string _versionText: ""
    property string _codenameText: ""

    // the art: the tour's cutouts (a mirror of ryoku/shell/quickshell/welcome/parts/art.js,
    // keep the two in step), the installer's own depth-mapped statues (gui/art, credits from
    // ryoku-site app/lib/colossus/asset.ts) and the Hyperion bust built in layers
    readonly property var figures: ({
        hannya: {
            path: root.artDir + "/hannya.webp",
            credit: "Hannya mask, Hayashi Kihei · Tokyo National Museum · public domain"
        },
        zeus: {
            path: root.artDir + "/zeus.webp",
            credit: "Zeus of Otricoli · photo Joseolgon · CC BY 4.0"
        },
        hercules: {
            path: root.artDir + "/hercules.webp",
            credit: "Farnese Hercules · photo Marie-Lan Nguyen · CC BY 2.5"
        },
        rikishi: {
            path: root.artDir + "/rikishi.webp",
            credit: "Kongō Rikishi, Kōfuku-ji · public domain"
        },
        general: {
            path: root.artDir + "/general.webp",
            credit: "Heavenly General · The Met · CC0"
        },
        "zeus-otricoli": {
            path: root.guiDir + "/art/zeus-otricoli/statue-1024.webp",
            depth: root.guiDir + "/art/zeus-otricoli/statue-depth.webp",
            credit: "Zeus of Otricoli, marble, Vatican · photo Joseolgon · CC BY 4.0"
        },
        anytos: {
            path: root.guiDir + "/art/anytos/statue-1024.webp",
            depth: root.guiDir + "/art/anytos/statue-depth.webp",
            credit: "Colossal head of the Titan Anytos, marble, Athens · photo George E. Koronaios · CC BY-SA 4.0"
        },
        caracalla: {
            path: root.guiDir + "/art/caracalla/statue-1024.webp",
            depth: root.guiDir + "/art/caracalla/statue-depth.webp",
            credit: "Caracalla Farnese, marble, Naples · photo Marie-Lan Nguyen · CC BY 2.5"
        },
        // Installing and Done: two hands (art/hands, drawn by parts/Reach); no tracks
        hands: {
            path: root.guiDir + "/art/hands/human.webp",
            credit: "Hands: generated for Ryoku"
        }
    })

    readonly property var figureIds: ["hannya", "anytos", "caracalla", "zeus", "hercules", "general",
        "rikishi", "zeus-otricoli"]

    // art/tracks.json: { "<figure id>": [{x, y, w, h, tag}] } in 0..1 of the image
    property var tracks: ({})
    // art/levels.json: { "<figure id>": {black, white, gamma} }, each photo's tone levels
    property var levelTable: ({})

    // the file:// URL of a figure, or "" for an unknown id
    function art(id) {
        const entry = root.figures[id];
        return entry ? "file://" + entry.path : "";
    }

    // the credit line a figure's licence asks for, data rather than a phrase to translate
    function credit(id) {
        const entry = root.figures[id];
        return entry ? entry.credit : "";
    }

    // where the callouts lock on a figure
    function blobs(id) {
        const list = root.tracks[id];
        return Array.isArray(list) ? list : [];
    }

    // a figure's tone levels for the Lens: (black, white, gamma), neutral when unknown
    function levels(id) {
        const l = root.levelTable[id];
        if (!l || typeof l !== "object")
            return Qt.vector3d(0, 1, 1);
        const n = (v, d) => typeof v === "number" && isFinite(v) ? v : d;
        return Qt.vector3d(n(l.black, 0), n(l.white, 1), n(l.gamma, 1));
    }

    function _normalize(p) {
        const absolute = String(p).startsWith("/");
        const out = [];
        for (const part of String(p).split("/")) {
            if (part === "" || part === ".")
                continue;
            if (part === "..") {
                if (out.length > 0)
                    out.pop();
                continue;
            }
            out.push(part);
        }
        return (absolute ? "/" : "") + out.join("/");
    }

    function _first(a, b, fallback) {
        const x = String(a || "").trim();
        if (x.length > 0)
            return x;
        const y = String(b || "").trim();
        return y.length > 0 ? y : fallback;
    }

    function _readJson(view, name) {
        try {
            const text = view.text();
            const parsed = text ? JSON.parse(text) : {};
            return parsed && typeof parsed === "object" ? parsed : {};
        } catch (e) {
            console.warn("shinkigen: art/" + name + " unreadable:", e);
            return {};
        }
    }

    Component.onCompleted: {
        root.tracks = root._readJson(tracksFile, "tracks.json");
        root.levelTable = root._readJson(levelsFile, "levels.json");
        root._versionText = String(versionFile.text() || "").split("\n")[0];
        root._codenameText = String(codenameFile.text() || "").split("\n")[0];
    }

    FileView {
        id: versionFile
        path: root.repo + "/VERSION"
        blockLoading: true
        printErrors: false
    }

    FileView {
        id: codenameFile
        path: root.repo + "/CODENAME"
        blockLoading: true
        printErrors: false
    }

    FileView {
        id: tracksFile
        path: root.guiDir + "/art/tracks.json"
        blockLoading: true
        printErrors: false
    }

    FileView {
        id: levelsFile
        path: root.guiDir + "/art/levels.json"
        blockLoading: true
        printErrors: false
    }
}
