#!/usr/bin/env bash
# The NixOS low-memory path partitions the disk itself and hands the native
# installer a manual layout. Run its real parted and sfdisk steps on a sparse
# image file; every command that needs a device or root is recorded instead.
set -euo pipefail
cd "$(dirname "$0")/.."
for tool in parted sfdisk; do
  command -v "$tool" >/dev/null || { echo "skip: needs $tool"; exit 0; }
done
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/bin"
log=$work/log
export LOG=$log FIX_MOUNTS='' FIX_TYPES=$'disk\npart' FIX_OFFLINE=0
for name in wipefs partprobe udevadm mount umount btrfs; do
  printf '#!/usr/bin/env bash\necho "%s $*" >>"$LOG"\n' "$name" >"$work/bin/$name"
done
cat >"$work/bin/curl" <<'SH'
#!/usr/bin/env bash
((!FIX_OFFLINE))
SH
# lsblk cannot read an image file. Partitions are named after the image.
cat >"$work/bin/lsblk" <<'SH'
#!/usr/bin/env bash
case "$*" in
  "-dnro TYPE,RO "*) echo 'disk 0' ;;
  "-nro MOUNTPOINTS "*) echo "$FIX_MOUNTS" ;;
  "-nro TYPE "*) echo "$FIX_TYPES" ;;
  "-bdnro SIZE "*) stat -c %s "${!#}" ;;
  "-nrpo NAME,PARTN "*) printf '%s \n' "${!#}"; for n in 1 2 3; do printf '%sp%s %s\n' "${!#}" "$n" "$n"; done ;;
  *) exit 64 ;;
esac
SH
cat >"$work/bin/backend" <<'SH'
#!/usr/bin/env bash
[[ "$*" == "--iso --disk $RYOKU_DISK --firmware uefi --list-partitions" ]] || exit 65
echo '{"snapshot":"'"$(printf '%064d' 7)"'","firmware":"uefi","partitions":[]}'
SH
chmod +x "$work/bin/"*
export PATH="$work/bin:$PATH"

run() {
  # The host decides the firmware branch; only the UEFI layout is portable.
  [[ -d /sys/firmware/efi ]] || { echo "skip: needs a UEFI host"; exit 0; }
  bash -c '
    set -euo pipefail
    fail() { printf "NixOS: %s\n" "$*" >&2; exit 1; }
    nix_store_close() { echo "store closed" >>"$LOG"; }
    source installation/iso/online/nix-disk.sh
    nix_index=999999
    '"$1"
}
reject() {
  if run "$1" >"$work/out" 2>&1; then
    echo "unexpected success: $1" >&2
    exit 1
  fi
  grep -q "$2" "$work/out" || { cat "$work/out" >&2; exit 1; }
}
gib=1073741824

export RYOKU_DISK=$work/disk
truncate -s $((52 * gib)) "$RYOKU_DISK"
reject 'nix_disk_partition $((6 * 1048576))' 'at least 53 GiB'
truncate -s $((64 * gib)) "$RYOKU_DISK"
reject 'nix_disk_partition $((3 * 1048576))' '4 GiB of free memory'
FIX_MOUNTS=/run/media reject 'nix_disk_partition $((6 * 1048576))' 'in use'
FIX_TYPES=$'disk\npart\ncrypt' reject 'nix_disk_partition $((6 * 1048576))' 'mappings'
FIX_OFFLINE=1 reject 'nix_disk_partition $((6 * 1048576))' 'No network'
[[ ! -s $log ]] || { echo 'a refused disk was touched' >&2; cat "$log" >&2; exit 1; }

# The layout the native installer's manual mode accepts.
run 'nix_disk_partition $((6 * 1048576))' >/dev/null
table=$(sfdisk -J "$RYOKU_DISK")
part() { jq -r ".partitiontable.partitions[$1].$2" <<<"$table"; }
[[ $(part 0 type) == C12A7328-F81F-11D2-BA4B-00A0C93EC93B && $(part 0 start) == 2048 &&
   $(part 0 size) == $((1024 * 2048)) ]]
[[ $(part 1 type) == 0FC63DAF-8483-4772-8E79-3D69D8477DE4 && $(part 1 start) == $((1025 * 2048)) ]]
(($(part 1 size) * 512 >= 40 * gib))
[[ $(part 2 name) == ryoku-nix-scratch ]]
(($(part 2 size) * 512 > 11 * gib && $(part 2 start) == $(part 1 start) + $(part 1 size)))
grep -qx "wipefs -aq ${RYOKU_DISK}p3" "$log"

# Manual mode replaces --confirm-disk and keeps everything else.
out=$(run 'nix_disk=$RYOKU_DISK nix_disk_firmware=uefi
  args=(--iso --yes --disk "$RYOKU_DISK" --confirm-disk "$RYOKU_DISK" --filesystem btrfs)
  nix_disk_args backend; printf "%s\n" "${args[@]}"')
[[ $out == "--iso
--yes
--disk
$RYOKU_DISK
--filesystem
btrfs
--partitioning
manual
--partition-snapshot
$(printf '%064d' 7)
--root-partition
${RYOKU_DISK}p2
--confirm-root
${RYOKU_DISK}p2
--boot-partition
${RYOKU_DISK}p1
--boot-action
format" ]] || { printf '%s\n' "$out" >&2; exit 1; }

# After the install the scratch partition is gone and root reaches the end,
# and only then does the installer report completion.
: >"$log"
out=$(run 'nix_disk=$RYOKU_DISK; sleep 60 & nix_disk_flusher=$!; nix_disk_finish')
[[ ${out##*$'\n'} == @@RYOKU_DONE ]]
table=$(sfdisk -J "$RYOKU_DISK")
[[ $(jq '.partitiontable.partitions | length' <<<"$table") == 2 ]]
(($(part 1 start) + $(part 1 size) >= 64 * gib / 512 - 2048))
grep -q "^btrfs filesystem resize max " "$log"
grep -qx 'store closed' "$log"
echo 'install-online-nix-disk: ok'
