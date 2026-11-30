pragma ComponentBehavior: Bound

import QtQuick
import Ryoku.Ui.Singletons
import "Singletons" as StageCfg

// One wallpaper's scene as the editor shows it: which mode it wears, what that
// mode still needs, and the one action that moves it forward. The toolbar's
// badge, the Scene page, the stage strip and X-ray all read this object, so
// they can never disagree about whether a wallpaper is live.
QtObject {
    id: scene

    property string wall: ""

    readonly property var backend: StageCfg.StageBackend
    readonly property var cfg: StageCfg.Config
    readonly property bool video: /\.(mp4|webm|mkv|mov)$/i.test(String(scene.wall || ""))
    readonly property string mode: scene.backend.effectFor(scene.wall)
    readonly property bool cutMode: scene.mode === "depth" || scene.mode === "parallax"
    readonly property var steps: scene.backend.stepsFor(scene.wall)
    readonly property var wallJob: scene.backend.jobFor(scene.wall)
    readonly property var sceneJob: scene.wallJob && scene.wallJob.kind === "scene" ? scene.wallJob : null
    readonly property var otherJob: scene.backend.job && !scene.wallJob ? scene.backend.job : null
    // Layer and other-mode results stay with the editor that owns them.
    readonly property var wallLast: {
        const result = scene.backend.lastFor(scene.wall);
        return result && result.kind === "scene" && result.mode === scene.mode ? result : null;
    }
    readonly property var neededModel: scene.neededModelForWork()
    readonly property bool downloading: !!scene.neededModel
        && (scene.neededModel.kind === "cut" ? scene.backend.installing : scene.backend.spatialInstalling)
    readonly property bool modelBusy: scene.backend.installing || scene.backend.removing
        || scene.backend.spatialInstalling || scene.backend.spatialRemoving

    // Set by "Download and bring to life": the download finishing starts the
    // run the person already asked for, so one press does both.
    property bool bringPending: false

    readonly property string phase: {
        if (scene.wall === "")
            return "none";
        if (scene.video)
            return "video";
        if (scene.mode === "off")
            return "plain";
        if (scene.wallJob)
            return scene.wallJob.state === "stopping" ? "stopping" : "working";
        if (scene.otherJob)
            return "elsewhere";
        if (scene.downloading)
            return "downloading";
        if (scene.neededModel)
            return "needModel";
        if (scene.wallLast && scene.wallLast.state === "failed")
            return "failed";
        if (scene.nothingGenerated())
            return "fresh";
        if (scene.backend.needsWorkFor(scene.wall))
            return "stale";
        return "live";
    }
    readonly property bool live: scene.phase === "live"
    readonly property bool cutReady: scene.cutMode && scene.backend.layerCountFor(scene.wall) > 0
        && scene.backend.subjectFor(scene.wall) !== ""

    // The job's place in its run, for a blade: steps finished plus half of
    // the one running.
    readonly property real progress: {
        const job = scene.wallJob;
        const count = job && Array.isArray(job.steps) ? job.steps.length : 0;
        if (count === 0)
            return 0;
        return Math.min(1, (Number(job.index || 0) + 0.5) / count);
    }

    readonly property var status: scene.statusFor(scene.phase)
    readonly property string headline: scene.headlineFor()
    readonly property string line: scene.lineFor()

    function modeLabel(value) {
        if (value === "depth") return I18n.tr("Depth");
        if (value === "parallax") return I18n.tr("Parallax");
        if (value === "spatial") return I18n.tr("Spatial");
        return I18n.tr("Plain");
    }

    function nothingGenerated() {
        if (scene.steps.length === 0)
            return true;
        for (var i = 0; i < scene.steps.length; i++)
            if (!scene.steps[i] || scene.steps[i].state !== "missing")
                return false;
        return true;
    }

    function spatialInstalled(id) {
        const model = scene.backend.spatialModelById(id);
        if (model && model.installed === true)
            return true;
        return scene.backend.spatialInstalled
            && String(scene.backend.spatialInstalledModel) === String(id);
    }

    function neededModelForWork() {
        for (var i = 0; i < scene.steps.length; i++) {
            const step = scene.steps[i] || {};
            if (step.state === "ready")
                continue;
            const id = String(step.want || "");
            if (!id || step.step === "fill")
                continue;
            const spatial = step.step === "depth";
            const installed = spatial ? scene.spatialInstalled(id) : scene.backend.cutModelInstalled(id);
            if (installed)
                continue;
            const model = spatial ? scene.backend.spatialModelById(id) : scene.backend.modelById(id);
            return {
                kind: spatial ? "spatial" : "cut",
                id: id,
                label: I18n.tr(String(model && (model.label || model.id) || id)),
                size: String(model && model.size || ""),
                licence: String(model && model.licence || "")
            };
        }
        return null;
    }

    function statusFor(phase) {
        if (phase === "plain")
            return { text: I18n.tr("Flat"), tone: "plain", glyph: "" };
        if (phase === "video")
            return { text: I18n.tr("Video"), tone: "plain", glyph: "movie" };
        if (phase === "working") {
            const job = scene.wallJob;
            const count = job && Array.isArray(job.steps) ? job.steps.length : 0;
            return { text: count > 1
                    ? I18n.tr("Working %1/%2").arg(Math.min(count, Number(job.index || 0) + 1)).arg(count)
                    : I18n.tr("Working"),
                tone: "gold", glyph: "progress_activity" };
        }
        if (phase === "stopping")
            return { text: I18n.tr("Stopping"), tone: "amber", glyph: "stop_circle" };
        if (phase === "elsewhere")
            return { text: I18n.tr("Busy"), tone: "plain", glyph: "hourglass_top" };
        if (phase === "downloading")
            return { text: I18n.tr("Downloading"), tone: "gold", glyph: "download" };
        if (phase === "needModel")
            return { text: I18n.tr("Needs model"), tone: "amber", glyph: "download" };
        if (phase === "failed")
            return { text: I18n.tr("Couldn't finish"), tone: "jasper", glyph: "error" };
        if (phase === "fresh")
            return { text: I18n.tr("Not made yet"), tone: "amber", glyph: "auto_awesome" };
        if (phase === "stale")
            return { text: I18n.tr("Needs update"), tone: "amber", glyph: "update" };
        if (phase === "live")
            return { text: I18n.tr("Live"), tone: "gold", glyph: "motion_photos_on" };
        return { text: "", tone: "plain", glyph: "" };
    }

    function headlineFor() {
        switch (scene.phase) {
        case "plain": return I18n.tr("This wallpaper is flat");
        case "video": return I18n.tr("Not available for video wallpapers");
        case "working":
            return scene.wallJob && scene.wallJob.kind === "layer"
                ? I18n.tr("Cutting a new layer") : I18n.tr("Bringing it to life");
        case "stopping": return I18n.tr("Stopping");
        case "elsewhere": return I18n.tr("Busy with another wallpaper");
        case "downloading": return I18n.tr("Downloading the model");
        case "needModel": return I18n.tr("%1 needs one download").arg(scene.modeLabel(scene.mode));
        case "failed": return I18n.tr("Couldn't finish");
        case "fresh": return I18n.tr("Ready to bring to life");
        case "stale": return I18n.tr("Needs an update");
        case "live": return I18n.tr("%1 is live").arg(scene.modeLabel(scene.mode));
        }
        return "";
    }

    function lineFor() {
        switch (scene.phase) {
        case "plain":
            return I18n.tr("Pick Depth, Parallax or Spatial above to give it depth.");
        case "working": {
            const job = scene.wallJob;
            if (job && job.kind === "layer")
                return I18n.tr("Keep editing; the new layer arrives on its own.");
            const count = job && Array.isArray(job.steps) ? job.steps.length : 0;
            return I18n.tr("Step %1 of %2: %3. Keep editing; it finishes on its own.")
                .arg(Math.min(count, Number(job && job.index || 0) + 1)).arg(count)
                .arg(scene.backend.stepLabel(job && job.step));
        }
        case "stopping":
            return I18n.tr("Waiting for the model to stop. Force stop ends it right away.");
        case "elsewhere":
            return I18n.tr("Another wallpaper's job is running. Stop it here or wait for it.");
        case "downloading":
            return String((scene.neededModel && scene.neededModel.kind === "spatial"
                ? scene.backend.spatialProgress : scene.backend.progress) || I18n.tr("Starting download"));
        case "needModel":
            return I18n.tr("%1 does the work. Nothing runs until you press the button.")
                .arg(scene.neededModel ? scene.neededModel.label : I18n.tr("A model"));
        case "failed": {
            const detail = String(scene.wallLast && scene.wallLast.detail || "");
            return scene.backend.errorWords(scene.wallLast) + (detail ? "\n" + detail : "");
        }
        case "fresh":
            return I18n.tr("It takes a few seconds to a few minutes, depending on the model.");
        case "stale":
            return I18n.tr("Some steps are missing or were made with other settings.");
        case "live":
            if (scene.mode === "spatial")
                return I18n.tr("The picture is a 3D scene; each widget floats at its own depth.");
            if (scene.mode === "parallax")
                return I18n.tr("The cut drifts over a filled backdrop; widgets can sit behind it.");
            return I18n.tr("The subject is cut out; widgets can sit behind it.");
        }
        return "";
    }

    // The single button the readiness card offers for the phase.
    readonly property var action: {
        switch (scene.phase) {
        case "needModel":
            return { text: I18n.tr("Download and bring to life"),
                meta: scene.neededModel ? scene.neededModel.size : "",
                glyph: "download", kind: "gold", verb: "bring" };
        case "downloading":
            return { text: I18n.tr("Cancel download"), meta: "", glyph: "close", kind: "line", verb: "cancelDownload" };
        case "working":
            return { text: I18n.tr("Cancel"), meta: "", glyph: "close", kind: "line", verb: "cancel" };
        case "stopping":
            return { text: I18n.tr("Force stop"), meta: "", glyph: "stop", kind: "danger", verb: "force" };
        case "elsewhere":
            return { text: I18n.tr("Stop the other job"), meta: "", glyph: "stop", kind: "line", verb: "cancel" };
        case "failed":
            return { text: I18n.tr("Try again"), meta: "", glyph: "refresh", kind: "gold", verb: "retry" };
        case "fresh":
            return { text: I18n.tr("Bring to life"), meta: "", glyph: "auto_awesome", kind: "gold", verb: "generate" };
        case "stale":
            return { text: I18n.tr("Update"), meta: "", glyph: "update", kind: "gold", verb: "generate" };
        case "live":
            return { text: I18n.tr("Redo all"), meta: "", glyph: "refresh", kind: "line", verb: "redo" };
        }
        return null;
    }

    function act(verb) {
        switch (verb) {
        case "bring":
            scene.bringPending = true;
            scene.download();
            return;
        case "cancelDownload":
            scene.bringPending = false;
            if (scene.neededModel && scene.neededModel.kind === "spatial")
                scene.backend.cancelSpatialInstall();
            else
                scene.backend.cancelInstall();
            return;
        case "cancel":
            scene.backend.cancel();
            return;
        case "force":
            scene.backend.forceCancel();
            return;
        case "retry":
            if (!scene.backend.needsWorkFor(scene.wall))
                scene.backend.redo(String(scene.wallLast && scene.wallLast.step || ""), scene.wall);
            else
                scene.backend.generate(scene.wall);
            return;
        case "generate":
            scene.backend.generate(scene.wall);
            return;
        case "redo":
            scene.backend.redo("", scene.wall);
            return;
        }
    }

    function download() {
        const model = scene.neededModel;
        if (!model)
            return;
        if (model.kind === "spatial")
            scene.backend.installSpatialModel(model.id);
        else
            scene.backend.install(model.id);
    }

    function setMode(value) {
        if (!scene.video && scene.wall !== "")
            scene.backend.setEffect(value, scene.wall);
    }

    // The readiness line: the model first, then the backend's steps, each as
    // done, running, waiting, stale or needing a download.
    readonly property var rows: {
        const out = [];
        if (scene.mode === "off" || scene.video)
            return out;
        const spatial = scene.mode === "spatial";
        const needed = scene.neededModel;
        const pickedId = spatial ? scene.cfg.spatialModel : scene.cfg.cutModel(scene.mode);
        const picked = spatial ? scene.backend.spatialModelById(pickedId) : scene.backend.modelById(pickedId);
        out.push({
            key: "model",
            title: spatial ? I18n.tr("Depth model") : I18n.tr("Cut-out model"),
            detail: needed ? needed.label + (needed.licence ? " · " + needed.licence : "")
                : I18n.tr(String(picked && (picked.label || picked.id) || pickedId)),
            meta: needed ? needed.size : I18n.tr("ready"),
            state: needed ? (scene.downloading ? "run" : "need") : "done",
            indeterminate: true
        });
        const job = scene.sceneJob;
        for (var i = 0; i < scene.steps.length; i++) {
            const step = scene.steps[i] || {};
            const name = String(step.step || "");
            var state = "todo";
            if (job) {
                const sequence = Array.isArray(job.steps) ? job.steps : [];
                const at = sequence.indexOf(name);
                const current = Number(job.index || 0);
                state = at < 0 ? (step.state === "ready" ? "done" : "todo")
                    : at < current ? "done" : at === current ? "run" : "todo";
            } else if (step.state === "ready") {
                state = "done";
            } else if (step.state === "stale" || step.state === "outdated") {
                state = "stale";
            }
            out.push({
                key: name,
                title: name === "cut" ? I18n.tr("Cut the subject")
                    : name === "fill" ? I18n.tr("Fill the backdrop")
                    : name === "depth" ? I18n.tr("Depth map") : scene.backend.stepLabel(name),
                detail: step.state === "outdated" ? I18n.tr("Made with another model")
                    : step.state === "stale" ? I18n.tr("The wallpaper changed") : "",
                meta: "",
                state: state,
                indeterminate: true
            });
        }
        return out;
    }

    // What each mode card says beside its picture.
    function modeStatus(value) {
        if (value === scene.mode)
            return scene.status;
        if (value === "off")
            return { text: I18n.tr("Flat"), tone: "plain", glyph: "" };
        if (value === "spatial") {
            if (scene.backend.hasDepthFor(scene.wall))
                return { text: I18n.tr("Map ready"), tone: "jade", glyph: "check" };
            const id = scene.cfg.spatialModel;
            if (scene.spatialInstalled(id))
                return { text: I18n.tr("Model ready"), tone: "plain", glyph: "" };
            const model = scene.backend.spatialModelById(id);
            return { text: String(model && model.size || I18n.tr("Download")), tone: "amber", glyph: "download" };
        }
        const hasCut = scene.backend.subjectFor(scene.wall) !== "";
        const hasFill = scene.backend.backgroundFor(scene.wall) !== "";
        if (hasCut && (value === "depth" || hasFill))
            return { text: I18n.tr("Cut ready"), tone: "jade", glyph: "check" };
        const id = scene.cfg.cutModel(value);
        if (scene.backend.cutModelInstalled(id))
            return { text: I18n.tr("Model ready"), tone: "plain", glyph: "" };
        const model = scene.backend.modelById(id);
        return { text: String(model && model.size || I18n.tr("Download")), tone: "amber", glyph: "download" };
    }

    // The download's exit triggers a catalogue recheck; the run starts only
    // once that recheck says the model is here, and is dropped if it is not.
    property bool awaitingRecheck: false
    readonly property Connections finishBring: Connections {
        target: scene.backend
        function onInstallingChanged() { scene.downloadEnded(); }
        function onSpatialInstallingChanged() { scene.downloadEnded(); }
        function onModelsChanged() { scene.recheckLanded(); }
        function onSpatialModelsChanged() { scene.recheckLanded(); }
    }
    function downloadEnded() {
        if (scene.bringPending && !scene.backend.installing && !scene.backend.spatialInstalling)
            scene.awaitingRecheck = true;
    }
    function recheckLanded() {
        if (!scene.bringPending || !scene.awaitingRecheck)
            return;
        scene.awaitingRecheck = false;
        scene.bringPending = false;
        if (!scene.neededModel)
            scene.backend.generate(scene.wall);
    }
}
