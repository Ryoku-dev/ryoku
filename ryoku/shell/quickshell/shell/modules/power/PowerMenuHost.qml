import QtQuick
import "../components"

// The power menu route (`ryoku-shell power`): the power menu chosen in Hub
// (kind `powerMenu`), else Ryoku's own PowerMenu. The shell makes one and
// calls toggle(mon); the built-in keeps its window behind a lazy loader, so a
// closed menu costs nothing.
ComponentHost {
    kind: "powerMenu"
    builtin: Component { PowerMenu {} }
}
