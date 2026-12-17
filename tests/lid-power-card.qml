import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons
import shell.services as Shell

// Load the real Orpheus card with an isolated power helper and saved settings.
ShellRoot {
    id: probe
    property int phase: 0
    property int ticks: 0
    property bool passed: false
    property int readsBeforeRace: 0
    property int refusedAt: 0
    readonly property string repo: Quickshell.env("RYOKU_REPO")

    Component.onCompleted: Shell.Battery.present = true

    QtObject {
        id: scene
        property real cardMaxHeight: 700
    }

    Loader {
        id: card
        Component.onCompleted: card.setSource(probe.repo
            + "/ryoku/shell/quickshell/shell/subshells/orpheus/qml/cards/PowerCard.qml",
            { "scene": scene, "shown": true })
        onStatusChanged: if (status === Loader.Error) probe.fail("card did not load")
    }

    Process {
        id: changeOutsideCard
        command: ["ryoku-power", "lid", "set", "onlyWhenPluggedIn", "true"]
        onExited: code => {
            if (code !== 0)
                probe.fail("external change failed");
            else
                card.item.shown = true;
        }
    }

    // Settings is the only place that allows running on battery.
    Process {
        id: allowBattery
        command: ["ryoku-power", "lid", "set", "onlyWhenPluggedIn", "false"]
        onExited: code => {
            if (code !== 0)
                probe.fail("battery change failed");
            else
                card.item.shown = true;
        }
    }

    Process {
        id: raceChange
        command: ["ryoku-power", "lid", "set", "onlyWhenPluggedIn", "false"]
        onExited: code => {
            if (code !== 0)
                probe.fail("race change failed");
            else
                card.item.shown = true;
        }
    }

    function fail(reason) {
        console.log("FAIL: " + reason);
        Qt.quit();
    }

    function findLabel(item, needle) {
        if (!item)
            return null;
        if (item.text === needle)
            return item;
        for (const child of item.children || []) {
            const found = findLabel(child, needle);
            if (found)
                return found;
        }
        return null;
    }

    function findNamed(item, needle) {
        if (!item)
            return null;
        if (item.objectName === needle)
            return item;
        for (const child of item.children || []) {
            const found = findNamed(child, needle);
            if (found)
                return found;
        }
        return null;
    }

    function findMode(item) {
        if (!item)
            return null;
        if (item.model && Array.isArray(item.model)
                && item.model.some(entry => entry.value === "plugged"))
            return item;
        for (const child of item.children || []) {
            const found = findMode(child);
            if (found)
                return found;
        }
        return null;
    }

    Timer {
        interval: 100
        repeat: true
        running: true
        onTriggered: {
            probe.ticks++;
            if (probe.ticks > 150) {
                probe.fail("timed out in phase " + probe.phase);
                return;
            }
            if (!card.item || !card.item.lidLoaded)
                return;
            if (probe.phase < 3 && Shell.LidPolicy.refreshing)
                return;
            if (probe.phase === 0) {
                if (!card.item.keepRunningWithLidClosed || !card.item.onlyWhenPluggedIn) {
                    probe.fail("initial saved choice not read");
                    return;
                }
                if (probe.findLabel(card.item, "Lid closed")) {
                    probe.fail("redundant lid section header is still visible");
                    return;
                }
                const title = probe.findLabel(card.item, "Keep running with lid closed");
                const row = probe.findNamed(card.item, "lidRow");
                const lidSwitch = probe.findNamed(card.item, "lidSwitch");
                const healthValue = probe.findNamed(card.item, "batteryHealthValue");
                const healthLabel = probe.findLabel(card.item, "Battery health");
                const mode = probe.findMode(card.item);
                const settingsButton = probe.findLabel(card.item, "Power settings");
                if (probe.findLabel(card.item, "Lock and turn off the display")
                        || probe.findLabel(card.item, "Keep running when")) {
                    probe.fail("redundant lid explanation is still visible");
                    return;
                }
                if (!row || !lidSwitch || !healthValue || !healthLabel || !title
                        || title.truncated) {
                    probe.fail("lid or battery-health labels are missing or cropped");
                    return;
                }
                if (title.font.family !== healthLabel.font.family
                        || title.font.pixelSize !== healthLabel.font.pixelSize
                        || title.font.weight !== healthLabel.font.weight
                        || title.font.letterSpacing !== healthLabel.font.letterSpacing) {
                    probe.fail("lid label typography differs from Battery health");
                    return;
                }
                if (mode) {
                    probe.fail("the card offers running on battery in one tap");
                    return;
                }
                if (!settingsButton || row.width !== settingsButton.width) {
                    probe.fail("power card controls have mismatched widths");
                    return;
                }
                const left = title.mapToItem(card.item, 0, 0).x;
                const healthLeft = healthLabel.mapToItem(card.item, 0, 0).x;
                const right = lidSwitch.mapToItem(card.item, lidSwitch.width, 0).x;
                const healthRight = healthValue.mapToItem(card.item, healthValue.width, 0).x;
                if (Math.abs(left - healthLeft) > 0.5 || Math.abs(right - healthRight) > 0.5) {
                    probe.fail("lid label/switch are inset relative to battery health");
                    return;
                }
                card.item.setLid("onlyWhenPluggedIn", false);
                probe.refusedAt = probe.ticks;
                probe.phase = 1;
            } else if (probe.phase === 1) {
                if (!card.item.onlyWhenPluggedIn) {
                    probe.fail("the card wrote the battery allowance");
                    return;
                }
                if (probe.ticks - probe.refusedAt < 10)
                    return;
                card.item.shown = false;
                allowBattery.running = true;
                probe.phase = 5;
            } else if (probe.phase === 5) {
                if (!card.item.shown || card.item.onlyWhenPluggedIn)
                    return;
                const note = probe.findNamed(card.item, "lidBatteryNote");
                if (!note || !note.visible) {
                    probe.fail("the card does not say it also runs on battery");
                    return;
                }
                card.item.shown = false;
                changeOutsideCard.running = true;
                probe.phase = 2;
            } else if (probe.phase === 2) {
                if (!card.item.shown || !card.item.onlyWhenPluggedIn)
                    return;
                probe.readsBeforeRace = Bus.readCount;
                Bus.delayNextMs = 400;
                card.item.shown = false;
                card.item.shown = true;
                probe.phase = 3;
            } else if (probe.phase === 3) {
                if (!Bus.holding)
                    return;
                card.item.shown = false;
                raceChange.running = true;
                probe.phase = 4;
            } else if (probe.phase === 4) {
                if (!card.item.shown || Shell.LidPolicy.refreshing)
                    return;
                if (Bus.readCount < probe.readsBeforeRace + 2 || card.item.onlyWhenPluggedIn) {
                    probe.fail("reopening during an in-flight read dropped the later refresh");
                    return;
                }
                console.log("PASS: saved mode, no battery write from the card, external refresh and queued reopen read");
                probe.passed = true;
                Qt.quit();
            }
        }
    }
}
