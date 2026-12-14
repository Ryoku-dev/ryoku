#!/usr/bin/env bash
# The hosted runner may recreate /dev/kvm between the live boot and the
# installed boot. Grant the runner access at each launch. Neither QEMU nor
# the test harness runs as root.
set -euo pipefail

df -h "${RUNNER_TEMP:?}"
free -h
sudo apt-get update -q -o Acquire::Retries=3
sudo apt-get install -y --no-install-recommends qemu-system-x86 qemu-utils ovmf python3-pexpect acl
[[ -c /dev/kvm ]] || { echo "::error::The installation test requires KVM"; exit 1; }

tools=$(mktemp -d "$RUNNER_TEMP/ryoku-qemu.XXXXXXXX")
trap 'rm -rf -- "$tools"' EXIT
cat >"$tools/qemu-system-x86_64" <<'RUN'
#!/usr/bin/env bash
set -euo pipefail
if [[ ! -r /dev/kvm || ! -w /dev/kvm ]]; then
  sudo -n setfacl -m "u:$(id -un):rw" /dev/kvm
fi
exec /usr/bin/qemu-system-x86_64 "$@"
RUN
chmod 0755 "$tools/qemu-system-x86_64"
PATH="$tools:$PATH" /usr/bin/python3 "$@"
