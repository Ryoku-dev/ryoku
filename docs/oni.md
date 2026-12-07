# Oni

Oni connects your own agent harness and your own models to the Ryoku desktop.
It runs nothing hosted: the harness is one you installed (Claude Code, Codex,
omp, pi, Hermes or one you register), the models are the endpoints you add,
the model servers you run or the sign-ins your harness already holds, and every
key stays on this computer. It also hosts your chats with a harness, lets an
agent use your apps, and, if you turn it on, a browser of its own.

Oni is off by default, and nothing of it runs while it is off. Ryoku Settings >
Oni System has the switch and an Open Ryoni row. Everything else is set up in
the Oni area of the Ryoni app.

## The parts

| Program | What it does |
|---|---|
| `onid` | The Oni daemon. It answers the harness and the desktop, runs tools and asks, holds the approvals, serves the Gate, hosts chats with harnesses, runs desktop and browser tools, keeps the log, and starts the Kura keeper and the Shield. The shell daemon starts it when something needs it, and it stops after a minute with nothing to do. |
| `ryoni` | The command line. A harness uses it for desktop tools and Kura items; you use it to check and switch things. |
| `ryoni-app` | The Ryoni app, "Ryoni" in the launcher. It is one window: Ryoni's own pages for chat, agents and teams, and the Oni area where Oni is set up. It also draws Kura's passphrase prompt. |
| `onid-pointer`, `onid-keyboard` | Small helpers that move the pointer and type for an approved tool or login fill. |

Inside `onid` live three things with their own names:

- **the Gate**, a model endpoint on this computer that your harnesses can use
  instead of calling a provider themselves;
- **Kura**, a sealed store for keys, variables and logins that an agent can use
  without ever reading them;
- **the Shield**, the sandbox a harness runs in when Oni starts it.

## Turning it on

Turn on Oni System in Ryoku Settings, or run `ryoni on`. Then open Ryoni (the
Open Ryoni row, the launcher, or `ryoni app`), go to the Oni area, pick a
harness on Harnesses and connect it.

The Gate is off until you turn it on, from the Models page or `ryoni gate on`.
Kura is empty until you set a passphrase on the Kura page. Browser use is off
until you turn it on and install what it needs (see Browser use).

## The app

Ryoni is one window. Its sidebar leads to Ryoni's own pages (chat, agents,
projects, teams, memory and their settings) and to **Oni**, whose own list has
seven pages. Ryoni's Ask and Agents pages are real chats hosted by `onid`;
its projects, goals, memory, teams, dreams and routines show sample data for
now, marked on the top bar. The Oni area always talks to the real `onid`. Ryoni keeps no keys of its own:
every key an agent may use is set up in Kura, and a card that asks for one opens
Kura's page to add it.

`ryoni app <page>` opens one Oni page by its name.

- **Overview** (`overview`): Oni, the Gate and Kura at a glance, tokens used
  through the Gate over 24 hours, 7 days or 30 days, which harness and which
  model used them, approvals waiting and the latest activity.
- **Harnesses** (`harnesses`): every registered harness, whether it is
  installed, connected, wired to the Gate and shielded. Connect or disconnect
  one, pick its model, run a test, copy its setup prompt, and choose the one
  Oni uses for its own asks.
- **Models** (`models`): the Gate. Its switch and address, the endpoints and
  llama.cpp servers, every model with its class, the routes, the clients
  allowed in, the decision model and the token savers.
- **Kura** (`kura`): set up, lock and unlock the store, add variables, keys and
  logins, and say where each may be used.
- **Approvals** (`approvals`): what is waiting for an answer, the rule for each
  kind of tool, the grants you gave, and the Shield's switch and hidden paths.
- **Activity** (`activity`): one timeline of asks, actions, tool calls, model
  requests, Kura uses and harness changes, newest first, and the switch that
  keeps or drops text in the log. Ryoni's team ledger is a separate page,
  Ledger.
- **Knowledge** (`knowledge`): Prowl's indexed projects, the skill text Oni
  gives a harness, the voice command switch, and your recent asks.

The app follows the style and the colours chosen in Settings, and has no
picker of its own. A second `ryoni-app` or `ryoni app <page>` hands its page to
the window that is already open.

## Harnesses

A harness is an agent program you already use. Oni knows five out of the box,
Claude Code, Codex, omp, pi and Hermes, and you can register any other with
`ryoni harness register` or on the Harnesses page.

**Connecting** a harness installs Oni's skill (a `ryoku-oni` folder in the
harness's skills folder) and the hook or plugin that harness takes, which runs
`ryoni harness-hook` on each prompt. A whole file Oni installs gets a receipt
beside it (`<file>.ryoku-receipt`); a hook entry inside the harness's own
settings is recognised by its content. Anything you changed afterwards is left
alone. The hook says nothing while Oni is off. **Disconnecting** removes what
Oni installed and still finds unchanged. A file you changed afterwards stays
and Oni names it. Everything else Oni installed is still removed, and the
folders Oni created go once they are empty.

Chats need the harness to speak ACP; see Chats.

The harness Oni uses for its own asks (the Alt+Space bar, Oni Actions on
selected text with Super+Shift+O, and the Alt+Ctrl voice command) is the one
marked "Use this harness for Oni".

### What Oni writes into a harness's config

While the Gate is on, a connected harness is also **wired** to it: Oni writes
the Gate's address with that harness's own client token into the harness's own
config.

| Harness | File | Oni's part |
|---|---|---|
| Claude Code | `~/.claude/settings.json` | `env.ANTHROPIC_BASE_URL` |
| Codex | `~/.codex/oni.config.toml` | a profile named `oni`, used only when you pick one of the Gate's models |
| omp | `~/.omp/agent/models.yml` | a provider block between `# oni:begin` and `# oni:end` |
| pi | `~/.pi/agent/models.json` | `providers.oni` |
| Hermes | `~/.hermes/config.yaml` | a provider block between `# oni:begin` and `# oni:end` |

A harness's own folder variable (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`,
`PI_CODING_AGENT_DIR`, `HERMES_HOME`) moves the file with it. Beside the file
Oni keeps `<file>.oni-backup`, the file as it was before Oni's first change,
and `<file>.oni-receipt`, which part is Oni's and its digest. The prompt hook
in Claude Code's `settings.json` and Codex's `hooks.json` has its own pair
beside its file, `<file>.oni-hook-backup` and `<file>.oni-hook-receipt`, so
each can be undone on its own.

For Claude Code and pi, Oni wires over a value you already set in that place
(`env.ANTHROPIC_BASE_URL` or `providers.oni`). It keeps your exact value in
its receipt and puts it back when the wiring is undone or the harness is
disconnected.

For Codex, omp and Hermes, Oni does not write over an entry of yours. It
refuses, names the entry, and asks you to rename or remove it and connect
again.

A value Oni never wrote is yours. With nothing wired, it is left exactly as it
is and is not reported as edited by hand, and disconnecting still removes what
Oni installed.

The wiring is undone when you disconnect the harness, when you turn the Gate
off, when you turn Oni off, and by `onid retire`. Removing the package undoes
it too on Arch, CachyOS, Fedora and Void, for every user with Oni state (an
upgrade leaves it in place). NixOS has no removal step, so run `onid retire`
before you take Oni out there. Undoing puts back exactly what was there. If
you edited Oni's part since, Oni does not overwrite your change: the
Harnesses page shows the conflict and the file.

An agent cannot ask Oni to run another agent: `ryoni ask` from inside a
session or the Shield is refused.

### The Shield

When Oni starts a harness (an ask from the desktop, a test, or
`ryoni harness run <id>`) it runs it in the Shield by default. Inside, the
harness sees:

- the whole system read-only, and its workspace and its own state folders
  writable;
- none of your keys and secrets: `~/.ssh`, `~/.gnupg`, cloud and deploy
  credentials, package publishing tokens, password managers and the login
  keyring, browser, chat and mail profiles, shell history, Oni's own config,
  state and Kura, the state of every other registered harness, the `.env`
  files in the workspace, and any extra paths you add on the Approvals page;
- private `/tmp`, `/dev/shm` and `/run`, with only Oni's agent socket inside;
- an environment cleared and set from the harness record.

The network stays open. The Shield needs bubblewrap at `/usr/bin/bwrap` and
unprivileged user namespaces. The Harnesses and Approvals pages show what this
machine can enforce: full, partial with the reasons (an older bubblewrap, or a
kernel before 6.12 without Landlock socket scoping), or none. With none, Oni
refuses to run a shielded harness rather than run it open.

A shielded harness acts outside its workspace only through Oni's tools, and
those ask first. A program run with `ryoni tool exec` runs outside the Shield,
as you, once you approved that exact command, and the approval says so: "It
runs outside the Shield, as you, in" and the folder.

Each harness has a switch to run unshielded, and `ryoni harness run <id>
--unshielded` does it for one session. An unshielded harness runs as you, with
everything that means (see the limits below).

## Chats

A chat is a conversation with a harness that `onid` hosts over the Agent Client
Protocol (ACP). `onid` is the only ACP client: it starts one harness process
per chat, inside the Shield as the harness's record says, and keeps the chat
when the Ryoni window closes. Ryoni's Ask and Agents pages and `ryoni chat`
use the same chats.

**Harnesses.** omp and Hermes speak ACP themselves (`<command> acp`; Oni runs
omp with `--approval-mode always-ask`, so the chat's mode decides). Claude Code,
Codex and pi need an adapter program on `PATH` that Oni names but never
installs. Ryoku ships the Claude Code and Codex adapters (`claude-agent-acp-bin`,
`codex-acp-bin`); if one is missing, update or reinstall Ryoku (`ryoku update`).
`pi-acp` is not packaged:

| Harness | Adapter | Install |
|---|---|---|
| Claude Code | `claude-agent-acp` | comes with Ryoku |
| Codex | `codex-acp` | comes with Ryoku |
| pi | `pi-acp` | `npm install -g pi-acp` |

Another harness is registered with `--acp` or `--acp-command=CMD` and
`--acp-args=ARGS` (`ryoni harness register`).

**Kinds and modes.** An Ask chat works in a scratch folder Oni keeps for it,
an Agent chat in a folder you name. A chat's mode says how far it goes before
asking: `read-only` (the harness may read, search, think and fetch inside its
folder, and Oni refuses the rest), `ask` (the default: only those reads and
`ryoni tool` calls go ahead, the rest asks) or `auto` (everything the harness
asks for). A harness's own permission requests are advisory; what keeps it in
its folder is the Shield.

**Permissions are approvals.** A question the harness asks (run a command, change
a file) is an approval of the kind "agent": it shows on the desktop pop-up, on
the Approvals page and in the chat, with the answers the harness offers.
Only you answer. No answer in 10 minutes cancels it. A `ryoni tool` call the
harness makes asks through Oni's own approvals and shows in the chat too.

**Transcripts.** A chat is kept by default, one folder per chat under
`~/.local/state/ryoku/oni/chats/` with its summary and its events. Every
string is redacted and Kura-scrubbed before it is written, and the deltas of one
message are merged, so a transcript has fewer, longer text events than the
live feed. The `chat.history` setting (`oni.chat.history`) turns this off, and
every new chat is then temporary. A **temporary chat** lives in memory only and
leaves nothing behind when `onid` ends (`ryoni chat new --temporary`).
Deleting a chat removes its transcript and an Ask chat's scratch folder.

**Resume.** A chat outlives the window, not `onid`: when `onid` ends, the chat
is left stopped and the next message starts its harness again and asks it to
reopen its own session. If the harness cannot, the chat goes on in a fresh one
and says so; the transcript stays. A chat's harness stops after 15 minutes
with no turn and no open question (`oni.chat.idleStopMinutes`, 0 never,
at most 1,440), and `onid` stays up while one runs.

```sh
ryoni chat new --agent --harness=omp --mode=ask   # Agent chat in this folder
ryoni chat send <id> "what does this repo build?" # prints the turn as JSON lines
ryoni chat log <id> [--since=SEQ]; ryoni chat list [--kind=ask|agent]
ryoni chat mode <id> read-only; ryoni chat model <id> <model>
ryoni chat cancel|stop|delete <id>
```

`chat send` exits 0 when the turn ended normally, 3 when it was cancelled and 1
when it failed; `--no-wait` returns at once and `--image=PATH` attaches a
picture.

## The Gate

The Gate is a model endpoint on this computer. It listens on
`127.0.0.1:4102` and `[::1]:4102` (the port is `oni.gate.port`), only while
Oni and the Gate are both on. The shell holds the port while `onid` sleeps and
starts it on the first request. It answers only requests addressed to
localhost and refuses any request from a web page.

Routes, each also under `/s/<token>/`:

- `GET /v1/models`
- `POST /v1/chat/completions` (OpenAI Chat Completions)
- `POST /v1/responses` (OpenAI Responses)
- `POST /v1/messages` and `POST /v1/messages/count_tokens` (Anthropic Messages)

A harness may speak any of the three, and the Gate translates when the
provider speaks another, streaming included.

### Clients

Every request carries a client token, `oni-` and 32 more characters, in the
path (`/s/<token>`), as a bearer token or as `x-api-key`. Connecting a harness
while the Gate is on makes its client. Others are made on Models > Clients,
which shows the token once. Oni keeps only a hash of it in `gate.json`. A
client may have 16 requests in flight.

A client names a model as:

- `oni/<route>`: a route. `auto`, `fast`, `smart` and `local` are built in and
  you can make your own, each an ordered list of models, with a "local only"
  switch;
- `<provider>/<model>`: that model alone, named by the provider's id (an
  endpoint you added, or `llamacpp` for a llama.cpp server);
- a name the harness uses on its own (`claude-sonnet-...`), which the client's
  mapping sends to a route, a model or the harness's own provider. A new
  client sends every name to `oni/auto`.

The Gate tries the route's models in order, skips one that lacks what the
request needs (tools, pictures, context length) or is resting after a failure,
keeps one conversation on one model for 30 minutes, and fails over to the next
only before the first byte reached the harness. Every answer carries
`x-oni-model`, `x-oni-provider` and `x-oni-attempts`.

### Providers

The Gate has no built-in list of providers. It knows three kinds, all of them
yours, and never contacts anything else:

- **Endpoints you add.** An OpenAI-compatible address (or an Anthropic Messages
  or an OpenAI Responses one) with a name, a base URL, how the key is sent
  (bearer token, none, a named header, or Cloudflare's account id and token)
  and the Kura key item that holds the key. The Gate never sees the key; Kura
  attaches it to the request. Oni asks the endpoint for its models, and a
  model it does not list can be added by name, with its own class and tool
  settings. An endpoint on this computer or your local network must be marked
  as allowed to be private when you add it; without that the Gate refuses to
  connect to it. Add them on the Models page.
- **llama.cpp servers.** Oni never installs llama.cpp and never starts a server
  for your chats. It looks at the addresses you list, `127.0.0.1:8080` and
  `127.0.0.1:9931` until you change the list (at most 16, with
  `ryoni gate local add`, `move` and `remove` or on the Models page). A server
  is listed but off until you switch it on, and nothing is sent to it before
  that, since anything could be listening on its port. Before using one on
  this computer, Oni checks who listens at its address and refuses a program
  inside a shield or one running as another person; a server that fails the
  check is listed with the reason and never used. A server on another machine
  of your network cannot be checked, so it is used because you set its
  address. There is no Ollama support: a model served by Ollama is reached as an
  endpoint you add.
- **Sign-ins your harnesses already hold**, passed through untouched (below).

An endpoint has a tier, free, credits or paid. Left empty it is free for an
address on this computer or a private network and paid otherwise. An automatic
route never reaches a paid model: only a request that names it does.

### Subscriptions stay with their harness

A subscription sign-in is never stored by Oni. It stays with its harness, and
a request passes through only for a client whose pass-through switch you turned
on (Models > Clients) and only when its model name is mapped to "its own
provider". Oni keeps nothing of the sign-in and sends it nowhere else.

- **Claude Code**: its own request, with its own sign-in, goes to
  `https://api.anthropic.com` untouched.
- **Codex**: with pass-through on, Oni writes this provider into Codex's Oni
  profile (`~/.codex/oni.config.toml`, see below), and Codex attaches its own
  sign-in, ChatGPT or an OpenAI API key, to the requests it sends there:

  ```toml
  model_providers.oni = { name = "Oni", base_url = "http://127.0.0.1:4102/s/<client token>/v1", wire_api = "responses", requires_openai_auth = true }
  ```

  `requires_openai_auth = true` is what makes Codex send its sign-in to a
  provider other than its own. With pass-through off Oni leaves it out, since
  it makes Codex show its login screen to a person who never signed in. The
  provider's name stays Oni: only a provider named OpenAI gets Codex's
  compressed bodies and ChatGPT routing headers, which the Gate cannot read.
  A request made with a ChatGPT sign-in goes to
  `https://chatgpt.com/backend-api/codex`, one made with an API key to
  `https://api.openai.com/v1`; the hosts are fixed and no setting changes
  them. The Gate carries on only the headers Codex needs there (the sign-in,
  the body's shape and the ones that keep a turn on one backend), never
  cookies, relays the answer byte for byte and counts the tokens of the
  finished response. A ChatGPT sign-in's request for Codex's model list is
  relayed the same way.

A harness's model names that you do not map go to a route or a model instead,
and a request that cannot pass through (pass-through off, or no sign-in on the
request) is refused with a sentence that says what to change.

### How a request is routed

Every request that goes to `oni/auto` is sorted by the class of model it
needs, **light**, **standard** or **strong**, and the models of that class are
tried first, then the nearest class. This always works with no decision model:
rules answer. `oni/fast` asks for light, `oni/smart` for strong, and
`oni/local` keeps your order of llama.cpp servers and takes the largest model.

**A model's class** comes from the first of these that says: your own setting
for it (`ryoni gate model set <provider/model> class=light|standard|strong`, or
on the Models page); its parameter count, the server's or the one written in
its id (`7b`, `270m`), where up to 4.5 billion is light, up to 14 billion
standard and more strong; what its listing says (a reasoning model is strong,
a context window of 8,192 tokens or less light); words in its id (`mini`,
`nano`, `lite`, `haiku`, `small`, `tiny`, `micro`, `instant`, `flash` are
light, `opus`, `pro`, `max`, `ultra`, `sol`, `large`, `thinking`, `reasoner`,
`r1`, `o1`, `o3` strong, light winning over strong); otherwise standard. The
Models page shows what decided each one.

**The rules** read the request's last message, its size, tools and reasoning
effort, and the first that matches decides; each is "sure", "likely" or
"unsure":

1. The harness named a model whose name says a class, such as `haiku` or
   `opus`: that class (sure).
2. Housekeeping, such as a title or a summary, with no tools and a short
   message or answer: light (sure).
3. High reasoning effort: strong (sure).
4. Low or no reasoning effort and no code, system or planning words: light for
   200 characters or fewer with no tools, else standard (likely).
5. A request over 60% of the largest window among the models that could take
   it: strong (likely).
6. Words that ask for weighing or planning (compare, trade-offs, strategy,
   architecture and the like), or a question over 1,500 characters: strong
   (likely).
7. Code or system words, a code fence, or any tools: standard (likely).
8. A short first message, 200 characters or fewer, no tools: light (unsure).
9. Anything else: standard (unsure).

A new message of yours decides anew; the tool steps that follow keep its class.
A decision is kept for ten minutes per client and text.

**Which models are tried.** Within a class, a model on this computer goes first,
since it needs no account and has no quota; then by measured speed for light
work and for `fast`, and by steadiness for the rest. A model is skipped when it
is paid and was not named, when the request has tools and it does not call
them or nobody knows whether it does, when its window is smaller than the
request, or while it rests after failures. Each answer's reason in the ledger
says why that model was first.

**Does it call tools?** For a model whose listing does not say, run the tools
test: `ryoni gate model test-tools <provider/model>` (or the button on the
Models page) sends one request that forces one dummy tool and remembers for 24
hours whether the model called it. A model that answered in text is marked as
not calling tools. Your own setting, `tools=yes` or `tools=no` in
`ryoni gate model set`, wins over the test.

### The decision model

A decision model is optional. When it is set, it can refine the rules'
answer; it never blocks one. An error, a timeout, a busy slot or a confidence
below the floor (0.55 unless you set another) leaves the rules' answer
standing; three failures in a row make Oni leave it alone for two minutes.

It must be a decision or classification model: a small model that answers a
question about the request, never a chat model. Three kinds:

- `systemone`: a System One endpoint, `POST /v1/systemone`. TypeSafe's hosted
  Jev (`https://api.typesafe.ai`, model `jev-latest`) is offered in the form,
  with its key in a Kura item; so is a llama-server you run yourself.
- `openai`: an OpenAI-compatible classifier URL and model that Oni asks to
  classify. It is marked experimental.
- `local`: a `llama-server` that Oni starts on loopback with a decision model
  file you pick or download. See below.

Its **mode** is `ambiguous` (the default: ask only when the rules are not
sure), `always` or `off`. It is shown only the last message you wrote, cut to
4,000 characters: never the system prompt, earlier turns, tool output,
pictures, headers or keys. Two decisions run at a time and a verdict is kept
for ten minutes. The default budget is 1,500 ms for a host off this computer
and 800 ms on it (0 to 5,000 ms).

**Consent.** A remote decider is off until you confirm that the last message,
up to 4,000 characters, goes to that host. The confirmation names the host
and lapses when the host changes. A request that may only use local models
never asks a remote decider.

**Local decider.** Oni starts `llama-server` from `PATH`, or from the full
path you give, only for this and only while the Gate is on. It binds to
`127.0.0.1` on a free port with a 1,024-token window, one slot and at most
four threads, and it frees the model after 120 seconds without a request.
Oni refuses a model file over 600 MB. Oni never installs llama.cpp; if
`llama-server` is not there, the decider says so and the rules route alone.
Two presets can be downloaded on request, each pinned by address and SHA-256
and kept under `~/.local/share/ryoku/oni/deciders/`:

| Preset | File | Size | Memory loaded | Licence |
|---|---|---|---|---|
| `julia-1-q8` | Julia-1-Q8_0.gguf | 168 MB | about 320 MB | Apache-2.0 |
| `laya-q8` | Laya-Q8_0.gguf | 449 MB | about 490 MB | Apache-2.0 |

Both are ggml-org's GGUF builds from Hugging Face. The memory figures were
measured with the decider's own flags on llama.cpp's CPU build.

From the command line:

```sh
ryoni gate decider                        # settings, whether it is asked now, why not
ryoni gate local download julia-1-q8      # fetch a preset on request
echo '{"kind":"local","modelFile":"/home/me/.local/share/ryoku/oni/deciders/Julia-1-Q8_0.gguf"}' | ryoni gate decider set
echo '{"kind":"systemone","url":"https://api.typesafe.ai","key":"TYPESAFE_API_KEY","model":"jev-latest","remoteConsent":true}' | ryoni gate decider set
ryoni gate decider test "compare two designs"   # rules and decider, routes nothing
ryoni gate local start                    # load the local decider now
ryoni gate local stop
```

`gate decider set` takes the whole settings object (`kind`, `mode`, `url`,
`key`, `model`, `timeoutMs`, `floor`, `remoteConsent`, `server`, `modelFile`)
and refuses unknown fields.

### Token savers

Models > Savers trims tool output before it reaches a model, and is off by
default. **Safe** strips terminal escape codes and progress redraws and
replaces an exact repeat of an earlier tool result over 512 bytes with a
pointer to it. **Strong** also folds runs of four or more near-identical lines
and cuts a result over 16 KiB to its first 8 KiB and last 4 KiB, keeping the
whole result for 24 hours so `ryoni saved <id>` can print it. A cut result is
kept only for a request that was actually answered. Only tool output changes;
your text, the model's text and tool calls never do. The tokens saved are an
estimate.

### Limits that keep the Gate standing

The Gate holds at most 256 MiB of request bodies at once across all clients,
takes one body up to 64 MiB, drops a client that sends none of its body for
60 seconds, keeps at most 256 connections open and reads at most 64 KiB of
headers. A client past one of these gets a plain refusal in its own protocol.

### The ledger

`gate/ledger.db` keeps hourly counts per client, provider and model (requests,
failures, tokens in and out, cache reads and writes, the saved estimate, time
to first byte) for 400 days, and the last 1000 requests: time, client,
protocol, the model asked for, the provider and model that answered,
attempts, tokens, duration, status and why that model was picked. Model and
provider names in a row are cut to 256 bytes and the reason to one line of
300. A usage report shows the 50 biggest groups and sums the rest as "other".
The ledger never keeps the text of a request or an answer.

## Desktop use

`ryoni tool desktop <verb>` reads and drives other apps through AT-SPI
(accessibility), with the pointer and keyboard only as a last step. It needs
Python with PyGObject and AT-SPI 2 (the `ryoku-shell` package depends on them),
`grim` for pictures and `wl-clipboard` for paste. Verbs that name an app take
`--app <name | part of a title | pid:N>`; `--window N` picks a window.

| Verb | What it does |
|---|---|
| `status`, `list` | Session facts; apps with accessible windows (up to 50). No approval. |
| `windows --app A` | The app's windows, with size and, when the window manager says, position. |
| `state --app A [--window N] [--element N] [--query T] [--max N] [--frames]` | The window as an indexed tree: `index role (states) name, Value: ..., Secondary Actions: ...`. |
| `wait --app A (--text T \| --enabled T \| --window-title T) [--timeout MS]` | Poll every 250 ms (default 10 s, at most 120 s). |
| `click`, `move --app A (--element N \| --x X --y Y) [--button] [--count 1-3]`, `scroll ... --direction D [--pages N]` | Act on an element, or on a point. |
| `action --app A --element N --name ACTION`, `set-value --app A --element N -- VALUE` | Use an element's own action; set a field. |
| `type [--app A [--element N]] -- TEXT`, `paste [--app A] [--chord C] -- TEXT`, `key [--app A] CHORD` | Text (at most 16,384 bytes) and keys. Paste gives the clipboard back. |
| `screenshot [--app A [--annotate]]` | The whole screen, or one window with each actionable element boxed and numbered by its index. |

**The tree.** An element keeps its index while it exists in that window; read a
state again after the window changes and use indexes within two minutes (Oni
keeps the last 32 states). Reads return at most 1,200 elements; a cut is marked
at the parent, which `--element` reads on. Password fields show `[redacted]`. An
action returns the window again, as only the changes since your last read when
that is at most half the size of the whole tree. `--frames` adds window-local
boxes `@x,y wxh`; coordinates are logical pixels from the window's top left.

**Order of preference.** Accessible actions first (`click --element`,
`set-value`, `type --element`), then the pointer and keys. Those reach only the
focused window: they refuse otherwise (`window_not_focused`) unless `--focus`
brings it to the front. The pointer also needs the window manager to say where
the window is, which Oni asks `ryoku wm state` and `ryoku wm caps` (the
window-manager seam); a window with no known place gives `window_not_placed`.
Input goes through `onid-pointer` (absolute) and `onid-keyboard`.

**Pictures.** A window picture is cut from the screen by the window's place and
bounded to 1,280 pixels on its long edge and 900 kB. It is a private file;
the eight newest are kept and they are removed when `onid` stops.

**Result shape.** Every reply has `ok`. An action answers `action` (`path`:
accessibility, pointer, keyboard or clipboard; `delivery`: background or
foreground; `verification`: `verified` with what was read back, or `unverified`
with why) and `state`. With `ok` false, `error` has `code`, `message` and
`next`, and `state` shows the window as it is. Nothing was done unless the code is
`verification_failed`. The codes: `app_not_found`, `app_blocked`,
`window_not_found`, `window_not_focused`, `window_not_placed`,
`element_not_found`, `element_not_enabled`, `element_not_clickable`,
`action_not_supported`, `value_not_settable`, `text_not_insertable`,
`verification_failed`, `wait_timeout`, `screenshot_failed`, `input_failed`,
`clipboard_failed`, `stalled`. Arguments that do not parse, refused approvals
and a missing accessibility service are plain errors instead.

**What is refused.** Oni does not read or drive password managers (1Password,
Bitwarden, Dashlane, LastPass, NordPass, Proton Pass, KeePass). A key chord
that would end the session is a **blocked shortcut**: numeric key codes,
power, sleep and logoff keys, text-console switches, `ctrl+alt+delete`,
`ctrl+alt+backspace`, `ctrl+alt+l` and `super+l`, `alt+F4`, `ctrl+q`, and
`super+shift+e`. It runs only after you approve that one press: it asks every
time, with once or deny, even with full access on or a grant given, and
never inside a plan.

**Approvals.** `windows`, `state` and `wait` ask the way a screenshot does,
once per app. Acting verbs ask for each exact command.

### Plans

`ryoni tool plan < plan.json` runs a JSON array of typed steps (at most 32,
64 KiB) after one approval that lists every step. The step set is closed: `state`,
`wait`, `click`, `move`, `action`, `set_value`, `type`, `paste`, `key`, `scroll`,
`screenshot`. There is no `exec`, Kura or browser step. The whole plan is checked
before anything runs.

```json
[{"op":"click","target":{"app":"Text Editor","element":4}},
 {"op":"type","target":{"app":"Text Editor","element":7},"text":"hi","expect":{"text":"hi"}}]
```

Each step that names an element reads its window first, so a stale index stops
the plan. `expect` (`text`, `enabled`, `window_title` or `changed`) is checked
after a step that acts; a miss stops with `verification_failed`. Two acting
steps in a row that leave the window unchanged and read nothing back stop the
plan as `stalled`. Oni never retries a step. The reply lists each step and, on
a stop, `stoppedAt`, the error and the window as it is.

## Browser use

Browser use lets an agent read and drive web pages in a browser of Oni's own,
through `ryoni tool browser [--engine light|full] <verb> ...`. It is off
(`oni.browser`); nothing of it runs while it is off.

**Two engines, both from Ryoku.** The programs of both engines come with Ryoku
(`obscura-bin` and `agent-browser-bin`, dependencies of ryoku-shell); Oni
downloads nothing. The light engine is Obscura (Apache-2.0), a small headless
browser Oni drives over a pipe; a running session is about 45 MB, against about
400 MB proportional for the full engine, which is agent-browser driving a
Chromium-family browser (chromium, google-chrome, brave and similar) found on
`PATH`. Chromium is optional: without it only the light engine works.

**Which engine runs.** A verb that names one (`--engine light` or `--engine
full`) runs there, and the other engine is stopped first. With none named, the
engine already running is used, else Obscura, else the full engine when Obscura
is missing. A first `open` or `tab new` with no engine named moves to the full
engine, if it is installed, when Obscura fails with something other than a
network error, a blocked address or a timeout, or loads a page with nothing to
read or click. A page blocked as private network is never handed to the full
engine. Site approvals carry over when the engine changes. The light engine
takes only `--interactive` for a snapshot and no `--annotate`; anything else
needs `--engine full`.

**Private profile, no open port.** The full engine runs with its own profile
under `~/.local/share/ryoku/oni/browser/`, never yours, and your browser,
logins and history are not touched. Its controls run on a pipe, and a bridge in
a user and network namespace of its own gives agent-browser the WebSocket it
needs, so no control port exists on this machine's network. A system without
unprivileged user namespaces or `nsenter` (util-linux) cannot use the full
engine; Oni says so rather than open a port. Obscura keeps nothing on disk and
never reaches private network addresses. The browser stops after 10 minutes with
nothing to do, and Oni stops it when browser use is turned off or Oni ends.

**Verbs.** `open <url>`, `snapshot [--interactive] [--compact] [--urls]
[--delta] [--depth N] [--selector CSS]`, `click|check|uncheck <@ref>`, `fill|type
<@ref> <text>`, `press <key>`, `select <@ref> <option>...`, `scroll <direction>
[pixels]`, `wait --text T | --url P | --load STATE`, `tab list|new|switch|close`,
`screenshot [--annotate]` and `get text|url|title`. A snapshot lists
accessible elements with refs: `@e3` on the full engine, `@e2-3` on the light
one. `ryoni tool browser show [--browser ID]
<url>` is separate: it opens a page in your own browser after asking.

**Approvals per site.** The first use of a site (its host, with a port when it
is not the default) asks once for the requester's session while the browser
runs: allow once, for the session, always, or deny. Every verb that reads or
acts on a page checks the address the tab shows first, so a page a click led to
asks too, and a page that redirects somewhere refused is replaced with a blank
one. Pages other than http and https are refused. Rules for the "browser" kind
and full access skip the ask.

**Page content is data.** Everything a verb returns from a page carries an
`untrusted` notice, and page text is cut to 60,000 characters. Pictures are
private files, the eight newest kept.

**Status and memory.** `browser.status` is the only admin operation: it says
which engines are present, whether each is ready, what is running and the
resident memory of the browser and its helper while it runs. Nothing runs at
rest.

## Kura

Kura holds three kinds of item:

- **variables**, a name like `DATABASE_URL` and a value, grouped in sets (one
  per project, for example);
- **keys**, a name like `GITHUB_TOKEN` and a value, optionally for a Gate
  provider;
- **logins**, a username, a password and an optional one-time code seed.

Names are capitals, digits and underscores. A value is at most 64 KiB.

### Where an item may be used

Each item has bindings:

- a **host** (`api.github.com`, or `*.example.com`) with optional methods and
  path, and how the value goes on the request: bearer token, a named header,
  basic authentication, a query parameter, or Cloudflare's account id and
  token;
- a **program**, by absolute path. A program you can write to is pinned by its
  hash, and a changed file no longer matches. A pinned program runs from a
  sealed copy Kura holds in memory, so rewriting the file after the check
  changes nothing; a pinned program over 256 MiB is refused with a note to
  install it where only root can change it, such as `/usr/local/bin`;
- a **window**, for logins: the app and an optional title.

A binding is "Allow quietly" or "Ask first" (one click on the desktop). A use
outside every binding needs your passphrase, typed into Oni's own prompt
window, which offers allow once, allow and bind, or deny.

### How an agent uses an item

An agent never reads a value. It asks Kura to use one in one of three ways:

```sh
ryoni http --auth GITHUB_TOKEN https://api.github.com/user
ryoni run --env NPM_TOKEN -- npm publish
ryoni fill github.com --field password
```

- `ryoni http` sends a request with the key attached and prints the answer.
  HTTPS only unless the binding allows HTTP. Kura refuses private and local
  addresses unless the binding allows them, removes the caller's own
  credentials and cookies, never follows a redirect, and drops `Set-Cookie`
  from the answer.
- `ryoni run` starts a bound program with the items in its environment. The
  program gets a fixed clean environment (the system `PATH`, your `HOME`,
  `USER`, `LOGNAME` and `XDG_RUNTIME_DIR`, and the caller's terminal, locale
  and zone variables such as `TERM`, `LANG`, `LC_*` and `TZ`) plus the named
  variables, and nothing else from the caller. A locale or zone value that
  names a file is dropped. A bare program name is looked up only in the
  system folders. `--env-set` passes a whole set, and `--env-file` reads a
  file of `NAME=oni://set/<set>/NAME` lines.
- `ryoni fill` types a login's username, password, both, or its current
  one-time code into the window that has focus, once approved. The answers
  are once, for this session, or deny; a session answer covers that same
  window only, and the password goes in without a new click only when the
  focused field reports itself as a password field.

Approvals and the prompt window show a program, its arguments or a window
title with control characters and direction marks removed; a long text keeps
its start and end and says how many characters were left out.

`ryoni kura` lists the item names an agent may ask for and where each may be
used, never a value. Output from `http` and `run` passes through a scrubber
that replaces any stored value it sees, and its common encodings, with
`[NAME]`.

### Unlocking

Kura is sealed with a passphrase of at least 8 characters. Unlocking happens
on the Kura page, or in Oni's prompt window when an agent needs an item while
Kura is locked; the prompt window takes three tries. Wrong passphrases are
counted together however they are typed. After three in a row Kura waits 30
seconds before the next try, doubling up to 15 minutes; the right passphrase
clears it, and the wait outlasts a restart of Oni.

Kura remembers which store file this computer last opened and its last save.
If the file is another Kura or an older save, Kura says so and asks for the
passphrase instead of opening at login; typing it accepts the file. If the
main file cannot be read, Kura opens the backup copy and says so, in the
unlock prompt and with a desktop notice.

Kura does not unlock while another program is tracing its keeper, since a
tracer can read the keeper's memory. The use that asked is refused, and a
desktop notice names the tracing process.

Setup shows a **recovery code** once, eight groups of four characters. It
opens Kura when the passphrase is lost. Changing the passphrase keeps the
recovery code; making a new code replaces the old one.

Kura locks when you lock it, when the screen locks, before the computer
sleeps, after the idle minutes you set (never, by default), and when Oni
stops. Locking closes Kura's open connections and wipes the scrubber's copies
of values. While Kura is unlocked by passphrase, `onid` keeps running so the
unlock is not lost.

Each use is recorded with the item, the target and the answer, never the
value. Uses an agent caused are written at most once a minute, and always
when Kura locks or stops; your own changes are saved at once.

**Unlock when I log in** puts a key for Kura in the login keyring, so Kura
opens without a prompt while you are logged in. The cost: any program you run
can then read every Kura value while you are logged in. It is off by default.

Reveal on the Kura page shows one value after you type the passphrase. The
app turns off core dumps at start, so a crash does not write a revealed value
to disk. Oni tells programs apart by the file each runs, which it cannot read
while the app hides itself, so the app shows itself only while it connects to
Oni and hides again at once; a program that stays hidden is refused with a
sentence that says why.

### What Kura protects and what it does not

Kura keeps values out of the agent, the log, the Gate and every file but its
own sealed store. A stored value leaves Kura only as the bytes of a request to
a bound host, the environment of a program Kura started, or keystrokes into an
approved window.

It does not protect against everything:

1. Without the Shield, a program running as you can read the environment of a
   program Kura started, fake a window, watch the keyboard, and drive Oni's own
   app. The Shield is what keeps a harness away from all of that.
2. "Unlock when I log in" puts Kura's key in the login keyring: any program
   you run can then read every Kura value while you are logged in.
3. A program you bind to a value is trusted with it. It reads its settings
   from the folder it runs in, so programs that run configured commands (git,
   npm, cargo, make) hand the value to whoever wrote those settings.
4. Hiding a value in output is a net for accidents, not a guarantee: a value
   that arrives in slow pieces is not hidden, a whole correct guess is
   confirmed, and values shorter than six characters are not hidden. A program
   that changes a value before printing it is not caught either.
5. Inside the Shield the network is open, everything in the workspace is
   readable, and a secret folder created after the session started is visible
   until the session ends.
6. The Gate uses a provider's key without asking; "Ask first" on a binding
   applies to agents.
7. The risk label on a command is a hint from its name, not an analysis.
8. A subscription harness passing through the Gate keeps its own sign-in; Oni
   stores nothing of it. Claude Code's path was proved against a scripted
   provider, and Codex's against the real Codex program with a made-up sign-in
   and a scripted host, not against the live services.
9. A shielded harness can still change its own settings folder, so what it
   writes there (a hook, a plugin) runs the next time that harness starts,
   shielded or not.
10. With full access on, or the Commands rule set to Allow, a shielded
    harness can run any program outside the Shield without asking, so the
    Shield then only limits what the harness does directly.
11. A pin covers the one file, so a pinned script that loads other files
    runs whatever those hold.
12. A pinned program that finds its own files through its own path sees the
    sealed copy, not the folder it came from.
13. The wait after wrong passphrases slows guesses made through Oni. A
    program running as you outside the Shield can read Kura's file and guess
    on its own.
14. When Kura locks it wipes the store's and the scrubber's copies of a
    value. Copies Oni's own runtime made while using it, inside a request or
    a program's environment, are not wiped.
15. A host that honours a method override sent in the body or the query
    (`_method`) can be told to do something other than the method the
    binding allows.
16. Kura's record of which store file it last opened can itself be rewritten
    by a program running as you outside the Shield.

## Approvals and rules

A tool that acts on the desktop asks first: running a program, opening or
closing an app, opening a web page, using Oni's browser (once per site),
typing, clicking or moving the pointer, and taking a screenshot. Reading what
is on screen in another app asks the way a screenshot does, once per app. A plan
asks once for all its steps. A question a chat's harness asks is an approval
too (see Chats).

An approval shows on the desktop and on the Approvals page with what is asked,
who asked, the exact command and a risk word. The answers are once, for this
session (offered only when the asker runs in a harness session), always, or
deny; no answer in 90 seconds is deny. **Only you answer:
an approval can be answered from the desktop pop-up or the Ryoni app, never by
`ryoni` and never by the program that asked.** Oni takes a change to full
access or the Shield switch only from the app.

Approvals > Rules sets each kind of tool (apps, browser, commands, typing and
clicking, screenshots) to "Ask first" or "Allow". Full access skips every tool
approval except a blocked system shortcut, which asks every time. The grants you gave with "always" are listed there with revoke. A
Kura "Ask first" binding asks the same way.

## The log

`requests.jsonl` in Oni's state folder is private to you (0600). Every line
keeps the facts of one request: what was asked, who asked, how it ended, how
long it took, the harness and model. A program a harness runs on its own,
outside an Oni session (a harness you started in a terminal running `ryoni`),
is named after that harness under `via`; this is a label for you, never a
reason to trust the program. While "Keep text of tool calls and asks"
is on, a line also keeps the arguments and, for tool calls, asks and context
lookups, the first 400 bytes of the request and the answer. Text actions such
as translate or rewrite keep only facts. Every kept text has secrets redacted
and Kura values scrubbed. The log keeps 7 days, at most 5000 lines and 4 MiB.

Activity merges this log with the Gate's ledger and Kura's own record of uses,
which names the item, the target and the answer, never the value.
`ryoni log [n]` prints the last lines.

## Commands

From `ryoni help`. Agent commands work inside the Shield; the others need the
desktop side.

| Command | What it does |
|---|---|
| `ryoni context < input.json` | Local facts and knowledge for `{"text": ...}` on stdin |
| `ryoni ask [--remember] < input.json` | Ask the selected harness; `--remember` adds the prompt to the recent asks |
| `ryoni tool <operation> [args...]` | Run a tool: apps, browser, system, desktop, plan, exec |
| `ryoni tool desktop <verb> ...` | Read and drive other apps (see Desktop use) |
| `ryoni tool plan < plan.json` | Run typed desktop steps after one approval |
| `ryoni tool browser <verb> ...` | Use Oni's own browser, or `show` a page in yours (see Browser use) |
| `ryoni http [--auth ITEM] [-X M] [-H 'N: v']... [--data @file\|-\|text] URL` | Send an HTTP request with a Kura credential attached |
| `ryoni run [--env NAME[=ITEM]]... [--env-set SET] [--env-file FILE] [--tty] -- program [args...]` | Run a bound program with Kura variables in its environment |
| `ryoni fill <login> [--field username\|password\|code\|both]` | Type a Kura login into the focused window once approved |
| `ryoni kura` | List Kura item names and where each may be used, never values |
| `ryoni saved <id>` | Print the full tool result a token saver cut |
| `ryoni status` | Show Oni, its harness, the Shield, the Gate and Kura |
| `ryoni on`, `ryoni off` | Switch Oni on or off |
| `ryoni app [page]` | Open the Ryoni app, on an Oni page when one is named |
| `ryoni action < action.json` | Run a desktop action, such as translate or rewrite |
| `ryoni history [clear]` | List or forget the recent asks |
| `ryoni harness list` | List the registered harnesses |
| `ryoni harness register <id> <command> [name] [flags]` | Add a harness to the registry |
| `ryoni harness unregister <id>` | Remove a harness from the registry |
| `ryoni harness select <id>` | Make a harness the one asks run on |
| `ryoni harness connect <id>` | Install Oni's skill and hook into a harness |
| `ryoni harness disconnect <id>` | Remove Oni's skill, hook and Gate wiring from a harness |
| `ryoni harness refresh [id]` | Check again what is installed and connected |
| `ryoni harness test [id]` | Run a short prompt to prove a harness answers |
| `ryoni harness run <id> [--unshielded] [-- args...]` | Run a harness in an Oni session on this terminal |
| `ryoni chat new\|send\|log\|list\|stop\|cancel\|delete\|mode\|model` | Start and drive the chats `onid` hosts (see Chats) |
| `ryoni models [harness]` | List the models a harness offers |
| `ryoni model [set <id>]` | Show or set the model quick asks use |
| `ryoni setup-prompt [id]` | Print the prompt that sets up a harness by hand |
| `ryoni gate status` | Show the Gate |
| `ryoni gate on`, `ryoni gate off` | Switch the Gate on or off |
| `ryoni gate providers` | List the model providers the Gate knows |
| `ryoni gate routes` | List the named routes |
| `ryoni gate clients` | List the clients allowed to use the Gate |
| `ryoni gate usage` | Show requests and tokens over the last day |
| `ryoni gate test [model]` | Send a short prompt through the Gate |
| `ryoni gate model set <provider/model> [class=light\|standard\|strong] [tools=yes\|no]` | Save a model's class and tool support; what is not given is cleared |
| `ryoni gate model test-tools <provider/model>` | Send one request with a dummy tool and keep whether the model called it, for 24 hours |
| `ryoni gate decider`, `gate decider set`, `gate decider test [text]` | Show, save (JSON on stdin) or try the decision model |
| `ryoni gate local add <address>`, `move <id> <address>`, `remove <id>` | List, move or unlist a llama.cpp server |
| `ryoni gate local start`, `stop`, `download <preset>` | Run, stop or fetch a model for the local decider (`julia-1-q8`, `laya-q8`) |
| `ryoni kura status` | Show whether Kura exists and is locked |
| `ryoni kura lock` | Lock Kura |
| `ryoni kura unlock` | Open Kura's unlock window |
| `ryoni approvals` | List the approvals waiting for an answer |
| `ryoni log [n]` | Print the last n lines of the request log |
| `ryoni prowl [index <dir>]` | Show what Prowl has indexed, or index a directory |
| `ryoni harness-hook [claude]` | Print the prompt hook a connected harness calls |
| `ryoni skill` | Print Oni's skill for harnesses |
| `ryoni version` | Print the version |
| `ryoni help` | Print this list |

Errors go to stderr as `ryoni: <sentence>` with exit status 1. JSON output is
one object or array per line.

`onid` takes `onid version` and `onid retire`, which undoes the Gate wiring in
every harness config and exits. The shell runs the daemon itself; there is no
reason to start it by hand.

## Where files live

| Path | Holds |
|---|---|
| `~/.config/ryoku/shell.json`, object `oni` | The switches: `on`, `gate.on`, `gate.port`, `shield`, `fullAccess`, `voiceCommand`, `logText`, `browser`, `chat.history`, `chat.idleStopMinutes`, the harness registry and the selected harness and model |
| `~/.config/ryoku/oni/gate.json` | Endpoints you added, listed llama.cpp servers, routes, decider settings, favourites, client token hashes, savers (0600) |
| `~/.config/ryoku/oni/rules.json` | Tool rules and lasting grants (0600) |
| `~/.local/state/ryoku/oni/requests.jsonl` | The request log (0600) |
| `~/.local/state/ryoku/oni/history.json` | Recent asks |
| `~/.local/state/ryoku/oni/gate/ledger.db` | The Gate's ledger |
| `~/.local/state/ryoku/oni/chats/<id>/` | A kept chat: `meta.json` and `events.jsonl` |
| `~/.local/share/ryoku/oni/chats/<id>/work` | An Ask chat's scratch folder |
| `~/.local/share/ryoku/oni/deciders/` | Decision models downloaded for the local decider |
| `~/.local/share/ryoku/oni/browser/` | What browser use downloaded and Oni's browser profile |
| `~/.local/state/ryoku/oni/saved/` | Tool results a saver cut, for 24 hours |
| `~/.local/share/ryoku/oni/AGENTS.md` | What a harness reads for an Oni ask |
| `~/.local/share/ryoku/oni/kura/kura.db` | Kura's sealed store, and `kura.db.bak`, the previous version |
| `$XDG_RUNTIME_DIR/onid/` | The sockets while Oni runs (0700) |

The `XDG_*` variables move each folder as usual. Oni's config, state and data
folders are 0700.

## When Oni is switched off

Turning Oni off, in Settings or with `ryoni off`:

- stops what Oni is doing and ends `onid`, the Kura keeper, every shielded
  session it started, every chat's harness (the chats stay kept and resume on
  their next message), Oni's browser and the local decider;
- locks Kura;
- undoes the Gate wiring in every harness config and lets go of the Gate's
  port;
- leaves the skill and hook in connected harnesses, which stay silent until
  Oni is on again. Disconnect a harness to remove them.

Your settings, Kura, the log, the ledger, kept chats and what browser use
downloaded stay where they are. Turning the
Gate alone off undoes the wiring and closes the port, and leaves the rest of
Oni running. Turning browser use off stops the browser and keeps its files.
