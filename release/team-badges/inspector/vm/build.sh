#!/bin/bash
# Build the inspector's VM image: Ubuntu, Docker, gVisor, the worker image and the supervisor,
# with every fixture (good and hostile) run through it before the image counts as built.
# Runs unprivileged on any machine with KVM; holds no secret. About ten minutes and 8 GB.
#
#   vm/build.sh --renderer card-render-<version>.tar.gz --mika-license LICENSE --out DIR
#
# --renderer is the private card renderer, from Mika's tools/card-render/build_bundle.py.
set -euo pipefail
here=$(cd -- "$(dirname -- "$0")" && pwd) kit=$(dirname -- "$here") repo=$(git -C "$here" rev-parse --show-toplevel)
ubuntu_url=https://cloud-images.ubuntu.com/releases/noble/release-20261017/ubuntu-24.04-server-cloudimg-amd64.img
renderer='' mika_license='' out=''
while (($#)); do
    case $1 in
        --renderer) renderer=$(realpath -e -- "$2") ;;
        --mika-license) mika_license=$(realpath -e -- "$2") ;;
        --out) mkdir -p -- "$2"; out=$(realpath -e -- "$2") ;;
        *) sed -n '2,9p' "$0" >&2; exit 64 ;;
    esac
    shift 2
done
[[ $renderer && $mika_license && $out ]] || { sed -n '2,9p' "$0" >&2; exit 64; }
for tool in qemu-system-x86_64 qemu-img xorriso curl; do command -v "$tool" >/dev/null || { echo "$tool is missing" >&2; exit 69; }; done

work=$(mktemp -d "$out/.build.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
base=$out/$(basename "$ubuntu_url")
[[ -f $base ]] || { curl -4 -fsSL --connect-timeout 15 --retry 5 --retry-all-errors -C - -o "$base.part" "$ubuntu_url"; mv "$base.part" "$base"; }
(cd "$out" && curl -4 -fsSL --connect-timeout 15 --max-time 60 --retry 5 --retry-all-errors "${ubuntu_url%/*}/SHA256SUMS" | grep -F "*$(basename "$base")" | sha256sum -c --quiet)

# the renderer as the Dockerfile's private build context
mkdir -p "$work/payload/private_renderer/renderer" "$work/seed"
tar -xzf "$renderer" -C "$work/payload/private_renderer/renderer" --strip-components=1
cp "$mika_license" "$work/payload/private_renderer/LICENSE"
cp "$repo/LICENSE" "$work/payload/private_renderer/LICENSE.Ryoku"
cp "$repo/NOTICE" "$work/payload/private_renderer/NOTICE.Ryoku"
cp /usr/share/licenses/noto-fonts-cjk/LICENSE "$work/payload/private_renderer/LICENSE.Noto"
cp /usr/share/licenses/ttf-material-symbols-variable/LICENSE "$work/payload/private_renderer/LICENSE.MaterialSymbols"
tar -C "$kit" --exclude=__pycache__ -cf - . | (mkdir "$work/payload/kit" && tar -C "$work/payload/kit" -xf -)
tar -C "$work/payload" --owner=0 --group=0 -czf "$work/seed/payload.tgz" .
cp "$here/provision.sh" "$work/seed/provision.sh"
echo 'instance-id: ryoku-inspector-build' > "$work/seed/meta-data"
cat > "$work/seed/user-data" <<'YAML'
#cloud-config
ssh_pwauth: false
disable_root: true
runcmd:
  - [sh, -c, 'mkdir -p /run/seed && mount -o ro /dev/disk/by-label/cidata /run/seed && exec bash /run/seed/provision.sh']
YAML
xorriso -as mkisofs -quiet -V cidata -J -r -o "$work/seed.iso" "$work/seed"

disk=$work/disk.qcow2 proof=$work/proof.raw
qemu-img convert -O qcow2 "$base" "$disk"
qemu-img resize -q "$disk" 14G
truncate -s 256M "$proof"
echo "Building. The guest's console is $out/build.log"
timeout 45m qemu-system-x86_64 -machine q35,accel=kvm -cpu host -smp 4 -m 4096 \
    -nodefaults -display none -monitor none -no-reboot -sandbox on \
    -chardev "file,id=console,path=$out/build.log" -serial chardev:console \
    -drive "file=$disk,if=virtio,discard=unmap" \
    -drive "file=$work/seed.iso,if=virtio,format=raw,readonly=on" \
    -drive "file=$proof,if=virtio,format=raw" \
    -device virtio-rng-pci -netdev user,id=net,ipv6=off -device virtio-net-pci,netdev=net,mac=52:54:00:72:79:6f
rm -rf "$out/proof"; mkdir "$out/proof"
tar -C "$out/proof" -xf "$proof" || true # absent when the build failed before the proof
line=$(tr -d '\r' < "$out/build.log" | grep -o 'RYOKU-INSPECTOR-BUILT image=sha256:[0-9a-f]\{64\} renderer=[0-9a-f]\{64\}' | tail -1) \
    || { echo "The build failed inside the guest; see $out/build.log and $out/proof" >&2; exit 1; }
qemu-img convert -c -O qcow2 "$disk" "$out/inspector.qcow2.part"
mv "$out/inspector.qcow2.part" "$out/inspector.qcow2"
(cd "$out" && sha256sum inspector.qcow2 > inspector.qcow2.sha256)
echo "${line#RYOKU-INSPECTOR-BUILT }" | tee "$out/inspector.txt"
du -h "$out/inspector.qcow2"
