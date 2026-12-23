import Lithic
import "Singletons"

// a face of the overview: Lithic's cut where the desktop wears it, else a rectangle with
// the overview's own radius
CutRect {
    design: Theme.cut ? "" : "native"
    cut: Theme.cut ? LithicTokens.cut.large : Theme.radius
}
