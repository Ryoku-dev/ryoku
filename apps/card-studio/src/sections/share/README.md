# Share, Submit and Badge (WP10b)

- **Share** (`share/index.tsx`): the system card's place. Share PNG and Share GIF run `cards render own
  still|moving <path>`; Copy renders into a private folder under `$XDG_RUNTIME_DIR` and then runs `cards copy
  <file>` (never Electron's image clipboard), Save writes `ryoku-card-<user>-<stamp>.<ext>` into Pictures.
  A worn video design offers the PNG only; the video and a music clip ride inside it: `cards render own still` draws CardShare.qml headless, which adds `--video-project <id> <rev>` or `--music-project <id>` to `profile card --signed-scene` (test/share-real-ui.test.mjs reads the ryVD and ryMU chunks back from a real render).
  Advanced (worn Free canvas design) makes the Legacy sticker and the `.ryokucard` with `studio render <id>`.
  Hosted shares of the own card have no Go path and are left out. Rarity comes from the card facts through
  the Hub's `registry/rarity.js`. Back to stock runs `profile reset` and keeps the old profile for Undo,
  written back through `profile set` (`text.*` keys one by one), and what stock added that the old profile lacked goes through `profile unset`.
- **Submit** (`submit/index.tsx`): `studio check`, `studio pack` (shown as PublishPanel shows them), then
  `account submission prepare`, the whole draft, three consents, `submit <nonce> <sha> rights policy review`
  and the job actions. After select or clear it asks `studio:profile:publish` (WP10a) to send the record.
  `studio submit` is never run.
- **Badge** (`current/tabs/badge.tsx`, `current/badge/`): BadgeTab's actions through `badge` and `design`
  verbs, each followed by a fresh `badge status`. `badge/store.ts` is the one state Share and Badge share.
- Main: `electron/ipc/{share,badge,account}.mts`; they import no Electron at load, so their tests run in
  Node against a fake `ryoku-hub` (`test/share-ipc.test.mts`). `test/share-ui.test.mjs` drives the built
  app in the sandbox; `SHOTS=<dir>` also saves 960 x 540 pictures.
