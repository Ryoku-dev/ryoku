//@ pragma Env QML_XHR_ALLOW_FILE_READ=1
//@ pragma AppId ryoku-card-studio-render
//@ pragma ShellId ryoku-card-studio-render
import Quickshell

// draws a design for `ryoku-hub studio render` and `studio pack`, with no studio window open.
// It is split as shell.qml is and for the same reasons; RenderBody.qml does the work
ShellRoot {
    LazyLoader {
        active: true
        source: "file://" + Quickshell.shellDir + "/RenderBody.qml"
    }
}
