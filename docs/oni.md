# Oni

Oni connects your own agent harness and your own models to the Ryoku desktop.
It runs nothing hosted: the harness is one you installed (Claude Code, Codex,
omp, pi, Hermes or one you register), the models are the providers you pick or
the model servers you run, and every key stays on this computer.

Oni is off by default, and nothing of it runs while it is off. Ryoku Settings >
Oni System has the switch and an Open Ryoni row. Everything else is set up in
the Oni area of the Ryoni app.

## The parts

| Program | What it does |
|---|---|
| `onid` | The Oni daemon. It answers the harness and the desktop, runs tools and asks, holds the approvals, serves the Gate, keeps the log, and starts the Kura keeper and the Shield. The shell daemon starts it when something needs it, and it stops after a minute with nothing to do. |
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
Kura is empty until you set a passphrase on the Kura page.

## The app

Ryoni is one window. Its sidebar leads to Ryoni's own pages (chat, agents,
projects, teams, memory and their settings) and to **Oni**, whose own list has
seven pages. Ryoni's own pages show sample data for now, marked on the top bar;
the Oni area always talks to the real `onid`. Ryoni keeps no keys of its own:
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
- **Models** (`models`): the Gate. Its switch and address, the providers and
  their keys, every model, the routes, the clients allowed in, and the token
  savers.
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
- `<provider>/<model>`: that model alone;
- a name the harness uses on its own (`claude-sonnet-...`), which the client's
  mapping sends to a route, a model or the harness's own provider. A new
  client sends every name to `oni/auto`.

The Gate tries the route's models in order, skips one that lacks what the
request needs (tools, pictures, context length) or is resting after a failure,
keeps one conversation on one model for 30 minutes, and fails over to the next
only before the first byte reached the harness. Every answer carries
`x-oni-model`, `x-oni-provider` and `x-oni-attempts`.

### Providers

The Gate knows the providers in its built-in list and any you add (a base URL,
a protocol, how the key is sent and which Kura key holds it). **A built-in
remote provider stays off until you turn it on or save a key for it, and the
Gate never contacts a provider you did not choose.** A provider's key is a
Kura key item (`OPENROUTER_API_KEY` for `openrouter`, unless you name
another); the Gate never sees it, Kura attaches it to the request. A provider
you add on this computer or your local network must be marked as allowed to
be private when you add it; without that the Gate refuses to connect to it.

Local model servers on this computer are found on their own: llama.cpp
(`llamacpp`) at `127.0.0.1:8080` and Ollama (`ollama-local`) at
`127.0.0.1:11434`. A server Oni finds is listed but stays off until you switch
it on, and nothing is sent to it before that, since anything could be
listening on its port. Before using one on this computer, Oni checks who
listens at its address and refuses a program inside a shield or one running
as another person; a server that fails the check is listed with the reason
and never used. Either address can point at another machine on your local
network.

### Subscriptions stay with their harness

A subscription sign-in is never stored by Oni. It stays with its harness:

- **Claude Code**: turn on pass-through for its client on Models > Clients and
  map its models to "its own provider". Claude Code's own request, with its own
  sign-in, goes to Anthropic untouched; Oni keeps nothing of the sign-in and
  sends it nowhere else.
- **Codex**: its ChatGPT sign-in never passes through the Gate. Oni's `oni`
  profile is used only when you pick a Gate model for Codex.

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
   stores nothing of it, and that path was proved against a scripted provider,
   not the live service.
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
closing an app, opening a web page, typing, clicking or moving the pointer,
and taking a screenshot. Reading what is on screen in another app asks the way
a screenshot does, once per app.

An approval shows on the desktop and on the Approvals page with what is asked,
who asked, the exact command and a risk word. The answers are once, for this
session (offered only when the asker runs in a harness session), always, or
deny; no answer in 90 seconds is deny. **Only you answer:
an approval can be answered from the desktop pop-up or the Ryoni app, never by
`ryoni` and never by the program that asked.** Oni takes a change to full
access or the Shield switch only from the app.

Approvals > Rules sets each kind of tool (apps, browser, commands, typing and
clicking, screenshots) to "Ask first" or "Allow". Full access skips every tool
approval. The grants you gave with "always" are listed there with revoke. A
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
| `ryoni tool <operation> [args...]` | Run a desktop tool: apps, browser, system, desktop, exec |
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
| `~/.config/ryoku/shell.json`, object `oni` | The switches: `on`, `gate.on`, `gate.port`, `shield`, `fullAccess`, `voiceCommand`, `logText`, the harness registry and the selected harness and model |
| `~/.config/ryoku/oni/gate.json` | Providers, routes, favourites, client token hashes, savers (0600) |
| `~/.config/ryoku/oni/rules.json` | Tool rules and lasting grants (0600) |
| `~/.local/state/ryoku/oni/requests.jsonl` | The request log (0600) |
| `~/.local/state/ryoku/oni/history.json` | Recent asks |
| `~/.local/state/ryoku/oni/gate/ledger.db` | The Gate's ledger |
| `~/.local/state/ryoku/oni/saved/` | Tool results a saver cut, for 24 hours |
| `~/.local/share/ryoku/oni/AGENTS.md` | What a harness reads for an Oni ask |
| `~/.local/share/ryoku/oni/kura/kura.db` | Kura's sealed store, and `kura.db.bak`, the previous version |
| `$XDG_RUNTIME_DIR/onid/` | The sockets while Oni runs (0700) |

The `XDG_*` variables move each folder as usual. Oni's config, state and data
folders are 0700.

## When Oni is switched off

Turning Oni off, in Settings or with `ryoni off`:

- stops what Oni is doing and ends `onid`, the Kura keeper and every shielded
  session it started;
- locks Kura;
- undoes the Gate wiring in every harness config and lets go of the Gate's
  port;
- leaves the skill and hook in connected harnesses, which stay silent until
  Oni is on again. Disconnect a harness to remove them.

Your settings, Kura, the log and the ledger stay where they are. Turning the
Gate alone off undoes the wiring and closes the port, and leaves the rest of
Oni running.
