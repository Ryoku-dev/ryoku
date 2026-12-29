import QtQuick
import QtTest
import "../../ryoku/shell/quickshell/reload-cover" as Reload
import "../../ryoku/shell/quickshell/reload-cover/ReloadAudio.js" as Audio

TestCase {
    name: "ReloadAudio"

    Component {
        id: video
        Reload.ReloadVideo {
            descriptor: ({ kind: "video", audioEnabled: true })
        }
    }

    function output(item) {
        const audio = findChild(item, "reloadAudio")
        verify(!!audio)
        return audio
    }

    function test_previewAndOptIn() {
        const item = createTemporaryObject(video, this)
        const audio = output(item)
        verify(audio.muted)
        item.audioOwner = true
        verify(!audio.muted)
        for (const descriptor of [undefined, {}, { kind: "video" },
                { kind: "image", audioEnabled: true }, { kind: "video", audioEnabled: "true" },
                { kind: "video", audioEnabled: 1 }, { kind: "video", audioEnabled: false },
                { kind: "video", audioEnabled: true, enabled: false }]) {
            item.descriptor = descriptor
            verify(audio.muted)
        }
        item.descriptor = { kind: "video", audioEnabled: true }
        verify(!audio.muted)
        item.active = false
        verify(audio.muted)
    }

    function test_volumeChanges() {
        const item = createTemporaryObject(video, this, { audioOwner: true })
        const audio = output(item)
        fuzzyCompare(audio.volume, 0.7, 0.0001)
        for (const [value, expected] of [[0, 0], [30, 0.3], [100, 1], [-1, 0], [101, 1],
                [null, 0.7], ["30", 0.7], [false, 0.7], [NaN, 0.7], [Infinity, 0.7]]) {
            item.descriptor = { kind: "video", audioEnabled: true, audioVolume: value }
            fuzzyCompare(audio.volume, expected, 0.0001)
            compare(audio.muted, expected === 0)
        }
    }

    function test_screensAndDismissal() {
        const first = createTemporaryObject(video, this)
        const second = createTemporaryObject(video, this)
        for (const [screens, phase, owner] of [[[], "hold", null], [[first], "closing", first],
                [[first, second], "hold", first], [[second], "hold", second],
                [[second], "opening", null], [[second], "failed", null]]) {
            for (const item of [first, second]) {
                item.audioOwner = Audio.ownsAudio(item, screens, phase)
                compare(output(item).muted, item !== owner)
            }
        }
    }
}
