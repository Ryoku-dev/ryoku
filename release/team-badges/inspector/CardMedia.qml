pragma Singleton
import QtQuick

// Inspector-only data seam: Ryoku asks `ryoku-hub media current` for the checked picture. Here
// the worker already re-encoded it, and it lies in the sandbox's own profile folder.
QtObject {
    readonly property string file: RenderData.hero.kind === "custom" ? "/tmp/config/ryoku/profile/" + RenderData.hero.source : ""
    readonly property string poster: file
    readonly property string digest: ""
    readonly property string error: ""
}
