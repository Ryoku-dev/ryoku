import QtQuick
import Quickshell
import shell.services
import "modules/polkit" as P

// Drives Polkit and PolkitPrompt with the frames the daemon pushes. Two wrong
// answers carry the same error text, and the window must still take a third;
// a second request can follow the first so closely that no empty frame lands
// between them, and an info frame asks nothing new so it must not drop the wait.
ShellRoot {
    id: root
    property int phase: 0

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

    LazyLoader {
        id: card
        active: Polkit.active
        P.PolkitPrompt {}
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
            } else {
                root.check(!Polkit.busy, "a prompt under unchanged text is stuck");
                Polkit.apply({ active: false, message: "", info: "", error: "", prompt: "", echo: false, asked: 5 });
                root.check(!Polkit.active && !Polkit.busy, "the closed window left the wait on");
                console.log("POLKIT-PROMPT-PROBE-PASS");
                Qt.quit();
            }
        }
    }
}
