import QtQuick
import QtTest
import Lithic

// Who has the keys once a dialog or drawer has faded out: what opened it, unless someone took them.
Item {
    id: host
    width: 900
    height: 700

    // first lies in a box so a disabled first leaves the keys on the box, as around a real button
    FocusScope {
        id: box
        width: 200
        height: 60
        Plaque { id: first; text: "First" }
    }
    Plaque { id: second; y: 60; text: "Second" }
    Plaque { id: named; y: 120; text: "Named" }

    Dialog {
        id: dialog
        title: "Eject?"
        parent: host
        actions: [{ text: "Eject", kind: "gold" }]
    }

    Dialog {
        id: next
        title: "Really?"
        parent: host
        actions: [{ text: "Yes", kind: "gold" }]
    }

    Drawer {
        id: drawer
        opener: first
        parent: host
        Plaque { text: "Inside" }
    }

    TestCase {
        name: "KeysAfterClosing"
        when: windowShown

        function init() {
            Lithic.reduceMotion = false
            dialog.opener = null
            second.forceActiveFocus()
            first.forceActiveFocus(Qt.TabFocusReason)
        }

        function cleanup() {
            first.enabled = true
            dialog.opener = null
            drawer.opener = first
            for (const popup of [next, dialog, drawer]) {
                popup.close()
                tryCompare(popup, "visible", false)
            }
        }

        function open(popup) {
            popup.open()
            tryCompare(popup, "opened", true)
        }

        function shut(popup) {
            keyClick(Qt.Key_Escape)
            verify(popup.visible, "it still fades")
        }

        function test_theOpenerHasThemAgain() {
            open(dialog)
            verify(!first.activeFocus)
            shut(dialog)
            tryCompare(dialog, "visible", false)
            verify(first.activeFocus)
            verify(first.visualFocus, "still marked for the keys")
        }

        function test_aNamedOpenerHasThem() {
            dialog.opener = named
            open(dialog)
            shut(dialog)
            tryCompare(dialog, "visible", false)
            verify(named.activeFocus)
        }

        function test_whoTookThemMeanwhileKeepsThem_data() {
            return [{ tag: "dialog", popup: dialog, opener: null }, { tag: "dialog with a named opener", popup: dialog, opener: named }, { tag: "drawer", popup: drawer }]
        }
        function test_whoTookThemMeanwhileKeepsThem(data) {
            if (data.popup === dialog)
                dialog.opener = data.opener
            open(data.popup)
            shut(data.popup)
            second.forceActiveFocus(Qt.TabFocusReason)
            tryCompare(data.popup, "visible", false)
            verify(second.activeFocus, "the keys went to " + host.Window.activeFocusItem)
        }

        function test_aDisabledHolderGivesThemToTheNamed_data() {
            return [{ tag: "dialog", popup: dialog }, { tag: "drawer", popup: drawer }]
        }
        function test_aDisabledHolderGivesThemToTheNamed(data) {
            data.popup.opener = named
            open(data.popup)
            first.enabled = false
            shut(data.popup)
            tryCompare(data.popup, "visible", false)
            verify(named.activeFocus, "the box around the disabled holder kept them: " + host.Window.activeFocusItem)
        }

        function test_aSecondDialogKeepsThem() {
            open(dialog)
            shut(dialog)
            next.open()
            tryCompare(dialog, "visible", false)
            tryCompare(next, "opened", true)
            const inside = host.Window.activeFocusItem
            verify(inside !== first && inside !== null)
            keyClick(Qt.Key_Escape)
            tryCompare(next, "visible", false)
        }

        function test_aHiddenControlDoesNotKeepThem() {
            open(dialog)
            shut(dialog)
            second.forceActiveFocus()
            second.visible = false
            tryCompare(dialog, "visible", false)
            second.visible = true
            verify(first.activeFocus)
        }
    }
}
