# The inspector VM

Uploaded ZIPs are opened in a virtual machine on the homelab and nowhere else. The VM checks one
submission, signs the result, powers off, and the next boot starts from the same untouched image.

- `build.sh` builds the image on any machine with KVM and runs every fixture through it first
- `provision.sh` is what the guest runs while it is being built, and never again
- `ryoku-inspector-vm.service` the VM itself, as a service on the homelab
- `egress.nft` what that service's account may reach
- `install.sh` puts an image on the homelab, makes its keys and prints the public one

What the guest runs is in `../host/`; the pipeline is described in `../deployment.txt`.

## What holds a hostile ZIP

From the inside out:

1. gVisor, in a container with no network, no capabilities, a read-only root, an unprivileged user,
   1200 MiB and 180 seconds. Decoding and rendering are two separate containers, and the second
   never sees the original bytes.
2. The supervisor, an unprivileged user that can start those two containers and nothing else. It
   holds the signing key, so the key is never in the place where a ZIP is opened.
3. The guest's own kernel. It has no login, no SSH and no disk that outlives the boot.
4. QEMU, as an account with no home, no shell and no capabilities. It can open `/dev/kvm` and its
   own image. It cannot see `/home`, the Docker socket or Mika.
5. The network. The guest has one route, a pipe to `cards.ryoku.dev:443`. It has no DNS and cannot
   reach the internet, the homelab or the machine it runs on. The host's firewall holds QEMU's
   account to the same, in case QEMU is what breaks.

The guest checks this at every boot (`../host/ryoku-inspector-isolation-check`) and powers off
without taking a job if anything but the gate answers. A supervisor that fails powers off too.

A break-out of all of it still lands on the homelab, as an account that owns nothing. What it could
take is the inspector's key and gate token: enough to claim jobs and to sign a false technical
pass, not to publish. Publishing needs the review and the reviewer's own key. Revoke both as below.

## Build

    vm/build.sh --renderer card-render-<version>.tar.gz --mika-license LICENSE --out DIR

`--renderer` comes from `tools/card-render/build_bundle.py` in Mika's repository, pointed at this
checkout. The image is private: it carries Mika's renderer. It holds no key.

`DIR/proof` is what the build measured: good fixtures certified, hostile ones refused, and the
supervisor's account refused everything but its own two commands. A failed check means no image.

## Install or update

Copy `inspector.qcow2`, `inspector.qcow2.sha256`, `ryoku-inspector-vm.service`, `egress.nft` and
`install.sh` into one folder on the homelab, then:

    sudo ./install.sh inspector-prod-YYYYMMDD

It starts nothing. Register the public key it prints (see Homelab rollout in `../../README.md`),
then `systemctl enable --now ryoku-inspector-vm`. For a newer image run it again with the same key
id and restart the service. Nothing updates inside the guest, so rebuild for Ubuntu, Docker and
gVisor fixes, at least monthly.

It takes about a minute per submission, up to 3 GB of memory while it works and about 600 MB while
it waits, at the lowest priority.

## Watch it

    journalctl -fu ryoku-inspector-vm

The guest's console is in there. With no work it waits, and starts afresh once a day.

## If the key may be out

`systemctl stop ryoku-inspector-vm`, set `"revoked": true` for the key id in the gate's
`INSPECTOR_KEYS`, delete `/etc/ryoku-inspector-vm/private/gate-token`, and run `install.sh` with a
new key id. The old id stays listed as revoked; never use it again.
