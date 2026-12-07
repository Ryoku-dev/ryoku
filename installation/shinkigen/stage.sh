#!/usr/bin/env bash
# add the Shinkigen GUI installer to a STAGED Ryoku archiso profile.
#
#   stage.sh <staged-profile-dir>
#   stage.sh --check-payload <baked-repo-dir>
#
# installation/iso/build.sh runs this on every build, on its throwaway profile
# copy, after the edition variant (plain or cachyos) is staged: every archiso
# ISO carries both installers. It appends the GUI's live-session packages, trims
# them with NoExtract (noextract.conf), adds the text installer entries to the
# boot menus, lays the airootfs overlay beside this script over the staged one,
# and makes tty1 start shinkigen-session. The committed profile under
# installation/iso is never touched.
#
# --check-payload runs after build.sh bakes the repo (git archive of HEAD, or of
# the working tree with RYOKU_ISO_WORKTREE=1) into airootfs/usr/share/ryoku. It
# fails the build unless that payload carries VERSION, CODENAME and every file of
# the checkout's installation/shinkigen/gui tree (art, compiled shaders), so an
# uncommitted GUI cannot ship an ISO that silently falls back to the text installer.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)   # installation/shinkigen

die() { printf 'shinkigen/stage.sh: error: %s\n' "$*" >&2; exit 1; }

check_payload() {
  local payload=$1 repo rel f missing=0
  repo=$(cd "$here/../.." && pwd)
  [[ -d $payload ]] || die "baked repo payload not found: $payload"
  for f in VERSION CODENAME; do
    [[ -s $payload/$f ]] || die "the payload has no $f (the GUI reads Ryoku's version and codename from it)"
  done
  [[ -f $payload/installation/shinkigen/gui/shell.qml ]] ||
    die "the payload has no Shinkigen GUI; commit installation/shinkigen/gui or build with RYOKU_ISO_WORKTREE=1"
  # every non-ignored file of the checkout's GUI, tracked or not, must be baked.
  while IFS= read -r rel; do
    [[ -e $repo/$rel && ! -e $payload/$rel ]] || continue
    printf 'shinkigen/stage.sh: not in the payload: %s\n' "$rel" >&2
    missing=$((missing + 1))
  done < <(git -C "$repo" ls-files --cached --others --exclude-standard -- installation/shinkigen/gui)
  ((missing == 0)) ||
    die "$missing GUI file(s) missing from the payload; commit them or build with RYOKU_ISO_WORKTREE=1"
  # a shader source without its compiled .qsb renders nothing in Quickshell.
  for f in "$payload"/installation/shinkigen/gui/shaders/*.frag "$payload"/installation/shinkigen/gui/shaders/*.vert; do
    [[ -e $f ]] || continue
    [[ -s $f.qsb ]] || die "compiled shader missing from the payload: ${f#"$payload"/}.qsb"
  done
  printf '\033[1;35m::\033[0m %s\n' "Shinkigen payload checked: VERSION $(<"$payload/VERSION"), CODENAME $(<"$payload/CODENAME"), GUI complete"
}

if [[ ${1:-} == --check-payload ]]; then
  [[ -n ${2:-} ]] || die "usage: stage.sh --check-payload <baked-repo-dir>"
  check_payload "$2"
  exit 0
fi

profile=${1:-}

[[ -n $profile ]] || die "usage: stage.sh <staged-profile-dir>"
[[ -f $profile/profiledef.sh && -f $profile/packages.x86_64 && -d $profile/airootfs ]] ||
  die "not an archiso profile: $profile"
profile=$(cd "$profile" && pwd -P)
[[ $profile != "$(cd "$here/../iso" && pwd -P)" ]] ||
  die "refusing to edit the committed profile; pass the staged copy"

# Each edit below is checked after the fact, so a drifted base profile fails the
# build instead of shipping a boot menu or package set nobody reviewed.

# 1. the overlay's session launcher must stay executable in the squashfs.
profiledef=$profile/profiledef.sh
grep -q 'shinkigen-session' "$profiledef" ||
  printf '%s\n' 'file_permissions+=(["/usr/local/bin/shinkigen-session"]="0:0:755")' >>"$profiledef"
grep -q '"/usr/local/bin/shinkigen-session"' "$profiledef" || die "could not add shinkigen-session to $profiledef"

# 2. live-session packages: the additions list minus comments, each appended once.
packages=$profile/packages.x86_64
while IFS= read -r line; do
  pkg=${line%%#*}
  pkg=${pkg//[[:space:]]/}
  [[ -n $pkg ]] || continue
  grep -qx -- "$pkg" "$packages" || printf '%s\n' "$pkg" >>"$packages"
done <"$here/packages.x86_64"
grep -qx quickshell "$packages" || die "could not add the GUI packages to $packages"

# 3. trim what those packages bring in (noextract.conf): the NoExtract lines go
#    right under [options] of the staged pacman.conf mkarchiso installs with.
pacman_conf=$profile/pacman.conf
if ! grep -q '^# shinkigen: noextract.conf' "$pacman_conf"; then
  tmp=$(mktemp "${pacman_conf}.tmp.XXXXXX")
  awk -v extra="$here/noextract.conf" '
    { print }
    $0 == "[options]" && !done {
      print "# shinkigen: noextract.conf"
      while ((getline line < extra) > 0) if (line ~ /^NoExtract = /) print line
      done = 1
    }' "$pacman_conf" >"$tmp"
  chmod --reference="$pacman_conf" "$tmp"
  mv "$tmp" "$pacman_conf"
fi
[[ $(grep -c '^NoExtract = ' "$pacman_conf") == "$(grep -c '^NoExtract = ' "$here/noextract.conf")" ]] ||
  die "could not add the NoExtract lines to $pacman_conf"

# 4. boot menu. The default entry boots the Shinkigen GUI; "Ryoku installer
#    (text)" and the safe-graphics entry put ryoku.installer=text on the kernel
#    cmdline, which shinkigen-session turns into the text installer. Every entry
#    is derived from the staged default, so an edition's kernel rewrite (CachyOS)
#    carries over.
flag=ryoku.installer=text

# 4a. UEFI (systemd-boot). Order by sort-key: GUI, text, safe graphics, copy to RAM.
entries=$profile/efiboot/loader/entries
for f in 01-ryoku-linux.conf 02-ryoku-nomodeset.conf 03-ryoku-copytoram.conf; do
  [[ -f $entries/$f ]] || die "boot entry not found: $entries/$f"
done
# titles swap "Ryoku Linux installer" for "Ryoku installer (text)" and keep the
# rest, so an edition's branding (CachyOS) and the firmware tag carry over.
if [[ ! -f $entries/04-ryoku-text.conf ]]; then
  sed -e '/^title /s/Ryoku Linux installer/Ryoku installer (text)/' \
    -e 's/^sort-key .*/sort-key 02/' \
    -e "/^options /s/\$/ $flag/" \
    "$entries/01-ryoku-linux.conf" >"$entries/04-ryoku-text.conf"
  sed -i -e '/^title /s/Ryoku Linux installer/Ryoku installer (text)/' \
    -e 's/^sort-key .*/sort-key 03/' \
    -e "/^options /s/\$/ $flag/" \
    "$entries/02-ryoku-nomodeset.conf"
  sed -i 's/^sort-key .*/sort-key 04/' "$entries/03-ryoku-copytoram.conf"
fi
for f in 04-ryoku-text.conf 02-ryoku-nomodeset.conf; do
  grep -q '^title  *Ryoku installer (text)' "$entries/$f" || die "UEFI entry $f is not titled as the text installer"
done
grep -q "^options .* $flag\$" "$entries/04-ryoku-text.conf" || die "UEFI text entry has no $flag"
grep -q "^options .* nomodeset $flag\$" "$entries/02-ryoku-nomodeset.conf" ||
  die "UEFI safe-graphics entry has no $flag"
! grep -q "$flag" "$entries/01-ryoku-linux.conf" "$entries/03-ryoku-copytoram.conf" ||
  die "a GUI boot entry carries $flag"
diff <(grep -E '^(linux|initrd) ' "$entries/01-ryoku-linux.conf") \
  <(grep -E '^(linux|initrd) ' "$entries/04-ryoku-text.conf") >/dev/null ||
  die "UEFI text entry boots another kernel than the default entry"

# 4b. BIOS (syslinux). Blocks are paragraphs: the text entry is the default
#     block relabelled, placed right after it.
sys=$profile/syslinux/archiso_sys-linux.cfg
[[ -f $sys ]] || die "syslinux menu not found: $sys"
if ! grep -q '^LABEL ryoku-text$' "$sys"; then
  tmp=$(mktemp "${sys}.tmp.XXXXXX")
  awk -v flag="$flag" '
    BEGIN { RS = ""; ORS = "\n\n" }
    $1 == "LABEL" && $2 == "ryoku" {
      print
      t = $0
      sub(/^LABEL ryoku\n/, "LABEL ryoku-text\n", t)
      sub(/TEXT HELP\n.*\nENDTEXT/, "TEXT HELP\nBoot straight into the text installer.\nUse this if the Shinkigen installer does not start.\nENDTEXT", t)
      sub(/MENU LABEL Ryoku Linux installer/, "MENU LABEL Ryoku installer (text)", t)
      sub(/APPEND [^\n]*/, "& " flag, t)
      print t
      next
    }
    $1 == "LABEL" && $2 == "ryoku-nomodeset" {
      sub(/TEXT HELP\n.*\nENDTEXT/, "TEXT HELP\nThe text installer with kernel mode-setting disabled (safe graphics).\nUse this if the screen goes black or garbled at boot.\nENDTEXT")
      sub(/MENU LABEL Ryoku Linux installer/, "MENU LABEL Ryoku installer (text)")
      sub(/APPEND [^\n]*/, "& " flag)
    }
    { print }' "$sys" >"$tmp"
  chmod --reference="$sys" "$tmp"
  mv "$tmp" "$sys"
fi
[[ $(grep -c '^LABEL ryoku-text$' "$sys") == 1 ]] || die "syslinux text entry missing in $sys"
[[ $(grep -c "^APPEND .* $flag\$" "$sys") == 2 ]] || die "syslinux: expected $flag on two entries in $sys"
[[ $(awk -v flag=" $flag" '/^LABEL /{l=$2} /^APPEND / && index($0, flag){print l}' "$sys" | sort | tr '\n' ' ') == "ryoku-nomodeset ryoku-text " ]] ||
  die "syslinux: $flag is on the wrong entries in $sys"
[[ $(grep -c '^MENU LABEL Ryoku installer (text)' "$sys") == 2 ]] || die "syslinux: text entries are not titled in $sys"

# 4c. GRUB loopback (Ventoy GRUB2 mode, Super Grub Disk), same shape.
loop=$profile/grub/loopback.cfg
[[ -f $loop ]] || die "GRUB loopback config not found: $loop"
if ! grep -qF -- "--id 'ryoku-text'" "$loop"; then
  tmp=$(mktemp "${loop}.tmp.XXXXXX")
  awk -v flag="$flag" '
    BEGIN { RS = ""; ORS = "\n\n" }
    /^menuentry / && /--id .ryoku. \{/ {
      print
      t = $0
      sub(/^menuentry "Ryoku Linux installer/, "menuentry \"Ryoku installer (text)", t)
      sub(/--id .ryoku. \{/, "--id '\''ryoku-text'\'' {", t)
      sub(/\n *linux [^\n]*/, "& " flag, t)
      print t
      next
    }
    /^menuentry / && /--id .ryoku-nomodeset. \{/ {
      sub(/^menuentry "Ryoku Linux installer/, "menuentry \"Ryoku installer (text)")
      sub(/\n *linux [^\n]*/, "& " flag)
    }
    { print }' "$loop" >"$tmp"
  chmod --reference="$loop" "$tmp"
  mv "$tmp" "$loop"
fi
grep -qF -- "--id 'ryoku-text'" "$loop" || die "GRUB text entry missing in $loop"
[[ $(grep -c "^ *linux .* $flag\$" "$loop") == 2 ]] || die "GRUB: expected $flag on two entries in $loop"
[[ $(grep -c '^menuentry "Ryoku installer (text)' "$loop") == 2 ]] || die "GRUB: text entries are not titled in $loop"

# 5. airootfs overlay: /usr/local/bin/shinkigen-session and root's .zlogin (tty1
#    starts shinkigen-session; tty2+ and ttyS0 stay plain root shells).
cp -a "$here/airootfs/." "$profile/airootfs/"
chmod 0755 "$profile/airootfs/usr/local/bin/shinkigen-session"
chmod 0644 "$profile/airootfs/root/.zlogin"
grep -q shinkigen-session "$profile/airootfs/root/.zlogin" || die "tty1 does not start shinkigen-session"

printf '\033[1;35m::\033[0m %s\n' "Shinkigen staged onto $profile"
