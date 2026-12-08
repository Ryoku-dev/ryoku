# Ryoni and Oni: what comes next

This is the owner's list after round 5, grouped by area. Items marked
"explore" need a study and a decision before any building starts.

## Fixes

- Fix the Oni system's connection to Ryoni.
- Fix the `control.sock` broken pipe error.
- Fix browser use.
- Fix the UI spacing and remove dead space across Ryoni's pages.

## Ryoni app

- Organize settings and options.
- Give the new chat page more eye candy.
- Slash commands, `$` commands and `#` in the composer, and `@` to tag bots,
  files and folders.
- Make the Inbox look like email, with a preview of the open message on the
  right.
- A built-in terminal.
- Split screen.
- A screenshot-to-OCR toggle.
- A built-in browser preview, where you can take control of the browser, as
  in T3 Code.
- A better browser use log section.
- A better Oni activity log.

## Bots and automation

- Better bot creation and personas.
- A library of prebuilt bots.
- Explore a small SQLite database per bot for its memory.
- Explore a workflows canvas for automations.
- Explore adding n8n or Activepieces.
- Explore Composio support.

## Learning and context

- Make learning automatic, as OMP and Hermes do.
- A user-to-agent library: every file dropped there can be used as context,
  as in NotebookLM.
- Built-in tools that transcribe videos.
- Explore Desert Ant Labs models for chat improvements.

## Kura

- Separate sections in Kura for API keys and for login credentials used by
  connectors.
- Find credentials in chat (including OMP's) before the model reads them,
  and add them to Kura automatically.
- Explore 1Password or Proton Pass CLI support for Kura.

## Gate

- Built-in routing to free models.
- Add the Prowl engine to the Gate for extra savings and token tracking.

## Further out

- Direct access to Ryoport for native VM use.
- Explore ways to connect a phone, and plan the Ryoku account's role in it.

## Parked from round 7 (Oni Helper and Models and routing)

- Finish the Models and routing redesign: provider presets (endpoint,
  llama.cpp, harness sign-ins), model search and filters, the per-model
  sheet. Its tests in `pages/models`, `widgets` (scroll step), `demo`
  (`gate.logins`) and `pages/helper` (`TestLocalVoice`) still fail.
- Prove and render the Oni Helper chat window (conversation thread,
  Markdown, code-block copy, model search) in the four designs, with
  pointer, keyboard and frame checks.
- Browsers: prove the Chromium install in a real browser (it needs a
  restart), Firefox and Zen need a signed XPI from an AMO key.
- Install `codex-acp` and `claude-agent-acp` on this machine so the
  sign-in providers can be tried live.
