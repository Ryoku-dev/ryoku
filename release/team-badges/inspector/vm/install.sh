#!/bin/bash
# Homelab, root: install or update the card inspector VM. Run it from a folder holding
# inspector.qcow2 and inspector.qcow2.sha256 (from build.sh), ryoku-inspector-vm.service and
# egress.nft. Keys made here stay here; it prints what the gate has to know and starts nothing.
#
#   sudo ./install.sh inspector-prod-YYYYMMDD
set -euo pipefail
[[ $EUID -eq 0 && ${1:-} =~ ^[A-Za-z0-9._-]{1,64}$ ]] || { sed -n '2,7p' "$0" >&2; exit 64; }
key_id=$1
cd -- "$(dirname -- "$0")"
[[ -c /dev/kvm ]] || { echo 'This machine has no /dev/kvm.' >&2; exit 69; }
sha256sum -c inspector.qcow2.sha256
apt-get -qy install --no-install-recommends qemu-system-x86 socat nftables openssl

id ryoku-inspector-vm >/dev/null 2>&1 || useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin ryoku-inspector-vm
install -d -m 0755 /var/lib/ryoku-inspector-vm /etc/ryoku-inspector-vm
install -d -m 0700 /etc/ryoku-inspector-vm/private
install -m 0644 egress.nft /etc/ryoku-inspector-vm/egress.nft
install -m 0644 ryoku-inspector-vm.service /etc/systemd/system/
# private (it carries the renderer); renamed into place, so a running VM keeps its own image
install -o root -g ryoku-inspector-vm -m 0640 inspector.qcow2 /var/lib/ryoku-inspector-vm/inspector.qcow2.new
mv /var/lib/ryoku-inspector-vm/inspector.qcow2{.new,}

cd /etc/ryoku-inspector-vm/private
umask 077
# a new key id means a new key; the same id keeps the one it names
[[ -f key-id && $(<key-id) == "$key_id" ]] || { head -c 32 /dev/urandom > inspection-key; echo "$key_id" > key-id; }
[[ -f gate-token ]] || head -c 32 /dev/urandom | base64 -w0 | tr '+/' '-_' | tr -d = > gate-token
public=$({ printf '\x30\x2e\x02\x01\x00\x30\x05\x06\x03\x2b\x65\x70\x04\x22\x04\x20'; cat inspection-key; } | openssl pkey -inform DER -pubout -outform DER | tail -c 32 | base64 -w0)

nft -c -f /etc/ryoku-inspector-vm/egress.nft
systemctl daemon-reload
systemd-analyze verify /etc/systemd/system/ryoku-inspector-vm.service
cat <<TEXT

Installed, not started. The gate needs:
  var     INSPECTOR_KEYS          "$key_id": public key $public
  secret  INSPECTOR_WORKER_TOKEN  the contents of /etc/ryoku-inspector-vm/private/gate-token
Then: systemctl enable --now ryoku-inspector-vm, and journalctl -fu ryoku-inspector-vm
TEXT
