# Ryotunes music

To play music in Ryotunes, run `ryoni tool exec ryotunes-cli search '{"query":"kanye west"}'`. The JSON array contains complete track objects. For an artist-only request, choose a matching track; ask only if the artist is ambiguous. Run `ryoni tool exec ryotunes-cli play '<JSON>'` with `{"item":<selected track object>}`. Verify with `ryoni tool exec ryotunes-cli get_playback`: `now.videoId` must match the track's `video_id`, and `paused` must be false. Do not invent IDs or claim playback without checking.

`search` contacts the selected provider and can fail or require an account; it does not start playback. `play` changes the queue and playback. Opening the app alone does not play a song. `ryoni tool exec` returns `stdout`, `stderr`, `exit_code`, `stdout_truncated` and `stderr_truncated`: parse the JSON in `stdout`, check the exit code, and do not select from truncated output.

Every `ryoni tool exec` asks the person first unless their rules allow commands or full access is on. An approved command runs outside the Shield, as the person. Do not try to get around an approval or the Oni switch. Do not change providers or sign in without the user's authorization.

If a Ryotunes search answer is cut, narrow the query or use a bounded filter with the JSON argument passed separately, for example `ryoni tool exec bash -o pipefail -c 'ryotunes-cli search "$1" | jq -c ".[0:5]"' _ '{"query":"kanye west"}'`. Do not interpolate the query into shell code. A command that starts a shell is marked high risk on the approval. Check the exit code and parse the returned `stdout` JSON.

After `play`, run `ryoni tool exec ryotunes-cli get_playback`. Check that `now.videoId` matches the selected result's `video_id`, `paused` is false, and `position` advances in a later snapshot. A successful command or matching title alone does not prove audible output. Report provider, connection, and playback failures instead of claiming success.

`ryotunes-cli --help` and `ryotunes-cli methods` discover the installed interface without connecting to the daemon. Commands require a reachable Ryotunes daemon; the default socket is `$XDG_RUNTIME_DIR/ryotunes/ryotunesd.sock`, or `/tmp/ryotunes-<uid>/ryotunesd.sock` when no absolute runtime directory is set. An alternate socket can be passed before the method: `ryotunes-cli --socket PATH search '{"query":"song"}'`. Availability and methods vary by installed version; do not assume Ryotunes or its daemon is installed.
