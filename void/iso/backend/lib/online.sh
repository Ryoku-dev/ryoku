#!/usr/bin/env bash
# The universal image runs native static XBPS on Arch, targeting glibc Void.
# Keep the exact verified indexes from preflight through both transactions.
VOID_XBPS_WORK=
VOID_XBPS_SOURCES=()
VOID_UNIVERSAL_URL=https://universalrepo.pages.dev/void

void_pin_online_repo() {
  local pointer=$1 manifest tag channel major
  case $pointer in
    https://repo.ryoku.dev/stable/void/channels/testing/x86_64) channel=testing ;;
    https://repo.ryoku.dev/stable/void/x86_64) channel=stable ;;
    *) die 'Unknown Void release channel: %s' "$pointer" ;;
  esac
  manifest=$(curl --proto '=https' --retry 2 --max-time 25 -fsSL "$pointer/release.json") ||
    die 'Could not read the Ryoku Void release. Check the network and try again.'
  tag=$(jq -er --arg channel "$channel" 'select(.channel == $channel) | .release' <<<"$manifest") ||
    die 'The Ryoku Void release does not match the selected channel.'
  VOID_XBPS_VERSION=$(jq -er '.version' <<<"$manifest") || die 'Missing Ryoku Void package version.'
  major=$(cut -d. -f1 "$RYOKU_REPO/VERSION")
  [[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+[[:alnum:].+-]*$ && $tag == "v$major."* &&
    $VOID_XBPS_VERSION == "$major."* ]] || die 'No compatible Ryoku Void release is available for this image.'
  if [[ $channel == testing ]]; then
    VOID_XBPS_REPO="${pointer%/x86_64}/builds/${tag//+/_}/x86_64"
  else
    VOID_XBPS_REPO="${pointer%/x86_64}/releases/$tag/x86_64"
  fi
}

void_online_seed_keys() {
  local keys=$VOID_XBPS_WORK/root/var/db/xbps/keys
  local official=/var/db/xbps/keys/60:ae:0c:d6:f0:95:17:80:bc:93:46:7a:89:af:a3:2d.plist
  install -d "$keys"
  install -m644 "$official" "$RYOKU_XBPS_KEYRING_DIR"/*.plist "$keys/" ||
    die 'Void or Ryoku signing keys are missing from this image.'
  if void_uses_universal; then
    local key=$RYOKU_REPO/void/iso/keys/universal/0f:fa:c3:8e:fd:cd:c9:52:88:f0:34:ca:df:6c:c6:fa.plist
    install -d "$VOID_XBPS_WORK/universal"
    install -m644 "$key" "$VOID_XBPS_WORK/universal/" &&
      install -m644 "$key" "$keys/" || die 'The UniversalRepository signing key is missing from this image.'
  fi
}

void_online_cleanup() {
  [[ -z ${RYOKU_DRYRUN:-} && -n $VOID_XBPS_WORK ]] || return 0
  if mountpoint -q "$VOID_XBPS_WORK/root"; then umount "$VOID_XBPS_WORK/root" || return 1; fi
  rm -rf -- "$VOID_XBPS_WORK"
  VOID_XBPS_WORK=
}

void_verify_plan() {
  local plan=$1 allow='' kernel headers pkg
  local -a selected
  if ! grep -qE '^linux[0-9]+\.[0-9]+-[0-9]' "$plan" || ! grep -qE '^linux[0-9]+\.[0-9]+-headers-[0-9]' "$plan"; then
    die 'Void could not resolve the stock kernel and headers.'
  fi
  if [[ ${RYOKU_CHOICE_REASON_BY_PACKAGE[$RYOKU_COMPOSITOR]-} == repo=universal ]]; then
    IFS=, read -ra selected <<<"${RYOKU_CHOICE_PACKAGES[compositor:$RYOKU_COMPOSITOR]}"
    for pkg in "${selected[@]}"; do
      if [[ ${RYOKU_CHOICE_REASON_BY_PACKAGE[$pkg]-} == repo=universal ]]; then allow+=,$pkg; fi
    done
  fi
  if [[ $RYOKU_KERNEL == linux-cachyos ]]; then
    allow+=,linux-cachyos,linux-cachyos-headers
    kernel=$(awk -v url="$VOID_UNIVERSAL_URL" '$4 == url && $1 ~ /^linux-cachyos-[0-9]/ {sub(/^linux-cachyos-/,""); print $1}' "$plan")
    headers=$(awk -v url="$VOID_UNIVERSAL_URL" '$4 == url && $1 ~ /^linux-cachyos-headers-[0-9]/ {sub(/^linux-cachyos-headers-/,""); print $1}' "$plan")
    [[ -n $kernel && $kernel == "$headers" ]] || die 'The CachyOS kernel and its matching headers are unavailable.'
  fi
  awk -v url="$VOID_UNIVERSAL_URL" -v allowed=",$allow," '
    $4 == url {
      sub(/-[^-]+$/, "", $1)
      if (!index(allowed, "," $1 ",")) { print "Unexpected UniversalRepository package: " $1 > "/dev/stderr"; exit 1 }
    }' "$plan" || die 'The selected Void packages would use an unrequested third-party package.'
}

# UniversalRepository redirects large archives to a separate mirror. Fetch
# them before partitioning, while a failed download can still leave the disk
# intact. XBPS also verifies the cached archives when it installs them.
void_verify_universal_signatures() {
  local pkgver arch hash file cache=$VOID_XBPS_WORK/root/var/cache/xbps
  local remaining=$((384 * 1024 * 1024)) available
  available=$(awk '/^MemAvailable:/ {print $2}' /proc/meminfo)
  ((available >= 1024 * 1024)) || die 'Free at least 1 GiB of memory to check the UniversalRepository downloads.'
  mkdir -p "$cache"
  while read -r pkgver arch; do
    [[ $pkgver =~ ^[A-Za-z0-9._+-]+$ && $arch == x86_64 ]] || die 'Unexpected third-party package: %s' "$pkgver"
    file=$pkgver.$arch.xbps
    hash=$(xbps-query -r "$VOID_XBPS_WORK/root" -i --repository="$VOID_UNIVERSAL_URL" -Rp filename-sha256 "${pkgver%-*}") ||
      die 'Missing UniversalRepository checksum for %s.' "$pkgver"
    [[ $hash =~ ^[0-9a-f]{64}$ ]] || die 'Invalid UniversalRepository checksum for %s.' "$pkgver"
    curl --proto '=https' --retry 2 --max-time 25 --max-filesize 4096 -fsSL \
      "$VOID_UNIVERSAL_URL/$file.sig2" -o "$cache/$file.sig2" ||
      die 'Could not download the UniversalRepository signature for %s.' "$pkgver"
    printf '%b' "$(sed 's/../\\x&/g' <<<"$hash")" |
      openssl pkeyutl -verify -pubin -inkey "$RYOKU_REPO/void/packages/repo/universal.pub" \
        -pkeyopt digest:sha256 -sigfile "$cache/$file.sig2" >/dev/null ||
      die 'The UniversalRepository signature for %s did not verify.' "$pkgver"
    log 'Downloading and checking %s before partitioning' "$pkgver"
    ((remaining > 0)) && curl --proto '=https' --connect-timeout 15 --max-time 600 \
      --retry 3 --retry-all-errors --retry-max-time 600 --max-filesize "$remaining" -fsSL \
      "$VOID_UNIVERSAL_URL/$file" -o "$cache/$file" ||
      die 'Could not download %s. The disk has not been touched. Retry or choose stock Void packages.' "$pkgver"
    printf '%s  %s\n' "$hash" "$cache/$file" | sha256sum --check --status ||
      die 'The UniversalRepository archive for %s did not verify.' "$pkgver"
    remaining=$((remaining - $(stat -c %s "$cache/$file")))
  done < <(awk -v url="$VOID_UNIVERSAL_URL" '$4 == url {print $1, $3}' "$VOID_XBPS_WORK/plan")
}

void_online_preflight() {
  local mirror=https://repo-default.voidlinux.org/current pointer desktop keys before tool source
  local -a packages=("${VOID_BASE_PACKAGES[@]}" "${VOID_DESKTOP_PACKAGES[@]}")
  pointer=$(void_remote_repo_url)
  export XBPS_ARCH=x86_64
  log 'Checking the complete Void package selection before partitioning'
  if [[ -n $RYOKU_DRYRUN ]]; then
    VOID_XBPS_WORK=/run/ryoku-xbps.DRYRUN
    VOID_XBPS_REPO=$pointer
  else
    for tool in xbps-install xbps-query curl jq openssl; do
      command -v "$tool" >/dev/null || die 'The universal image is missing %s.' "$tool"
    done
    void_pin_online_repo "$pointer"
    VOID_XBPS_WORK=$(mktemp -d /run/ryoku-xbps.XXXXXXXX)
    # Even -n checks space for the entire desktop against its scratch root.
    # Use the installer's minimum disk size as a sparse ceiling. Downloads
    # are limited to bootstrap files and selected third-party packages.
    mkdir "$VOID_XBPS_WORK/root"
    mount -t tmpfs -o "size=$RYOKU_MIN_DISK_BYTES,mode=0700,nodev,nosuid,noexec" tmpfs "$VOID_XBPS_WORK/root" ||
      die 'Could not create the private XBPS verification directory.'
    void_online_seed_keys
  fi
  local root=$VOID_XBPS_WORK/root
  local -a repos=("$VOID_XBPS_REPO" "$mirror" "$mirror/nonfree" "$mirror/multilib" "$mirror/multilib/nonfree")
  if void_uses_universal; then repos+=("$VOID_UNIVERSAL_URL"); fi
  VOID_XBPS_SOURCES=(-i)
  for source in "${repos[@]}"; do VOID_XBPS_SOURCES+=(-R "$source"); done
  local -a transaction=(xbps-install -r "$root" "${VOID_XBPS_SOURCES[@]}")
  if [[ -n $RYOKU_DRYRUN ]]; then
    run "${transaction[@]}" -S
    run "${transaction[@]}" -ny "${packages[@]}"
    return
  fi
  keys=$root/var/db/xbps/keys
  before=$(sha256sum "$keys"/*.plist)
  run "${transaction[@]}" -S || die 'One or more signed Void repositories could not be synchronized.'
  for source in "${repos[@]}"; do
    xbps-query -r "$root" -i --repository="$source" -L | grep -Fq " $source (RSA signed)" ||
      die 'Could not verify the signed XBPS repository at %s.' "$source"
  done
  desktop=$(xbps-query -r "$root" -i --repository="$VOID_XBPS_REPO" -Rp pkgver ryoku-desktop) ||
    die 'Ryoku Desktop is unavailable from the selected Void release.'
  [[ $desktop == "ryoku-desktop-${VOID_XBPS_VERSION}_"* ]] ||
    die 'Ryoku Desktop does not match the Void release metadata.'
  run "${transaction[@]}" -ny "${packages[@]}" >"$VOID_XBPS_WORK/plan" ||
    die 'The selected Void packages could not be resolved. The disk has not been touched.'
  void_verify_plan "$VOID_XBPS_WORK/plan"
  if void_uses_universal; then void_verify_universal_signatures; fi
  # These small downloads exercise actual package signatures and mirror redirects.
  run "${transaction[@]}" -Dy base-files ryoku-keyring ||
    die 'Could not download and verify the Void and Ryoku bootstrap packages.'
  [[ $(sha256sum "$keys"/*.plist) == "$before" ]] || die 'The XBPS trust keys changed during verification.'
  log 'Verified the Void package selection for %s' "$desktop"
}

void_online_target_on() {
  run mkdir -p /mnt/etc/xbps.d
  write_file /mnt/etc/xbps.d/20-ryoku.conf <<EOF_REPO
repository=$VOID_XBPS_REPO
EOF_REPO
  if void_uses_universal; then
    void_chroot ryoku-host repo enable universal --offline-key-dir "$VOID_XBPS_WORK/universal"
  fi
}
