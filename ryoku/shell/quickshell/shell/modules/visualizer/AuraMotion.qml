pragma ComponentBehavior: Bound
import QtQuick
import Ryoku.Ui
import "Singletons"

// The `aura` look's motion: the shared cava bands folded into twelve sectors and
// followed with the organic field's asymmetric attack/release, plus the peaks
// that ride them, the beat pulse, the transient onset and the phase that turns
// the current. AuraField paints from what this hands it and knows no audio.
//
// The aura twin of Motion: one Timer rather than vsync, reduced while releasing
// into the opted-in idle field and stopped once that field is still. The same
// adaptive tier applies under load.
Item {
    id: motion

    required property VizItem cfg
    property bool active: true
    // While the Stage Editor frames the desktop, silence plays a made-up beat
    // instead of resting, so the field visibly moves while it is placed.
    property bool demo: false

    readonly property int sectors: 12

    // --- outputs, straight into AuraField ---------------------------------
    property var bands: []
    property var peaks: []
    property real energy: 0
    property real pulse: 0
    property real onset: 0
    property real phase: 0

    // eased sector values from the frame before this one, so the follow filter
    // has something to move from.
    property var held: []
    property real prevEnergy: 0
    property real activity: 0
    property real dt: 1 / 30

    // --- budget ------------------------------------------------------------
    property real govOverrun: 1
    property int govTier: 0
    property real govSince: 0
    readonly property bool govOn: Config.adaptive
    readonly property int fps: {
        if (!motion.govOn || motion.govTier === 0)
            return Config.fps;
        return motion.govTier === 1 ? Math.min(Config.fps, 30) : Math.min(Config.fps, 24);
    }

    // The rates the organic field uses, scaled by smoothing and by the user's
    // attack and release: a transient snaps up, everything else sinks gently.
    readonly property real smooth08: motion.cfg.smoothing * 8
    readonly property real attackRate: 24 * motion.cfg.auraAttack
        / (1 + motion.smooth08 * 0.22)
    readonly property real releaseRate: 8 * motion.cfg.auraRelease
        / (1 + motion.smooth08 * 0.20)
    readonly property real energyAttack: 12 * motion.cfg.auraAttack
        / (1 + motion.smooth08 * 0.18)
    readonly property real energyRelease: 3.2 * motion.cfg.auraRelease
        / (1 + motion.smooth08 * 0.16)

    readonly property bool sourceSounding: !Spectrum.silent
    readonly property bool sounding: motion.sourceSounding || motion.activity > 0.02
    readonly property bool frozen: Performance.visualizerFrozen
    readonly property bool hardFrozen: Performance.visualizerHardFrozen
    readonly property bool demoing: motion.demo && !motion.sourceSounding && !motion.hardFrozen
    property real demoTime: 0
    readonly property bool ambient: motion.cfg.idleWave && !motion.hardFrozen
    readonly property real fade: motion.ambient ? 1
        : Math.max(0, Math.min(1, (motion.activity - 0.02) / 0.25))
    property bool idleSettled: false
    readonly property bool animating: motion.sourceSounding || motion.demoing || motion.activity > 0.02
        || motion.energy > 0.004 || (motion.ambient && !motion.idleSettled)
    // The preview beat as a 32-band spectrum: a swell, a bass kick every 0.6 s
    // and treble shimmer.
    function demoLevels() {
        var t = motion.demoTime;
        var kick = Math.pow(Math.max(0, Math.cos(t * Math.PI / 0.6)), 6);
        var out = new Array(32);
        for (var i = 0; i < 32; i++) {
            var x = i / 31;
            out[i] = Math.max(0.03, Math.min(1, 0.3 + 0.28 * Math.sin(t * 1.3 + x * 5.2) * Math.sin(t * 0.7 + x * 2.1)
                + kick * Math.max(0, 1 - x * 2.2) * 0.45 + 0.1 * Math.abs(Math.sin(t * 6.1 + i * 1.7))));
        }
        return out;
    }

    Timer {
        id: ticker
        interval: Math.round(1000 / (motion.sourceSounding || motion.demoing ? motion.fps : Math.max(20, motion.fps / 2)))
        running: motion.active && Config.enabled && motion.animating
        repeat: true
        property real last: 0
        // A stop leaves `last` stale: the first tick after a hard freeze or
        // inactive surface would otherwise clock the whole frozen span as one
        // frame and spike the governor. Reseed that first tick.
        onRunningChanged: if (!ticker.running) ticker.last = 0;
        onTriggered: {
            var now = Date.now();
            var raw = ticker.last > 0 ? (now - ticker.last) / 1000 : ticker.interval / 1000;
            ticker.last = now;
            if (motion.govOn)
                motion.governor(raw, ticker.interval / 1000);
            motion.tick(Math.min(0.05, raw));
        }
    }

    // Climb and descend tiers on a slow average of the overrun, with a dwell, so
    // a single hitch never trips a change and the tier cannot oscillate.
    function governor(raw, asked) {
        // A gap far past the asked interval is a resume, not sustained overrun:
        // counting it would trip a tier the instant animation restarts.
        if (raw > asked * 4)
            return;
        var ratio = Math.min(3, asked > 0 ? raw / asked : 1);
        motion.govOverrun += (ratio - motion.govOverrun) * 0.1;
        var now = Date.now();
        if (now - motion.govSince < 2500)
            return;
        if (motion.govOverrun > 1.6 && motion.govTier < 2) {
            motion.govTier += 1;
            motion.govSince = now;
        } else if (motion.govOverrun < 1.15 && motion.govTier > 0) {
            motion.govTier -= 1;
            motion.govSince = now;
        }
    }

    function tick(dt) {
        motion.dt = dt;
        var goal = motion.sourceSounding || motion.demoing ? 1 : 0;
        if (goal > 0)
            motion.idleSettled = false;
        if (motion.demoing)
            motion.demoTime += dt;
        motion.activity += (goal - motion.activity)
            * (1 - Math.exp(-dt / (goal > motion.activity ? 0.05 : 1.1)));

        var source = motion.demoing ? motion.demoLevels()
            : motion.frozen && Spectrum.placementHolds === 0 ? [] : Spectrum.levels;
        var driven = new Array(source.length);
        for (var s = 0; s < source.length; s++)
            driven[s] = Math.min(1, Math.pow(Math.max(0, source[s]), 0.72) * motion.cfg.gain);
        var shaped = AuraMath.applyProfile(driven,
                                           motion.cfg.auraProfile,
                                           motion.cfg.auraAccent);
        var raw = AuraMath.sectors(shaped);
        var eased = new Array(motion.sectors);
        for (var i = 0; i < motion.sectors; i++) {
            var from = (motion.held && i < motion.held.length) ? motion.held[i] : 0;
            eased[i] = AuraMath.follow(from, raw[i], dt,
                                       motion.attackRate, motion.releaseRate);
        }
        motion.held = eased;

        // one contrast pass over the frame's own spread, and the weighted energy.
        var f = AuraMath.frame(eased);
        motion.bands = f.levels;

        // Peaks trail the live sectors and only fall: a hit stays drawn as the
        // crest moves past it.
        var pk = motion.peaks;
        var np = new Array(motion.sectors);
        var peakRate = 2.1 * motion.cfg.auraRelease / (1 + motion.smooth08 * 0.14);
        for (var p = 0; p < motion.sectors; p++) {
            var pc = (pk && p < pk.length) ? pk[p] - dt * peakRate : 0;
            np[p] = f.levels[p] > pc ? f.levels[p] : Math.max(0, pc);
        }
        motion.peaks = np;

        motion.energy = AuraMath.follow(motion.energy, f.energy, dt,
                                        motion.energyAttack, motion.energyRelease);
        var rise = Math.max(0, motion.energy - motion.prevEnergy);
        motion.prevEnergy = motion.energy;
        motion.onset = AuraMath.follow(motion.onset, Math.min(1, rise * 7.5), dt, 28, 4.8);

        // The pulse follows sustained bass and transients, deliberately quicker
        // than the field's own envelope, so the current reads as musical instead
        // of merely wobbling.
        var bass = Math.max(f.levels[0] || 0, f.levels[1] || 0);
        motion.pulse = AuraMath.follow(motion.pulse,
            Math.min(1, bass * 0.72 + motion.energy * 0.42 + motion.onset * 0.88),
            dt, 18, 5.2);

        if (motion.sourceSounding || motion.demoing || (motion.ambient && !motion.idleSettled))
            motion.phase = (motion.phase + dt * motion.cfg.auraMotionSpeed
                * (0.055 + (motion.ambient ? motion.cfg.auraIdleMotion : 0) * 0.035
                   + motion.energy * 0.075 + motion.onset * 0.12)) % 1;

        var maxBand = 0;
        for (var b = 0; b < f.levels.length; b++)
            maxBand = Math.max(maxBand, f.levels[b]);
        if (!motion.sourceSounding && !motion.demoing && motion.activity < 0.003
                && motion.energy < 0.002 && motion.pulse < 0.002
                && motion.onset < 0.002 && maxBand < 0.002)
            motion.idleSettled = true;
    }

    // A stopped Timer must leave a resting field behind, not the last frame of
    // the music.
    onAnimatingChanged: if (!motion.animating) {
        motion.energy = 0;
        motion.pulse = 0;
        motion.onset = 0;
        motion.peaks = [];
        motion.held = [];
    }

    onHardFrozenChanged: if (motion.hardFrozen) {
        motion.activity = 0;
        motion.energy = 0;
        motion.prevEnergy = 0;
        motion.pulse = 0;
        motion.onset = 0;
        motion.bands = [];
        motion.peaks = [];
        motion.held = [];
    }

    onAmbientChanged: motion.idleSettled = false

    // Turning the governor off must not leave a stale cap latched: re-enabling
    // adaptive quality starts clean at the full frame rate.
    onGovOnChanged: if (!motion.govOn) {
        motion.govTier = 0;
        motion.govOverrun = 1;
    }
}
