import QtQuick
import Quickshell
import shell.services
import "modules/polkit" as P

// Drives KeyringPrompt with the payloads the daemon pushes.
ShellRoot {
    id: root
    property int phase: 0
    property var fields: []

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
        console.log("KEYRING-PROMPT-PROBE-FAIL " + what);
        Qt.quit();
    }

    LazyLoader {
        id: card
        active: Keyring.active
        P.KeyringPrompt {}
    }

    Timer {
        interval: 400
        repeat: true
        running: true
        onTriggered: {
            root.phase++;
            if (root.phase === 1) {
                Keyring.apply(JSON.stringify({ id: 7, type: "password", title: "Unlock", message: "An app wants it", passwordNew: true }));
            } else if (root.phase === 2) {
                root.check(card.item && card.item.visible, "no card for an active prompt");
                root.fields = root.find(card.item.contentItem, []);
                root.check(root.fields.length === 2, "a new password needs two fields, got " + root.fields.length);
                root.fields[0].text = "one";
                root.fields[1].text = "two";
                card.item.trySubmit();
                root.check(card.item.mismatch && !Keyring.busy, "a mismatch was sent");
                root.fields[1].text = "one";
                card.item.trySubmit();
                root.check(!card.item.mismatch && Keyring.busy, "the answer was not sent");
            } else if (root.phase === 3) {
                Keyring.apply(JSON.stringify({ id: 8, type: "password", warning: "Wrong password" }));
            } else if (root.phase === 4) {
                root.fields = root.find(card.item.contentItem, []);
                root.check(root.fields.length === 1 && root.fields[0].text === "", "a retry kept the old answer");
                root.check(root.fields[0].errorText === "Wrong password", "a retry hides why");
                Keyring.dismiss();
            } else {
                root.check(!card.active && !Keyring.active, "cancel left the card up");
                console.log("KEYRING-PROMPT-PROBE-PASS");
                Qt.quit();
            }
        }
    }
}
