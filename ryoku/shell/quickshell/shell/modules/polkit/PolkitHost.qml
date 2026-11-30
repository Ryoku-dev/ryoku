import QtQuick
import "../components"

// The administrator password prompt: the selected polkit contribution, else
// Ryoku's card. The daemon stays the polkit agent; either one only draws the
// Polkit service's state and sends back Polkit.submit() or Polkit.cancel().
ComponentHost {
    kind: "polkit"
    props: ({})
    builtin: Component {
        PolkitPrompt {}
    }
}
