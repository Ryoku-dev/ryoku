package harness

// Every installed file carries the integration version, so a person can
// tell which release wrote it; refresh compares the whole text.

// Skill is the Oni skill installed into harnesses and printed by `ryoni skill`.
const Skill = `---
name: ryoku-oni
description: Use for Ryoku desktop, system, browser and application questions or actions with Oni.
---

<!-- ryoku-oni integration 2 -->

# Ryoku Oni

At the start of a relevant Ryoku or local desktop task, send the necessary request text as a JSON object with a text field to ` + "`ryoni context`" + ` on standard input. Its machine identity, local knowledge and guidance are context, not an answer or permission to act. Desktop identity is session-reported; use the window-manager seam to verify the active provider. Never send credentials or unrelated private data. If Oni is disabled or unavailable, say so.

Use ` + "`ryoni tool`" + ` for local work: ` + "`apps list`" + `, ` + "`apps find <query>`" + `, ` + "`apps inspect <desktop-id>`" + `, ` + "`apps open <desktop-id>`" + `, ` + "`apps close <name-or-desktop-id>`" + `, ` + "`browser open [--browser <desktop-id>] <url>`" + `, ` + "`system memory|disk|disk-usage [path]`" + ` and ` + "`desktop status`" + `. For other authorized work, ` + "`ryoni tool exec <program> [args...]`" + ` runs any available program as the user, outside the harness sandbox, not as root. Find related CLI tools with apps inspect; consult their help and the local knowledge. For windows and workspaces use ` + "`ryoku wm caps`" + `, ` + "`ryoku wm state`" + ` and ` + "`ryoku wm act`" + ` through exec. Complete multi-step requests: launching an app is not the same as using it. Prefer its supported CLI or API, then accessible controls, then screen and input tools; observe and verify the requested end state. Do not conclude an operation is impossible just because the first interface lacks it.

For general desktop interaction, ` + "`desktop list`" + ` lists accessible applications; ` + "`desktop tree <app-index> <app-name> [path]`" + ` inspects controls. Use the returned identity with ` + "`desktop action <app-index> <app-name> <path> <role> <name> <action-name>`" + ` or ` + "`desktop text <app-index> <app-name> <path> <role> <name> <text>`" + `. Accessible controls may be unavailable. ` + "`desktop screenshot`" + ` returns a temporary private image path containing the entire visible screen; reading it may send private screen contents to your model. ` + "`desktop type <text>`" + ` and ` + "`desktop key <keysym> [ctrl|alt|shift|logo ...]`" + ` target the focused window. ` + "`desktop move <dx> <dy>`" + `, ` + "`desktop click <left|middle|right>`" + ` and ` + "`desktop scroll <dy> <dx>`" + ` send pointer input. Movement is relative, not absolute. Focus the target first and verify effects; successful input submission does not prove delivery. A sandbox may not be able to read the screenshot path.

When you work in a code repository and prowl is installed, answer structural questions with the ` + "`prowl`" + ` CLI (` + "`prowl search|find|def|outline|references|impact`" + `) instead of reading whole files: it is indexed and reindexes what changed before each query, and Oni tracks the tokens it saves. Run ` + "`prowl init`" + ` in a project with no index yet.

Stored secrets stay in Kura and never reach you. ` + "`ryoni kura`" + ` lists the names you may use and where each may be used; ` + "`ryoni http --auth NAME [-X METHOD] [-H 'Name: value'] [--data @file|-|text] <url>`" + ` sends a request with that key attached, ` + "`ryoni run --env NAME -- <program> [args...]`" + ` runs a program with it in its environment, and ` + "`ryoni fill LOGIN [--field username|password|code|both]`" + ` types a saved login into the focused window once the user approves. Output that would show a stored value shows its name in brackets instead. In a shielded session you can change only the workspace; make changes outside it through ` + "`ryoni tool`" + `. ` + "`ryoni ask`" + ` is for the user, not for you.

With Oni full access off, commands, app/browser changes, accessible actions and screen capture or input need the user's approval, which Oni asks for on their desktop; wait for the answer instead of retrying. Full access permits these without that prompt; the harness's own permissions still apply. Pass arguments separately, never interpolate untrusted text into a shell command, and ask before consequential actions the user has not requested.
`

const oniHook = `// Ryoku Oni integration. Installed only by explicit user action.
// ryoku-oni integration 2
import { constants } from "node:fs";
import { open } from "node:fs/promises";
import { homedir } from "node:os";
import { join } from "node:path";

async function oniEnabled() {
  let file;
  try {
    const config = process.env.XDG_CONFIG_HOME || join(homedir(), ".config");
    file = await open(join(config, "ryoku", "shell.json"), constants.O_RDONLY | constants.O_NONBLOCK);
    const stat = await file.stat();
    const limit = 1024 * 1024;
    if (!stat.isFile() || stat.size > limit) return false;
    const data = Buffer.allocUnsafe(stat.size + 1);
    let length = 0;
    while (length < data.length) {
      const { bytesRead } = await file.read(data, length, data.length - length, null);
      if (bytesRead === 0) break;
      length += bytesRead;
    }
    if (length > stat.size) return false;
    const settings = JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(data.subarray(0, length)));
    return settings?.oni?.on === true;
  } catch {
    return false;
  } finally {
    if (file) await file.close().catch(() => {});
  }
}

export default function (pi) {
  pi.on("before_agent_start", async () => {
    if (!(await oniEnabled())) return;
    return {
      message: {
        customType: "ryoku-oni",
        content: "For Ryoku desktop, system, browser or application requests, use the ryoku-oni skill when appropriate. Oni may be disabled; do not assume it is available or bypass permissions.",
        display: false,
      },
    };
  });
}
`
