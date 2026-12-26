import QtQuick
import QtTest
import shell.services

TestCase {
    name: "OsdLogin"
    Component { id: sourceComponent; OsdSource {} }

    function frame(volume, muted) {
        return { volume: volume, muted: muted, mic_volume: 0.5, mic_muted: true, sink: "s", source: "m" };
    }

    function init() {
        OsdFeed.audioKnown = false;
        OsdFeed.volume = 0;
        OsdFeed.muted = false;
        OsdFeed.micMuted = false;
    }

    function test_lateFirstReading_data() {
        return [{ tag: "volume", kind: "volume" }, { tag: "mic", kind: "mic" }];
    }

    function test_lateFirstReading(data) {
        const osd = createTemporaryObject(sourceComponent, null, { kind: data.kind });
        tryCompare(osd, "armed", true);
        OsdFeed.applyAudio(frame(-1, false));
        OsdFeed.applyAudio(frame(0.44, true));
        verify(!osd.flashing, "the first reading is no change");
        const next = frame(0.44, false);
        next.mic_muted = false;
        OsdFeed.applyAudio(next);
        verify(osd.flashing, "a change after it shows");
    }
}
