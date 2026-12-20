import QtQuick
import QtTest
import "../../ryoku/hub/quickshell/components/about" as About

// Two independent coloured markers in an in-memory atlas. Exercise the same
// packaged shader the focused binder loads, including its software fallback.
Item {
    id: root
    width: 315
    height: 440
    About.SceneOverlay {
        id: art
        anchors.fill: parent
        source: "data:image/svg+xml," + encodeURIComponent(
            '<svg xmlns="http://www.w3.org/2000/svg" width="1260" height="880">'
            + '<rect x="160" y="250" width="90" height="320" fill="lime"/>'
            + '<rect x="1000" y="250" width="90" height="320" fill="red"/></svg>')
        parallax: ({ back: 0.15, front: 1, blend: "normal", plate: "#112233" })
    }
    TestCase {
        name: "PortableCardDepth"
        when: windowShown
        function markers(tilt) {
            art.tilt = Qt.vector2d(tilt, 0);
            waitForRendering(art, 400);
            const image = grabImage(art);
            const y = Math.floor(image.height / 2);
            let back = -1;
            let front = -1;
            for (let x = 0; x < image.width; ++x) {
                if (back < 0 && image.green(x, y) > 180)
                    back = x;
                if (front < 0 && image.red(x, y) > 180)
                    front = x;
            }
            verify(back > 0 && front > back);
            return [(630 * back) / image.width, (630 * front) / image.width];
        }
        function test_separatePlanes() {
            if (root.GraphicsInfo.api === GraphicsInfo.Software) {
                compare(art.status, Image.Error); // TradingCard shows the full poster.
                return;
            }
            tryCompare(art, "status", Image.Ready);
            const left = markers(-1);
            const right = markers(1);
            const far = left[0] - right[0];
            const near = left[1] - right[1];
            verify(far >= 11 && far <= 17, "backdrop moved " + far);
            verify(near >= 98 && near <= 104, "foreground moved " + near);
        }
    }
}
