//@ pragma Env QML_XHR_ALLOW_FILE_READ=1
//@ pragma Env RYOKU_STUDIO_CLASSIC=0
//@ pragma AppId ryoku-card-studio
import Quickshell

// Ryoku Card Studio's entry point; `qs -p <this directory>` loads it. Quickshell reads pragmas
// from the root file only, so they stay here; the body loads by file URL, so its imports
// outside this directory (../Singletons, ../components/about) resolve, and Qt's disk cache,
// which skips qs: URLs, keeps it
ShellRoot {
    LazyLoader {
        active: true
        source: "file://" + Quickshell.shellDir + "/StudioBody.qml"
    }
}
