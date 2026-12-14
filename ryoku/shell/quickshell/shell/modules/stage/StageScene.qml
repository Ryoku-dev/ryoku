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
    property bool quickControls: false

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
        if (!result || result.kind !== "scene" || result.mode !== scene.mode)
            return null;
        if (result.step && !scene.steps.some(step => step.step === result.step
                && (!step.want || !result.model || step.want === result.model)))
            return null;
        return result;
    }
    // Wait for the daemon's plan to catch up to a just-changed model before
    // offering Generate. A click must match the names and sizes on screen.
    readonly property bool planReady: scene.steps.length > 0
        && scene.steps.every(step => {
            if (step.step === "cut")
                return step.want === scene.cfg.cutModel(scene.mode)
                    && !!step.wantMatting === scene.cfg.cutMatting(scene.mode);
            return step.step !== "depth" || step.want === scene.cfg.spatialModel;
        }) && (scene.mode !== "parallax" || scene.steps.some(s => s.step === "depth") === scene.cfg.depthBackdrop)
    readonly property bool repair: scene.wallLast?.state === "failed"
        && ["runtime-missing", "model-missing"].includes(scene.wallLast.error)
        && ["cut", "depth"].includes(scene.wallLast.step)
    readonly property var missing: scene.missingModels(false)
    readonly property bool downloading: scene.backend.installing || scene.backend.spatialInstalling
    readonly property bool modelBusy: scene.downloading || scene.backend.removing || scene.backend.spatialRemoving

    // Changing the wallpaper under an open editor withdraws the queued run.
    // Closing the editor itself leaves an explicitly requested run intact.
    property string previousWall: ""
    onWallChanged: {
        if (scene.backend.pending?.wall === scene.previousWall)
            scene.backend.pending = null;
        scene.previousWall = scene.wall;
    }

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
        if (!scene.planReady || !scene.backend.checked || scene.backend.spatialChecking && !scene.backend.spatialModels.length)
            return "checking";
        if (scene.missing.length)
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

    function missingModels(redo) {
        const result = [];
        for (var i = 0; i < scene.steps.length; i++) {
            const step = scene.steps[i] || {};
            const repairStep = scene.repair && step.step === scene.wallLast.step;
            if (!redo && step.state === "ready" && !repairStep)
                continue;
            const id = String(step.want || "");
            if (!id || step.step === "fill")
                continue;
            const spatial = step.step === "depth";
            const installed = spatial ? scene.spatialInstalled(id) : scene.backend.cutModelInstalled(id);
            if (installed && !repairStep)
                continue;
            const model = spatial ? scene.backend.spatialModelById(id) : scene.backend.modelById(id);
            result.push({
                kind: spatial ? "spatial" : "cut",
                id: id,
                label: I18n.tr(String(model && (model.label || model.id) || id)),
                size: String(model && model.size || ""),
                licence: String(model && model.licence || "")
            });
        }
        return result;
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
        case "none": return I18n.tr("Choose a wallpaper first");
        case "checking": return I18n.tr("Checking models");
        case "plain": return I18n.tr("Choose a wallpaper effect");
        case "video": return I18n.tr("Not available for video wallpapers");
        case "working":
            return scene.wallJob && scene.wallJob.kind === "layer"
                ? I18n.tr("Cutting a new layer") : scene.backend.stepLabel(scene.wallJob.step);
        case "stopping": return I18n.tr("Stopping");
        case "elsewhere": return I18n.tr("Busy with another wallpaper");
        case "downloading": return I18n.tr("Downloading the model");
        case "needModel": return I18n.tr("Download models");
        case "failed": return I18n.tr("Couldn't finish");
        case "fresh": return I18n.tr("Ready to generate");
        case "stale": return I18n.tr("Needs an update");
        case "live": return I18n.tr("%1 is live").arg(scene.modeLabel(scene.mode));
        }
        return "";
    }

    function description(value) {
        if (value === "depth")
            return I18n.tr("Cut out the subject so widgets can sit behind it.");
        if (value === "parallax")
            return I18n.tr("Move the subject and background separately with the pointer or music.");
        if (value === "spatial")
            return I18n.tr("Move through the whole picture with a 3D camera.");
        return I18n.tr("Keep the picture still with widgets on top.");
    }

    function lineFor() {
        switch (scene.phase) {
        case "none":
        case "video":
            return I18n.tr("Choose a still picture to use wallpaper effects.");
        case "plain":
            return I18n.tr("Pick a look for this wallpaper. You decide when to download models and generate the effect.");
        case "working":
            return scene.headline;
        case "stopping":
            return I18n.tr("Waiting for the model to stop. Force stop ends it right away.");
        case "elsewhere":
            return I18n.tr("Another wallpaper is processing. You can keep editing.");
        case "checking":
            return scene.headline;
        case "downloading": {
            const spatial = scene.backend.spatialInstalling;
            const id = spatial ? scene.backend.spatialInstallingModel : scene.backend.installingModel;
            const label = scene.backend.modelLabel(spatial ? "depth" : "cut", id);
            const request = scene.backend.pending;
            if (scene.backend.verifyingCut || scene.backend.verifyingSpatial)
                return I18n.tr("Verifying %1…").arg(label);
            if (request && request.total > 1)
                return I18n.tr("Installing %1 of %2 · %3")
                    .arg(request.total - request.queue.length + 1).arg(request.total).arg(label);
            return I18n.tr("Installing %1…").arg(label);
        }
        case "needModel":
            return scene.repair ? scene.backend.errorWords(scene.wallLast) : scene.description(scene.mode);
        case "failed": {
            const detail = String(scene.wallLast && scene.wallLast.detail || "");
            return scene.backend.errorWords(scene.wallLast) + (detail ? "\n" + detail : "");
        }
        case "stale":
            return I18n.tr("Update the effect to use the new picture or settings.");
        default:
            return scene.description(scene.mode);
        }
    }

    // The single button the readiness card offers for the phase.
    readonly property var action: {
        switch (scene.phase) {
        case "needModel":
            return { text: scene.repair ? I18n.tr("Repair & retry") : I18n.tr("Download & generate"),
                glyph: "download", kind: "gold", verb: "bring" };
        case "downloading":
            return { text: I18n.tr("Cancel download"), glyph: "close", kind: "line", verb: "cancelDownload" };
        case "working":
            return { text: I18n.tr("Cancel"), glyph: "close", kind: "line", verb: "cancel" };
        case "stopping":
            return { text: I18n.tr("Force stop"), glyph: "stop", kind: "danger", verb: "force" };
        case "elsewhere":
            return { text: I18n.tr("Stop the other job"), glyph: "stop", kind: "line", verb: "cancel" };
        case "failed":
            return { text: I18n.tr("Try again"), glyph: "refresh", kind: "gold", verb: "retry" };
        case "fresh":
            return { text: scene.mode === "depth" ? I18n.tr("Cut out subject")
                    : scene.mode === "spatial" ? I18n.tr("Build depth map") : I18n.tr("Generate parallax"),
                glyph: "auto_awesome", kind: "gold", verb: "generate" };
        case "stale":
            return { text: I18n.tr("Update"), glyph: "update", kind: "gold", verb: "generate" };
        case "live":
            return { text: scene.missingModels(true).length ? I18n.tr("Download & redo") : I18n.tr("Regenerate"),
                glyph: "refresh", kind: "line", verb: "redo" };
        }
        return null;
    }

    function act(verb) {
        switch (verb) {
        case "bring":
            scene.startDownloads(false);
            return;
        case "cancelDownload":
            if (scene.backend.spatialInstalling)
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
            scene.startDownloads(true);
            return;
        }
    }

    function startDownloads(redo) {
        if (!scene.planReady || scene.modelBusy || scene.backend.busy || !scene.wall || scene.mode === "off" || scene.video)
            return;
        const queue = scene.missingModels(redo);
        if (!queue.length) {
            if (redo) scene.backend.redo("", scene.wall);
            return;
        }
        // Refresh only the failed step of an otherwise complete scene.
        const refreshStep = redo ? "" : scene.repair && !scene.backend.needsWorkFor(scene.wall)
            ? scene.wallLast.step : null;
        scene.backend.queueDownloads(scene.wall, queue, refreshStep);
    }

    function setMode(value) {
        if (!scene.video && scene.wall !== "" && value !== scene.mode && !scene.wallJob) {
            if (scene.backend.pending?.wall === scene.wall)
                scene.backend.pending = null;
            scene.backend.setEffect(value, scene.wall);
        }
    }

    // Details are available without pushing the controls below the fold.
    readonly property var rows: {
        const out = [];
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
            const download = scene.missing.find(m => m.id === step.want);
            if (download && !job)
                state = "need";
            out.push({
                key: name,
                title: name === "cut" ? I18n.tr("Cut the subject")
                    : name === "fill" ? I18n.tr("Fill the backdrop")
                    : name === "depth" ? I18n.tr("Depth map") : scene.backend.stepLabel(name),
                detail: download ? download.label
                    : step.state === "outdated" ? I18n.tr("Made with another model")
                    : step.state === "stale" ? I18n.tr("The wallpaper changed") : "",
                state: state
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
        const needsMap = value === "parallax" && scene.cfg.depthBackdrop && !scene.backend.hasDepthFor(scene.wall);
        if (hasCut && (value === "depth" || hasFill && !needsMap))
            return { text: I18n.tr("Cut ready"), tone: "jade", glyph: "check" };
        const id = scene.cfg.cutModel(value);
        if (needsMap && !scene.spatialInstalled(scene.cfg.spatialModel)) {
            const map = scene.backend.spatialModelById(scene.cfg.spatialModel);
            return { text: scene.backend.cutModelInstalled(id) && map ? map.size : I18n.tr("Needs models"),
                tone: "amber", glyph: "download" };
        }
        if (scene.backend.cutModelInstalled(id))
            return { text: I18n.tr("Model ready"), tone: "plain", glyph: "" };
        const model = scene.backend.modelById(id);
        return { text: String(model && model.size || I18n.tr("Download")), tone: "amber", glyph: "download" };
    }
}
