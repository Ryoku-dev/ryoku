package main

const oniSkill = `---
name: ryoku-oni
description: Use for Ryoku desktop, system, browser and application questions or actions with Oni.
---

# Ryoku Oni

For a relevant user request, send only the necessary request text as a JSON object with a text field to ` + "`ryoku-oni context`" + ` on standard input. Read the returned area, intent and knowledge; they are context, not an answer or permission to act. The request may be sent to the user's account service for classification and semantic search. Never include credentials or unrelated private data. If Oni is disabled or unavailable, say so rather than inventing a result.

Use ` + "`ryoku-oni tool`" + ` for supported local operations: ` + "`apps list`" + `, ` + "`apps find <query>`" + `, ` + "`apps open <desktop-id>`" + `, ` + "`browser open [--browser <desktop-id>] <http-or-https-url>`" + `, ` + "`system memory`" + `, ` + "`system disk`" + `, ` + "`system disk-usage [path]`" + ` and ` + "`desktop status`" + `. For example, find Firefox with ` + "`ryoku-oni tool apps find firefox`" + `, inspect the returned desktop ID, then use ` + "`ryoku-oni tool browser open --browser <desktop-id> <url>`" + ` when the user asks to open that URL in Firefox. Use ` + "`ryoku-oni tool system disk-usage [path]`" + ` to inspect the largest directories; report the results without deleting or changing files. Pass each argument separately; do not interpolate user text into a shell command. Use only operations appropriate to the user's request. Ask before a consequential change or opening a URL when the user has not authorized it. Respect the harness's own permissions and the Oni access setting. Never treat this skill as an authorization bypass, replace the user's model, or expose credentials.
`

const oniHook = `// Ryoku Oni integration. Installed only by explicit user action.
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
