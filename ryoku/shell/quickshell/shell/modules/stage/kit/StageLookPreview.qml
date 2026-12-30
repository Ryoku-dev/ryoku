import QtQuick
import Lithic
import Ryoku.Ui
import "../../visualizer" as Viz

// A visualizer look drawn by the desktop's own renderer (SpectrumField, or
// AuraField for the edge field), fed a made-up beat instead of cava, so a
// tile shows the real look rather than a sketch of it. It moves only while
// `running`; stopped, it holds one representative frame.
Item {
    id: preview

    property string look: "bars"
    property bool running: false
    property bool lit: false
    // Optional per-instance knobs; the look's defaults otherwise.
    property string shape: "rounded"
    property real thickness: 0.58
    property int segments: 10
    property real glow: 0.6

    readonly property bool aura: preview.look === "aura"
    readonly property bool stars: preview.look === "stars"
    readonly property bool field: preview.aura || preview.stars
    readonly property int bandCount: 24
    property real time: 2.4
    property real spin: 0

    // Eight stops from quiet ink to the accent, so the tile wears the
    // reader's colours in every style.
    readonly property var ramp: {
        const low = preview.lit ? Lithic.mix(Lithic.fg2, Lithic.gold, 0.35) : Lithic.fg3;
        const high = preview.lit ? Lithic.gold : Lithic.fg;
        const out = [];
        for (let i = 0; i < 8; ++i)
            out.push(Lithic.mix(low, high, i / 7));
        return out;
    }

    // A beat: a slow swell, a kick every 0.6 s, and treble shimmer on top.
    readonly property real kick: Math.pow(Math.max(0, Math.cos(preview.time * Math.PI / 0.6)), 6)
    readonly property var levels: {
        const out = [];
        const t = preview.time;
        for (let i = 0; i < preview.bandCount; ++i) {
            const x = i / (preview.bandCount - 1);
            const body = 0.32 + 0.3 * Math.sin(t * 1.3 + x * 5.2) * Math.sin(t * 0.7 + x * 2.1);
            const bass = preview.kick * Math.max(0, 1 - x * 2.2) * 0.45;
            const shimmer = 0.12 * Math.abs(Math.sin(t * 6.1 + i * 1.7));
            out.push(Math.max(0.04, Math.min(1, body + bass + shimmer)));
        }
        return out;
    }
    readonly property real energy: 0.35 + preview.kick * 0.5

    Timer {
        interval: 33
        repeat: true
        running: preview.running && preview.visible && !Lithic.reduceMotion
        onTriggered: {
            preview.time += interval / 1000;
            preview.spin = (preview.spin + 0.6) % 360;
        }
    }

    SpectrumField {
        anchors.fill: parent
        visible: !preview.field
        levels: preview.levels
        peaks: preview.levels
        energy: preview.energy
        fade: 1
        ramp: preview.ramp
        style: preview.look
        shape: preview.shape
        thickness: preview.thickness
        segments: preview.segments
        glow: preview.glow
        boxX: 0.06
        boxY: 0.1
        boxW: 0.88
        boxH: 0.8
        grow: preview.look === "curtain" ? "down" : "up"
        spin: preview.spin
    }

    AuraField {
        anchors.fill: parent
        visible: preview.aura
        active: preview.aura
        bands: preview.levels
        peaks: preview.levels
        energy: preview.energy
        pulse: preview.kick
        onset: preview.kick
        phase: preview.time
        edges: ["left", "right", "top", "bottom"]
        depth: Math.max(8, Math.min(preview.width, preview.height) * 0.3)
        cornerRadius: 6
        primaryColor: preview.ramp[2]
        secondaryColor: preview.ramp[5]
        tertiaryColor: preview.ramp[7]
    }

    Viz.Starfield {
        anchors.fill: parent
        visible: preview.stars
        active: preview.stars
        demo: preview.running
        musicActive: preview.running
        dark: false
        frozen: false
        reduceMotion: Lithic.reduceMotion
        fps: 30
        bloom: preview.glow
        brightness: preview.running ? 1.0 : 1.5
        glow: 1.35
        constellations: "random"
        drift: 0.6
        shooting: 0.6
        density: 1.0
        haze: false
        levels: preview.levels
        energy: preview.energy
        fade: 1
        starColor: preview.ramp[7]
        accentColor: preview.ramp[3]
    }
}
