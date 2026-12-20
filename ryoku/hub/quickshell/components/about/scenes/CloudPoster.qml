pragma ComponentBehavior: Bound
import QtQuick
import "Cosmos.js" as Cosmos

// A portable cloud has no author-supplied thumbnail. Project its own packed
// points once for Qt's software backend, which cannot run a View3D.
Canvas {
    id: image
    required property var host
    readonly property string points: host.cloud
    readonly property bool night: host.night
    readonly property real yaw: host.yaw * Math.PI/180
    readonly property real pitch: (8+host.pitch) * Math.PI/180
    readonly property real zoom: host.zoom
    property bool complete: false

    function refresh() {
        complete = false;
        requestPaint();
    }
    onPointsChanged: refresh()
    onNightChanged: refresh()
    onYawChanged: refresh()
    onPitchChanged: refresh()
    onZoomChanged: refresh()
    onPainted: complete = true
    onPaint: {
        const ctx = getContext("2d");
        ctx.reset();
        const bg = ctx.createLinearGradient(0,0,0,height);
        bg.addColorStop(0,"#08061a");
        bg.addColorStop(.5,night ? "#132552" : "#331637");
        bg.addColorStop(1,"#08061a");
        ctx.fillStyle = bg;
        ctx.fillRect(0,0,width,height);
        const ca = Math.cos(yaw), sa = Math.sin(yaw);
        const cb = Math.cos(pitch), sb = Math.sin(pitch);
        ctx.globalCompositeOperation = "lighter";
        Cosmos.cloud({light: (x,y,z,size,h,d,tint) => {
            const depth = x*sa + z*ca;
            const proj = height / (.689 * (1080/zoom - y*sb - depth*cb));
            const px = width/2 + proj * (x*ca - z*sa);
            const py = height/2 - proj * (y*cb - depth*sb);
            ctx.fillStyle = tint;
            for (let i=1;i<=2;i++) {
                ctx.globalAlpha = i === 1 ? .52 : .13;
                ctx.beginPath();
                ctx.arc(px,py,size*proj*i,0,2*Math.PI);
                ctx.fill();
            }
        }}, points);
    }
}
