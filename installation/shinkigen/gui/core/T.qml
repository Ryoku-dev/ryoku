pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Io

// the installer's words: tr("...") looks the English literal up in
// <repo>/ryoku/i18n/catalog/<lang>.json and falls back to it. English ships no catalogue of
// its own, so "en" reads nothing. Bindings that call tr() follow a language change
Singleton {
    id: root

    property string lang: "en"
    property var catalog: ({})
    // bumped on every load, so a binding that read a missing word re-reads it
    property int revision: 0

    // the catalogues in ryoku/i18n/catalog/, so a language id never sends the reader
    // through a chain of missing files (a rebound FileView re-fires no signal)
    readonly property var files: ["ar", "bn", "cs", "de", "el", "en", "es", "fa", "fi", "fr", "he",
        "hi", "hu", "id", "it", "ja", "ko", "ml", "mr", "nb", "nl", "pl", "pt", "pt_BR", "ro", "ru",
        "sv", "ta", "te", "th", "tr", "uk", "vi", "zh_CN", "zh_TW"]

    readonly property string file: root.fileFor(root.lang)
    readonly property bool rtl: ["ar", "fa", "he"].indexOf(root.file) >= 0

    function tr(s) {
        root.revision;
        const text = String(s);
        const found = root.catalog[text];
        return typeof found === "string" && found.length > 0 ? found : text;
    }

    function use(id) {
        const next = String(id || "en");
        if (next === root.lang)
            return;
        root.lang = next;
        Qt.callLater(root._read);
    }

    // "pt-BR", "pt_BR.UTF-8" and "pt_BR" all find pt_BR.json; "de_AT" finds de.json
    function fileFor(id) {
        const clean = String(id || "en").split(".")[0].replace("-", "_");
        if (root.files.indexOf(clean) >= 0)
            return clean;
        const base = clean.split("_")[0];
        return root.files.indexOf(base) >= 0 ? base : "en";
    }

    function _read() {
        // the language may have moved again since this read was queued: read the latest
        const file = root.file;
        if (file === "en") {
            root.catalog = {};
            root.revision++;
            return;
        }
        let table = {};
        // a FileView made for this one path: a FileView whose path is rebound keeps handing
        // back the file it loaded first, which left the old language's words in place
        const view = reader.createObject(root, {
            path: Look.repo + "/ryoku/i18n/catalog/" + file + ".json"
        });
        try {
            const text = view ? view.text() : "";
            table = text ? (JSON.parse(text) || {}) : {};
        } catch (e) {
            console.warn("shinkigen: catalogue", file, "unreadable:", e);
            table = {};
        }
        if (view)
            view.destroy();
        root.catalog = table;
        root.revision++;
    }

    Component.onCompleted: {
        const fromEnv = Quickshell.env("SHINKIGEN_LANG") || Quickshell.env("RYOKU_LANG");
        if (fromEnv)
            root.use(fromEnv);
    }

    Component {
        id: reader

        FileView {
            blockLoading: true
            printErrors: false
        }
    }
}
