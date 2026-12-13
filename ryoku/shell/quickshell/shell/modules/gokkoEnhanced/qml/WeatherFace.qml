pragma ComponentBehavior: Bound
import QtQuick
import "../../../services/lib/weather.js" as Wx

Item {
    id:root
    required property var weather
    required property var options
    required property int variant
    property color ink:"#f6f6f9"
    readonly property var now:weather?.current
    readonly property bool valid:!!weather?.hasData&&!!now
    readonly property bool imperial:!!now?.temperature?.endsWith("F")
    readonly property real pad:Math.max(6,Math.min(width,height)*.085)
    readonly property bool compact:width<height*1.55
    readonly property bool detailed:variant>=6&&variant<=9
    readonly property bool panel:variant===8
    readonly property real mainWidth:detailed&&!compact?width*(panel ? .30 : .34):width
    readonly property string temperature:valid?(Number.isFinite(now.tempC)?Math.round(options.fahrenheit?now.tempC*1.8+32:now.tempC)+"°":temp(now.temp)):"–"
    readonly property string sky:valid?Wx.symbolFor(now.code,now.isDay):"cloud_off"
    readonly property real windKmh:valid?now.windValue*(imperial?1.609344:1):0
    readonly property string wind:Math.round(options.fahrenheit?windKmh*.621371:windKmh)+(options.fahrenheit?" mph":" km/h")
    function temp(v){if(!Number.isFinite(v))return "–";return Math.round(!!options.fahrenheit===imperial?v:imperial?(v-32)/1.8:v*1.8+32)+"°"}
    readonly property var metrics:!valid?[]:variant===7?(weather.hourly||[]).slice(0,3).map(d=>[String(d.time).slice(0,5),temp(d.temp),"partly_cloudy_day"]):variant===9?[["Rise",now.sunrise,"wb_twilight"],["Set",now.sunset,"wb_twilight"],["Rain",now.precipProb+"%","rainy"]]:[["Feels",temp(now.feels),"device_thermostat"],["Humidity",now.humidity+"%","humidity_percentage"],["Wind",wind,"air"]]
    component FaceText:Text {
        color:root.ink
        font.family:"Inter"
        font.pixelSize:15
        font.weight:Font.Medium
        minimumPixelSize:6
        fontSizeMode:Text.Fit
        horizontalAlignment:Text.AlignHCenter
        verticalAlignment:Text.AlignVCenter
        wrapMode:Text.NoWrap
        elide:Text.ElideRight
    }
    Column {
        anchors.centerIn: parent
        visible: !root.valid
        width: Math.max(1, parent.width - root.pad * 2)
        spacing: 4
        Accessible.role: Accessible.StaticText
        Accessible.name: "Weather unavailable"
        Symbol {
            width: parent.width
            height: Math.min(parent.width * .56, root.height * (message.visible ? .26 : .52))
            text: "cloud_off"
            font.pixelSize: Math.max(10, height * .86)
            color: Qt.alpha(root.ink, .75)
        }
        FaceText {
            id: message
            visible: parent.width >= 95 && root.height >= 40
            width: parent.width
            height: Math.min(23, root.height * .28)
            text: "Weather unavailable"
            font.pixelSize: Math.min(18, height * .75)
        }
    }
    Item {
        anchors.fill:parent
        visible:root.valid&&root.variant<5
        Symbol {
            visible:root.variant>0
            anchors.horizontalCenter:parent.horizontalCenter
            y:root.variant>=2?parent.height*.12:parent.height*.10
            width:parent.width*.7;height:parent.height*(root.variant===1 ? .80 : root.variant===4 ? .37 : .36)
            font.pixelSize:Math.min(width,height)*.88
            text:root.variant===2?"humidity_percentage":root.variant===3?"air":root.sky
            color:root.variant===2?"#65d6f4":root.variant===3?"#b7b7bc":root.ink
        }
        FaceText {
            visible:root.variant!==1
            anchors.horizontalCenter:parent.horizontalCenter
            y:root.variant===0?0:parent.height*.48
            width:parent.width-root.pad*2;height:root.variant===0?parent.height:parent.height*.42
            text:root.variant===2?(root.now?.humidity ?? 0)+"%":root.variant===3?root.wind:root.temperature
            font.pixelSize:Math.min(width*.62,height*.80)
            font.weight:Font.DemiBold
        }
    }
    Item {
        anchors.fill:parent
        visible:root.valid&&root.variant>=5
        Item {
            x:root.pad;y:root.pad
            width:root.mainWidth-root.pad*(root.detailed&&!root.compact?1:2)
            height:root.compact&&root.detailed?parent.height*.46-root.pad:parent.height-root.pad*2
            FaceText {
                anchors.top:parent.top;width:parent.width;height:parent.height*.23
                text:root.weather?.city||"Weather";horizontalAlignment:Text.AlignLeft
                font.pixelSize:Math.min(width*.22,height*.84);font.weight:Font.Medium
            }
            FaceText {
                anchors.left:parent.left;y:parent.height*.24
                width:root.detailed?parent.width:parent.width*.66;height:parent.height*.55
                text:root.temperature;horizontalAlignment:Text.AlignLeft
                font.pixelSize:Math.min(width*.68,height*.88);font.weight:Font.DemiBold
            }
            FaceText {
                anchors.bottom:parent.bottom;width:parent.width;height:parent.height*.20
                text:"↑"+root.temp(root.now?.hi)+"  ↓"+root.temp(root.now?.lo)
                horizontalAlignment:Text.AlignLeft;color:Qt.alpha(root.ink,.66)
                font.pixelSize:Math.min(width*.17,height*.8)
            }
            Symbol {
                visible:!root.detailed
                anchors.right:parent.right;anchors.top:parent.top
                width:parent.width*.35;height:parent.height*.55
                text:root.sky;font.pixelSize:Math.min(width,height)*.85
                color:root.ink
            }
        }
        Grid {
            id:details
            visible:root.detailed
            x:root.compact?root.pad:root.mainWidth
            y:root.compact?parent.height*.51:root.pad
            width:root.compact?parent.width-root.pad*2:parent.width-x-root.pad-(root.panel?parent.width*.20:0)
            height:root.compact?parent.height-y-root.pad:parent.height-root.pad*2
            columns:3
            spacing:0
            Repeater {
                model:root.metrics
                delegate:Item {
                    required property var modelData
                    width:details.width/3;height:details.height
                    Symbol {
                        anchors.horizontalCenter:parent.horizontalCenter;y:parent.height*.10
                        width:parent.width*.9;height:parent.height*.38
                        text:parent.modelData[2];color:"#b0b0b6";font.pixelSize:Math.min(width,height)*.75
                    }
                    FaceText {
                        anchors.horizontalCenter:parent.horizontalCenter;y:parent.height*.49
                        width:parent.width*.92;height:parent.height*.30
                        text:parent.modelData[1]||"–";font.pixelSize:Math.min(width*.24,height*.84)
                        font.weight:Font.DemiBold
                    }
                    FaceText {
                        anchors.horizontalCenter:parent.horizontalCenter;y:parent.height*.81
                        width:parent.width*.93;height:parent.height*.16
                        text:parent.modelData[0];font.pixelSize:Math.min(width*.19,height*.8);color:"#a9a9ad"
                    }
                }
            }
        }
        Rectangle {
            visible:root.panel&&!root.compact
            width:Math.min(parent.width*.18,parent.height*.80);height:width;radius:width/2
            anchors.right:parent.right;anchors.rightMargin:root.pad*.65;anchors.verticalCenter:parent.verticalCenter
            gradient:Gradient{GradientStop{position:0;color:"#ffd16b"}GradientStop{position:1;color:"#ff8e24"}}
        }
    }
}
