pragma ComponentBehavior: Bound
import QtQuick
import shell.services
import Ryoku.Ui.Singletons
import Ryoku.Ui
import "../../../services/lib/weather.js" as Wx
import "Faces.js" as Faces

Canvas {
    id: root
    required property var tile
    property bool nativeFace: family==="Weather"||family==="Clock"&&[1,2,3,4,6,16,17,18].includes(variant)
    readonly property var design: tile.design
    readonly property int variant: design.style
    readonly property string family: design.group
    readonly property var options: tile.options
    property int dayOffset: 0
    readonly property date date: {
        const t = tile.clock.date;
        if (family === "Calendar" && dayOffset)
            return new Date(t.getFullYear(), t.getMonth(), t.getDate() + dayOffset, 12)
        return options.zone === undefined ? t : new Date(t.getTime() + (t.getTimezoneOffset() + options.zone) * 60000);
    }
    readonly property string day: Qt.formatDateTime(date, "yyyy-MM-dd")
    readonly property var events: {
        if (family !== "Calendar" || variant < 2 || variant > 5)
            return []
        if (variant !== 5)
            return Events.forDate(day).slice(0, 3)
        return Events.events.filter(e => (e.endDate || e.date) >= day)
            .sort((a, b) => (a.date + a.time).localeCompare(b.date + b.time)).slice(0, 2)
    }
    function navigate(x, y) {
        if (variant < 2 || variant > 4 || width < height * 2)
            return false
        const part = x / (width * (variant === 3 ? .53 : .31))
        if (part >= 1)
            return false
        if (y >= height * .65)
            dayOffset += (part < .5 ? -1 : 1) * (variant === 3 ? 7 : 1)
        else if (variant === 3)
            dayOffset += Math.floor(part * 7) - (date.getDay() + 6) % 7
        else
            dayOffset = 0
        return true
    }
    readonly property var reading: family === "System" ? (!!tile?.sampleData ? [.24,.63,5530,48,256] : [Sysinfo.cpu, Sysinfo.mem, Network.downBps, Sysinfo.hasTemp ? Sysinfo.tempC : null, Sysinfo.monitor.storageUsedGiB])[Math.floor(variant / 2)] : null
    readonly property var history: family === "System" && variant % 2 === 1 && variant < 8 ? (!!tile?.sampleData ? Array.from({length:48}, (_,j) => (0.42 + .13*Math.sin(j*.39) + .08*Math.cos(j*.93)) * (variant === 5 ? 9000 : variant === 7 ? 100 : 1)) : Samples.series[Math.floor(variant / 2)]) : []
    readonly property string city: family === "Weather" ? (options.city || "") : ""
    property var local: null
    readonly property var weather: family === "Weather" ? (!!tile?.sampleData ? ({
        hasData:true, city:"Example city",
        current:{code:2,isDay:true,tempC:19,temp:19,temperature:"19°C",feels:18,hi:22,lo:13,humidity:63,windValue:12,sunrise:"07:10",sunset:"18:40",precipProb:15},
        hourly:[{time:"12:00",temp:19},{time:"13:00",temp:20},{time:"14:00",temp:22}]
    }) : city ? local : Weather.frame) : null
    function refresh() {
        if (!city) {
            Weather.retry();
            return;
        }
        const query = city;
        if (tile.preview || !visible)
            return;
        Bus.call("weather.city", {
            city: query
        }, (ok, data) => {
            if (root && root.city === query)
                root.local = ok ? data : null;
        });
    }
    onCityChanged: {
        local = null;
        requested.restart();
    }
    Timer {
        id: requested
        interval: 220
        onTriggered: if (root.city)
            root.refresh()
    }
    Timer {
        interval: 905000
        repeat: true
        running: !!root.city && !root.tile.preview && root.visible
        onTriggered: root.refresh()
    }
    onVisibleChanged: if (visible && city)
        requested.restart()
    property int frame: 0
    Timer {
        interval: 440
        running: root.visible && !root.tile.preview && root.family === "Animations" && !Preferences.reduced
        repeat: true
        onTriggered: {
            root.frame = (root.frame + 1) % 6;
            root.requestPaint();
        }
    }
    property bool sampling: false
    property string subscription: ""
    Component.onCompleted: {
        if (family === "System" && !tile.preview) {
            subscription = tile.owner;
            Sysinfo.setActive(subscription, true);
            sampling = variant % 2 === 1 && variant < 8;
            if (sampling)
                Samples.references++;
        }
        requestPaint();
    }
    Component.onDestruction: if (subscription) {
        Sysinfo.setActive(subscription, false);
        if (sampling)
            Samples.references--;
    }
    readonly property color ink: tile.ink
    onInkChanged: requestPaint()
    onOptionsChanged: requestPaint()
    onVariantChanged: requestPaint()
    onDateChanged: requestPaint()
    onEventsChanged: requestPaint()
    onWeatherChanged: requestPaint()
    onReadingChanged: requestPaint()
    onHistoryChanged: requestPaint()
    onWidthChanged: requestPaint()
    onHeightChanged: requestPaint()
    function rate(n) {
        return n >= 1048576 ? (n / 1048576).toFixed(1) + " MB/s" : n >= 1024 ? (n / 1024).toFixed(1) + " KB/s" : Math.round(n) + " B/s";
    }
    function stats(c, p, w, h, i) {
        const n = Math.floor(i / 2), accent = ["#36d1ff", "#fa9b41", "#6cbef7", "#80ce76", "#7ed7aa"][n];
        const total = !!tile?.sampleData ? 512 : Sysinfo.monitor.storageTotalGiB;
        const value = reading === null || n === 4 && !total ? "–" : n === 2 ? rate(reading) : n === 3 ? Math.round(reading) + "°" : i === 9 ? Math.round(total - reading) + " GiB" : Math.round(reading * 100 / (n === 4 ? total : 1)) + "%";
        if (i === 9 || i === 4) {
            p.text(i === 9 ? value : "↓ " + value, w * .5, h * .4, Math.min(w * .17, h * .24));
            p.text(i === 9 ? "free" : "↑ " + rate(!!tile?.sampleData ? 1840 : Network.upBps), w * .5, h * .68, Math.min(w * .15, h * .19), accent);
            return;
        }
        const name = ["CPU", "RAM", "NET", "TEMP", "DISK"][n];
        if (i % 2 === 0) {
            const r = Math.min(w, h) * .4;
            p.dot(w / 2, h / 2, r, "#45ffffff", undefined, r * .13);
            const fraction = n === 3 ? reading / 100 : n === 4 ? reading / Math.max(total, 1) : reading;
            p.dot(w / 2, h / 2, r, accent, Math.min(1, Math.max(0, fraction)) * Math.PI * 2 - Math.PI / 2, r * .13);
            p.text(name, w * .5, h * .38, r * .36, accent);
            p.text(value, w * .5, h * .62, r * .51);
        } else {
            p.text(name, w * .08, h * .22, h * .17, accent, "left");
            p.text(value, w * .93, h * .22, h * .17, ink, "right");
            const max = n === 2 ? Math.max(1, Math.max.apply(null, history)) : n === 3 ? 100 : 1;
            c.beginPath();
            for (let j = 0; j < history.length; j++) {
                const x = w * (1 - (history.length - j) / 48), y = h * (.91 - .52 * Math.min(1, history[j] / max));
                if (!j)
                    c.moveTo(x, y);
                else
                    c.lineTo(x, y);
            }
            c.strokeStyle = accent;
            c.lineWidth = Math.max(1.3,h*.027);
            c.lineJoin = "round";
            c.lineCap = "round";
            c.stroke();
        }
    }
    function conditions(c, p, w, h, i) {
        const now = weather?.current;
        if (!weather?.hasData || !now) {
            const word = i < 4 ? ["Temp", "Sky", "Humidity", "Wind"][i] : (city || "Weather");
            p.text(word, w / 2, h * .34, Math.min(h * .2, w * .17));
            p.text(i < 4 ? "–" : "Unavailable", w / 2, h * .66, Math.min(h * .22, w * .15));
            return;
        }
        const imperial = now.temperature?.endsWith("F");
        const temp = v => Math.round(!!options.fahrenheit === imperial ? v : imperial ? (v - 32) / 1.8 : v * 1.8 + 32) + "°";
        const sky = ({
                "sun": now.isDay ? "☀" : "☾",
                "cloud": "☁",
                "rain": "☂",
                "snow": "❄",
                "storm": "ϟ",
                "fog": "≋"
            })[Wx.glyphFor(now.code)];
        const main = Number.isFinite(now.tempC) ? Math.round(options.fahrenheit ? now.tempC * 1.8 + 32 : now.tempC) + "°" : temp(now.temp);
        const kmh = now.windValue * (imperial ? 1.609344 : 1);
        const wind = options.fahrenheit ? Math.round(kmh * .621371) + " mph" : Math.round(kmh) + " km/h", humid = now.humidity + "%";
        if (i < 4) {
            p.text([main, sky, humid, wind][i], w / 2, h * (i >= 2 ? .63 : .5), Math.min(h * .43, w * [.36, .53, .26, .19][i]));
            if (i >= 2)
                p.text(i === 2 ? "Humidity" : "Wind", w / 2, h * .25, h * .15);
        } else if (i === 4)
            p.text(sky + " " + main, w / 2, h / 2, h * .46);
        else if (i === 14) {
            p.text(main + "  " + weather.city, 9, h * .32, h * .25, ink, "left");
            p.text(Wx.labelFor(now.code) + " · " + temp(now.feels), 9, h * .7, h * .19, ink, "left");
        } else {
            if (i === 11 || i === 12) {
                const progress = Math.max(0, Math.min(1, (date.getHours() - 6) / 12));
                p.dot(w * .5, h * 2.1, h * 1.5, "#582e27");
                p.dot(w * (.1 + progress * .8), h * (.84 - .33 * Math.sin(progress * Math.PI)), h * .115, "#ffc362");
            }
            p.text(weather.city, 9, h * .16, Math.min(h*.12,w*.075), ink, "left");
            p.text(main, 9, h * .52, Math.min(h*.37,w*.23), ink, "left");
            if (i === 5 || i === 10 || i === 13) {
                p.text(sky, w * .78, h * .53, h * .43);
                p.text("↑" + temp(now.hi) + "  ↓" + temp(now.lo), 9, h * .86, h * .145, ink, "left");
            }
            if (i === 6 || i === 8 || i === 9) {
                const arr = i === 9 ? [["Rise", now.sunrise], ["Set", now.sunset], ["Rain", now.precipProb + "%"]] : [["Feels", temp(now.feels)], ["Humidity", humid], ["Wind", wind]];
                const left=w*.42, right=w*.96, cell=(right-left)/3;
                const narrow=w<h*1.55;
                if(narrow){
                    arr.forEach((v,j)=>{
                        p.text(v[0],w*.52,h*(.43+j*.17),Math.min(h*.075,w*.09),ink,"left");
                        p.text(v[1],w*.95,h*(.43+j*.17),Math.min(h*.08,w*.105),ink,"right");
                    });
                }else arr.forEach((v,j)=>{
                    const x=left+cell*(j+.5);
                    p.text(v[0],x,h*.40,Math.min(h*.105,cell*.22));
                    p.text(v[1],x,h*.64,Math.min(h*.14,cell*.30));
                });
            }
            if (i === 7)
                weather.hourly.slice(0, 3).forEach((d, j) => {
                    p.text(d.time, w * (.4 + j * .22), h * .31, h * .16);
                    p.text(temp(d.temp), w * (.4 + j * .22), h * .65, h * .23);
                });
        }
    }
    antialiasing: true
    onPaint: {
        const c = getContext("2d"), i = variant, w = width, h = height;
        c.reset();
        if(nativeFace)return;
        const p = Faces.pen(c, w, h, String(ink));
        if (family === "Clock")
            Faces.clock(c, w, h, i, date, options, String(ink));
        if (family === "Calendar")
            Faces.calendar(c, w, h, i, date, events, String(ink));
        if (family === "Animations")
            Faces.cat(c, w, h, i, frame);
        if (family === "System")
            stats(c, p, w, h, i);
        if (family === "Weather")
            conditions(c, p, w, h, i);
    }
}
