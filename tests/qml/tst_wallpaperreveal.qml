import QtQuick
import QtTest
import "../../ryoku/shell/quickshell/shell/modules/wallpaper" as Wallpaper

Item {
    id: root
    width: 288
    height: 162

    Rectangle { id: first; anchors.fill: parent; color: "red" }
    Rectangle { id: second; anchors.fill: parent; color: "blue" }
    ShaderEffectSource { id: a; sourceItem: first; live: false; hideSource: true }
    ShaderEffectSource { id: b; sourceItem: second; live: false; hideSource: true }

    Wallpaper.WallpaperReveal {
        id: reveal
        anchors.fill: parent
        oldTex: a
        newTex: b
    }

    Wallpaper.WallpaperReveal {
        id: budget
        visible: false
        oldTex: a
        newTex: b
    }

    TestCase {
        name: "WallpaperReveal"
        when: windowShown

        function init() {
            if (root.GraphicsInfo.api === GraphicsInfo.Software)
                skip("Requires a Qt Quick shader backend")
            failOnWarning(/(failed to find shader|shader preparation failed|Binding loop|not installed|is not a type)/i)
        }

        function test_switchDuringSand() {
            reveal.spec = { shader: "sand-mobius", sand: { style: 13, quality: "auto" } }
            reveal.progress = 0.45
            waitForRendering(reveal)
            verify(reveal.fragmentShader.toString().endsWith("/skwd/sand-base.frag.qsb"))
            reveal.spec = { kind: "wave", angle: 30 }
            waitForRendering(reveal)
            compare(reveal.kind, 2)
            verify(reveal.fragmentShader.toString().endsWith("/reveal.frag.qsb"))
            verify(!reveal.failed)
            reveal.spec = { shader: "slat-turn" }
            waitForRendering(reveal)
            verify(reveal.fragmentShader.toString().endsWith("/skwd/slat-turn.frag.qsb"))
            verify(!reveal.failed)
            reveal.progress = 1
            reveal.spec = null
        }

        function test_grainBudgets() {
            const sizes = [[3840, 2160], [2160, 3840], [7680, 2160]]
            const limits = { low: 24000, auto: 64000, full: 150000 }
            for (const [w, h] of sizes) {
                budget.width = w
                budget.height = h
                let last = 0
                for (const quality of ["low", "auto", "full"]) {
                    budget.spec = { sand: { style: 11, quality } }
                    const count = budget.grid.x * budget.grid.y
                    verify(count > last && count <= limits[quality])
                    verify(budget.grid.x <= 1024 && budget.grid.y <= 1024)
                    last = count
                }
            }
            budget.spec = null
        }

        function test_frames_data() {
            const rows = []
            for (const shader of ["photo-cutout", "slat-turn", "crop-relay", "sunlit-arcade", "paper-heart"])
                rows.push({ tag: shader, spec: { shader } })
            for (const style of [0, 4, 7, 8, 10, 11, 12, 13, 14])
                rows.push({ tag: "sand-" + style, spec: { shader: "sand", sand: { style, quality: "low" } } })
            return rows
        }

        function test_frames(data) {
            reveal.spec = data.spec
            reveal.progress = 0
            tryCompare(reveal, "status", ShaderEffect.Compiled)
            const start = grabImage(reveal)
            compare(start.red(25, 25), 255)
            compare(start.blue(25, 25), 0)
            reveal.progress = 0.5
            waitForRendering(reveal)
            const middle = grabImage(reveal)
            verify(!reveal.failed)
            verify(!middle.equals(start))
            if (data.spec.sand) {
                // A successful base pass with a missing particle layer would
                // leave the middle of the screen empty for the whole helix.
                let grains = 0
                for (let y = 4; y < middle.height; y += 8) {
                    for (let x = 4; x < middle.width; x += 8) {
                        if (Math.abs(middle.red(x, y) - middle.blue(x, y)) > 60)
                            grains++
                    }
                }
                verify(grains > 10)
            }
            reveal.progress = 1
            const end = grabImage(reveal)
            compare(end.red(25, 25), 0)
            compare(end.blue(25, 25), 255)
            verify(!middle.equals(end))
            reveal.spec = null
            compare(reveal.kind, 0)
            verify(reveal.fragmentShader.toString().endsWith("/reveal.frag.qsb"))
        }
    }
}
