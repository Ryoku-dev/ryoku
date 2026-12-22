# Working on Ryoku itself

This guide is for a change to the Ryoku source tree: a fix or feature that ends
in a pull request, a live dev loop from a checkout, and the teardown that puts
the machine back on the packaged build. For a change to a user's desktop, use
the rest of this skill instead.

## Pick the base branch
- `unstable-dev` is the current v2 line. Send a feature or fix there unless a
  maintainer says otherwise.
- `hyperion` is retired. Do not open a pull request against it. A PR based
  there can be rejected by policy even when the code is correct.
- When review asks for another base, do not simply retarget. If any file the
  change depends on does not exist on the new base, port the diff to a fresh
  worktree off that base, open a second PR, and close the first with a pointer.
  Retargeting a branch that was built on the old base drags that history into
  the diff.
- Confirm the files exist before porting:
  `git cat-file -e origin/<base>:<path>` for each path the change touches.

## Fork and open the PR
- Check `gh api repos/OWNER/REPO --jq .permissions`. Without `push: true`, push
  to a fork and open a cross-repo PR.
- `gh repo fork OWNER/REPO --clone=false` creates the fork. `--remote` is not
  accepted together with a repository argument; add the remote yourself:
  `git remote add fork https://github.com/OWNER/name.git`. Remotes are shared by
  every worktree of a repository, so do not add one twice.
- Push and open:
  `git push fork <branch>` then
  `gh pr create -R OWNER/REPO --base <base> --head OWNER:branch --title ... --body-file ...`.
- `gh pr create` prints event-listener hints on success, so capture the URL from
  the output. If a PR already exists it exits non-zero and prints that URL.
  Search first with `gh pr list -R OWNER/REPO --search "in:title ..." --state all`.
- After an amend, `git push --force-with-lease fork <branch>`.
- The repository hooks are authoritative: `core.hooksPath .githooks` rejects an
  em-dash and expects release-note trailers such as `Note: New:` and
  `Note: Fixed:`. Keep the repository-local identity.

## PR body
Follow `.github/PULL_REQUEST_TEMPLATE.md`. The checked-in headings are the
source of truth:

`## What changed`, `## Area`, `## How it was tested`, `## Checklist`.

- Put the short explanation and the new features first, then the evidence.
- Name the commit subject area in `Area`.
- State the test commands and their result, and describe what was tested by
  hand on a running desktop when the change is user-facing.
- Edition, compositor, channel, version, and system details are useful on a
  bug fix. They are optional on a documentation or feature pull request.
- State a deliberate behavior change explicitly, with the reason, instead of
  hiding it in the diff.
- Keep filing notes, permission problems, and anything written only to the user
  out of the body.
- No em-dash.

## Review and CI
- Reviewer bots (`mika/policy`, walkthrough comments) are a signal, not the
  whole review. Read the linked comment and every inline finding.
- Reply in thread, one reply per finding:
  `gh api repos/OWNER/REPO/pulls/N/comments/<comment-id>/replies -f body=...`.
  Name the commit that fixed it.
- When a finding changes behavior, update the PR body in the same pass. Stale
  claims in the deeper dive cause another review round.
- Before blaming your change for a failing check, reproduce it on the base:
  `git show origin/<base>:<path>` and
  `git diff --stat origin/<base> -- <path>`. The "Validate Markdown relative
  links" job, for example, flags a regex such as `](?:...)` in a pre-existing
  README. Say so and leave that file alone.
- `gh pr checks` exits non-zero when anything fails and prints event-listener
  hints. Filter it (`grep -P "\tfail\t"`, `grep pending`) and give CI 60 to 120
  seconds after a push.

## Dev loop: bootstrap
This sequence is for a systemd user session and Hyprland. On Void, `systemctl`
cannot stop or restore the runit service: stop before changing the running
session. On niri, `dev-binds.sh` cannot bind the checkout: do not run it.

Run the change from a checkout instead of deploying it over `~/.config`.

1. Record the state: `systemctl --user is-active ryoku-shell`,
   `systemctl --user show ryoku-shell -p ExecStart -p DropInPaths`, and
   `pgrep -af 'ryoku-shell daemon|qs -c shell'`.
2. Stop the service: `systemctl --user stop ryoku-shell`.
3. Run the checkout daemon in the background:
   `ryoku/shell/dev-run.sh > /tmp/ryoku-dev.log 2>&1 &`.
4. Before binding, confirm `ryoku/hyprland/dev-binds.sh` can find its binary.
   The script currently looks for `$here/ipc/ryoku-shell` under
   `ryoku/hyprland/`, while `dev-run.sh` builds
   `ryoku/shell/ipc/ryoku-shell`. If that path is missing, do not run
   `dev-binds.sh on`: it unbinds the shipped handler before binding a dead
   command. Bind the checkout by hand, or skip live chords.
5. Bind the checkout only after that path exists:
   `ryoku/hyprland/dev-binds.sh on`.
6. Rebind anything the dev binds do not cover (media keys, for example) with a
   temporary script under `/tmp`, and write it down so teardown removes it.
7. Open the checkout's Hub with
   `<checkout>/ryoku/shell/ipc/ryoku-shell hub open <page-id>`.

## Dev loop: teardown
This sequence matches the systemd and Hyprland bootstrap above. Do this before
handing the machine back, even when the change is unfinished.

1. `<checkout>/ryoku/shell/dev-stop.sh`.
2. Confirm the checkout daemon is gone: `pgrep -af 'ryoku-shell daemon'`.
3. Restore the compositor config: `hyprctl reload`
   (or `ryoku wm act config.reload`).
4. `systemctl --user start ryoku-shell`.
5. Verify exactly one daemon and one shell: one `daemon` process,
   `qs -c shell`, service `active`, and the daemon binary matching the
   materialized QML (packaged or local build).
6. Verify the restored binds exist (`hyprctl binds -j`) and that Super+comma
   opens Ryoku Settings.
7. Remove the temporary `/tmp` scripts and logs.
8. Check for a dev drop-in:
   `systemctl --user show ryoku-shell -p ExecStart -p DropInPaths`. A file such
   as `ryoku-shell.service.d/ryoku-dev-bin.conf` keeps the service on
   `~/.local/bin/ryoku-shell` after the loop. Do not remove it on sight: compare
   the service binary with the materialized QML (`~/.config/quickshell/shell`).
   When both came from the same local build, that drop-in is what keeps the
   desktop working. Switching to an older packaged binary makes the daemon and
   the QML disagree, and the shell can half-break: a crash on load, dead IPC
   functions, or missing surfaces. Ask the user before changing it. When they
   want the packaged build, refresh the materialized config from the package
   first, then disable the drop-in and verify the bar, dock, and Super+comma.

## Gates before committing
Run the project's own gates, not only a parser check:

```bash
bash tests/<topic>.sh
bash tests/brightness-ddc-gate.sh
(cd ryoku/shell/ipc && go test ./...)
(cd ryoku/wm && go test ./...)
bash -n <changed scripts>
luac -p <changed lua>
node --check <changed schema js>    # strip the .pragma line first
jq -e . <changed json>
bin/ryoku-dev-verify-qml-bindings <files>
qmllint <changed qml>
bin/ryoku-dev-verify-wm-isolation --quiet
bin/ryoku-dev-verify-delivery --quiet
bin/ryoku-dev-scan-slop --staged
gofmt -l <changed go>
```

`ryoku-dev-verify-qml-bindings` checks repeated bindings. It does not replace
`qmllint`. CI uses `qmllint` to reject syntax errors. A bare checkout can warn
about missing imports for modules that are not installed; those warnings are
expected. A syntax error is not. A parser, unit test, or build is not the last
proof: run the changed command or surface, perform the user action, and observe
the result. Update the matching changelog and documentation in the same change.

## Branch differences
Do not assume the same files exist on every base. Inspect the chosen base
before porting.

- Current `unstable-dev` has `ryoku/hub/quickshell/schema/notifications.js` and
  the volume boost key `audio.boost`. It has no `DesktopPage.js`.
- Older names such as `qsbar.audioBoost` still appear in changelog history.
  Keep the base's own key names instead of importing another branch's.
- Port deliberately, and drop a change whose target does not exist.

## One behaviour per action
When a key and a bar control do the same thing, route both through one helper.
The daemon can `exec` the helper the media key runs, so the grid, the setting
and the cap are read once. Do not rebuild the same arithmetic in two places: a
relative `wpctl` step and a grid step diverge, and review will catch it.

Validate numeric settings in one place. With jq, a non-number means the shipped
default, a number clamps into the range, and a fraction floors. Guard against
zero before dividing.

## Check the local-service state
A dev loop can leave the machine on a local build without touching `~/.config`:

- `systemctl --user show ryoku-shell -p ExecStart -p DropInPaths` says which
  binary the service runs.
- `readlink -f ~/.local/bin/ryoku-shell` and its timestamp separate a local
  build from the packaged `/usr/bin/ryoku-shell`.
- Compare that timestamp with `~/.config/quickshell/shell`. When both were
  written by the same local build, the local binary is the correct one for this
  machine, even if the package is installed. Swapping to the packaged binary
  without re-materializing the QML can break the shell.
- `pgrep -af 'ryoku-shell daemon|qs -c shell'` should show one of each after
  teardown.
