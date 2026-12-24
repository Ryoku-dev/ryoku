// The AI chat panel's conversation (design.md R29, R30, R38): AssistantSession.qml at desktop
// 1f47947a0 on the ProjectStore. What differs: the proposal is the store's preview, bound to the
// design, its revision, the selection and the turn, and Apply is the store's applyPreview; Ryoni's
// tool steps and error codes are R38's. Plain TypeScript, so the tests drive it with the fake
// store and a fake engine.
import type { Choice, LibraryItem, Model, Schema, Scope } from "@hub/studio/panels/AssistantTools.js";
import { tr } from "../shared/i18n.ts";
import type { Project } from "../shared/project.ts";
import type { ProjectStore } from "../shared/store.ts";
import { Studio, Tools } from "../shared/studio/index.ts";
import { plays } from "../editor/edits.ts";
import { update } from "../editor/session.ts";
import { editing, wordsInside } from "./editing.ts";

export interface Library { items: LibraryItem[]; byId: Record<string, LibraryItem> }
export interface Exit { turn: number; code: number | null; timedOut: boolean }
// main's side (electron/ipc/assistant.mts); the tests pass a fake
export interface Engine {
  rpc(request: Record<string, unknown>): Promise<unknown>; // null when Ryoni cannot answer
  send(turn: number, request: unknown): Promise<unknown>;
  stop(): Promise<unknown>;
  validate(id: string, project: Project): Promise<unknown>;
  schema(): Promise<unknown>;
  library(): Promise<Library | null>;
  listen(line: (turn: number, line: string) => void, exit: (exit: Exit) => void): () => void;
  /** Each design's own conversation, kept on this computer. */
  recall?(id: string): Message[];
  remember?(id: string, history: readonly Message[]): void;
}
export interface Step { name: string; ok: boolean }
export type Outcome = "waiting" | "applied" | "discarded" | "failed";
export interface Message { role: "user" | "assistant"; text: string; steps?: Step[]; outcome?: Outcome }
export interface Proposal {
  data: Project; edits: unknown[]; select: string;
  on: boolean[]; // the edits the person keeps, one tick each
  skipped: number; // edits of the reply this card could not take
  id: string; revision: number; selected: readonly string[]; turn: number;
  stale: boolean;
}
type Status = Parameters<typeof Tools.choices>[0];
interface Built { data: Project; select: string; edits: unknown[] }
interface Sent { id: string; revision: number; selected: readonly string[]; scope: Scope; tools: boolean; plain: unknown }

const PROMPT = 4000;
const REPLY = 65536;
const LAYER = /^[A-Za-z0-9_-]{1,32}$/; // ryoku-hub's layer ids; Ryoni refuses a request with a longer one
const same = (a: readonly string[], b: readonly string[]) => a.length === b.length && a.every((id, i) => id === b[i]);

// One quiet line for each Card Studio tool Ryoni ran (the names of studio mcp --private)
export function stepText(name: string): string {
  switch (name) {
    case "studio_guide": return tr("Read the Card Studio guide");
    case "studio_schema": return tr("Read the settings");
    case "studio_library": return tr("Read the library");
    case "studio_get": return tr("Checked the layout");
    case "studio_edit": return tr("Tried the edits");
    default: return tr("Used a Card Studio tool");
  }
}

// The Studio's own words for Ryoni's error codes; Ryoni's text names its own settings
function codeText(code: unknown): string | null {
  switch (code) {
    case "invalid": return tr("Ryoni could not read this request. Try a shorter request.");
    case "unavailable": return tr("Your model is unavailable. Choose another to start a new conversation.");
    case "failed": return tr("Ryoni could not finish this reply. Check your connection and model.");
    case "credit": return tr("The API credit balance is too low. Add credit or choose another model.");
    case "signin": return tr("Sign in to the model provider again, or choose another model.");
    case "terms": return tr("Accept the updated Ryoku Ember terms at ai.ryoku.dev/account, then try again.");
    case "entitlement": return tr("Ember comes with Ryoku Ember. See ai.ryoku.dev/pricing or choose another model.");
    case "limit": return tr("The provider's usage limit was reached. Try again later or choose another model.");
    case "images": return tr("Choose a model that accepts images.");
    case "ember-signin": return tr("Sign in to your Ryoku Account in Ryoku Settings, or choose another model.");
    case "tools": return tr("Card Studio tools are unavailable. Update Ryoku and try again.");
  }
  return null;
}

export class Session {
  scope: Scope = "card";
  models: Choice[] = [];
  modelKey = "";
  schema: Schema | null = null;
  library: Library | null = null;
  loading = false;
  loaded = false;
  error = "";
  history: Message[];
  stream = "";
  steps: Step[] = [];
  state: "" | "reply" | "validate" = "";
  proposal: Proposal | null = null;
  original = false; // the person compares with the design as it is
  applied: Project | null = null;
  retry = "";
  draft = "";
  version = 0;
  private turn = 0;
  private complete = false;
  private running: number | null = null; // the turn whose engine has not exited yet
  private sent: Sent | null = null;
  private again = 0; // the turn sent without Ryoni's tools once the engine that refused them exits
  private offered: readonly unknown[] = []; // the tools Ryoni's oni-helper takes (R38)
  private projectId: string | null;
  private kept: Message[]; // the history as it was last remembered
  private listeners = new Set<() => void>();
  private shown = 0; // panels on screen
  private parked = false; // a preview put away while no panel was on screen
  readonly store: ProjectStore;
  private engine: Engine;

  constructor(store: ProjectStore, engine: Engine) {
    this.store = store;
    this.engine = engine;
    this.projectId = store.id;
    this.history = this.kept = this.recall();
    store.subscribe(() => this.storeChanged());
    engine.listen((turn, line) => { if (turn === this.turn) this.receive(line); }, exit => this.exited(exit));
  }

  subscribe = (fn: () => void) => {
    this.listeners.add(fn);
    return () => { this.listeners.delete(fn); };
  };
  // an answer that still waited when the design or the window closed was never used
  private recall(): Message[] {
    return (this.projectId && this.engine.recall?.(this.projectId) || []).map(m => m.outcome === "waiting" ? { ...m, outcome: "discarded" } : m);
  }
  private emit() {
    if (this.history !== this.kept && this.projectId) this.engine.remember?.(this.projectId, this.kept = this.history);
    this.version++;
    for (const fn of [...this.listeners]) fn();
  }

  get model(): Choice | undefined { return this.models.find(m => m.key === this.modelKey); }
  get busy(): boolean { return this.state !== ""; }
  get answer(): string { return this.stream.split("```")[0].trim(); }
  private get tools(): boolean { return this.offered.includes("card-studio"); }
  // why Card and Selection cannot change the design now. Ask only talks, but Ryoni's tools read
  // the saved design, so with them an open conflict holds Ask too (R22).
  get blocked(): string {
    const { readOnly, conflict } = this.store;
    const ask = this.scope === "ask";
    if (readOnly && !ask) return readOnly;
    if (conflict && (!ask || this.tools)) return conflict.gone ? tr("This design was deleted outside Card Studio. Save it as a new design first.")
      : tr("This design changed outside Card Studio. Choose which version to keep first.");
    return "";
  }
  get ready(): boolean {
    const { id, project, selection } = this.store;
    return !!this.model && !!this.schema && !this.loading && !this.busy && !this.proposal && this.running === null
      && !!id && !!project && !this.blocked && (this.scope !== "selection" || selection.length > 0);
  }
  // the proposal still matches what the person sees
  private live(p: Proposal): boolean {
    const s = this.store;
    return s.id === p.id && s.revision === p.revision && same(s.selection, p.selected) && s.preview === (this.original ? null : p.data);
  }
  // why a reply no longer fits: Card works on the whole design, Selection on the layers picked at send
  private moved(sent: Sent): string {
    const s = this.store;
    if (s.id !== sent.id || s.revision !== sent.revision) return tr("The design changed during the reply. Send your request again.");
    if (sent.scope === "selection" && !same(s.selection, sent.selected)) return tr("The selection changed during the reply. Send your request again.");
    return "";
  }

  activate(): void {
    if (!this.loaded && !this.loading) void this.refresh();
  }

  async refresh(): Promise<void> {
    if (this.loading || this.busy) return;
    this.loading = true;
    this.error = "";
    this.emit();
    const schema = await this.engine.schema().catch(() => null) as Schema | null;
    this.schema = schema?.project && schema.layer ? schema : null;
    if (!this.schema) {
      this.loading = false;
      this.error = tr("Could not load the Studio tools. Update Ryoku and try again.");
      return this.emit();
    }
    this.library ??= await this.engine.library().catch(() => null);
    const status = await this.engine.rpc({ op: "harnesses", refresh: this.loaded }).catch(() => null) as Status | null;
    let omp: Model[] = [];
    if (status?.harnesses?.some(h => h.id === "omp" && h.enabled && h.installed && !h.problem)) {
      const accounts = await this.engine.rpc({ op: "providers" }).catch(() => null) as { providers?: { id: string; connected?: boolean; modelCount?: number }[] } | null;
      const providers = (accounts?.providers || []).filter(p => p.connected && p.modelCount! > 0).map(p => p.id);
      if (providers.length) {
        const data = await this.engine.rpc({ op: "omp-model-picker", harness: "omp", query: "", limit: 100 }).catch(() => null) as { ompModelPicker?: { rows?: Model[] } } | null;
        omp = (data?.ompModelPicker?.rows || []).filter(m => providers.includes(m.provider!));
      }
    }
    const offered = status?.oniHelper?.tools;
    this.offered = Array.isArray(offered) ? offered : [];
    this.loading = false;
    this.loaded = true;
    this.models = Tools.choices(status || {}, omp);
    if (!this.models.length) {
      this.error = !status ? tr("Could not reach Ryoni. Install or update Ryoni, then refresh.")
        : tr("Connect a model in Ryoni settings, then refresh.");
    }
    if (!this.modelKey) {
      this.modelKey = (this.models.find(m => m.preferred) || this.models.find(m => m.harness === status?.defaultHarness) || this.models[0])?.key || "";
    } else if (!this.model && this.models.length) {
      this.error = tr("Your model is unavailable. Choose another to start a new conversation.");
    }
    this.emit();
  }

  private storeChanged(): void {
    if (this.store.id !== this.projectId) {
      this.projectId = this.store.id;
      this.draft = "";
      return this.reset(this.recall());
    }
    const p = this.proposal;
    // dropped by any change, a drag, an outside edit, another selection or open()
    if (p && !p.stale && !this.live(p)) {
      p.stale = true;
      if (this.store.preview === p.data) this.store.setPreview(null);
    }
    this.emit();
  }

  private dropProposal(): void {
    const p = this.proposal;
    this.proposal = null;
    this.original = false;
    this.parked = false;
    if (p && this.store.preview === p.data) this.store.setPreview(null);
  }

  /** Starts a new conversation, or takes up the one `told` holds. */
  reset(told?: Message[]): void {
    this.stop();
    this.history = told ?? [];
    if (told) this.kept = told;
    this.retry = "";
    this.error = "";
    this.dropProposal();
    this.applied = null;
    this.emit();
  }

  stop(): void {
    ++this.turn;
    if (this.running !== null) void this.engine.stop().catch(() => undefined);
    this.state = "";
    this.stream = "";
    this.steps = [];
    this.emit();
  }

  private fail(reason: string): void {
    this.stop();
    this.error = reason;
    this.emit();
  }

  choose(key: string): void {
    if (key === this.modelKey) return;
    this.reset();
    this.modelKey = key;
    this.emit();
  }

  setScope(scope: Scope): void {
    if (this.busy || this.proposal) return;
    this.scope = scope;
    this.emit();
  }

  setDraft(text: string): void {
    this.draft = text;
    this.emit();
  }

  /** Sends text as soon as the models are known; what cannot go yet waits in the message field. */
  async ask(text: string): Promise<void> {
    this.setDraft(text);
    if (!this.loaded) await this.refresh();
    while (this.loading) await new Promise<void>(done => {
      const stop = this.subscribe(() => { if (!this.loading) { stop(); done(); } });
    });
    if (this.draft === text) this.submit();
  }

  // Sends the draft; true when it went, and the draft is then empty
  submit(): boolean {
    if (!this.send(this.draft)) return false;
    this.draft = "";
    this.emit();
    return true;
  }

  send(text: string): boolean {
    text = text.trim();
    if (!this.ready || !text || text.length > PROMPT) return false;
    const { store, scope } = this;
    const model = this.model!;
    const turn = ++this.turn;
    const selected = store.selection.slice();
    const guide = Tools.skill(this.schema!, store.project!, selected, this.library, text, scope);
    const messages = [{ role: "system", content: guide }]
      .concat(this.history.slice(-12).map(m => ({ role: m.role, content: m.text })), [{ role: "user", content: text }]);
    this.history = this.history.slice(-59).concat([{ role: "user", text }]);
    // Ryoni's tools read the design from the disk, so the disk holds this revision first (R22)
    const tools = this.tools
      ? { kind: "card-studio", project: store.id!, scope, selected: selected.filter(id => LAYER.test(id)).slice(0, 64) } : undefined;
    const plain = { harness: model.harness, provider: model.provider, model: model.model, messages };
    this.sent = { id: store.id!, revision: store.revision, selected, scope, tools: !!tools, plain };
    this.stream = "";
    this.steps = [];
    this.error = "";
    this.retry = text;
    this.complete = false;
    this.state = "reply";
    this.emit();
    (tools ? store.flush() : Promise.resolve()).then(() => {
      if (turn === this.turn) this.start(turn, tools ? { ...plain, tools } : plain);
    }, (error: Error) => {
      if (turn === this.turn) this.fail(error?.message || tr("Studio could not save the changes. Use Undo or retry saving."));
    });
    return true;
  }

  private start(turn: number, request: unknown): void {
    this.running = turn;
    this.engine.send(turn, request).catch(() => {
      if (this.running === turn) this.running = null;
      if (turn === this.turn) this.fail(tr("Ryoni could not finish this reply. Check your connection and model."));
    });
  }

  private receive(line: string): void {
    if (this.state !== "reply") return;
    let frame: Record<string, unknown> | null = null;
    try {
      const value = JSON.parse(line);
      if (value && typeof value === "object" && !Array.isArray(value)) frame = value;
    } catch { /* unreadable */ }
    if (!frame || frame.error || this.complete) {
      // Ryoni lists its tools from its own server but starts them from this engine's PATH, which
      // can lack `ryoku-hub studio mcp`: the turn goes once more without them, after this engine
      // exits (main runs one reply at a time)
      if (frame?.error && frame.code === "tools" && this.sent!.tools && !this.complete) {
        this.sent!.tools = false;
        this.again = ++this.turn;
        this.stream = "";
        this.steps = [];
        return this.emit();
      }
      const coded = frame?.error ? codeText(frame.code) : null;
      return this.fail(coded ?? (frame?.error ? String(frame.error).slice(0, 400) : tr("Ryoni returned an unreadable reply. Update Ryoni and try again.")));
    }
    if (frame.done === true) this.complete = true;
    else if (this.sent!.tools && typeof frame.tool === "string" && typeof frame.ok === "boolean") this.steps = this.steps.concat([{ name: frame.tool, ok: frame.ok }]);
    else if (typeof frame.delta === "string" && this.stream.length + frame.delta.length <= REPLY) this.stream += frame.delta;
    else return this.fail(tr("The reply was incomplete or too long. Ask for a smaller change."));
    this.emit();
  }

  private exited({ turn, code, timedOut }: Exit): void {
    if (this.running === turn) this.running = null;
    if (this.again === this.turn && this.running === null) {
      this.again = 0;
      this.start(this.turn, this.sent!.plain);
    }
    if (turn !== this.turn || this.state !== "reply") return this.emit();
    if (timedOut) return this.fail(tr("Ryoni timed out. Try a shorter request."));
    this.finished(code === 0);
  }

  private finished(ok: boolean): void {
    if (!ok || !this.complete || !this.stream.trim()) return this.fail(tr("Ryoni could not finish this reply. Check your connection and model."));
    let result: { text: string; edits: unknown[] };
    try { result = Tools.parse(this.stream); } catch { return this.fail(tr("The proposed edits were incomplete. Ask for a simpler change.")); }
    this.stream = "";
    this.history = this.history.concat([{ role: "assistant", text: result.text || tr("Review the proposed changes."), steps: this.steps }]);
    this.steps = [];
    const sent = this.sent!;
    // an answer to a question is words, whatever else came with it
    if (!result.edits.length || sent.scope === "ask") {
      this.state = "";
      this.retry = "";
      return this.emit();
    }
    void this.settle(result.edits, sent);
  }

  private async settle(edits: unknown[], sent: Sent): Promise<void> {
    const moved = this.moved(sent);
    if (moved) return this.refuse(moved);
    this.state = "validate";
    this.emit();
    const turn = this.turn;
    const built = await this.build(edits, sent, turn);
    if (turn !== this.turn) return;
    const late = this.moved(sent);
    if (late) return this.refuse(late);
    if (!built) return this.refuse(sent.scope === "selection" ? tr("That answer changes more than the layers you picked. Nothing changed. Choose Card, then send it again.")
      : tr("That answer could not be put on the card. Nothing changed. Send it again, or ask for one thing at a time."));
    this.state = "";
    this.original = this.parked = !this.shown;
    // bound to the selection it arrives to; Selection's is still the one at send
    const selected = sent.scope === "selection" ? sent.selected : this.store.selection;
    this.proposal = { ...built, on: built.edits.map(() => true), skipped: edits.length - built.edits.length,
      id: sent.id, revision: sent.revision, selected, turn, stale: false };
    this.mark("waiting");
    if (this.shown) this.store.setPreview(built.data);
    if (this.shown && plays(built.data)) update({ playing: true, back: false, focus: "" }); // motion is seen moving
    // the first picture on an empty design has nothing to be compared with, and people closed the
    // window on it believing it was theirs: it stays, and Undo takes it away
    const { layers, card } = this.store.project!;
    if (!layers.length && !card.scene?.preset) return this.apply();
    this.emit();
  }

  private refuse(reason: string): void {
    this.mark("failed");
    this.fail(reason);
  }

  // Says on the reply what became of it.
  private mark(outcome: Outcome): void {
    const at = this.history.findLastIndex(m => m.role === "assistant");
    this.history = this.history.map((m, i) => i === at ? { ...m, outcome } : m);
  }

  // What of these edits this card can take. Go has the last word on a value: when it refuses the
  // whole, the edits go in one at a time and only what it refuses is left out.
  private async build(edits: readonly unknown[], sent: Sent, turn: number): Promise<Built | null> {
    let broken = false;
    const attempt = async (list: readonly unknown[]): Promise<Built | null> => {
      let made: ReturnType<typeof Tools.propose>;
      try { made = Tools.propose(editing(this.store.project!), this.library, this.schema!, list, Studio, sent.scope, sent.selected); } catch { return null; }
      const data = await this.engine.validate(sent.id, wordsInside(this.store.project!, made.data)).catch(error => {
        broken = ["timeout", "missing"].includes((error as { kind?: string })?.kind ?? "");
        return null;
      }) as Project | null;
      if (!data || data.version !== 1 || !Array.isArray(data.layers)) return null;
      return {
        // Project.qml's commit lets go of parts whose parent left
        data: data.layers.some(l => !!l.parentPart) ? { ...data, layers: Studio.releaseParts(data.layers) } : data,
        select: made.select, edits: made.used.map(i => list[i]),
      };
    };
    let best = await attempt(edits);
    if (best || edits.length < 2) return best;
    for (const edit of edits) {
      if (broken || turn !== this.turn) return null;
      const kept: readonly unknown[] = best?.edits ?? [];
      const next = await attempt([...kept, edit]);
      if (next && next.edits.length > kept.length) best = next;
    }
    return best;
  }

  /** Ticks one edit of the proposal on or off; the card shows what is left at once. */
  async toggle(index: number): Promise<void> {
    const p = this.proposal;
    if (!p || p.stale || this.busy || !this.sent) return;
    const on = p.on.map((value, i) => i === index ? !value : value);
    if (!on.includes(true)) return;
    const built = await this.build(p.edits.filter((_, i) => on[i]), this.sent, this.turn);
    if (!built || this.proposal !== p || p.stale) return;
    this.proposal = { ...p, on, data: built.data, select: built.select };
    if (!this.original && this.shown) this.store.setPreview(built.data);
    this.emit();
  }

  // The canvas previews a proposal only while a panel on screen offers Apply and Discard for it
  show(): () => void {
    if (++this.shown === 1 && this.parked) {
      this.parked = false;
      this.compare(false);
    }
    return () => {
      if (--this.shown > 0 || !this.proposal || this.original) return;
      this.compare(true);
      this.parked = true;
    };
  }

  // the person's Original and Preview switch
  compare(original: boolean): void {
    const p = this.proposal;
    if (!p || p.stale || original === this.original) return;
    this.original = original;
    this.store.setPreview(original ? null : p.data);
    this.emit();
  }

  apply(): void {
    const p = this.proposal;
    if (!p || this.busy) return;
    if (p.stale) {
      this.dropProposal();
      return this.fail(tr("The design changed. Send your request again to keep your latest edits."));
    }
    this.proposal = null;
    this.original = false;
    this.retry = "";
    if (this.store.preview !== p.data) this.store.setPreview(p.data);
    if (!this.store.applyPreview()) return this.fail(tr("The design changed. Send your request again to keep your latest edits."));
    // one layer changed is one to go on with; after more, the card shows without handles over it
    this.store.select(p.select && p.edits.length === 1 ? [p.select] : p.selected);
    update({ back: false, focus: "" }); // the stage shows the front, whole, as AssistantSession.qml did
    this.applied = this.store.project;
    this.mark("applied");
    const turn = this.turn;
    this.store.flush().catch((error: Error) => {
      if (turn !== this.turn) return;
      this.error = error?.message || tr("Studio could not save the changes. Use Undo or retry saving.");
      this.emit();
    });
    this.emit();
  }

  discard(): void {
    this.dropProposal();
    this.mark("discarded");
    this.retry = "";
    this.emit();
  }

  // the panel offers it while the applied proposal is still the design's latest step
  get canUndo(): boolean {
    return !!this.applied && this.applied === this.store.project && !this.busy && !this.proposal;
  }
  undo(): void {
    if (!this.canUndo) return;
    this.store.undo();
    this.applied = null;
    this.mark("discarded");
    this.emit();
  }
}
