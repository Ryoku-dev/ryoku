pragma ComponentBehavior: Bound
import QtQuick
import "../../../services/lib/weather.js" as Wx

Item {
    id:root
    required property var weather
    required property var options
    readonly property var current:weather?.current
    readonly property bool valid:!!weather?.hasData&&!!current
    readonly property bool day:current?.isDay??true
    readonly property real t:current?.tempC??NaN
    readonly property string condition:valid?Wx.labelFor(current.code):"Unavailable"
    readonly property string temperature:valid&&Number.isFinite(t)?Math.round(options.fahrenheit?t*1.8+32:t)+"°":"–"
    Rectangle {anchors.fill:parent;color:root.day?"#191b20":"#141729";radius:Math.min(width,height)*.2}
    Canvas {
        id:sky
        anchors.fill:parent
        property bool daylight:root.day
        property bool available:root.valid
        onDaylightChanged:requestPaint()
        onAvailableChanged:requestPaint()
        onWidthChanged:requestPaint()
        onHeightChanged:requestPaint()
        Component.onCompleted:requestPaint()
        onPaint:{
            const c=getContext("2d");c.reset()
            if(!available)return
            const r=Math.min(width,height)*.18
            const x=width*.5,y=height*.76
            const sun=c.createRadialGradient(x,y-r*.25,r*.04,x,y,r)
            sun.addColorStop(0,daylight?"#ff9c39":"#f6f1e7")
            sun.addColorStop(1,daylight?"#f05119":"#c3c9e7")
            c.fillStyle=sun;c.beginPath();c.arc(x,y,r,0,2*Math.PI);c.fill()
            const land=c.createLinearGradient(0,height*.65,0,height)
            land.addColorStop(0,daylight?"#877b70":"#5b6484")
            land.addColorStop(1,daylight?"#434345":"#353d59")
            c.fillStyle=land;c.beginPath();c.moveTo(0,height)
            c.quadraticCurveTo(width*.5,height*.45,width,height)
            c.closePath();c.fill()
        }
    }
    Column {
        x:Math.max(6,parent.height*.12);y:Math.max(3,parent.height*.10)
        width:parent.width*.60;spacing:1
        LabelText {width:parent.width;text:root.valid?(root.day?"Day":"Night"):"Weather";font.pixelSize:Math.max(9,Math.min(19,root.height*.24));font.weight:Font.DemiBold;color:"#fafafa"}
        LabelText {width:parent.width;text:root.condition;font.pixelSize:Math.max(7,Math.min(13,root.height*.16));color:"#d4d5da"}
    }
    LabelText {
        anchors.right:parent.right;anchors.top:parent.top
        anchors.rightMargin:Math.max(6,parent.height*.12);anchors.topMargin:Math.max(3,parent.height*.10)
        width:parent.width*.32;text:root.temperature;horizontalAlignment:Text.AlignRight
        font.pixelSize:Math.max(10,Math.min(28,parent.height*.31));font.weight:Font.DemiBold;color:"#fafafa"
    }
}
