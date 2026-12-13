import { createRequire } from "node:module";
const require = createRequire(import.meta.url);
const { codecOf, profileOf, cardFor, isHeadsetProfile, profilesOf, profileTarget } = require("./btcard.js");

let failed = 0;
function eq(actual, expected, message) {
    if (actual === expected) console.log("PASS " + message);
    else { failed++; console.log("FAIL " + message + "\n  expected " + expected + "\n  got      " + actual); }
}

// The bug these pin: the codec and profile live on the sink node, and the card
// scan read the wrong card (or none) when more than one was present.

eq(codecOf({ "api.bluez5.codec": "ldac" }), "LDAC", "a codec property is upper-cased");
eq(codecOf({}), "", "a node without a codec reads empty");
eq(codecOf(null), "", "a missing property map reads empty");

eq(profileOf({ "api.bluez5.profile": "a2dp-sink" }), "a2dp-sink", "a profile property is lower-cased");
eq(profileOf({}), "", "a node without a profile reads empty");

eq(cardFor("58:18:62:8B:43:B1"), "bluez_card.58_18_62_8B_43_B1", "a colon MAC maps to the card name");
eq(cardFor("58-18-62-8B-43-B1"), "bluez_card.58_18_62_8B_43_B1", "a dashed MAC maps to the card name");
eq(cardFor("WH-1000XM6"), "", "a non-MAC address reads empty");

eq(isHeadsetProfile("headset-head-unit-msbc"), true, "a headset profile is a headset");
eq(isHeadsetProfile("a2dp-sink"), false, "an a2dp profile is not a headset");

const cardText = [
    "Card #50",
    "\tName: alsa_card.pci-0000_00_1f.3",
    "\tProfiles:",
    "\t\toutput:stereo-fallback: Stereo (sinks: 1, sources: 0, priority: 100, available: yes)",
    "\tActive Profile: output:stereo-fallback",
    "Card #51",
    "\tName: bluez_card.58_18_62_8B_43_B1",
    "\tProfiles:",
    "\t\ta2dp-sink: High Fidelity Playback (sinks: 1, sources: 0, priority: 40, available: yes)",
    "\t\ta2dp-sink-aac: High Fidelity Playback, AAC (sinks: 1, sources: 0, priority: 30, available: yes)",
    "\t\theadset-head-unit: Headset (sinks: 1, sources: 1, priority: 20, available: yes)",
    "\t\theadset-head-unit-msbc: Headset, mSBC (sinks: 1, sources: 1, priority: 10, available: yes)",
    "\t\theadset-head-unit-cvsd: Headset, CVSD (sinks: 1, sources: 1, priority: 5, available: no)",
    "\t\ta2dp-sink-ldac: High Fidelity Playback, LDAC (sinks: 1, sources: 0, priority: 50, available: unknown)",
    "\tActive Profile: a2dp-sink",
    ""
].join("\n");

const bluez = profilesOf(cardText, "bluez_card.58_18_62_8B_43_B1");
eq(Object.keys(bluez).length, 6, "the card's profile map is read, not the sound card's");
eq(bluez["a2dp-sink"], "yes", "an available profile is marked available");
eq(bluez["headset-head-unit-cvsd"], "no", "an unavailable profile is marked unavailable");
eq(bluez["a2dp-sink-ldac"], "unknown", "an unknown availability is kept, not dropped");
eq(Object.keys(profilesOf(cardText, "missing_card")).length, 0, "an absent card reads empty");

eq(profileTarget(bluez, "a2dp"), "a2dp-sink", "a2dp prefers the plain profile over the AAC variant");
eq(profileTarget(bluez, "headset"), "headset-head-unit", "headset prefers the plain profile over mSBC");
eq(profileTarget({ "headset-head-unit-msbc": "yes" }, "headset"), "headset-head-unit-msbc",
    "headset falls back to mSBC when it is the only profile");
eq(profileTarget({ "a2dp-sink-aac": "yes" }, "a2dp"), "a2dp-sink-aac",
    "a2dp falls back to the first matching profile");
eq(profileTarget({ "a2dp-sink": "no" }, "a2dp"), "", "an unavailable profile is never chosen");
eq(profileTarget({ "a2dp-sink": "no", "a2dp-sink-aac": "unknown" }, "a2dp"), "a2dp-sink-aac",
    "an unknown profile is selectable when no profile is available");
eq(profileTarget({ "a2dp-sink": "unknown" }, "a2dp"), "a2dp-sink",
    "an unknown profile is selectable on its own");
eq(profileTarget({ "a2dp-sink": "unknown", "a2dp-sink-aac": "yes" }, "a2dp"), "a2dp-sink-aac",
    "an available profile outranks an unknown one");
eq(profileTarget({}, "a2dp"), "", "no matching profile reads empty");

if (failed > 0) { console.log("\n" + failed + " test(s) FAILED"); process.exit(1); }
console.log("\nAll tests PASSED");
