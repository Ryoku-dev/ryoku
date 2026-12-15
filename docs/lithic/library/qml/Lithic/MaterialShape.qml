import QtQuick
import QtQuick.Shapes
import "loading.js" as Loading

// one of Material's shapes, still: the loading indicator's seven outlines, for something that
// stands on a shape, such as a category icon's backdrop. It never turns or morphs; what it
// holds sits on top. The outlines keep the indicator's frame, which these near-round shapes hide
Shape {
    id: root

    enum Kind { SoftBurst, Cookie9, Pentagon, Pill, Sunny, Cookie4, Oval }

    property int shape: MaterialShape.Cookie9
    property color fill: Lithic.fg
    readonly property string outline: {
        const count = Loading.morphs.length;
        const cubics = Loading.morphs[((root.shape % count) + count) % count];
        const at = (x, y) => (x * root.width).toFixed(2) + " " + (y * root.height).toFixed(2);
        let path = "M" + at(cubics[0][0][0], cubics[0][0][1]);
        for (const pair of cubics) {
            const c = pair[0];
            path += "C" + at(c[2], c[3]) + " " + at(c[4], c[5]) + " " + at(c[6], c[7]) + " ";
        }
        return path + "Z";
    }

    preferredRendererType: Shape.CurveRenderer

    ShapePath {
        strokeColor: "transparent"
        fillColor: root.fill
        PathSvg { path: root.outline }
    }
}
