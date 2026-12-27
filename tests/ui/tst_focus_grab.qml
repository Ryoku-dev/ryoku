import QtQuick
import QtTest
import Ryoku.Ui.Singletons

// A panel holds the grab while it is up. The compositor can hand the keyboard to
// the window behind and leave the grab up; the panel must then close.
Item {
    FocusGrab { id: grab }
    SignalSpy { id: cleared; target: grab; signalName: "cleared" }

    TestCase {
        name: "FocusGrab"

        function init() {
            Wm.caps = { focusGrab: true };
            App.active = true;
            grab.active = true;
            cleared.clear();
        }

        function test_closes_when_the_keyboard_goes_elsewhere() {
            App.active = false;
            wait(20);
            compare(cleared.count, 1);
        }
        // From one window of the shell to the next there is a moment with none.
        function test_stays_when_another_window_of_the_shell_takes_it() {
            App.active = false;
            App.active = true;
            wait(20);
            compare(cleared.count, 0);
        }
        function test_a_closed_panel_says_nothing() {
            grab.active = false;
            App.active = false;
            wait(20);
            compare(cleared.count, 0);
        }
        function test_without_grabs_nothing_changes() {
            Wm.caps = { focusGrab: false };
            App.active = false;
            wait(20);
            compare(cleared.count, 0);
        }
    }
}
