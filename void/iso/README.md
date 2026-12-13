# Ryoku Void ISO

The Void image boots straight into the same text installer the Arch and CachyOS
images offer as their "Ryoku installer (text)" entry (the Shinkigen GUI is not
on Void yet). The initial notice lists unavailable packages. The ISO carries a
complete offline XBPS repository and installs x86_64 glibc Void with Ryoku,
SDDM, Limine, and dracut.

The default window manager is niri. You can also choose Umbriel. Selecting it
enables UniversalRepository for Umbriel and its portal updates. The installer
checks the public key from the ISO against the pinned fingerprint and digest
without connecting to the network.

`build.sh` stages the shared installer, builds its static TUI, assembles the
offline repository, and runs a pinned `void-mklive` in the official Void
container. Build from a completed Ryoku repository:

```sh
RYOKU_VOID_ISO_RYOKU_REPO=/path/to/void-repo/x86_64 \
RYOKU_VOID_ISO_KEYRING_DIR=/path/to/key-plists \
RYOKU_VOID_ISO_WORK=/tmp/ryoku-void-iso \
RYOKU_VOID_ISO_OUT="$PWD/void/iso/out" \
RYOKU_VOID_ISO_WORKTREE=1 \
  void/iso/build.sh
```

The keyring directory is optional when the local repository's
`ryoku-keyring` package already contains its plist and required for an HTTP
repository. Set `RYOKU_CONTAINER_ENGINE=podman` to use Podman.
`--stage-only` stops after preparing the root tree. The result is
`out/ryoku-void-<version>-x86_64.iso` plus `out/SHA256SUMS`.

For a release build, reserve 64 GiB for work and 32 GiB for output.

## Snapshots

The installer's **Snapshots & rollback** toggle is on by default. An enabled
install creates `@snapshots` at `/.snapshots`, writes the shared snapper root
config, enables daily cleanup through the `snapper-cleanup` runit service, and
starts the `limine-snapper-sync` watcher. Turning the option off writes
`/etc/ryoku/snapshots-disabled`.

The Void kernel post-install hook writes each installed kernel series and its
dracut initramfs under **Ryoku Linux** in `/boot/limine.conf`. It preserves the
**Snapshots** subtree managed by `limine-snapper-sync`.

To restore, reboot into **Ryoku Linux -> Snapshots**, run
`sudo limine-snapper-restore` from the chosen snapshot, then reboot.

`.github/workflows/build-iso-void.yml` runs the preflight and build on
`void-v*` tags or manual dispatch. It verifies that the plist derived from the
`VOID_REPO_SIGNING_KEY` secret matches the committed
`void/packages/srcpkgs/ryoku-keyring/files/` entry before building.
