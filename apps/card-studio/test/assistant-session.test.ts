// The AI chat panel's conversation (src/assistant/session.ts) on the fake store and a fake engine:
// model discovery, what reaches Ryoni, the reply's frames and caps, stale turns, the operations a
// proposal may not make, and a proposal that shows, goes stale, applies once and undoes.
import assert from "node:assert/strict";
import { test } from "node:test";
import { Session, type Engine, type Exit, type Library } from "../src/assistant/session.ts";
import type { Project } from "../src/shared/project.ts";
import { DEFAULTS, session as view, update } from "../src/editor/session.ts";
import { createFakeStore } from "../src/shared/store.ts";
import { Tools } from "../src/shared/studio/index.ts";

const ID = "0123456789ab";
const settle = () => new Promise(resolve => setImmediate(resolve));

// Synthetic: every private value says so, to prove none of them reaches the model
function design(): Project {
  const layer = (id: string, extra: Record<string, unknown> = {}) => ({
    id, name: `Private name ${id}`, plane: "art1", kind: "shape", src: "shape/circle", text: "", font: "display",
    x: 0.5, y: 0.5, w: 0.4, h: 0.4, rotation: 0, skewX: 0, flipX: false, flipY: false, opacity: 1, color: "#ffffff",
    outline: { width: 0, color: "#000000" }, mirror: false, visible: true, locked: false, group: "", motion: [], ...extra,
  });
  return {
    version: 1, name: "Private title", loop: 2,
    card: {
      palette: { ink: "#f2f2f2", accent: "#ff8800", plate: "#101010", rim: "#5c5c5c" }, effects: [],
      words: { tagline: "Private tagline", epithet: "" }, badge: { title: "Private badge", kanji: "一", accent: "#ffffff" },
    },
    planes: {
      background: {}, frame: {}, emblem: {}, art0: { depth: 0, blend: "normal" }, art1: { depth: 0.35, blend: "normal" },
      art2: { depth: 0.7, blend: "normal" }, art3: { depth: 1, blend: "screen" },
    },
    layers: [
      layer("a1"), layer("a2"), layer("pinned", { locked: true }), layer("code", { kind: "qml", src: "private-program.qml" }),
      layer("words", { kind: "text", src: "", text: "Private words" }),
      layer("photo", { kind: "image", src: "0123456789abcdef.png" }),
    ],
    assets: { "0123456789abcdef.png": { width: 10, height: 10, frames: 1, durations: [] } },
  } as unknown as Project;
}
const SCHEMA = {
  project: { loop: "seconds", name: "text", face: "qml", "card.scene.preset": "preset", "card.scene.night": "bool", "card.palette.accent": "#rrggbb" },
  layer: Object.fromEntries(["x", "y", "w", "h", "color", "opacity", "motion", "plane", "text", "name", "src", "kind", "locked", "parentPart", "path", "mask"].map(k => [k, k])),
  motions: ["bob", "spin"], motionRanges: {}, effects: ["foil"],
};
const item = (id: string, kind: string) => ({ id, kind, haystack: id });
const LIBRARY: Library = { items: [item("shape/circle", "shape"), item("tabler/star", "icon")], byId: { "shape/circle": item("shape/circle", "shape"), "tabler/star": item("tabler/star", "icon") } };
const row = (provider: string, id: string, extra = {}) => ({ provider, id, ...extra });
const STATUS = {
  defaultHarness: "pi",
  harnesses: [
    { id: "pi", enabled: true, installed: true, models: [row("mock", "m1", { name: "Mock", default: true }), row("mock", "m2")] },
    { id: "claude", enabled: true, installed: true, signedIn: true, models: [row("anthropic", "opus")] },
    { id: "codex", enabled: true, installed: true, signedIn: true, models: [row("openai", "gpt")] },
  ],
  oniHelper: { harnesses: ["ryoni", "pi", "omp", "claude", "codex"], tools: ["card-studio"] },
};
const OLDER = { defaultHarness: "pi", harnesses: STATUS.harnesses };

type Sent = { turn: number; request: { harness: string; model: string; messages: { role: string; content: string }[]; tools?: unknown }; saves: number };
function fakeEngine(store: { saves(): Project[] }, answers: Record<string, unknown> = { harnesses: STATUS }) {
  let line: (turn: number, line: string) => void = () => undefined;
  let exit: (exit: Exit) => void = () => undefined;
  const calls = { rpc: [] as Record<string, unknown>[], send: [] as Sent[], stop: 0, validate: [] as Project[] };
  // what Go answers; a test may change either
  const go = { schema: SCHEMA as unknown, validate: (project: Project): unknown => structuredClone(project) };
  const engine: Engine = {
    rpc: async request => { calls.rpc.push(request); return answers[request.op as string] ?? null; },
    send: async (turn, request) => { calls.send.push({ turn, request: request as Sent["request"], saves: store.saves().length }); },
    stop: async () => { calls.stop++; },
    validate: async (_id, project) => { calls.validate.push(project); return go.validate(project); },
    schema: async () => go.schema,
    library: async () => LIBRARY,
    listen: (onLine, onExit) => { [line, exit] = [onLine, onExit]; return () => undefined; },
  };
  return {
    calls, go, engine,
    line: (turn: number, text: string) => line(turn, text),
    exit: (turn: number, code: number | null = 0, timedOut = false) => exit({ turn, code, timedOut }),
  };
}

async function open(answers?: Record<string, unknown>) {
  const store = createFakeStore(design(), ID);
  const fake = fakeEngine(store, answers);
  const session = new Session(store, fake.engine);
  const hide = session.show(); // the panel is on screen
  await session.refresh();
  return { store, fake, session, hide };
}
async function ask(session: Session, fake: ReturnType<typeof fakeEngine>, text: string): Promise<Sent> {
  assert.equal(session.send(text), true, session.error);
  await settle();
  return fake.calls.send.at(-1)!;
}
// the reply streamed in small pieces, as a model streams it, then done and a clean exit
function reply(fake: ReturnType<typeof fakeEngine>, turn: number, text: string) {
  for (let i = 0; i < text.length; i += 7) fake.line(turn, JSON.stringify({ delta: text.slice(i, i + 7) }));
  fake.line(turn, '{"done":true}');
  fake.exit(turn);
}
const block = (edits: unknown[]) => `A warm sun above the mark.\n\`\`\`studio\n${JSON.stringify(edits)}\n\`\`\``;
const SUN = [{ op: "add", kind: "shape", src: "shape/circle", as: "sun", fields: { x: 0.5, y: 0.3 } }];
async function propose(edits: unknown[] = SUN) {
  const opened = await open();
  const sent = await ask(opened.session, opened.fake, "Add a sun");
  reply(opened.fake, sent.turn, block(edits));
  await settle();
  return { ...opened, sent };
}

test("models: Claude Code and Codex only when Ryoni's helper takes them, the default preferred", async () => {
  const { session } = await open();
  assert.deepEqual(session.models.map(m => m.key), ["pi/mock/m1", "pi/mock/m2", "claude/anthropic/opus", "codex/openai/gpt"]);
  assert.equal(session.modelKey, "pi/mock/m1");
  assert.equal(session.error, "");
  const older = await open({ harnesses: OLDER });
  assert.deepEqual(older.session.models.map(m => m.harness), ["pi", "pi"]);
  // the Hub's choices() is declared with the answer it reads, oniHelper included
  assert.deepEqual(Tools.choices({ harnesses: STATUS.harnesses, oniHelper: { harnesses: ["pi"], tools: [] } }, []).map(m => m.harness), ["pi", "pi"]);
});

test("models: OMP's rows come from its connected providers; a missing Ryoni or schema says so", async () => {
  const omp = { id: "omp", enabled: true, installed: true };
  const { session, fake } = await open({
    harnesses: { harnesses: [omp] },
    providers: { providers: [{ id: "anthropic", connected: true, modelCount: 2 }, { id: "zai", connected: false, modelCount: 4 }] },
    "omp-model-picker": { ompModelPicker: { rows: [row("anthropic", "sonnet"), row("zai", "glm")] } },
  });
  assert.deepEqual(fake.calls.rpc, [
    { op: "harnesses", refresh: false }, { op: "providers" }, { op: "omp-model-picker", harness: "omp", query: "", limit: 100 },
  ]);
  assert.deepEqual(session.models.map(m => m.key), ["omp/anthropic/sonnet"]);
  await session.refresh();
  assert.deepEqual(fake.calls.rpc[3], { op: "harnesses", refresh: true });

  const missing = await open({});
  assert.deepEqual(missing.session.models, []);
  assert.equal(missing.session.error, "Could not reach Ryoni. Install or update Ryoni, then refresh.");
  assert.equal(missing.session.send("Hello"), false);
  const empty = await open({ harnesses: { harnesses: [] } });
  assert.equal(empty.session.error, "Connect a model in Ryoni settings, then refresh.");

  const store = createFakeStore(design(), ID);
  const old = fakeEngine(store);
  old.go.schema = { kinds: [] };
  const noTools = new Session(store, old.engine);
  await noTools.refresh();
  assert.equal(noTools.error, "Could not load the Studio tools. Update Ryoku and try again.");
  assert.deepEqual(old.calls.rpc, [], "Ryoni is not asked before the Studio's own tools load");
});

test("a request carries the guide, the last 12 messages and the text, and nothing private", async () => {
  const { session, fake, store } = await open();
  store.select(["a1", "pinned"]);
  for (let i = 0; i < 8; i++) {
    session.setScope("ask");
    const sent = await ask(session, fake, `Question ${i}`);
    reply(fake, sent.turn, `Answer ${i}`);
  }
  assert.equal(session.history.length, 16);
  const { request } = await ask(session, fake, "  Question 8  ");
  assert.deepEqual(request.messages.map(m => m.role), ["system", ...Array(6).fill(["user", "assistant"]).flat(), "user"]);
  assert.equal(request.messages[1].content, "Question 2");
  assert.equal(request.messages.at(-1)!.content, "Question 8");
  assert.match(request.messages[0].content, /Advice only\. Never return edits\./);
  assert.deepEqual(request.tools, { kind: "card-studio", project: ID, scope: "ask", selected: ["a1", "pinned"] });
  const text = JSON.stringify(request);
  for (const secret of ["Private", "private-program", "0123456789abcdef.png"]) assert.ok(!text.includes(secret), `${secret} reached the model`);
  assert.ok(request.messages[0].content.includes('"locked":true'), "the model sees which layers are locked");
});

test("prompt cap 4000, one reply at a time, and tools only when Ryoni offers them", async () => {
  const { session, fake } = await open({ harnesses: OLDER });
  assert.equal(session.send("x".repeat(4001)), false);
  assert.equal(session.send("   "), false);
  const sent = await ask(session, fake, "x".repeat(4000));
  assert.equal(sent.request.tools, undefined);
  assert.equal(session.send("again"), false, "busy");
  session.stop();
  assert.equal(fake.calls.stop, 1);
  assert.equal(session.ready, false, "the stopped engine has not exited yet");
  fake.line(sent.turn, '{"delta":"late"}');
  fake.exit(sent.turn, null);
  assert.equal(session.stream, "", "a stopped turn's lines are dropped");
  assert.equal(session.error, "");
  assert.equal(session.ready, true);
});

test("tool turns save the design first and show one quiet line per tool", async () => {
  const { session, fake, store } = await open();
  store.change("name", project => ({ ...project, name: "Private renamed" }));
  const sent = await ask(session, fake, "Add a sun");
  assert.equal(sent.saves, 1, "the disk held the change before Ryoni read it");
  fake.line(sent.turn, '{"tool":"studio_get","ok":true}');
  fake.line(sent.turn, '{"tool":"studio_edit","ok":false}');
  assert.deepEqual(session.steps, [{ name: "studio_get", ok: true }, { name: "studio_edit", ok: false }]);
  reply(fake, sent.turn, "Nothing to change.");
  assert.deepEqual(session.history.at(-1), { role: "assistant", text: "Nothing to change.", steps: [{ name: "studio_get", ok: true }, { name: "studio_edit", ok: false }] });

  const older = await open({ harnesses: OLDER });
  const plain = await ask(older.session, older.fake, "Add a sun");
  older.fake.line(plain.turn, '{"tool":"studio_get","ok":true}');
  assert.equal(older.session.error, "The reply was incomplete or too long. Ask for a smaller change.", "no tools were asked for");
});

test("an open conflict holds Ask when Ryoni's tools would read the disk; without them Ask still talks", async () => {
  const conflicted = async (answers?: Record<string, unknown>) => {
    const opened = await open(answers);
    opened.session.setScope("ask");
    opened.store.change("name", project => ({ ...project, name: "Mine" }));
    opened.store.outside({ ...opened.store.project!, name: "Theirs" });
    assert.ok(opened.store.conflict);
    return opened;
  };
  const { session, fake } = await conflicted();
  assert.equal(session.blocked, "This design changed outside Card Studio. Choose which version to keep first.");
  assert.equal(session.ready, false);
  assert.equal(session.send("What would improve this layout?"), false);
  await settle();
  assert.equal(fake.calls.send.length, 0);
  assert.deepEqual(session.history, []);

  const older = await conflicted({ harnesses: OLDER });
  assert.equal(older.session.blocked, "");
  const sent = await ask(older.session, older.fake, "What would improve this layout?");
  assert.equal(sent.request.tools, undefined);
  assert.equal(sent.saves, 0, "nothing reads the disk, so nothing waits for it");
});

test("frames: unknown, after done, too long, a bad exit and a timeout each fail the turn", async () => {
  const cases: [string, (fake: ReturnType<typeof fakeEngine>, turn: number) => void][] = [
    ["Ryoni returned an unreadable reply. Update Ryoni and try again.", (fake, turn) => fake.line(turn, "{not json")],
    ["Ryoni returned an unreadable reply. Update Ryoni and try again.", (fake, turn) => { fake.line(turn, '{"done":true}'); fake.line(turn, '{"delta":"more"}'); }],
    ["The reply was incomplete or too long. Ask for a smaller change.", (fake, turn) => fake.line(turn, '{"progress":1}')],
    ["The reply was incomplete or too long. Ask for a smaller change.", (fake, turn) => fake.line(turn, JSON.stringify({ delta: "x".repeat(65537) }))],
    ["Ryoni could not finish this reply. Check your connection and model.", (fake, turn) => { fake.line(turn, '{"delta":"Hi"}'); fake.exit(turn); }],
    ["Ryoni could not finish this reply. Check your connection and model.", (fake, turn) => { fake.line(turn, '{"delta":"Hi"}'); fake.line(turn, '{"done":true}'); fake.exit(turn, 1); }],
    ["Ryoni could not finish this reply. Check your connection and model.", (fake, turn) => fake.exit(turn, -2)],
    ["Ryoni timed out. Try a shorter request.", (fake, turn) => fake.exit(turn, null, true)],
    ["The proposed edits were incomplete. Ask for a simpler change.", (fake, turn) => reply(fake, turn, block(Array(65).fill(SUN[0])))],
  ];
  for (const [error, run] of cases) {
    const { session, fake } = await open();
    const sent = await ask(session, fake, "Add a sun");
    run(fake, sent.turn);
    assert.equal(session.error, error, String(run));
    assert.equal(session.busy, false);
    assert.equal(session.retry, "Add a sun", "Edit request brings the text back");
  }
  const { session, fake } = await open();
  const sent = await ask(session, fake, "Add a sun");
  fake.line(sent.turn, JSON.stringify({ delta: "x".repeat(65536) }));
  assert.equal(session.error, "", "65,536 characters is the cap, not past it");
});

test("error codes read in the Studio's words; without a code, Ryoni's text", async () => {
  const words: [unknown, string][] = [
    [{ error: "Oni Helper could not read this selection.", code: "invalid" }, "Ryoni could not read this request. Try a shorter request."],
    [{ error: "Choose an available model in Ryoni Settings.", code: "unavailable" }, "Your model is unavailable. Choose another to start a new conversation."],
    [{ error: "x", code: "credit" }, "The API credit balance is too low. Add credit or choose another model."],
    [{ error: "x", code: "ember-signin" }, "Sign in to your Ryoku Account in Ryoku Settings, or choose another model."],
    [{ error: "Something new went wrong." }, "Something new went wrong."],
    [{ error: "y".repeat(500), code: "brand-new" }, "y".repeat(400)],
  ];
  for (const [frame, error] of words) {
    const { session, fake } = await open();
    const sent = await ask(session, fake, "Hi");
    fake.line(sent.turn, JSON.stringify(frame));
    assert.equal(session.error, error);
  }
  // a runtime Ryoni stops taking leaves the list at the next refresh, so it is never sent
  const answers: Record<string, unknown> = { harnesses: STATUS };
  const { session, fake } = await open(answers);
  session.choose("claude/anthropic/opus");
  answers.harnesses = { ...STATUS, oniHelper: { harnesses: ["ryoni", "pi", "omp"], tools: ["card-studio"] } };
  await session.refresh();
  assert.equal(session.model, undefined);
  assert.equal(session.error, "Your model is unavailable. Choose another to start a new conversation.");
  assert.equal(session.send("Hi"), false);
  assert.equal(fake.calls.send.length, 0);
});

test("tools Ryoni cannot start: the turn goes once more without them, after that engine exits", async () => {
  const refused = JSON.stringify({ error: "Card Studio tools are unavailable. Update Ryoku and try again.", code: "tools" });
  const { session, fake, store } = await open();
  const first = await ask(session, fake, "Add a sun");
  const { tools, ...plain } = first.request;
  assert.ok(tools);
  fake.line(first.turn, refused);
  assert.equal(session.error, "");
  assert.equal(session.busy, true);
  await settle();
  assert.equal(fake.calls.send.length, 1, "main runs one reply at a time");
  fake.exit(first.turn, 1);
  await settle();
  const second = fake.calls.send[1];
  assert.deepEqual(second.request, plain);
  assert.notEqual(second.turn, first.turn);
  reply(fake, second.turn, block(SUN));
  await settle();
  assert.ok(session.proposal && !session.proposal.stale);
  assert.equal(store.preview, session.proposal.data);

  // only once: tool frames no longer count, and a second refusal reads in the Studio's words
  const twice = await open();
  const turn = (await ask(twice.session, twice.fake, "Add a sun")).turn;
  twice.fake.line(turn, refused);
  twice.fake.exit(turn, 1);
  await settle();
  twice.fake.line(twice.fake.calls.send[1].turn, refused);
  assert.equal(twice.session.error, "Card Studio tools are unavailable. Update Ryoku and try again.");
  assert.equal(twice.fake.calls.send.length, 2);
  const steps = await open();
  const turn2 = (await ask(steps.session, steps.fake, "Add a sun")).turn;
  steps.fake.line(turn2, refused);
  steps.fake.exit(turn2, 1);
  await settle();
  steps.fake.line(steps.fake.calls.send[1].turn, '{"tool":"studio_get","ok":true}');
  assert.equal(steps.session.error, "The reply was incomplete or too long. Ask for a smaller change.");

  // Stop before that engine exits sends nothing more
  const stopped = await open();
  const turn3 = (await ask(stopped.session, stopped.fake, "Add a sun")).turn;
  stopped.fake.line(turn3, refused);
  stopped.session.stop();
  stopped.fake.exit(turn3, 1);
  await settle();
  assert.equal(stopped.fake.calls.send.length, 1);
  assert.equal(stopped.session.ready, true);
});

test("a design or model switch cancels the reply and starts a new conversation", async () => {
  const { session, fake, store } = await open();
  const sent = await ask(session, fake, "Add a sun");
  session.setDraft("half typed");
  fake.line(sent.turn, '{"delta":"Hal"}');
  session.choose("pi/mock/m2");
  assert.equal(fake.calls.stop, 1);
  assert.deepEqual(session.history, []);
  assert.equal(session.busy, false);
  fake.line(sent.turn, '{"delta":"f"}');
  assert.equal(session.stream, "");
  fake.exit(sent.turn, null);

  const second = await ask(session, fake, "Add a moon");
  session.setDraft("half typed");
  store.outside(null); // the design was deleted outside, then kept as a copy under a new id
  await store.resolve("copy");
  assert.notEqual(store.id, ID);
  assert.equal(fake.calls.stop, 2, "the open design changed");
  assert.equal(session.draft, "");
  assert.deepEqual(session.history, []);
  fake.exit(second.turn);
  assert.equal(session.error, "");
});

test("the design changing during the reply drops it", async () => {
  const { session, fake, store } = await open();
  const sent = await ask(session, fake, "Add a sun");
  store.change("name", project => ({ ...project, name: "Changed" }));
  reply(fake, sent.turn, block(SUN));
  assert.equal(session.error, "The design changed during the reply. Send your request again.");
  assert.equal(fake.calls.validate.length, 0);
});

test("another selection during the reply keeps a Card reply and drops a Selection one", async () => {
  const { session, fake, store } = await open();
  const sent = await ask(session, fake, "Add a sun");
  store.select(["a2"]); // while Ryoni answers
  reply(fake, sent.turn, block(SUN));
  store.select(["a1"]); // while Go validates
  await settle();
  assert.equal(session.error, "");
  assert.ok(session.proposal && !session.proposal.stale);
  assert.deepEqual(session.proposal.selected, ["a1"], "bound to the selection it arrived to");
  assert.equal(store.preview, session.proposal.data);

  const picked = await open();
  picked.store.select(["a1"]);
  picked.session.setScope("selection");
  const bob = await ask(picked.session, picked.fake, "Make it bob");
  picked.store.select(["a2"]);
  reply(picked.fake, bob.turn, block([{ op: "edit", id: "a1", fields: { x: 0.25 } }]));
  assert.equal(picked.session.error, "The selection changed during the reply. Send your request again.");
  assert.equal(picked.fake.calls.validate.length, 0);
});

test("forbidden operations: scope, locked and code layers, unknown art and tools never reach validate", async () => {
  const forbidden: [string, unknown[], string[]?][] = [
    ["card", [{ op: "edit", id: "pinned", fields: { x: 0.2 } }]],
    ["card", [{ op: "remove", id: "code" }]],
    ["card", [{ op: "add", kind: "shape", src: "shape/not-in-the-library" }]],
    ["card", [{ op: "add", kind: "qml", src: "evil.qml" }]],
    ["card", [{ op: "shell", command: "rm -rf ~" }]],
    ["card", [{ op: "edit", id: "a1", fields: { face: "evil.qml" } }]],
    ["selection", [{ op: "edit", id: "a2", fields: { x: 0.2 } }], ["a1"]],
    ["selection", [{ op: "add", kind: "text", fields: { text: "Hi" } }], ["a1"]],
    ["ask", [{ op: "edit", id: "a1", fields: { x: 0.2 } }]],
  ];
  for (const [scope, edits, selected = []] of forbidden) {
    const { session, fake, store } = await open();
    store.select(selected);
    session.setScope(scope as "card");
    const sent = await ask(session, fake, "Do it");
    reply(fake, sent.turn, block(edits));
    await settle();
    assert.equal(session.error, scope === "ask" ? "" : scope === "selection"
      ? "That answer changes more than the layers you picked. Nothing changed. Choose Card, then send it again."
      : "That answer could not be put on the card. Nothing changed. Send it again, or ask for one thing at a time.", JSON.stringify(edits));
    assert.equal(session.history.at(-1)!.outcome, scope === "ask" ? undefined : "failed");
    assert.equal(fake.calls.validate.length, 0);
    assert.equal(store.preview, null);
  }
});

test("a candidate Go refuses is never shown", async () => {
  const { session, fake, store } = await open();
  fake.go.validate = () => { throw new Error("refusal"); };
  const sent = await ask(session, fake, "Add a sun");
  reply(fake, sent.turn, block(SUN));
  await settle();
  assert.equal(session.error, "That answer could not be put on the card. Nothing changed. Send it again, or ask for one thing at a time.");
  assert.equal(session.proposal, null);
  assert.equal(store.preview, null);
});

// A tester asked for a card six times and got none: one bad word in the reply threw the whole card away.
test("what fits of a reply is offered, what does not is left out and counted", async () => {
  const { session, fake, store } = await open();
  const validate = fake.go.validate;
  fake.go.validate = project => {
    if (project.layers.some(l => l.name === "bad")) throw new Error("refusal");
    return validate(project);
  };
  const settled = async () => { for (let i = 0; i < 40; i++) await settle(); };
  const sent = await ask(session, fake, "Add a sun");
  const word = (name: string) => ({ op: "add", kind: "text", as: name, fields: { name, text: name } });
  reply(fake, sent.turn, block([word("one"), { op: "shell" }, word("bad"), word("two"), { op: "edit", id: "two", fields: { x: 0.2 } }]));
  await settled();
  const p = session.proposal!;
  assert.deepEqual([p.edits.length, p.skipped, session.error], [3, 2, ""]);
  assert.deepEqual(p.data.layers.slice(-2).map(l => l.name), ["one", "two"]);
  assert.equal(store.preview, p.data);

  // one tick off: the card shows the rest, and an edit of the layer that left goes with it
  await session.toggle(1);
  assert.deepEqual(session.proposal!.on, [true, false, true]);
  assert.equal(session.proposal!.data.layers.at(-1)!.name, "one");
  assert.equal(store.preview, session.proposal!.data);
  await session.toggle(2);
  await session.toggle(0);
  assert.deepEqual(session.proposal!.on, [true, false, false], "the last tick stays");
  session.apply();
  assert.equal(store.project!.layers.at(-1)!.name, "one");
  assert.equal(session.history.at(-1)!.outcome, "applied");
});

test("a proposal shows live, never saves, and applies once as one undo step", async () => {
  const { session, fake, store } = await propose();
  const before = store.project!;
  assert.equal(fake.calls.validate.length, 1);
  const proposal = session.proposal!;
  assert.ok(proposal && !proposal.stale);
  assert.equal(store.preview, proposal.data);
  assert.equal(store.project, before, "nothing reaches the design before Apply");
  assert.equal(proposal.data.layers.length, before.layers.length + 1);
  assert.equal(proposal.data.layers.at(-1)!.src, "shape/circle");
  assert.equal(session.history.at(-1)!.text, "A warm sun above the mark.");
  session.compare(true);
  assert.equal(store.preview, null);
  assert.equal(session.proposal!.stale, false, "Original is not a change");
  session.compare(false);
  assert.equal(store.preview, proposal.data);
  await settle();
  assert.equal(store.saves().length, 0, "a proposal never reaches autosave");

  session.apply();
  assert.equal(store.project, proposal.data);
  assert.deepEqual(store.selection, [proposal.select]);
  assert.equal(store.preview, null);
  await settle();
  assert.equal(store.saves().length, 1);
  assert.equal(session.canUndo, true);
  session.apply();
  assert.equal(store.saves().length, 1, "Apply happens once");
  session.undo();
  assert.equal(store.project, before, "one undo step takes it all back");
  assert.equal(session.canUndo, false);
});

test("Apply turns the stage back to the front and out of a plane's focus, as AssistantSession.qml did", async () => {
  const { session } = await propose();
  update({ back: true, focus: "art1" });
  session.apply();
  assert.equal(view().back, false);
  assert.equal(view().focus, "");
  update(DEFAULTS);
});

test("a change, a drag, an outside edit or another selection makes the proposal stale", async () => {
  const drops: [string, (store: ReturnType<typeof createFakeStore>) => void][] = [
    ["change", store => store.change("name", project => ({ ...project, name: "Changed" }))],
    ["drag", store => store.begin("move")],
    ["outside", store => store.outside({ ...store.project!, name: "From outside" })],
    ["selection", store => store.select(["a2"])],
  ];
  for (const [what, drop] of drops) {
    const { session, store } = await propose();
    drop(store);
    await settle();
    assert.equal(session.proposal?.stale, true, what);
    assert.equal(store.preview, null, what);
    session.apply();
    assert.equal(session.error, "The design changed. Send your request again to keep your latest edits.", what);
    assert.equal(session.proposal, null);
  }
  const { session, store } = await propose();
  session.discard();
  assert.equal(session.proposal, null);
  assert.equal(store.preview, null);
  assert.equal(session.retry, "");
});

test("selection scope edits only the selected layers, then selects them again", async () => {
  const { session, fake, store } = await open();
  store.select(["a1"]);
  session.setScope("selection");
  const sent = await ask(session, fake, "Make it bob");
  assert.deepEqual(sent.request.tools, { kind: "card-studio", project: ID, scope: "selection", selected: ["a1"] });
  reply(fake, sent.turn, block([{ op: "edit", id: "a1", fields: { x: 0.25, motion: [{ preset: "bob", amount: 0.4, speed: 1, phase: 0 }] } }]));
  await settle();
  session.apply();
  assert.equal(store.project!.layers.find(l => l.id === "a1")!.x, 0.25);
  assert.deepEqual(store.selection, ["a1"]);
});

test("the tools name layer ids of 1 to 32 characters, as ryoku-hub and Ryoni take them", async () => {
  const base = design();
  const [longest, longer] = ["l".repeat(32), "l".repeat(33)];
  const store = createFakeStore({ ...base, layers: base.layers.concat([{ ...base.layers[0], id: longest }, { ...base.layers[0], id: longer }]) }, ID);
  const fake = fakeEngine(store);
  const session = new Session(store, fake.engine);
  session.show();
  await session.refresh();
  store.select([longest, longer]);
  const { request } = await ask(session, fake, "Add a sun");
  assert.deepEqual(request.tools, { kind: "card-studio", project: ID, scope: "card", selected: [longest] });
});

test("the canvas previews a proposal only while a panel offers Apply for it", async () => {
  const { session, store, hide } = await propose();
  const data = session.proposal!.data;
  hide();
  assert.equal(store.preview, null, "the sidebar closed");
  assert.equal(session.proposal!.stale, false);
  const again = session.show();
  assert.equal(store.preview, data, "and opened again");
  again();

  // a reply that ends while no panel is on screen waits to be seen
  const { session: later, fake, store: other, hide: away } = await open();
  const sent = await ask(later, fake, "Add a sun");
  away();
  reply(fake, sent.turn, block(SUN));
  await settle();
  assert.ok(later.proposal && !later.proposal.stale);
  assert.equal(other.preview, null);
  later.show();
  assert.equal(other.preview, later.proposal!.data);
  later.apply();
  assert.equal(other.project, later.applied);
});

test("the first picture on an empty design stays without a press, and one Undo takes it away", async () => {
  const empty = { ...design(), layers: [] };
  const store = createFakeStore(empty, ID);
  const fake = fakeEngine(store);
  const session = new Session(store, fake.engine);
  session.show();
  await session.refresh();
  const sent = await ask(session, fake, "A sun");
  reply(fake, sent.turn, block(SUN));
  await settle();
  assert.equal(session.proposal, null, "there is nothing to compare it with, so nothing waits");
  assert.equal(store.project!.layers.length, 1);
  assert.equal(session.history.at(-1)!.outcome, "applied");
  assert.equal(session.canUndo, true);
  session.undo();
  assert.equal(store.project!.layers.length, 0);

  const second = await propose();
  assert.ok(second.session.proposal, "a change to what is there still asks");
});

test("each design keeps its own conversation, and an answer nobody kept reads as not used", async () => {
  const kept = new Map<string, string>();
  const memory = {
    recall: (id: string) => JSON.parse(kept.get(id) ?? "[]"),
    remember: (id: string, history: readonly unknown[]) => { if (history.length) kept.set(id, JSON.stringify(history)); else kept.delete(id); },
  };
  const store = createFakeStore(design(), ID);
  const fake = fakeEngine(store);
  const session = new Session(store, { ...fake.engine, ...memory });
  session.show();
  await session.refresh();
  const sent = await ask(session, fake, "Add a sun");
  reply(fake, sent.turn, block(SUN));
  await settle();
  assert.ok(session.proposal);

  // the window closed with the answer still waiting
  const again = new Session(createFakeStore(design(), ID), { ...fakeEngine(store).engine, ...memory });
  assert.deepEqual(again.history.map(m => [m.role, m.outcome]), [["user", undefined], ["assistant", "discarded"]]);

  // another design has none of it, and coming back does
  store.outside(null);
  await store.resolve("copy");
  assert.deepEqual(session.history, []);
  assert.equal(kept.size, 1, "opening another design wipes nothing");
  again.reset();
  assert.equal(kept.size, 0, "New conversation forgets it");
});

test("words the model puts past the card's edge come back inside, and a hand-placed one stays", async () => {
  const { session, store } = await propose([
    { op: "add", kind: "text", as: "title", fields: { text: "Frau Weiss", plane: "art1", x: 0.5, y: 0.95, w: 0.9, h: 0.2 } },
    { op: "edit", id: "a1", fields: { x: 0.9 } },
  ]);
  const layers = store.preview!.layers;
  const title = layers.at(-1)!;
  assert.ok(title.y + title.h / 2 <= 1, `the title ends at ${title.y + title.h / 2}`);
  assert.deepEqual(layers.find(l => l.id === "words"), design().layers.find(l => l.id === "words"), "words nobody asked about do not move");
  assert.equal(layers.find(l => l.id === "a1")!.x, 0.9, "only words are held in");
  assert.ok(session.proposal);
});
