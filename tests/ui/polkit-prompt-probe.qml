import QtQuick
import Quickshell
import shell.services
import "modules/confirm"
import "modules/polkit" as P

// Drives Polkit and PolkitPrompt with the frames the daemon pushes. Two wrong
// answers carry the same error text, and the window must still take a third;
// a second request can follow the first so closely that no empty frame lands
// between them, and an info frame asks nothing new so it must not drop the wait.
ShellRoot {
    id: root
    property int phase: 0
    property var events: null

    // What PAM says while the account is locked, one frame of it.
    readonly property string lock: "The account is locked due to 3 failed logins.\n(10 minutes left to unlock)"

    // The polkit kind's row, the way the store index ships it: selecting an item
    // other than Ryoku's own in shell.json is what puts another window on screen.
    readonly property var otherIndex: ({
        kinds: [{ id: "polkit", family: "store", builtin: "ryoku", owns: "polkit",
                  select: { file: "shell", key: "polkit.item" } }],
        items: [{ id: "other", prepared: true, provides: { polkit: [
            { id: "other-polkit", name: "Other", entry: "qml/Scene.qml" }] } }]
    })
    function otherWindow(on) {
        Shells.index = on ? root.otherIndex : Shells.builtInIndex;
        Config.frame = on ? { polkit: { item: "other-polkit" } } : {};
    }

    function find(item, out) {
        if (!item)
            return out;
        if (item.secret === true && item.visible)
            out.push(item);
        for (const child of item.children || [])
            root.find(child, out);
        return out;
    }
    function check(ok, what) {
        if (ok)
            return;
        console.log("POLKIT-PROMPT-PROBE-FAIL " + what);
        Qt.quit();
    }
    function findAll(item, out) {
        if (!item)
            return out;
        if (item.visible && typeof item.text === "string")
            out.push(item);
        for (const child of item.children || [])
            root.findAll(child, out);
        return out;
    }

    LazyLoader {
        id: card
        active: Polkit.active
        P.PolkitPrompt {}
    }

    RyokuConfirmationDialog {
        id: backupPrompt
        modelData: Quickshell.screens[0]
        action: root.phase >= 14 ? "update-prompt" : ""
        items: Array.from({ length: 30 }, (_, i) => "folder/file-" + i)
    }

    function findList(item) {
        if (String(item).startsWith("QQuickListView"))
            return item;
        for (const child of item.children || []) {
            const list = findList(child);
            if (list)
                return list;
        }
        return null;
    }

    Timer {
        interval: 400
        repeat: true
        running: true
        onTriggered: {
            root.phase++;
            if (root.phase === 1) {
                Polkit.apply({ active: true, message: "Install", info: "", error: "", prompt: "Password: ", echo: false, asked: 1 });
            } else if (root.phase === 2) {
                root.check(card.item && card.item.visible, "no window for an active prompt");
                const f = root.find(card.item.contentItem, []);
                root.check(f.length === 1, "one password field expected, got " + f.length);
                root.check(f[0].enabled && !Polkit.busy, "the field is dead before any answer");
                f[0].text = "one";
                card.item.trySubmit();
                root.check(Polkit.busy, "the first answer was not sent");
                Polkit.apply({ active: true, message: "Install", info: "", error: "Authentication failed. Try again.", prompt: "Password: ", echo: false, asked: 2 });
            } else if (root.phase === 3) {
                root.check(!Polkit.busy, "the first retry is stuck");
                const f = root.find(card.item.contentItem, []);
                root.check(f.length === 1 && f[0].text === "", "a retry kept the old answer");
                f[0].text = "two";
                card.item.trySubmit();
                root.check(Polkit.busy, "the second answer was not sent");
                // The second wrong password: the daemon says the very same thing.
                Polkit.apply({ active: true, message: "Install", info: "", error: "Authentication failed. Try again.", prompt: "Password: ", echo: false, asked: 3 });
            } else if (root.phase === 4) {
                root.check(!Polkit.busy, "the field stays dead after two wrong passwords");
                const f = root.find(card.item.contentItem, []);
                f[0].text = "three";
                card.item.trySubmit();
                root.check(Polkit.busy, "the third answer was not sent");
            } else if (root.phase === 5) {
                // A new request opens after the last frame carried no error at
                // all, which is what the coalescing below leans on.
                Polkit.apply({ active: true, message: "Mount", info: "", error: "", prompt: "Password: ", echo: false, asked: 4 });
                root.check(!Polkit.busy, "a second request could not open");
                const f = root.find(card.item.contentItem, []);
                f[0].text = "four";
                card.item.trySubmit();
                root.check(Polkit.busy, "the fourth answer was not sent");
            } else if (root.phase === 6) {
                // pam_fprintd narrating, or PAM_INFO: nothing was asked, so
                // the wait must stand.
                Polkit.apply({ active: true, message: "Mount", info: "Touch the reader", error: "", prompt: "Password: ", echo: false, fingerprint: "scanning", asked: 4 });
                root.check(Polkit.busy, "an info frame dropped a wait that was never answered");
                // The helper went away and the window asks again, still with no
                // error text: the empty frames between never reached us.
                Polkit.apply({ active: true, message: "Mount", info: "Touch the reader", error: "", prompt: "Password: ", echo: false, asked: 5 });
            } else if (root.phase === 7) {
                // The last refusal: the field and Authenticate go, PAM's own
                // lines stay, and one plain line and one button close it. The
                // answer it refuses left the wait on, and that ends here.
                Polkit.submit("nope");
                Polkit.apply({ active: true, message: "Install", info: "The account is locked due to 3 failed logins.\n(10 minutes left to unlock)", error: "", prompt: "", echo: false, refused: true, asked: 5 });
                root.check(Polkit.refused, "the refused frame did not reach the window");
                root.check(!Polkit.busy, "the refused frame still waits for a verdict");
                root.check(root.find(card.item.contentItem, []).length === 0, "a refused frame still shows the field");
                const ts = root.findAll(card.item.contentItem, []);
                const sys = ts.filter(i => i.text.includes("locked due to 3 failed logins."));
                root.check(sys.length === 1 && sys[0].text.indexOf("(10 minutes left to unlock)") > sys[0].text.indexOf("locked due to"), "the system lines are missing or out of order");
                root.check(ts.some(i => i.text === "The password was not accepted."), "our own line is missing");
                const cls = ts.filter(i => i.kind !== undefined);
                root.check(cls.length === 1 && cls[0].text === "Close", "not exactly one button, Close");
                root.check(!ts.some(i => (i.text === "Authenticate" || i.text === "Cancel") && i.visible), "a refused frame still offers an answer");
                card.item.trySubmit();
                Polkit.submit("late");
                root.check(!Polkit.busy, "an answer reached a refused frame");
                Polkit.busy = true;
                root.events = Qt.createQmlObject("import QtTest; TestEvent {}", sys[0]);
                root.events.keyClick(Qt.Key_Return, Qt.NoModifier, 0);
                root.check(!Polkit.busy, "Enter did not close the refused frame");
            } else if (root.phase === 8) {
                Polkit.apply({ active: true, message: "Install", info: "The account is locked due to 3 failed logins.\n(10 minutes left to unlock)", error: "", prompt: "", echo: false, refused: true, asked: 5 });
                Polkit.busy = true;
                root.events.keyClick(Qt.Key_Escape, Qt.NoModifier, 0);
                root.check(!Polkit.busy, "Escape did not close the refused frame");
            } else if (root.phase === 9) {
                // PAM may say nothing: the frame stands with only our line.
                Polkit.apply({ active: true, message: "Install", info: "", error: "", prompt: "", echo: false, refused: true, asked: 5 });
                const ts = root.findAll(card.item.contentItem, []);
                root.check(ts.some(i => i.text === "The password was not accepted."), "the silent refusal lost our line");
                root.check(!ts.some(i => i.text.includes("locked")), "a silent refusal invented a system line");
                const c2 = ts.filter(i => i.kind !== undefined);
                root.check(c2.length === 1 && c2[0].text === "Close", "the silent refusal lost its button");
                Polkit.apply({ active: false, message: "", info: "", error: "", prompt: "", echo: false, refused: false, asked: 5 });
                root.check(!Polkit.refused, "the closed window left the refusal on");
            } else if (root.phase === 10) {
                // Ryoku's own card draws the request and PAM's note apart, so both
                // stand exactly as the daemon sent them.
                root.check(Polkit.foreign === false, "our own window is not the default");
                Polkit.apply({ active: true, message: "Install", info: root.lock, error: "", prompt: "Password: ", echo: false, asked: 6 });
                root.check(Polkit.message === "Install", "our own window folded the note into the request");
                root.check(Polkit.info === root.lock, "our own window lost the note");
                root.otherWindow(true);
                root.check(Polkit.foreign === true, "a selected polkit item is not another window");
            } else if (root.phase === 11) {
                Polkit.apply({ active: true, message: "Install", info: root.lock, error: "", prompt: "Password: ", echo: false, asked: 7 });
                root.check(Polkit.message === root.lock + "\nInstall", "another window did not get the system lines first");
                root.check(Polkit.info === "", "another window shows the note twice");
            } else if (root.phase === 12) {
                // The next attempt says nothing: no line may be left over.
                Polkit.apply({ active: true, message: "Mount", info: "", error: "Authentication failed. Try again.", prompt: "Password: ", echo: false, asked: 8 });
                root.check(Polkit.message === "Mount", "another window kept a stale system line");
                root.check(Polkit.info === "", "another window still carries the note");
            } else if (root.phase === 13) {
                // The note can arrive a frame after the request, and go away again.
                Polkit.apply({ active: true, message: "Mount", info: "", error: "", prompt: "Password: ", echo: false, asked: 9 });
                Polkit.apply({ active: true, message: "Mount", info: root.lock, error: "", prompt: "Password: ", echo: false, asked: 9 });
                root.check(Polkit.message === root.lock + "\nMount", "a note in a later frame was not put first");
                Polkit.apply({ active: true, message: "Mount", info: "", error: "", prompt: "Password: ", echo: false, asked: 9 });
                root.check(Polkit.message === "Mount", "a note that went away stayed in the message");
                // And back to our own window, where the note belongs in info.
                root.otherWindow(false);
                Polkit.apply({ active: true, message: "Eject", info: root.lock, error: "", prompt: "Password: ", echo: false, asked: 10 });
                root.check(Polkit.foreign === false, "the card stayed another window");
                root.check(Polkit.message === "Eject" && Polkit.info === root.lock, "our own window lost a line after the switch");
            } else if (root.phase === 14) {
                root.check(!Polkit.busy, "a prompt under unchanged text is stuck");
                Polkit.apply({ active: false, message: "", info: "", error: "", prompt: "", echo: false, asked: 5 });
                root.check(!Polkit.active && !Polkit.busy, "the closed window left the wait on");
            } else {
                const list = root.findList(backupPrompt.contentItem);
                root.check(list && list.contentHeight > list.height, "the update file list must overflow");
                if (!list)
                    return;
                const events = Qt.createQmlObject("import QtTest; TestEvent {}", list);
                const start = list.contentY;
                events.keyClick(Qt.Key_PageDown, Qt.NoModifier, 0);
                root.check(list.contentY > start, "Page Down did not scroll the update file list");
                events.keyClick(Qt.Key_End, Qt.NoModifier, 0);
                root.check(list.atYEnd, "End did not reach the last file");
                events.keyClick(Qt.Key_Home, Qt.NoModifier, 0);
                root.check(list.atYBeginning, "Home did not return to the first file");
                root.check(backupPrompt.focusedChoice === "cancel", "scrolling changed the default answer");
                events.keyClick(Qt.Key_Tab, Qt.NoModifier, 0);
                root.check(backupPrompt.focusedChoice === "confirm", "Tab did not switch to the other answer");
                console.log("POLKIT-PROMPT-PROBE-PASS");
                Qt.quit();
            }
        }
    }
}
