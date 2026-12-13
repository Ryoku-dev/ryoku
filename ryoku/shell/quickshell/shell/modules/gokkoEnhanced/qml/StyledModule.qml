pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import Quickshell.Widgets
import Quickshell.Services.Mpris
import shell.services

Item {
    id: root
    required property string kind
    required property var clock
    required property var layout
    required property string owner
    signal openMusic
    property bool preview: false
    readonly property real k: Math.max(0.45, Math.min(width / 100, height / 65))
    readonly property bool stats: ["CPU Ring","RAM Ring","CPU Chart","RAM Chart","Network Speed","Temperature","Disk Ring"].includes(kind)
    readonly property bool music: ["Vinyl Player","Cover Player"].includes(kind)
    readonly property bool clockFace: kind.includes("Clock")
    readonly property real metric: kind.startsWith("CPU") ? Sysinfo.cpu : kind.startsWith("RAM") ? Sysinfo.mem :
        kind === "Disk Ring" ? Sysinfo.monitor.storageUsedGiB / Math.max(1, Sysinfo.monitor.storageTotalGiB) : 0
    readonly property string accent: kind.startsWith("CPU") ? "#52c9ed" : kind.startsWith("RAM") ? "#ffb33e" : "#61d99d"
    readonly property string timeText: Qt.formatDateTime(clock.date, "HH:mm")
    readonly property string day: Qt.formatDateTime(clock.date, "ddd")
    readonly property string today: Qt.formatDateTime(clock.date, "yyyy-MM-dd")
    readonly property var folderApps: Object.keys(layout.group || {}).filter(k => layout.group[k] === (layout.dockFolder || "")).map(k => DesktopEntries.byId(k)).filter(Boolean)
    readonly property var agenda: Events.events.filter(e => (e.endDate || e.date) >= today).sort((a,b) => (a.date+a.time).localeCompare(b.date+b.time)).slice(0,3)
    function rate(v) {
        return v >= 1048576 ? (v/1048576).toFixed(1)+" MB/s" : v >= 1024 ? (v/1024).toFixed(1)+" KB/s" : Math.round(v)+" B/s";
    }
    Component.onCompleted: {
        if (stats && !preview) Sysinfo.setActive(owner+"-"+kind,true);
        if (music && !preview) Music.holdClock(owner+"-"+kind,true);
    }
    Component.onDestruction: {
        if (stats && !preview) Sysinfo.setActive(owner+"-"+kind,false);
        if (music && !preview) Music.holdClock(owner+"-"+kind,false);
    }
    Loader {
        anchors.fill: parent
        active: root.clockFace
        sourceComponent: Item {
            Row {
                anchors.centerIn: parent
                visible: root.kind === "Flip Clock"
                spacing: 3
                Repeater {
                    model: root.timeText.split(":")
                    delegate: Rectangle {
                        required property string modelData
                        width: (root.width - 14)/2
                        height: root.height-12
                        radius: Math.min(10,height*0.16)
                        color: "#252529"
                        LabelText {
                            anchors.centerIn: parent
                            text: parent.modelData
                            font.pixelSize: Math.min(parent.height*0.7,parent.width*0.8)
                            font.weight: Font.Bold
                        }
                        Rectangle { anchors.verticalCenter: parent.verticalCenter; width: parent.width; height: 1; color: "#80000000" }
                    }
                }
            }
            Canvas {
                id: face
                Component.onCompleted: requestPaint()
                anchors.fill: parent
                visible: root.kind !== "Flip Clock"
                property string stamp: root.timeText
                onStampChanged: requestPaint()
                onWidthChanged: requestPaint()
                onHeightChanged: requestPaint()
                onPaint: {
                    const c=getContext("2d"); c.reset();
                    if (root.kind === "Dot Clock") {
                        const digits=["111101101101111","010110010010111","111001111100111","111001111001111","101101111001001","111100111001111","111100111101111","111001001001001","111101111101111","111101111001111"];
                        const text=root.timeText;
                        const cell=Math.min(width/19,height/7);
                        let x=(width-17*cell)/2, y=(height-5*cell)/2;
                        for (let n=0;n<text.length;n++) {
                            if(text[n]===":"){
                                for(const j of [1,3]) {c.fillStyle="#f4f4f5";c.beginPath();c.arc(x+cell*.5,y+(j+.5)*cell,cell*.36,0,Math.PI*2);c.fill();}
                                x+=2*cell;continue;
                            }
                            const bits=digits[Number(text[n])];
                            for(let i=0;i<15;i++){c.fillStyle=bits[i]==="1"?"#f3f3f4":"#343439";c.beginPath();c.arc(x+(i%3+.5)*cell,y+(Math.floor(i/3)+.5)*cell,cell*.37,0,Math.PI*2);c.fill();}
                            x+=4*cell;
                        }
                        return;
                    }
                    const r=Math.min(width,height)*.44, cx=width/2,cy=height/2;
                    const modern=root.kind==="Modern Clock";
                    c.fillStyle=modern?"#141416":"#efefeb";c.beginPath();c.arc(cx,cy,r,0,Math.PI*2);c.fill();
                    for(let i=0;i<12;i++){
                        const a=i*Math.PI/6;
                        c.strokeStyle=modern?"#f1f1ef":"#85858a";c.lineWidth=i%3===0?1.6:0.7;
                        c.beginPath();c.moveTo(cx+Math.sin(a)*r*.78,cy-Math.cos(a)*r*.78);c.lineTo(cx+Math.sin(a)*r*.9,cy-Math.cos(a)*r*.9);c.stroke();
                        if(modern&&i%3===0){c.fillStyle="#f4f4f4";c.font="bold "+Math.round(r*.31)+"px sans-serif";c.textAlign="center";c.textBaseline="middle";c.fillText(i===0?"12":String(i),cx+Math.sin(a)*r*.65,cy-Math.cos(a)*r*.65);}
                    }
                    const angles=[(root.clock.date.getHours()%12+root.clock.date.getMinutes()/60)*Math.PI/6,root.clock.date.getMinutes()*Math.PI/30];
                    for(let i=0;i<2;i++){c.strokeStyle=modern?"#f4f4f4":"#29292c";c.lineWidth=Math.max(1,r*(i===0?.055:.035));c.lineCap="round";c.beginPath();c.moveTo(cx,cy);c.lineTo(cx+Math.sin(angles[i])*r*(i===0?.48:.72),cy-Math.cos(angles[i])*r*(i===0?.48:.72));c.stroke();}
                    c.fillStyle="#f15d52";c.beginPath();c.arc(cx,cy,Math.max(2,r*.065),0,Math.PI*2);c.fill();
                }
            }
        }
    }
    Loader {
        anchors.fill: parent
        active: root.kind === "Date" || root.kind === "Month Dots" || root.kind === "Agenda"
        sourceComponent: Item {
            Column {
                visible: root.kind === "Date" || root.kind === "Agenda"
                x: 5
                width: root.kind === "Agenda" ? Math.min(parent.width*.26,60) : parent.width-10
                anchors.verticalCenter: parent.verticalCenter
                spacing: 0
                LabelText { width: parent.width; horizontalAlignment: Text.AlignHCenter; text: root.day; color: "#ff6a62"; font.weight: Font.Bold; font.pixelSize: Math.max(9,12*root.k) }
                LabelText { width: parent.width; horizontalAlignment: Text.AlignHCenter; text: Qt.formatDateTime(root.clock.date,"d"); font.pixelSize: Math.min(parent.width*.64,root.height*.48); font.weight: Font.DemiBold }
                LabelText { width: parent.width; horizontalAlignment: Text.AlignHCenter; text: Qt.formatDateTime(root.clock.date,"MMM"); font.pixelSize: Math.max(9,11*root.k); color: "#c6c6ca" }
            }
            Column {
                visible: root.kind === "Agenda"
                x: Math.min(parent.width*.26,60)+8
                width: Math.max(1,parent.width-x-6)
                anchors.verticalCenter: parent.verticalCenter
                spacing: 3
                Repeater {
                    model: root.agenda
                    delegate: LabelText {
                        required property var modelData
                        width: parent.width
                        text: "│  "+modelData.text
                        font.pixelSize: Math.max(9,11*root.k)
                    }
                }
                LabelText { visible: !root.agenda.length; width: parent.width; text: "No upcoming events"; font.pixelSize: Math.max(9,11*root.k); color: "#aaaab0" }
            }
            Column {
                anchors.centerIn: parent
                visible: root.kind === "Month Dots"
                spacing: 4
                readonly property int days: new Date(root.clock.date.getFullYear(),root.clock.date.getMonth()+1,0).getDate()
                Grid {
                    columns: 11
                    spacing: Math.max(2,root.height*.045)
                    Repeater {
                        model: 31
                        delegate: Rectangle {
                            required property int index
                            width: Math.min((root.width-28)/11,root.height*.13)
                            height: width
                            radius: width/2
                            visible: index < parent.parent.days
                            color: index+1===root.clock.date.getDate()?"#ff6d65":index<root.clock.date.getDate()?"#f4f4f5":"#55555c"
                        }
                    }
                }
                LabelText { text: Qt.formatDateTime(root.clock.date,"MMM")+"    "+(parent.days-root.clock.date.getDate())+" days left"; font.pixelSize: Math.max(9,10*root.k); color: "#c2c2c6" }
            }
        }
    }
    Loader {
        anchors.fill: parent
        active: root.stats
        sourceComponent: Item {
            Canvas {
                id: chart
                Component.onCompleted: requestPaint()
                anchors.fill: parent
                visible: root.kind.endsWith("Ring") || root.kind.endsWith("Chart")
                property real metric: root.metric
                property var ramHistory: []
                property var history: root.kind.startsWith("CPU") ? Sysinfo.cpuHistory : ramHistory
                Timer {
                    interval: 1500; repeat: true; triggeredOnStart: true
                    running: !root.preview && root.kind === "RAM Chart" && chart.visible
                    onTriggered: chart.ramHistory = chart.ramHistory.concat(Sysinfo.mem).slice(-48)
                }
                onMetricChanged: requestPaint()
                onHistoryChanged: requestPaint()
                onWidthChanged: requestPaint()
                onHeightChanged: requestPaint()
                onPaint: {
                    const c=getContext("2d");c.reset();
                    c.strokeStyle=root.accent;c.lineCap="round";
                    if(root.kind.endsWith("Ring")){
                        const r=Math.min(width,height)*.38;
                        c.lineWidth=Math.max(3,r*.16);c.strokeStyle="#404047";c.beginPath();c.arc(width/2,height/2,r,0,Math.PI*2);c.stroke();
                        c.strokeStyle=root.accent;c.beginPath();c.arc(width/2,height/2,r,-Math.PI/2,-Math.PI/2+Math.PI*2*Math.max(0,Math.min(1,metric)));c.stroke();
                    }else{
                        const a=history||[];c.lineWidth=2;c.beginPath();
                        for(let i=0;i<a.length;i++){const x=6+(width-12)*i/Math.max(1,a.length-1);const y=height-6-(height*.44)*Math.max(0,Math.min(1,Number(a[i])));if(i===0)c.moveTo(x,y);else c.lineTo(x,y);}c.stroke();
                    }
                }
            }
            Column {
                anchors.centerIn: parent
                anchors.verticalCenterOffset: root.kind.endsWith("Chart") ? -parent.height*.20 : 0
                spacing: 0
                LabelText {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: root.kind.startsWith("CPU")?"CPU":root.kind.startsWith("RAM")?"RAM":root.kind==="Disk Ring"?"Disk":root.kind==="Temperature"?"Temp":"Network"
                    font.pixelSize: Math.max(9,10*root.k);color:root.accent;font.weight:Font.DemiBold
                }
                LabelText {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: root.kind==="Temperature"?(Sysinfo.hasTemp?Math.round(Sysinfo.tempC)+"°":"–"):root.kind==="Network Speed"?"↓ "+root.rate(Network.downBps):Math.round(root.metric*100)+"%"
                    font.pixelSize: Math.max(10,Math.min(root.kind==="Network Speed"?13:20,root.height*.22))
                    font.weight:Font.Bold
                }
                LabelText { visible: root.kind==="Network Speed"; text:"↑ "+root.rate(Network.upBps);font.pixelSize: Math.max(10,Math.min(13,root.height*.2));color:"#aab2e6" }
            }
        }
    }
    Loader {
        anchors.fill: parent
        active: root.music
        sourceComponent: Item {
            Item {
                id: artwork
                x: root.kind==="Vinyl Player"?parent.width-height-5:5
                y: 5
                height: parent.height-10
                width: height
                ClippingRectangle {
                    anchors.fill: parent
                    radius: root.kind==="Vinyl Player"?width/2:Math.min(10,width*.18)
                    color: "#36343c"
                    Repeater {
                        model: root.kind==="Vinyl Player"?16:0
                        delegate: Rectangle {
                            required property int index
                            anchors.centerIn:parent
                            width:parent.width*(.97-index*.04)
                            height:width;radius:width/2;color:"transparent";border.color:"#35ffffff";border.width:1
                        }
                    }
                    Image {
                        anchors.centerIn:parent
                        width:root.kind==="Vinyl Player"?parent.width*.37:parent.width
                        height:width
                        source:Music.coverFor(Media.player)
                        fillMode:Image.PreserveAspectCrop
                        asynchronous:true
                        RotationAnimator on rotation {from:0;to:360;duration:14000;loops:Animation.Infinite;running:!root.preview&&!!Music.coverFor(Media.player)&&root.kind==="Vinyl Player"&&Media.playing&&!Preferences.reduced}
                    }
                }
                TapHandler { onTapped: root.openMusic() }
            }
            Column {
                x: root.kind==="Vinyl Player"?8:artwork.width+12
                width: Math.max(1,parent.width-artwork.width-64)
                anchors.verticalCenter:parent.verticalCenter
                spacing:2
                LabelText {width:parent.width;text:Music.title||"Music";font.weight:Font.Bold;font.pixelSize:Math.max(10,Math.min(14,root.height*.2))}
                LabelText {width:parent.width;text:Music.artist||"No active player";color:"#c0c0c5";font.pixelSize:Math.max(9,Math.min(12,root.height*.17))}
                LabelText {width:Math.round(parent.width);text:Music.stamp(Music.elapsed)+"    "+Music.stamp(Music.length);font.pixelSize:9;color:"#dedee2"}
                Rectangle {
                    width:parent.width;height:3;radius:1;color:"#64646a"
                    Rectangle{height:parent.height;width:Math.round(parent.width*Math.max(0,Math.min(1,Music.elapsed/Math.max(1,Music.length))));color:"white";radius:1}
                    MouseArea {anchors.fill:parent;anchors.margins:-3;enabled:!!Media.player?.canSeek;onClicked:mouse=>Music.seek(Music.length*Math.max(0,Math.min(1,(mouse.x-3)/parent.width)))}
                }
            }
            Grid {
                x: root.kind==="Vinyl Player"?artwork.x-width-4:parent.width-width-5
                anchors.verticalCenter:parent.verticalCenter
                columns:2;spacing:2
                readonly property real side:Math.max(15,Math.min(24,(root.height-10)/2))
                Chip {text:"⤨";width:parent.side;height:width;padding:0;selected:!!Media.player?.shuffle;enabled:!!Media.player?.shuffleSupported;onClicked:Media.player.shuffle=!Media.player.shuffle}
                Chip {text:Media.playing?"Ⅱ":"▶";width:parent.side;height:width;padding:0;enabled:!!Media.player;onClicked:Media.toggle()}
                Chip {text:"⏮";width:parent.side;height:width;padding:0;enabled:!!Media.player?.canGoPrevious;onClicked:Media.player.previous()}
                Chip {text:"⏭";width:parent.side;height:width;padding:0;enabled:!!Media.player?.canGoNext;onClicked:Media.player.next()}
            }
        }
    }
    Loader {
        anchors.fill: parent
        active: root.kind==="Pomodoro"
        sourceComponent: Item {
            Column {
                x:8;anchors.verticalCenter:parent.verticalCenter;width:parent.width*.53;spacing:0
                LabelText {text:Chronometer.focusRunning?(Chronometer.breakStage?"Break":"Focus"):"Ready";font.pixelSize:11;color:"#d0d0d5"}
                LabelText {text:Chronometer.format(Chronometer.focusRemaining*1000);font.pixelSize:Math.min(root.height*.43,parent.width*.30);color:"#ffac43";font.weight:Font.Bold}
            }
            Column {
                x:parent.width*.53;anchors.verticalCenter:parent.verticalCenter;width:parent.width*.30;spacing:2
                LabelText {text:"Today";font.pixelSize:10}
                LabelText {text:"Sessions: "+Chronometer.sessions;font.pixelSize:9}
                LabelText {text:"Focus: "+Math.floor(Chronometer.focusSeconds/60)+"m";font.pixelSize:9}
            }
            Column {
                anchors.right:parent.right;anchors.rightMargin:4;anchors.verticalCenter:parent.verticalCenter;spacing:2
                Chip {text:Chronometer.focusRunning?"Ⅱ":"▶";width:24;height:24;padding:0;onClicked:Chronometer.focusToggle()}
                Chip {text:"↺";width:24;height:21;padding:0;onClicked:Chronometer.focusReset()}
            }
        }
    }
    Loader {
        anchors.fill: parent
        active: root.kind==="GIF" || root.kind==="Pixel Cat" || ["Files","Trash","App Folder"].includes(root.kind)
        sourceComponent: Item {
            AnimatedImage {
                id: gifImage
                anchors.fill:parent;anchors.margins:4
                visible:root.kind==="GIF"
                source:root.kind==="GIF" && (root.layout.decorativeGif||"").startsWith("/")?"file://"+root.layout.decorativeGif:""
                fillMode:Image.PreserveAspectFit
                cache:false
                sourceSize:Qt.size(640,360)
                playing:visible&&!root.preview&&!Preferences.reduced
            }
            Canvas {
                id: cat
                Component.onCompleted: requestPaint()
                anchors.fill:parent
                visible:root.kind==="Pixel Cat"
                property int frame:0
                Timer {interval:300;repeat:true;running:!root.preview&&cat.visible&&!Preferences.reduced;onTriggered:{cat.frame=(cat.frame+1)%4;cat.requestPaint()}}
                onWidthChanged:requestPaint();onHeightChanged:requestPaint()
                onPaint:{
                    const c=getContext("2d");c.reset();
                    const a=["  11    11  "," 1221  1221 "," 1222112221 "," 1222222221 "," 1232222321 "," 1222442221 ","  12222221  ","   111111   ","   122221   ","  12222221  ","  122222211 ","  11  11  11"];
                    const scale=Math.min(width,height)/14, ox=(width-12*scale)/2,oy=(height-12*scale)/2;
                    for(let y=0;y<a.length;y++)for(let x=0;x<a[y].length;x++){let v=a[y][x];if(v===" ")continue;c.fillStyle=({"1":"#303038","2":"#e8d4ba","3":frame===3?"#e8d4ba":"#24242a","4":"#e48a9a"})[v];c.fillRect(ox+x*scale,oy+y*scale,scale,scale);}
                }
            }
            Column {
                anchors.centerIn:parent;spacing:2
                visible:!["GIF","Pixel Cat"].includes(root.kind) || root.kind==="GIF" && gifImage.status !== Image.Ready
                Item {
                    anchors.horizontalCenter:parent.horizontalCenter
                    width:Math.min(root.height*.62,root.width*.8);height:width
                    Image {
                        anchors.fill:parent
                        visible:root.kind==="Files"||root.kind==="Trash"
                        source:visible?Quickshell.iconPath(root.kind==="Files"?"system-file-manager":"user-trash",true):""
                        fillMode:Image.PreserveAspectFit
                        asynchronous:true
                    }
                    Grid {
                        anchors.centerIn:parent;visible:root.kind==="App Folder"&&root.folderApps.length>0
                        columns:3;spacing:2
                        Repeater {
                            model:root.folderApps.slice(0,9)
                            delegate:Image {
                                required property var modelData
                                width:Math.max(8,(root.height*.62-4)/3);height:width
                                source:Quickshell.iconPath(modelData.icon,true)
                                fillMode:Image.PreserveAspectFit
                            }
                        }
                    }
                    LabelText {anchors.centerIn:parent;visible:root.kind==="GIF"||root.kind==="App Folder"&&!root.folderApps.length;text:root.kind==="GIF"?"GIF":"▦";font.pixelSize:Math.min(root.height*.45,32)}
                }
                LabelText {anchors.horizontalCenter:parent.horizontalCenter;text:root.kind==="GIF" ? "Choose a GIF" : root.kind;font.pixelSize:10}
            }
            Menu {
                id: folderMenu
                Repeater {
                    model: root.folderApps
                    delegate: MenuItem {
                        required property var modelData
                        text: modelData.name
                        onTriggered: AppLaunch.run(modelData)
                    }
                }
                MenuItem { visible: !root.folderApps.length; enabled: false; text: "Choose an app folder in module settings" }
            }
            TapHandler {
                enabled:!root.preview
                onTapped:{
                    if(root.kind==="Files")Quickshell.execDetached(["xdg-open",Quickshell.env("HOME")]);
                    else if(root.kind==="Trash")Quickshell.execDetached(["gio","open","trash:///"]);
                    else if(root.kind==="App Folder")folderMenu.open();
                }
            }
        }
    }
}
