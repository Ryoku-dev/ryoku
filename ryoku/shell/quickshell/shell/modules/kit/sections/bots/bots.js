// What a Ryoni snapshot says about the bots: what waits for the owner, what
// each bot is doing and what comes next. Every field newer than the first
// engine may be missing and reads as empty. Words are QML's (translated).

var HOME = "home";
var CONTROLLER = "controller";
// the characters Ryoni draws; a portrait for each ships in portraits/
var CHARACTERS = ["crown", "cloud", "brain", "rocket", "sprout", "chat", "barbell", "star", "bunny", "magnifier", "mug", "witch-hat",
    "book", "shield", "ghost", "lightbulb", "camera", "bull", "paint-brush", "controller", "palette", "cat", "egg", "watering-can"];
var DEFAULTS = { controller: "crown", "demo:disk": "cloud", "demo:memory": "brain", "demo:updates": "rocket", "demo:focus": "sprout" };

// A bot with no saved character gets the one Ryoni derives from its id, so it
// looks the same in both places.
function portrait(bot) {
    if (CHARACTERS.indexOf(bot.character) >= 0)
        return bot.character;
    if (DEFAULTS[bot.id])
        return DEFAULTS[bot.id];
    var hash = 0;
    for (var i = 0; i < bot.id.length; i++)
        hash = (Math.imul(hash, 31) + bot.id.charCodeAt(i)) >>> 0;
    return CHARACTERS[1 + hash % (CHARACTERS.length - 1)];
}

function byId(list, id) {
    return (list || []).find(function(item) { return item.id === id; });
}

function latestRuns(workspace) {
    var out = {};
    (workspace.runs || []).forEach(function(run) {
        if (!out[run.taskId] || run.at > out[run.taskId].at)
            out[run.taskId] = run;
    });
    return out;
}

function newest(a, b) {
    return b.at - a.at;
}

// needs: Ryoni's own inbox rules (desktop/src/lib/inbox.ts), most urgent first.
// Team assignments stay out, Controller reviews those.
function needs(workspace, approvals) {
    if (!workspace)
        return [];
    var latest = latestRuns(workspace), failed = [], asking = [], review = [];
    (workspace.tasks || []).forEach(function(task) {
        if (task.assignment || ["done", "canceled", "working"].indexOf(task.status) >= 0)
            return;
        var run = latest[task.id];
        if (run && run.failed && !run.seen)
            failed.push({ kind: "failed", id: run.id, at: run.at, botId: task.botId, threadId: run.threadId, task: task, run: run });
        else if (task.flow && task.flow.stage === "ask")
            asking.push({ kind: "question", id: task.id, at: task.flow.log[task.flow.log.length - 1].at, botId: task.botId, threadId: task.threadId || "", task: task });
        else if (task.status === "review")
            review.push({ kind: "review", id: task.id, at: run ? run.at : 0, botId: task.botId, threadId: run ? run.threadId : task.threadId || "", task: task, run: run });
    });
    var asked = (approvals || []).map(function(approval) {
        var origin = approval.origin || {};
        var thread = origin.kind === "bot" ? byId(workspace.threads, origin.id) : undefined;
        return { kind: "approval", id: approval.id, at: 0, botId: thread ? thread.botId : "", threadId: origin.id || "", approval: approval };
    });
    var goals = (workspace.goals || []).filter(function(goal) {
        return goal.status === "paused" && goal.reason && goal.reason !== "Paused by owner";
    }).map(function(goal) {
        return { kind: "goal", id: goal.id, at: 0, botId: "", threadId: "", goal: goal };
    });
    return asked.concat(asking.sort(newest), failed.sort(newest), goals, review.sort(newest));
}

// running: every turn under way, a bot's own and a team's.
function running(workspace, active) {
    if (!workspace)
        return [];
    var own = (workspace.threads || []).filter(function(thread) { return (active || []).indexOf(thread.id) >= 0; }).map(function(thread) {
        var task = (workspace.tasks || []).find(function(item) { return item.running && item.running.threadId === thread.id; });
        var last = (thread.messages || [])[(thread.messages || []).length - 1];
        return { id: thread.id, botId: thread.botId, threadId: thread.id, task: task, at: task ? task.running.at : last ? last.at : 0 };
    });
    return own.concat((workspace.teams || []).filter(function(team) { return team.current; }).map(function(team) {
        return { id: team.id, botId: team.current.botId, threadId: "", task: byId(workspace.tasks, team.current.taskId), at: team.current.startedAt };
    }));
}

function upcoming(workspace) {
    return ((workspace || {}).routines || []).filter(function(routine) {
        return routine.nextAt && !routine.paused && !routine.completed;
    }).map(function(routine) {
        return { id: routine.id, at: routine.nextAt, botId: routine.botId, task: byId(workspace.tasks, routine.taskId) };
    }).sort(function(a, b) { return a.at - b.at; });
}

// fleet: one row per bot. state: needs | working | paused | scheduled | ready.
// An approval stops the turn, so it outranks Working; other news does not.
function fleet(workspace, waiting, turns, next) {
    return ((workspace || {}).bots || []).map(function(bot) {
        function mine(item) { return item.botId === bot.id; }
        var need = waiting.filter(mine), turn = turns.find(mine), timer = next.find(mine);
        var blocked = need.length > 0 && need[0].kind === "approval";
        return {
            id: bot.id, name: bot.name, job: bot.jobTitle || "", purpose: bot.purpose || "", portrait: portrait(bot),
            paused: bot.paused === true, waiting: need.length, need: need[0] || null, turn: turn || null, timer: timer || null,
            state: blocked ? "needs" : turn ? "working" : need.length > 0 ? "needs" : bot.paused ? "paused" : timer ? "scheduled" : "ready"
        };
    });
}

var RANK = { review: 1, waiting: 2, planned: 3, working: 3, done: 4 };

// tasks: a bot's work in the order it matters, the last few finished ones at
// the end. failed is the last run's, until the owner has seen it.
function tasks(workspace, botId) {
    var latest = latestRuns(workspace);
    var rows = (workspace.tasks || []).filter(function(task) {
        return task.botId === botId && task.status !== "canceled";
    }).map(function(task) {
        var run = latest[task.id];
        return Object.assign({}, task, {
            at: run ? run.at : 0, team: !!task.assignment,
            failed: !!(run && run.failed && !run.seen) && task.status !== "done" && !task.running, resultThread: run ? run.threadId : ""
        });
    });
    function rank(task) { return task.running ? 0 : RANK[task.status] || 3; }
    rows.sort(function(a, b) { return rank(a) - rank(b) || b.at - a.at; });
    var done = rows.filter(function(task) { return task.status === "done"; });
    return rows.filter(function(task) { return task.status !== "done"; }).concat(done.slice(0, 3));
}

// result: what a run answered. A run and the message it ended on share an id.
function result(workspace, run) {
    if (!run)
        return "";
    var thread = byId(workspace.threads, run.threadId);
    var message = thread ? byId(thread.messages, run.id) : undefined;
    return message ? plain(message.text) : "";
}

function lastRun(workspace, botId) {
    var run = (workspace.runs || []).filter(function(item) { return item.botId === botId; }).sort(newest)[0];
    if (!run)
        return null;
    var task = byId(workspace.tasks, run.taskId);
    return { id: run.id, at: run.at, failed: run.failed === true, threadId: run.threadId, title: task ? task.title : "",
        text: result(workspace, run) || (task && task.assignment && task.assignment.report) || "" };
}

// plain: the first paragraph that is not a heading, without its marks
function plain(text) {
    var parts = String(text || "").trim().split(/\n\s*\n/);
    return (parts.find(function(part) { return !/^#+ [^\n]*$/.test(part); }) || parts[0]).replace(/[*_`#>]+/g, "").replace(/\s+/g, " ").trim().slice(0, 400);
}

// chats: coding chats newest first, without the projects hidden in Ryoni.
// Terminal fonts put decorative glyphs in the private-use area of a title.
function chats(list, activity, hidden) {
    return (list || []).filter(function(chat) {
        return (hidden || []).indexOf(chat.cwd) < 0;
    }).sort(function(a, b) { return b.updated - a.updated; }).map(function(chat) {
        var state = (activity || {})[chat.id] || {};
        return { id: chat.id, title: String(chat.title || "").replace(/^[\s-]+/, ""), project: String(chat.cwd || "").split("/").pop(),
            at: chat.updated, state: state.attention ? "needs" : state.working ? "working" : "" };
    });
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { HOME: HOME, CONTROLLER: CONTROLLER, CHARACTERS: CHARACTERS, portrait: portrait, needs: needs, running: running,
        upcoming: upcoming, fleet: fleet, tasks: tasks, result: result, lastRun: lastRun, plain: plain, chats: chats };
