//@ pragma Env QML_XHR_ALLOW_FILE_READ=1
//@ pragma AppId ryoku-card-classic
//@ pragma ShellId ryoku-card-classic
import Quickshell

// A separate config lets classic edits use the existing window and its
// own Quickshell IPC while Electron serves the studio bus target.
ShellRoot {
    LazyLoader {
        active: true
        source: "file://" + Quickshell.shellDir + "/StudioBody.qml"
    }
}
