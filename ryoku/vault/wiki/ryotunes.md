# Ryotunes music

To play music in Ryotunes, run `ryotunes-cli search '{"query":"kanye west"}'`. The JSON array contains complete track objects. For an artist-only request, choose a matching track; ask only if the artist is ambiguous. Run `ryotunes-cli play '<JSON>'` with `{"item":<selected track object>}`. Verify with `ryotunes-cli get_playback`: `now.videoId` must match the track's `video_id`, and `paused` must be false. Do not invent IDs or claim playback without checking.

`search` contacts the selected provider and can fail or require an account; it does not start playback. `play` changes the queue and playback. Opening the app alone does not play a song. Parse the command's standard output as JSON, check its exit status, and do not select from truncated output.

Run commands as the desktop user and respect the permissions of the tool invoking them. Do not bypass an approval or change providers or sign in without the user's authorization.

If a Ryotunes search answer is cut, narrow the query or use a bounded filter with the JSON argument passed separately, for example `bash -o pipefail -c 'ryotunes-cli search "$1" | jq -c ".[0:5]"' _ '{"query":"kanye west"}'`. Do not interpolate the query into shell code. Check the exit status and parse the standard output as JSON.

After `play`, run `ryotunes-cli get_playback`. Check that `now.videoId` matches the selected result's `video_id`, `paused` is false, and `position` advances in a later snapshot. A successful command or matching title alone does not prove audible output. Report provider, connection, and playback failures instead of claiming success.

`ryotunes-cli --help` and `ryotunes-cli methods` discover the installed interface without connecting to the daemon. Commands require a reachable Ryotunes daemon; the default socket is `$XDG_RUNTIME_DIR/ryotunes/ryotunesd.sock`, or `/tmp/ryotunes-<uid>/ryotunesd.sock` when no absolute runtime directory is set. An alternate socket can be passed before the method: `ryotunes-cli --socket PATH search '{"query":"song"}'`. Availability and methods vary by installed version; do not assume Ryotunes or its daemon is installed.
