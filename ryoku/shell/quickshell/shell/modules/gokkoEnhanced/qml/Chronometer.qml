pragma Singleton
import QtQuick
import Quickshell

Singleton {
    id: root
    property int timerMinutes: Preferences.get("minutes")
    property double finish: 0
    property double started: 0
    property double saved: 0
    property double now: Date.now()
    property double focusLeft: 0
    property double focusStarted: 0
    property bool focusRunning: false
    property bool breakStage: false
    property string sessionDay: Qt.formatDate(new Date(), "yyyy-MM-dd")
    property int sessions: 0
    property int focusSeconds: 0
    readonly property int focusDuration: breakStage ? Preferences.get("breakMinutes") * 60 : Preferences.get("minutes") * 60
    readonly property int focusRemaining: Math.max(0, Math.ceil(focusRunning ? focusLeft - (now - focusStarted) / 1000 : focusLeft || focusDuration))
    function loadTotals(){
        const record=Preferences.data.focus
        if(record?.day===sessionDay){sessions=record.sessions;focusSeconds=record.seconds}
    }
    Component.onCompleted:loadTotals()
    Connections {
        target:Preferences
        function onReadyChanged(){if(Preferences.ready)root.loadTotals()}
    }
    function skip(){
        focusRunning=false
        focusLeft=0
        breakStage=!breakStage
    }
    function resetDaily() {
        const day = Qt.formatDate(new Date(), "yyyy-MM-dd");
        if (day !== sessionDay) {
            sessionDay = day;
            sessions = 0;
            focusSeconds = 0;
        }
    }
    SystemClock { precision: SystemClock.Minutes; onDateChanged: root.resetDaily() }
    function focusToggle() {
        resetDaily();
        now = Date.now();
        if (focusRunning) {
            focusLeft = focusRemaining;
            focusRunning = false;
        } else {
            if (focusLeft <= 0) focusLeft = focusDuration;
            focusStarted = now;
            focusRunning = true;
        }
    }
    function focusReset() {
        focusRunning = false;
        breakStage = false;
        focusLeft = 0;
    }
    signal expired
    readonly property string remaining: format(finish ? finish - now : timerMinutes * 60000)
    readonly property string elapsed: format(saved + (started ? now - started : 0))
    function format(ms) {
        const s = Math.max(0, Math.ceil(ms / 1000));
        return Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0");
    }
    function toggle() {
        now = Date.now();
        finish = finish ? 0 : now + Math.max(1,timerMinutes) * 60000;
    }
    function stop() {
        focusReset();
        finish = 0;
        started = 0;
        saved = 0;
    }
    function watch() {
        now = Date.now();
        if (started) {
            saved += now - started;
            started = 0;
        } else
            started = now;
    }
    Timer {
        interval: 1000
        running: !!root.finish || !!root.started || root.focusRunning
        repeat: true
        onTriggered: {
            root.now = Date.now();
            root.resetDaily();
            if (root.focusRunning && root.focusRemaining <= 0) {
                if (!root.breakStage) {
                    root.sessions++;
                    root.focusSeconds += root.focusDuration;
                    Preferences.save(Object.assign({},Preferences.data,{focus:{day:root.sessionDay,sessions:root.sessions,seconds:root.focusSeconds}}));
                }
                root.focusRunning = false;
                root.breakStage = !root.breakStage;
                root.focusLeft = 0;
                root.expired();
            }
            if (root.finish && root.now >= root.finish) {
                root.finish = 0;
                root.expired();
            }
        }
    }
}
