pragma Singleton
import Quickshell
import "fuzzysort.js" as FuzzySort

/**
 * Wrapper for FuzzySort to play nicely with Quickshell's imports
 */

Singleton {
    function go(...args) {
        return FuzzySort.go(...args)
    }

    function prepare(...args) {
        return FuzzySort.prepare(...args)
    }

    // Lower case and without accents, for a list that looks for a part of a name.
    function plain(text) {
        return FuzzySort.remove_accents(String(text ?? "").toLowerCase())
    }

    function cleanup() {
        FuzzySort.cleanup()
    }
}

