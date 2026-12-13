pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import Quickshell.Widgets
import shell.services
import "../../../utils/artcolor.js" as ArtColor

Item {
    id: root
    property string artwork: ""
    property bool coverLabel: false
    property string labelArtwork: artwork
    property string album: Music.album || ""
    property string artist: Music.artist || ""
    property bool playing: Media.playing
    property bool sampleData: false
    property bool patterned: true
    property bool colored: true
    property bool spinning: true
    readonly property color base: sampleData ? "#bc686e" : Qt.hsla(primary.hslHue,Math.max(.22,primary.hslSaturation*.65),.47,1)
    readonly property color primary: ArtColor.accentOf(palette.colors,Theme.primary)
    readonly property color streak: {
        let best=null,score=0;
        for(const c of palette.colors||[]){
            const hue=Math.abs(c.hslHue-primary.hslHue)
            const distance=Math.min(hue,1-hue)
            const v=distance*Math.max(.15,c.hslSaturation)*Math.max(.2,c.hslLightness)
            if(v>score){score=v;best=c}
        }
        return sampleData?"#edcc63":best&&score>.025?Qt.hsla(best.hslHue,Math.max(.35,best.hslSaturation),.72,1):Qt.hsla((primary.hslHue+.075)%1,Math.max(.2,primary.hslSaturation*.8),.77,1)
    }
    ArtworkPalette {id:palette;artwork:root.artwork}
    Item {
        id:disc
        anchors.fill:parent
        RotationAnimation on rotation {
            running:root.spinning&&!Preferences.reduced&&!root.sampleData
            paused:!root.playing
            from:0;to:360;duration:18000;loops:Animation.Infinite
        }
        Canvas {
            id:face
            anchors.fill:parent
            property color a:root.base
            property color b:root.streak
            property bool pattern:root.patterned
            property bool colored:root.colored
            onColoredChanged:requestPaint()
            onAChanged:requestPaint()
            onBChanged:requestPaint()
            onPatternChanged:requestPaint()
            onWidthChanged:requestPaint()
            onHeightChanged:requestPaint()
            Component.onCompleted:requestPaint()
            function noise(i){const n=Math.sin(i*127.1+311.7)*43758.5453;return n-Math.floor(n)}
            onPaint:{
                const c=getContext("2d");c.reset()
                const r=Math.min(width,height)*.495,cx=width/2,cy=height/2
                c.save();c.translate(cx,cy)
                c.beginPath();c.arc(0,0,r,0,2*Math.PI);c.clip()
                c.fillStyle=colored?a:"#222227";c.fillRect(-r,-r,r*2,r*2)
                if(pattern){
                    for(let i=0;i<56;i++){
                        c.save()
                        c.rotate(i*2*Math.PI/56+noise(i)*.055)
                        const tip=r*(.91+noise(i+100)*.13),inner=r*(.25+noise(i+200)*.22)
                        const thickness=r*(.008+noise(i+300)*.052)
                        const bend=(noise(i+400)-.5)*r*.22
                        c.fillStyle=b
                        c.beginPath();c.moveTo(0,-inner)
                        c.bezierCurveTo(bend*.16,-r*.48,bend*.8,-r*.56,bend*.7+thickness*.30,-r*.69)
                        c.quadraticCurveTo(bend+thickness*.72,-r*.79,thickness*.55,-tip)
                        c.lineTo(-thickness*.55,-tip)
                        c.quadraticCurveTo(bend-thickness*.8,-r*.82,bend*.66-thickness*.4,-r*.67)
                        c.bezierCurveTo(bend*.42-thickness*.2,-r*.56,bend*.10,-r*.45,0,-inner)
                        c.fill();c.restore()
                    }
                }
                for(let i=0;i<54;i++){
                    const g=r*(.35+i*.0119)
                    c.strokeStyle=i%5===0?"#3b000000":"#1c000000";c.lineWidth=Math.max(.4,r*.002)
                    c.beginPath();c.arc(0,0,g,0,Math.PI*2);c.stroke()
                }
                const sheen=c.createLinearGradient(-r,-r,r,r)
                sheen.addColorStop(0,"#36ffffff");sheen.addColorStop(.32,"#00ffffff");sheen.addColorStop(.55,"#14ffffff");sheen.addColorStop(1,"#28000000")
                c.fillStyle=sheen;c.fillRect(-r,-r,r*2,r*2)
                c.restore()
                c.strokeStyle="#64ffffff";c.lineWidth=1;c.beginPath();c.arc(cx,cy,r-.5,0,2*Math.PI);c.stroke()
            }
        }
        ClippingRectangle {
            anchors.centerIn:parent
            width:parent.width*.37;height:width;radius:width/2
            color:root.colored?Qt.darker(root.base,1.12):"#2b2b2d"
            Image {
                anchors.fill:parent
                visible:root.coverLabel
                source:root.labelArtwork
                fillMode:Image.PreserveAspectCrop
                asynchronous:true
            }
            Column {
                visible:!root.coverLabel||!root.labelArtwork
                anchors.horizontalCenter:parent.horizontalCenter;y:parent.height*.265;width:parent.width*.78;spacing:parent.width*.04
                LabelText {width:parent.width;horizontalAlignment:Text.AlignHCenter;text:root.sampleData?"Night drive":root.album||Music.title||"SIDE A";font.pixelSize:Math.max(5,parent.width*.104);font.weight:Font.DemiBold;color:"#f7f3f0"}
                Item { width: 1; height: parent.width * .11 }
                LabelText {width:parent.width;horizontalAlignment:Text.AlignHCenter;text:root.sampleData?"Example artist":root.artist;font.pixelSize:Math.max(4,parent.width*.075);color:"#eee5e1"}
                LabelText {width:parent.width;horizontalAlignment:Text.AlignHCenter;text:"SIDE A";font.pixelSize:Math.max(4,parent.width*.07);color:"#d7c9c5"}
            }
            Rectangle {anchors.centerIn:parent;width:Math.max(2,parent.width*.043);height:width;radius:width/2;color:"#19191c";border.color:"#70ffffff"}
        }
    }
}
