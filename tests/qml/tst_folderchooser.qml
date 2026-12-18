import QtQuick
import QtTest
import "../../ryoku/ui" as Ui

// Settings' folder chooser takes the folder it shows. Run from the repository root:
//   QT_QPA_PLATFORM=offscreen "$(qmake6 -query QT_HOST_BINS)/qmltestrunner" -import docs/lithic/library/qml -import tests/qml/stubs -input tests/qml/tst_folderchooser.qml
// tests/ has subfolders (perf-budget, qml, ui); tests/ui has none.
Item {
    id: root
    width: 900
    height: 800

    readonly property string testsDir: decodeURIComponent(String(Qt.resolvedUrl("..")).replace(/^file:\/\//, "").replace(/\/$/, ""))

    Ui.PathChooser {
        id: chooser
    }

    SignalSpy {
        id: accepts
        target: chooser
        signalName: "accepted"
    }

    SignalSpy {
        id: rejects
        target: chooser
        signalName: "rejected"
    }

    TestCase {
        name: "FolderChooser"
        when: windowShown

        function init() {
            chooser.chooseFiles = false;
            chooser.selectedFolder = "";
            chooser.selectedFile = "";
            accepts.clear();
            rejects.clear();
        }

        function cleanup() {
            if (chooser.showing)
                chooser.close();
            tryCompare(chooser, "showing", false);
        }

        function localOf(url) {
            return decodeURIComponent(String(url).replace(/^file:\/\//, ""));
        }

        function list() {
            return findChild(chooser.windowOverlay, "folderChooserList");
        }

        function findText(item, text) {
            if (!item)
                return null;
            if (item.text === text && item.visible)
                return item;
            for (let i = 0; i < item.children.length; ++i) {
                const found = findText(item.children[i], text);
                if (found)
                    return found;
            }
            return null;
        }

        function button(text) {
            const found = findText(chooser.windowOverlay, text);
            verify(found !== null, "the dialog shows " + text);
            return found;
        }

        // opens and waits until the folder has listed and the list holds the keys
        function openAt(path, hasFolders) {
            chooser.currentFolder = "file://" + path;
            chooser.open();
            tryCompare(chooser, "showing", true);
            const rows = list();
            verify(rows !== null, "the dialog lists folders");
            if (hasFolders)
                tryVerify(() => chooser.currentListing && rows.listView.count > 0 && rows.currentIndex === 0 && rows.listView.currentItem !== null, 3000, "the folder lists its contents");
            else
                tryVerify(() => findText(chooser.windowOverlay, "No folders inside") !== null, 3000, "an empty folder says so");
            tryVerify(() => rows.activeFocus, 3000, "the list has the keys");
            return rows;
        }

        function test_use_takes_a_folder_with_subfolders() {
            openAt(root.testsDir, true);
            const use = button("Use this folder");
            verify(use.enabled);
            mouseClick(use);
            compare(accepts.count, 1);
            compare(localOf(chooser.selectedFolder), root.testsDir, "not its first subfolder");
            tryCompare(chooser, "showing", false);
        }

        function test_use_takes_a_folder_without_subfolders() {
            openAt(root.testsDir + "/ui", false);
            const use = button("Use this folder");
            verify(use.enabled, "an empty folder can be chosen");
            mouseClick(use);
            compare(accepts.count, 1);
            compare(localOf(chooser.selectedFolder), root.testsDir + "/ui");
        }

        function test_file_mode_attaches_the_selected_file() {
            chooser.chooseFiles = true;
            const folder = root.testsDir + "/ui";
            const rows = openAt(folder, true);
            const name = rows.listView.currentItem.fileName;
            verify(!rows.listView.currentItem.fileIsDir);
            verify(button("Attach").enabled);
            keyClick(Qt.Key_Return);
            compare(accepts.count, 1);
            compare(localOf(chooser.selectedFile), folder + "/" + name);
            compare(String(chooser.selectedFolder), "");
            tryCompare(chooser, "showing", false);
        }

        function focusedName() {
            const item = chooser.windowOverlay.Window.activeFocusItem;
            return item ? String(item.Accessible.name) : "";
        }

        function test_keys_choose_the_shown_folder() {
            openAt(root.testsDir + "/ui", false);
            for (let i = 0; i < 6 && focusedName() !== "Use this folder"; ++i)
                keyClick(Qt.Key_Tab);
            compare(focusedName(), "Use this folder", "Tab reaches the action");
            keyClick(Qt.Key_Return);
            compare(accepts.count, 1);
            compare(localOf(chooser.selectedFolder), root.testsDir + "/ui");
        }

        function test_entering_a_subfolder_then_use_takes_it() {
            const rows = openAt(root.testsDir, true);
            keyClick(Qt.Key_End);
            const last = rows.listView.count - 1;
            compare(rows.currentIndex, last, "End selects the last folder");
            keyClick(Qt.Key_Home);
            compare(rows.currentIndex, 0, "Home selects the first folder");
            keyClick(Qt.Key_Down);
            compare(rows.currentIndex, 1, "Down moves the selection");
            keyClick(Qt.Key_Up);
            keyClick(Qt.Key_Down);
            const name = rows.listView.currentItem.fileName;
            keyClick(Qt.Key_Return);
            compare(chooser.shownPath, root.testsDir + "/" + name, "Return enters the folder");
            mouseClick(button("Use this folder"));
            compare(localOf(chooser.selectedFolder), root.testsDir + "/" + name);
        }

        function test_space_and_a_click_enter_a_folder() {
            const rows = openAt(root.testsDir, true);
            const name = rows.listView.currentItem.fileName;
            keyClick(Qt.Key_Space);
            compare(chooser.shownPath, root.testsDir + "/" + name, "Space enters the folder");
            chooser.close();
            tryCompare(chooser, "showing", false);
            const again = openAt(root.testsDir, true);
            tryVerify(() => !!again.listView.itemAtIndex(1));
            const second = again.listView.itemAtIndex(1);
            const secondName = second.fileName;
            mouseClick(second);
            compare(chooser.shownPath, root.testsDir + "/" + secondName, "a click enters the folder");
        }

        function test_up_then_use_takes_the_parent() {
            const rows = openAt(root.testsDir + "/ui", false);
            const up = findChild(chooser.windowOverlay, "folderChooserUp");
            compare(up.Accessible.name, "Up to tests");
            mouseClick(up);
            compare(chooser.shownPath, root.testsDir);
            tryVerify(() => rows.listView.currentItem !== null && rows.listView.currentItem.fileName === "ui", 3000, "the folder left stays selected");
            mouseClick(button("Use this folder"));
            compare(localOf(chooser.selectedFolder), root.testsDir);
        }

        function test_up_is_off_at_the_top() {
            openAt("/", true);
            verify(!findChild(chooser.windowOverlay, "folderChooserUp").enabled);
        }

        function test_a_missing_start_opens_at_the_folder_that_exists() {
            openAt(root.testsDir + "/ui/missing/deeper", false);
            compare(chooser.shownPath, root.testsDir + "/ui");
            mouseClick(button("Use this folder"));
            compare(localOf(chooser.selectedFolder), root.testsDir + "/ui");
        }

        function test_escape_and_cancel_leave_the_value() {
            chooser.selectedFolder = "file:///kept";
            openAt(root.testsDir, true);
            keyClick(Qt.Key_Escape);
            tryCompare(chooser, "showing", false);
            compare(rejects.count, 1);
            openAt(root.testsDir, true);
            mouseClick(button("Cancel"));
            tryCompare(chooser, "showing", false);
            compare(rejects.count, 2);
            compare(accepts.count, 0);
            compare(String(chooser.selectedFolder), "file:///kept");
        }

        function test_every_open_starts_at_the_current_folder() {
            openAt(root.testsDir, true);
            keyClick(Qt.Key_Return);
            verify(chooser.shownPath !== root.testsDir);
            keyClick(Qt.Key_Escape);
            tryCompare(chooser, "showing", false);
            openAt(root.testsDir, true);
            compare(chooser.shownPath, root.testsDir);
        }

        // a row under a resting pointer must not walk the list (#1148)
        function test_hover_alone_does_not_scroll() {
            const rows = openAt(root.testsDir.replace(/\/tests$/, "") + "/ryoku/shell/quickshell/shell/modules", true);
            const view = rows.listView;
            verify(view.contentHeight > view.height, "the folder overflows the list");
            const second = view.itemAtIndex(1);
            const at = second.mapToItem(rows, second.width / 2, second.height / 2);
            mouseMove(rows, at.x, at.y);
            wait(1500);
            const scrolled = view.contentY;
            mouseMove(root, 1, 1);
            compare(scrolled, 0, "hovering the second row scrolled the list");
        }
    }
}
