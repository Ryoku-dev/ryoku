#!/usr/bin/env bash
# hermetic test for ryoku-power: the battery charge-limit and PCIe ASPM levers.
# Every hardware seam points at tmp fixtures, including RYOKU_SYSFS_ROOT for
# vendor battery controls, so no real sysfs is read or written and no root is
# needed. Writable fake attributes keep privileged writes direct rather than
# reaching polkit.
# RYOKU_POWER_CONFIG also stays inside tmp, so the real user config remains
# untouched.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
helper="$here/../system/hardware/power/ryoku-power"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fail() { echo "FAIL: $1" >&2; exit 1; }

# snapshot the user's real config so we can prove this test never touches it.
realcfg="${XDG_CONFIG_HOME:-$HOME/.config}/ryoku/power.json"
realcfg_state="absent"; [[ -e $realcfg ]] && realcfg_state="$(cksum <"$realcfg")"

noaspm="$tmp/no-aspm"                  # a policy file that does not exist
nops="$tmp/no-ps"; mkdir -p "$nops"    # a power-supply dir with no battery
# Pin sysfs/lock defaults for the whole test, including direct helper calls.
export RYOKU_SYSFS_ROOT="$tmp/no-sys"
export RYOKU_ASPM_LOCK_FILE="$tmp/aspm-lock-unused"
shell_stub="$tmp/ryoku-shell"
cat >"$shell_stub" <<'EOF'
#!/usr/bin/env bash
if [[ ${1:-}:${2:-} == powerprofiles:state ]]; then
  printf '%s\n' '{"active_profile":"balanced","profiles":["balanced","power-saver"]}'
else
  exit 1
fi
EOF
chmod +x "$shell_stub"

mk_batt() { # <ps-dir> [value]: <dir>/BAT0/charge_control_end_threshold
  mkdir -p "$1/BAT0"
  if [[ $# -ge 2 ]]; then
    printf '%s\n' "$2" >"$1/BAT0/charge_control_end_threshold"
  else                                 # empty file == the kernel's pre-write ENODATA
    : >"$1/BAT0/charge_control_end_threshold"
  fi
}
batt_file() { printf '%s/BAT0/charge_control_end_threshold' "$1"; }
mk_aspm() { mkdir -p "$(dirname "$1")"; printf '%s\n' "$2" >"$1"; }  # <file> <content>

# run the helper with all seams pinned, so nothing leaks to real hardware.
rp() { # <ps> <aspm> <cfg> <laptop:1|0> [args...]
  local ps="$1" aspm="$2" cfg="$3" lap="$4"; shift 4
  RYOKU_SYSFS_ROOT="${sysfs_root:-$tmp/no-sys}" \
    RYOKU_POWER_SUPPLY_DIR="$ps" RYOKU_ASPM_POLICY_FILE="$aspm" \
    RYOKU_ASPM_LOCK_FILE="${aspm_lock:-$tmp/aspm-lock-unused}" \
    RYOKU_POWER_CONFIG="$cfg" RYOKU_ASSUME_LAPTOP="$lap" \
    RYOKU_CPU_DIR="$tmp/no-cpu" RYOKU_PLATFORM_PROFILE_FILE="$tmp/no-pp/platform_profile" \
    RYOKU_SHELL_BIN="$shell_stub" "$helper" "$@"
}

rp_root() { # <fake-sysfs-root> <cfg> [args...]
  local root="$1" cfg="$2"; shift 2
  mkdir -p "$root/class/power_supply"
  RYOKU_SYSFS_ROOT="$root" RYOKU_POWER_SUPPLY_DIR="$root/class/power_supply" \
    RYOKU_ASPM_POLICY_FILE="${aspm_policy:-$root/module/pcie_aspm/parameters/policy}" \
    RYOKU_ASPM_LOCK_FILE="${aspm_lock:-$tmp/aspm-lock-unused}" \
    RYOKU_POWER_CONFIG="$cfg" RYOKU_ASSUME_LAPTOP=1 \
    RYOKU_SHELL_BIN="$shell_stub" "$helper" "$@"
}

# build a fake CPU sysfs tree: <cpu-dir> <ncpus>. Values mirror the real
# amd-pstate-epp box so the boost ceiling math is exercised: highest_perf 196,
# nominal_perf 149, nominal_freq 4001 -> ceiling 5263060 kHz.
mk_cpu() {
  local root="$1" n="$2" i d
  for (( i = 0; i < n; i++ )); do
    d="$root/cpu$i/cpufreq"; mkdir -p "$d"
    printf 'performance powersave\n' >"$d/scaling_available_governors"
    printf 'default performance balance_performance balance_power power custom \n' \
      >"$d/energy_performance_available_preferences"
    printf 'powersave\n' >"$d/scaling_governor"
    printf 'power\n'      >"$d/energy_performance_preference"
    printf '4001000\n'    >"$d/scaling_max_freq"
    printf '4001000\n'    >"$d/cpuinfo_max_freq"
    printf '402786\n'     >"$d/cpuinfo_min_freq"
    mkdir -p "$root/cpu$i/acpi_cppc"
    printf '196\n'  >"$root/cpu$i/acpi_cppc/highest_perf"
    printf '149\n'  >"$root/cpu$i/acpi_cppc/nominal_perf"
    printf '4001\n' >"$root/cpu$i/acpi_cppc/nominal_freq"
  done
}

# run the helper with the CPU seams pinned and battery/aspm neutralised.
rpc() { # <cpu-dir> <pp-file|absent> <cfg> [args...]
  local cpu="$1" pp="$2" cfg="$3"; shift 3
  RYOKU_SYSFS_ROOT="${sysfs_root:-$tmp/no-sys}" \
    RYOKU_ASPM_LOCK_FILE="${aspm_lock:-$tmp/aspm-lock-unused}" \
    RYOKU_CPU_DIR="$cpu" RYOKU_PLATFORM_PROFILE_FILE="$pp" RYOKU_POWER_CONFIG="$cfg" \
    RYOKU_POWER_SUPPLY_DIR="$nops" RYOKU_ASPM_POLICY_FILE="$noaspm" \
    RYOKU_SHELL_BIN="$shell_stub" "$helper" "$@"
}

# --- charge-limit get: unset for an ENODATA-like read, the number once set ----
psA="$tmp/psA"; mk_batt "$psA"
cfgA="$tmp/cfgA/power.json"
[[ "$(rp "$psA" "$noaspm" "$cfgA" 1 charge-limit get)" == unset ]] \
  || fail "empty threshold did not read as unset"
rp "$psA" "$noaspm" "$cfgA" 1 charge-limit set 80
[[ "$(cat "$(batt_file "$psA")")" == 80 ]] || fail "set 80 did not write the sysfs attribute"
jq -e '.chargeLimit == 80' "$cfgA" >/dev/null || fail "set 80 did not persist to the config"
[[ "$(rp "$psA" "$noaspm" "$cfgA" 1 charge-limit get)" == 80 ]] || fail "get did not read back 80"

# --- charge-limit set: range + numeric validation, no write on rejection ------
psB="$tmp/psB"; mk_batt "$psB" 70
cfgB="$tmp/cfgB/power.json"
for good in 50 100; do
  rp "$psB" "$noaspm" "$cfgB" 1 charge-limit set "$good" \
    || fail "set rejected the in-range value $good"
  [[ "$(cat "$(batt_file "$psB")")" == "$good" ]] || fail "set $good did not write"
done
before="$(cat "$(batt_file "$psB")")"
for bad in 49 101 40 120 abc ""; do
  if rp "$psB" "$noaspm" "$cfgB" 1 charge-limit set "$bad" >/dev/null 2>&1; then
    fail "set accepted the invalid value '$bad'"
  fi
done
[[ "$(cat "$(batt_file "$psB")")" == "$before" ]] || fail "a rejected set still wrote the attribute"

# --- charge-limit clear: back to 100, key dropped, sibling preserved ----------
psC="$tmp/psC"; mk_batt "$psC" 80
cfgC="$tmp/cfgC/power.json"; mkdir -p "$(dirname "$cfgC")"
printf '{"chargeLimit":80,"aspm":"powersave"}\n' >"$cfgC"
rp "$psC" "$noaspm" "$cfgC" 1 charge-limit clear
[[ "$(cat "$(batt_file "$psC")")" == 100 ]] || fail "clear did not restore 100"
jq -e 'has("chargeLimit") | not' "$cfgC" >/dev/null || fail "clear left chargeLimit in the config"
jq -e '.aspm == "powersave"' "$cfgC" >/dev/null || fail "clear dropped the sibling aspm key"

# --- no battery: get is unsupported (non-zero), but apply is a clean no-op -----
cfgD="$tmp/no-cfgD/power.json"
if rp "$nops" "$noaspm" "$cfgD" 1 charge-limit get >/dev/null 2>&1; then
  fail "charge-limit get succeeded with no battery"
fi
rp "$nops" "$noaspm" "$cfgD" 1 apply || fail "apply errored on a machine with no knobs"

# --- alternate kernel/vendor threshold paths use the same backend --------------
vendor_charge_case() { # name path initial request normalized raw options clear-raw
  local name="$1" rel="$2" initial="$3" request="$4" normalized="$5"
  local raw="$6" options="$7" clear_raw="$8"
  local root="$tmp/vendor-$name" file cfg="$tmp/vendor-$name.json" caps
  file="$root/$rel"
  mkdir -p "$(dirname "$file")"
  printf '%s\n' "$initial" >"$file"

  rp_root "$root" "$cfg" charge-limit set "$request"
  [[ "$(cat "$file")" == "$raw" ]] || fail "$name wrote $(cat "$file"), want $raw"
  jq -e --argjson n "$normalized" '.chargeLimit == $n' "$cfg" >/dev/null \
    || fail "$name did not persist normalized limit $normalized"
  [[ "$(rp_root "$root" "$cfg" charge-limit get)" == "$normalized" ]] \
    || fail "$name did not read back normalized limit $normalized"

  caps="$(rp_root "$root" "$cfg" capabilities --json)"
  jq -e --argjson n "$normalized" '.battery.chargeLimit.current == $n' <<<"$caps" >/dev/null \
    || fail "$name was missing from charge capabilities"
  [[ "$(jq -r '.battery.chargeLimit.options // [] | join(" ")' <<<"$caps")" == "$options" ]] \
    || fail "$name capability choices were wrong"

  rp_root "$root" "$cfg" charge-limit clear
  [[ "$(cat "$file")" == "$clear_raw" ]] || fail "$name clear wrote $(cat "$file"), want $clear_raw"
}

vendor_charge_case stop \
  class/power_supply/BAT0/charge_stop_threshold 70 85 85 85 "" 100
vendor_charge_case smapi \
  devices/platform/smapi/BAT0/stop_charge_thresh 70 75 75 75 "" 100
vendor_charge_case ideapad \
  bus/platform/drivers/ideapad_acpi/VPC2004:00/conservation_mode 0 80 60 1 "60 100" 0
vendor_charge_case lg \
  devices/platform/lg-laptop/battery_care_limit 100 85 80 80 "80 100" 100
vendor_charge_case samsung \
  devices/platform/samsung/battery_life_extender 0 85 80 1 "80 100" 0
vendor_charge_case sony \
  devices/platform/sony-laptop/battery_care_limiter 100 75 80 80 "50 80 100" 100
vendor_charge_case huawei \
  devices/platform/huawei-wmi/charge_control_thresholds "40 70" 85 85 "0 85" "" "0 100"

# --- aspm: get unwraps [selected], set validates against the offered list -----
aspmE="$tmp/aspmE/policy"; mk_aspm "$aspmE" '[default] performance powersave powersupersave'
cfgE="$tmp/cfgE/power.json"
[[ "$(rp "$nops" "$aspmE" "$cfgE" 1 aspm get)" == default ]] || fail "aspm get did not unwrap [default]"
if rp "$nops" "$aspmE" "$cfgE" 1 aspm set turbo >/dev/null 2>&1; then
  fail "aspm set accepted a policy absent from the option list"
fi
grep -q '\[default\]' "$aspmE" || fail "a rejected aspm set mutated the policy file"
rp "$nops" "$aspmE" "$cfgE" 1 aspm set powersave || fail "aspm set rejected an offered policy"
[[ "$(cat "$aspmE")" == powersave ]] || fail "aspm set did not write the policy"
jq -e '.aspm == "powersave"' "$cfgE" >/dev/null || fail "aspm set did not persist to the config"

# --- status --json: exactly four keys; charge_limit is -1 when unset/unsupported
psF="$tmp/psF"; mk_batt "$psF"
aspmF="$tmp/aspmF/policy"; mk_aspm "$aspmF" '[default] performance powersave'
cfgF="$tmp/cfgF/power.json"
json="$(rp "$psF" "$aspmF" "$cfgF" 1 status --json)"
jq -e . <<<"$json" >/dev/null || fail "status --json is not valid JSON"
keys="$(jq -r 'keys_unsorted | join(",")' <<<"$json")"
[[ $keys == "charge_limit,charge_limit_supported,aspm,aspm_supported" ]] \
  || fail "status --json keys are not exactly the four contracted ones: $keys"
jq -e '.charge_limit == -1 and .charge_limit_supported == true' <<<"$json" >/dev/null \
  || fail "unset charge_limit was not reported as -1"
json="$(rp "$nops" "$aspmF" "$cfgF" 1 status --json)"
jq -e '.charge_limit == -1 and .charge_limit_supported == false' <<<"$json" >/dev/null \
  || fail "unsupported charge_limit was not reported as -1"

# --- apply with no config file changes nothing (byte-identical) and exits 0 ----
psG="$tmp/psG"; mk_batt "$psG" 55
aspmG="$tmp/aspmG/policy"; mk_aspm "$aspmG" '[default] performance powersave'
cfgG="$tmp/no-cfgG/power.json"                 # absent
cp "$(batt_file "$psG")" "$tmp/psG.orig"; cp "$aspmG" "$tmp/aspmG.orig"
rp "$psG" "$aspmG" "$cfgG" 1 apply || fail "apply with no config errored"
cmp -s "$(batt_file "$psG")" "$tmp/psG.orig" || fail "apply with no config wrote the battery attribute"
cmp -s "$aspmG" "$tmp/aspmG.orig" || fail "apply with no config wrote the aspm policy"
[[ -e $cfgG ]] && fail "apply created a config file that did not exist"

# --- apply with a config converges the hardware, idempotently -----------------
psH="$tmp/psH"; mk_batt "$psH"
aspmH="$tmp/aspmH/policy"; mk_aspm "$aspmH" '[default] performance powersave powersupersave'
cfgH="$tmp/cfgH/power.json"; mkdir -p "$(dirname "$cfgH")"
printf '{"chargeLimit":75,"aspm":"powersave"}\n' >"$cfgH"
rp "$psH" "$aspmH" "$cfgH" 1 apply || fail "apply with a config errored"
[[ "$(cat "$(batt_file "$psH")")" == 75 ]] || fail "apply did not converge the charge limit"
[[ "$(cat "$aspmH")" == powersave ]] || fail "apply did not converge the aspm policy"
rp "$psH" "$aspmH" "$cfgH" 1 apply || fail "second apply errored"
[[ "$(cat "$(batt_file "$psH")")" == 75 ]] || fail "second apply drifted the charge limit"
[[ "$(cat "$aspmH")" == powersave ]] || fail "second apply drifted the aspm policy"

# --- the laptop gate: a desktop (RYOKU_ASSUME_LAPTOP=0) touches nothing --------
psI="$tmp/psI"; mk_batt "$psI" 90
aspmI="$tmp/aspmI/policy"; mk_aspm "$aspmI" '[default] performance powersave'
cfgI="$tmp/cfgI/power.json"; mkdir -p "$(dirname "$cfgI")"
printf '{"chargeLimit":60,"aspm":"powersave"}\n' >"$cfgI"
cp "$(batt_file "$psI")" "$tmp/psI.orig"; cp "$aspmI" "$tmp/aspmI.orig"
rp "$psI" "$aspmI" "$cfgI" 0 apply || fail "apply on a desktop was not a clean exit"
cmp -s "$(batt_file "$psI")" "$tmp/psI.orig" || fail "desktop apply wrote the battery attribute"
cmp -s "$aspmI" "$tmp/aspmI.orig" || fail "desktop apply wrote the aspm policy"

# --- capabilities: a CPU tree without platform_profile reports three knobs ----
cpuJ="$tmp/cpuJ"; mk_cpu "$cpuJ" 2
cfgJ="$tmp/cfgJ/power.json"
capsJ="$(rpc "$cpuJ" "$tmp/no-pp/platform_profile" "$cfgJ" capabilities --json)"
jq -e . <<<"$capsJ" >/dev/null || fail "capabilities --json is not valid JSON"
[[ "$(jq -r '.cpu | keys_unsorted | join(",")' <<<"$capsJ")" == "governor,epp,maxFreqPct" ]] \
  || fail "capabilities did not report exactly three cpu knobs without platform_profile"
jq -e '.cpu.governor.options == ["performance","powersave"]' <<<"$capsJ" >/dev/null \
  || fail "capabilities governor options wrong"
jq -e '.cpu.epp.options == ["default","performance","balance_performance","balance_power","power"]' <<<"$capsJ" >/dev/null \
  || fail "capabilities epp options did not drop the raw-bias 'custom' preference"
jq -e '.activeProfile == "balanced" and .profiles == ["balanced","power-saver"]' <<<"$capsJ" >/dev/null \
  || fail "capabilities did not use ryoku-shell's active profile and ordered profile list"
# maxFreqPct reports what someone actually asked for, never a ratio inferred from
# the driver's resting state. This used to assert 76, being 4001000 of a 5263060
# ceiling, which on amd-pstate-epp is only scaling_max_freq sitting at the nominal
# clock while boost rides the CPPC perf request: an unconstrained machine
# presented as three-quarters capped, one slider drag from becoming truly capped.
jq -e '.cpu.maxFreqPct == {min:20,max:100,current:100}' <<<"$capsJ" >/dev/null \
  || fail "an unconfigured machine should report maxFreqPct 100 (uncapped), not a derived ratio"
jq -e '(has("battery")|not) and (has("aspm")|not)' <<<"$capsJ" >/dev/null \
  || fail "capabilities emitted battery/aspm whose sources were absent"

# --- closed-lid policy: off by default, boolean, one key, siblings kept -------
cfgP="$tmp/cfgP/power.json"; mkdir -p "$(dirname "$cfgP")"
printf '{"chargeLimit":80}\n' >"$cfgP"
# A false value is still a successful read: `jq -e` would treat it as failure.
lid_get() { # <key>
  local out
  out="$(rp "$nops" "$noaspm" "$cfgP" 1 lid get "$1")" ||
    fail "lid get $1 exited nonzero"
  printf '%s\n' "$out"
}
[[ "$(lid_get keepRunningOnAc)" == false ]] \
  || fail "lid keepRunningOnAc did not default to false"
[[ "$(lid_get onlyWhenPluggedIn)" == true ]] \
  || fail "lid restriction did not default to AC-only"
jq -e '.keepRunningOnAc == false' <(rp "$nops" "$noaspm" "$cfgP" 1 lid get) >/dev/null \
  || fail "lid get did not print the default policy object"
rp "$nops" "$noaspm" "$cfgP" 1 lid set keepRunningOnAc true \
  || fail "lid set rejected true"
jq -e '.lid.keepRunningOnAc == true and .chargeLimit == 80' "$cfgP" >/dev/null \
  || fail "lid set did not persist true or dropped a sibling key"
[[ "$(lid_get keepRunningOnAc)" == true ]] \
  || fail "lid get did not read back true"
rp "$nops" "$noaspm" "$cfgP" 1 lid set onlyWhenPluggedIn false \
  || fail "lid set rejected battery opt-in"
[[ "$(lid_get onlyWhenPluggedIn)" == false ]] \
  || fail "lid restriction false was merged back to true"
jq -e '.lid.onlyWhenPluggedIn == false and .lid.keepRunningOnAc == true' \
  <(rp "$nops" "$noaspm" "$cfgP" 1 capabilities --json) >/dev/null \
  || fail "capabilities did not expose the saved battery permission"
rp "$nops" "$noaspm" "$cfgP" 1 lid set onlyWhenPluggedIn true \
  || fail "lid set rejected AC-only restoration"
# A stored false must survive a merge: jq `//` would flip it back to the default.
rp "$nops" "$noaspm" "$cfgP" 1 lid set keepRunningOnAc false \
  || fail "lid set rejected false"
[[ "$(lid_get keepRunningOnAc)" == false ]] \
  || fail "a stored false was merged back to the default"
if rp "$nops" "$noaspm" "$cfgP" 1 lid set keepRunningOnAc yes >/dev/null 2>&1; then
  fail "lid set accepted a non-boolean value"
fi
if rp "$nops" "$noaspm" "$cfgP" 1 lid set bogus true >/dev/null 2>&1; then
  fail "lid set accepted an unknown key"
fi
[[ "$(lid_get keepRunningOnAc)" == false ]] \
  || fail "a rejected lid set still wrote the config"

# Malformed JSON must not be clobbered by a failed lid set.
cfgCorrupt="$tmp/cfgCorrupt/power.json"; mkdir -p "$(dirname "$cfgCorrupt")"
printf 'not valid json\n' >"$cfgCorrupt"
if rp "$nops" "$noaspm" "$cfgCorrupt" 1 lid set keepRunningOnAc true >/dev/null 2>&1; then
  fail "lid set succeeded on malformed json config"
fi
[[ "$(<"$cfgCorrupt")" == "not valid json" ]] \
  || fail "lid set corrupted malformed config on jq failure"

# A desktop has no lid, so capabilities omit the policy entirely.
capsP="$(rp "$nops" "$noaspm" "$cfgP" 1 capabilities --json)"
jq -e '.lid == {"keepRunningOnAc":false,"onlyWhenPluggedIn":true}' <<<"$capsP" >/dev/null \
  || fail "capabilities did not report the closed-lid policy on a laptop"
capsP="$(rp "$nops" "$noaspm" "$cfgP" 0 capabilities --json)"
jq -e '(has("lid")|not)' <<<"$capsP" >/dev/null \
  || fail "capabilities emitted a closed-lid policy on a desktop"

# --- profile set: validates against live caps, persists, preserves siblings ---
cpuK="$tmp/cpuK"; mk_cpu "$cpuK" 2
ppK="$tmp/ppK/platform_profile"; mkdir -p "$(dirname "$ppK")"
printf 'quiet\n' >"$ppK"; printf 'quiet balanced performance\n' >"$tmp/ppK/platform_profile_choices"
cfgK="$tmp/cfgK/power.json"; mkdir -p "$(dirname "$cfgK")"
printf '{"chargeLimit":80}\n' >"$cfgK"

rpc "$cpuK" "$ppK" "$cfgK" profile set balanced governor powersave \
  || fail "profile set rejected a valid governor"
if rpc "$cpuK" "$ppK" "$cfgK" profile set balanced governor turbo >/dev/null 2>&1; then
  fail "profile set accepted a governor absent from scaling_available_governors"
fi
if rpc "$cpuK" "$ppK" "$cfgK" profile set balanced epp custom >/dev/null 2>&1; then
  fail "profile set accepted the filtered 'custom' epp"
fi
for bad in 10 19 101 150 abc ""; do
  if rpc "$cpuK" "$ppK" "$cfgK" profile set balanced maxFreqPct "$bad" >/dev/null 2>&1; then
    fail "profile set accepted an out-of-range maxFreqPct: '$bad'"
  fi
done
rpc "$cpuK" "$ppK" "$cfgK" profile set balanced maxFreqPct 60 \
  || fail "profile set rejected a valid maxFreqPct"
if rpc "$cpuK" "$ppK" "$cfgK" profile set nope governor powersave >/dev/null 2>&1; then
  fail "profile set accepted an unknown profile name"
fi
if rpc "$cpuK" "$ppK" "$cfgK" profile set balanced bogusKey x >/dev/null 2>&1; then
  fail "profile set accepted an unknown key"
fi
jq -e '.chargeLimit == 80' "$cfgK" >/dev/null || fail "profile set dropped the sibling chargeLimit"
jq -e '.profiles.balanced.governor == "powersave" and .profiles.balanced.maxFreqPct == 60' "$cfgK" >/dev/null \
  || fail "profile set did not persist governor + maxFreqPct"
jq -e '.governor == "powersave" and .maxFreqPct == 60' \
  <(rpc "$cpuK" "$ppK" "$cfgK" profile get balanced) >/dev/null \
  || fail "profile get did not read back the saved definition"

# --- profile clear: a knob set once must be removable -------------------------
# Without this there was no way back: `set <p> <key> ""` is rejected by the
# validators and nothing else removed a key, so a definition could only be undone
# by hand-editing power.json. These are re-applied at every login and every
# profile switch, so an undoable-only-by-hand cap is a trap.
rpc "$cpuK" "$ppK" "$cfgK" profile clear balanced maxFreqPct \
  || fail "profile clear rejected a valid key"
jq -e '(.profiles.balanced | has("maxFreqPct") | not) and .profiles.balanced.governor == "powersave"' "$cfgK" >/dev/null \
  || fail "profile clear <key> did not drop just that key"
if rpc "$cpuK" "$ppK" "$cfgK" profile clear balanced bogusKey >/dev/null 2>&1; then
  fail "profile clear accepted an unknown key"
fi
if rpc "$cpuK" "$ppK" "$cfgK" profile clear nope >/dev/null 2>&1; then
  fail "profile clear accepted an unknown profile"
fi
rpc "$cpuK" "$ppK" "$cfgK" profile clear balanced \
  || fail "profile clear rejected a whole profile"
jq -e '(.profiles | has("balanced") | not)' "$cfgK" >/dev/null \
  || fail "profile clear <profile> did not drop the whole definition"
jq -e '.chargeLimit == 80' "$cfgK" >/dev/null \
  || fail "profile clear dropped the sibling chargeLimit"

# --- apply-profile: maxFreqPct -> kHz on every cpu, absent keys skipped -------
cpuL="$tmp/cpuL"; mk_cpu "$cpuL" 2
ppL="$tmp/ppL/platform_profile"; mkdir -p "$(dirname "$ppL")"
printf 'quiet\n' >"$ppL"; printf 'quiet balanced performance\n' >"$tmp/ppL/platform_profile_choices"
cfgL="$tmp/cfgL/power.json"; mkdir -p "$(dirname "$cfgL")"
cat >"$cfgL" <<'JSON'
{"chargeLimit":80,"profiles":{
  "power-saver":{"maxFreqPct":20},
  "performance":{"governor":"performance","epp":"performance","maxFreqPct":100,"platformProfile":"performance"}
}}
JSON

# only maxFreqPct=20 -> 5263060*20/100 = 1052612 kHz; gov/epp/pp left untouched.
rpc "$cpuL" "$ppL" "$cfgL" apply-profile power-saver || fail "apply-profile power-saver errored"
for c in "$cpuL"/cpu[0-9]*; do
  [[ "$(cat "$c/cpufreq/scaling_max_freq")" == 1052612 ]] || fail "apply-profile 20% wrong kHz on $(basename "$c")"
  [[ "$(cat "$c/cpufreq/scaling_governor")" == powersave ]] || fail "apply-profile 20% touched governor (absent key)"
  [[ "$(cat "$c/cpufreq/energy_performance_preference")" == power ]] || fail "apply-profile 20% touched epp (absent key)"
done
[[ "$(cat "$ppL")" == quiet ]] || fail "apply-profile 20% touched platform_profile (absent key)"

# all four keys -> 100% = 5263060 kHz, plus governor/epp/platform_profile.
rpc "$cpuL" "$ppL" "$cfgL" apply-profile performance || fail "apply-profile performance errored"
for c in "$cpuL"/cpu[0-9]*; do
  [[ "$(cat "$c/cpufreq/scaling_max_freq")" == 5263060 ]] || fail "apply-profile 100% wrong kHz on $(basename "$c")"
  [[ "$(cat "$c/cpufreq/scaling_governor")" == performance ]] || fail "apply-profile did not write governor"
  [[ "$(cat "$c/cpufreq/energy_performance_preference")" == performance ]] || fail "apply-profile did not write epp"
done
[[ "$(cat "$ppL")" == performance ]] || fail "apply-profile did not write platform_profile"

rpc "$cpuL" "$ppL" "$cfgL" apply-profile balanced || fail "apply-profile of an undefined profile errored"
[[ "$(cat "$cpuL/cpu0/cpufreq/scaling_max_freq")" == 5263060 ]] \
  || fail "apply-profile of an undefined profile changed sysfs"

# --- SAFETY: apply with no profiles block writes no CPU knob and never escalates
cpuM="$tmp/cpuM"; mk_cpu "$cpuM" 2
ppM="$tmp/ppM/platform_profile"; mkdir -p "$(dirname "$ppM")"; printf 'quiet\n' >"$ppM"
printf 'quiet balanced performance\n' >"$tmp/ppM/platform_profile_choices"
# read-only write targets: any CPU write would fall through to the pkexec branch.
chmod 0444 "$cpuM"/cpu*/cpufreq/scaling_max_freq "$cpuM"/cpu*/cpufreq/scaling_governor \
  "$cpuM"/cpu*/cpufreq/energy_performance_preference "$ppM"
cfgM="$tmp/cfgM/power.json"; mkdir -p "$(dirname "$cfgM")"
printf '{"chargeLimit":80}\n' >"$cfgM"                 # no profiles block
stub="$tmp/stub"; mkdir -p "$stub"; marker="$tmp/pkexec-called"
printf '#!/usr/bin/env bash\ntouch "%s"\nexit 0\n' "$marker" >"$stub/pkexec"; chmod +x "$stub/pkexec"
PATH="$stub:$PATH" RYOKU_CPU_DIR="$cpuM" RYOKU_PLATFORM_PROFILE_FILE="$ppM" \
  RYOKU_POWER_CONFIG="$cfgM" RYOKU_POWER_SUPPLY_DIR="$nops" RYOKU_ASPM_POLICY_FILE="$noaspm" \
  RYOKU_ASSUME_LAPTOP=1 RYOKU_SHELL_BIN="$shell_stub" "$helper" apply \
  || fail "apply with no profiles block did not exit 0"
[[ ! -e $marker ]] || fail "apply with no profiles block invoked pkexec"
for c in "$cpuM"/cpu[0-9]*; do
  [[ "$(cat "$c/cpufreq/scaling_max_freq")" == 4001000 ]] || fail "apply with no profiles block wrote a CPU knob"
done

# --- authorization: a PATH-shadowing dev helper escalates only the packaged path
rule="$here/../system/hardware/power/47-ryoku-power.rules"
grep -Fq 'action.lookup("program") === "/usr/bin/ryoku-power"' "$rule" \
  || fail "power rule does not stay pinned to the packaged helper"
grep -Fq 'subject.local && subject.active && subject.isInGroup("wheel")' "$rule" \
  || fail "power rule no longer requires an active local administrator"

cpuN="$tmp/cpuN"; mk_cpu "$cpuN" 1
cfgN="$tmp/cfgN/power.json"; mkdir -p "$(dirname "$cfgN")"
printf '{"profiles":{"balanced":{"governor":"performance"}}}\n' >"$cfgN"
chmod 0444 "$cpuN/cpu0/cpufreq/scaling_governor"
stubN="$tmp/stubN"; mkdir -p "$stubN"; pkexec_argv="$tmp/pkexec-argv"
cat >"$stubN/pkexec" <<EOF
#!/usr/bin/env bash
printf '%s\n' "\$@" >"$pkexec_argv"
EOF
chmod +x "$stubN/pkexec"
install -m755 "$helper" "$stubN/ryoku-power"
install -m755 "$(dirname "$helper")/ryoku-hw-laptop" "$stubN/ryoku-hw-laptop"
PATH="$stubN:$PATH" RYOKU_CPU_DIR="$cpuN" \
  RYOKU_PLATFORM_PROFILE_FILE="$tmp/no-ppN/platform_profile" \
  RYOKU_POWER_CONFIG="$cfgN" RYOKU_POWER_SUPPLY_DIR="$nops" \
  RYOKU_ASPM_POLICY_FILE="$noaspm" RYOKU_SHELL_BIN="$shell_stub" \
  ryoku-power apply-profile balanced \
  || fail "shadow helper escalation did not exit 0"
mapfile -t pkexec_args <"$pkexec_argv"
[[ ${pkexec_args[0]:-} == /usr/bin/ryoku-power ]] \
  || fail "pkexec program did not match the policy path: ${pkexec_args[0]:-missing}"
[[ ${pkexec_args[1]:-}:${pkexec_args[2]:-} == apply-profile:balanced ]] \
  || fail "pkexec did not preserve the profile command"

# An already-converged profile needs no privileged write at all.
cpuO="$tmp/cpuO"; mk_cpu "$cpuO" 1
cfgO="$tmp/cfgO/power.json"; mkdir -p "$(dirname "$cfgO")"
printf '{"profiles":{"balanced":{"governor":"powersave","epp":"power"}}}\n' >"$cfgO"
chmod 0444 "$cpuO/cpu0/cpufreq/scaling_governor" \
  "$cpuO/cpu0/cpufreq/energy_performance_preference"
markerO="$tmp/pkexec-converged"
printf '#!/usr/bin/env bash\ntouch "%s"\nexit 0\n' "$markerO" >"$stubN/pkexec"
chmod +x "$stubN/pkexec"
PATH="$stubN:$PATH" RYOKU_CPU_DIR="$cpuO" \
  RYOKU_PLATFORM_PROFILE_FILE="$tmp/no-ppO/platform_profile" \
  RYOKU_POWER_CONFIG="$cfgO" RYOKU_POWER_SUPPLY_DIR="$nops" \
  RYOKU_ASPM_POLICY_FILE="$noaspm" RYOKU_SHELL_BIN="$shell_stub" \
  "$helper" apply-profile balanced \
  || fail "converged apply-profile did not exit 0"
[[ ! -e $markerO ]] || fail "converged apply-profile invoked pkexec"

# --- a refused or failed escalation leaves power.json exactly as it was ---------
# A dismissed prompt must not keep the refused value, or `apply` would push it
# again at every login. Root writes the read-only fixtures directly, so this
# needs an unprivileged run.
if (( EUID != 0 )); then
  stubR="$tmp/stubR"; mkdir -p "$stubR"
  printf '#!/usr/bin/env bash\nexit 126\n' >"$stubR/pkexec"; chmod +x "$stubR/pkexec"
  psR="$tmp/psR"; mk_batt "$psR" 90; chmod 0444 "$(batt_file "$psR")"
  aspmR="$tmp/aspmR/policy"; mk_aspm "$aspmR" '[default] performance powersave powersupersave'
  chmod 0444 "$aspmR"
  cfgR="$tmp/cfgR/power.json"; mkdir -p "$(dirname "$cfgR")"
  printf '{"chargeLimit":90,"aspm":"default"}\n' >"$cfgR"; cp "$cfgR" "$tmp/cfgR.before"
  for args in "charge-limit set 80" "charge-limit clear" "aspm set powersave"; do
    # shellcheck disable=SC2086 # args is a word list on purpose
    if PATH="$stubR:$PATH" rp "$psR" "$aspmR" "$cfgR" 1 $args 2>/dev/null; then
      fail "refused '$args' reported success"
    fi
    cmp -s "$cfgR" "$tmp/cfgR.before" || fail "refused '$args' kept its value: $(cat "$cfgR")"
  done
  [[ -z "$(find "$(dirname "$cfgR")" -name 'power.json.*')" ]] || fail "a refused write left a config backup behind"

  cfgR2="$tmp/cfgR2/power.json"
  if PATH="$stubR:$PATH" rp "$psR" "$aspmR" "$cfgR2" 1 charge-limit set 80 2>/dev/null; then
    fail "refused charge-limit set into a new config reported success"
  fi
  [[ ! -e $cfgR2 ]] || fail "a refused first charge limit created power.json: $(cat "$cfgR2")"

  # the active profile is applied on set, so its refusal must not keep the knob
  cpuR="$tmp/cpuR"; mk_cpu "$cpuR" 1; chmod 0444 "$cpuR/cpu0/cpufreq/scaling_governor"
  cfgR3="$tmp/cfgR3/power.json"; mkdir -p "$(dirname "$cfgR3")"
  printf '{"profiles":{"balanced":{"epp":"power"}}}\n' >"$cfgR3"; cp "$cfgR3" "$tmp/cfgR3.before"
  if PATH="$stubR:$PATH" rpc "$cpuR" "$tmp/no-ppR/platform_profile" "$cfgR3" \
      profile set balanced governor performance 2>/dev/null; then
    fail "refused profile set reported success"
  fi
  cmp -s "$cfgR3" "$tmp/cfgR3.before" || fail "refused profile set kept its value: $(cat "$cfgR3")"

  # a failed direct write (the kernel rejecting the value) restores it too
  psW="$tmp/psW"; mk_batt "$psW" 90
  rm "$(batt_file "$psW")"; mkdir "$(batt_file "$psW")"   # writable, but every write fails
  cfgW="$tmp/cfgW/power.json"; mkdir -p "$(dirname "$cfgW")"
  printf '{"chargeLimit":90}\n' >"$cfgW"; cp "$cfgW" "$tmp/cfgW.before"
  if rp "$psW" "$noaspm" "$cfgW" 1 charge-limit set 80 2>/dev/null; then
    fail "a failed direct write reported success"
  fi
  cmp -s "$cfgW" "$tmp/cfgW.before" || fail "a failed direct write kept its value: $(cat "$cfgW")"
fi

# --- firmware-held ASPM (#1013): a refusal hides the setting, never retries ----
# The kernel answers EPERM to every policy write, root included, when the
# firmware keeps ASPM. The escalated run reports that as exit 3; the caller then
# reports the policy unsupported for this kernel and firmware.
if (( EUID != 0 )); then
  stubF="$tmp/stubF"; mkdir -p "$stubF"; pkexec_calls="$tmp/pkexec-calls-F"
  cat >"$stubF/pkexec" <<EOF
#!/usr/bin/env bash
echo x >>"$pkexec_calls"
echo "ryoku-power: this computer's firmware keeps PCIe power saving under its own control" >&2
exit 3
EOF
  chmod +x "$stubF/pkexec"
  aspmF2="$tmp/aspmF2/policy"; mk_aspm "$aspmF2" '[default] performance powersave powersupersave'
  chmod 0444 "$aspmF2"
  psF2="$tmp/psF2"; mk_batt "$psF2" 80
  cfgF2="$tmp/cfgF2/power.json"; mkdir -p "$(dirname "$cfgF2")"
  aspm_lock="$tmp/stateF/ryoku/aspm-firmware-locked"
  json="$(PATH="$stubF:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 status --json)"
  [[ $(jq -r .aspm_supported <<<"$json") == true ]] || fail "a fresh machine hid ASPM"
  rc=0; PATH="$stubF:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 aspm set powersave 2>"$tmp/errF" || rc=$?
  (( rc == 3 )) || fail "a firmware-refused aspm set exited $rc, not 3"
  grep -q firmware "$tmp/errF" || fail "the refusal did not say the firmware holds ASPM"
  [[ -s $aspm_lock ]] || fail "a firmware refusal was not remembered"
  json="$(PATH="$stubF:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 status --json)"
  [[ $(jq -r .aspm_supported <<<"$json") == false ]] || fail "status still offers firmware-held ASPM"
  PATH="$stubF:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 capabilities | jq -e 'has("aspm") | not' >/dev/null \
    || fail "capabilities still offer firmware-held ASPM"
  printf '{"aspm":"powersave"}\n' >"$cfgF2"
  PATH="$stubF:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 apply || fail "apply failed on firmware-held ASPM"
  [[ $(wc -l <"$pkexec_calls") == 1 ]] || fail "firmware-held ASPM was escalated again"
  printf 'an older kernel\n' >"$aspm_lock"
  json="$(PATH="$stubF:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 status --json)"
  [[ $(jq -r .aspm_supported <<<"$json") == true ]] || fail "a lock from another kernel or firmware still hid ASPM"

  # the escalated side: a write the kernel refuses exits 3 and leaves no lock as
  # root. A zero file-size limit stands in for EPERM; reads still work.
  aspmE2="$tmp/aspmE2/policy"; mk_aspm "$aspmE2" '[default] performance powersave'
  rm -f "$aspm_lock"
  out="$( (trap '' XFSZ; ulimit -f 0
    PKEXEC_UID="$(id -u)" rp "$psF2" "$aspmE2" "$cfgF2" 1 aspm set powersave 2>&1); echo "rc=$?")"
  [[ $out == *"rc=3" ]] || fail "a refused escalated aspm write did not exit 3: $out"
  [[ $out == *firmware* ]] || fail "a refused escalated aspm write did not name the firmware: $out"
  [[ ! -e $aspm_lock ]] || fail "the escalated run wrote the caller's lock"

  # apply hitting ASPM_REFUSED on a fresh lock must record the lock and exit 0,
  # while an escalated apply still propagates exit 3 to the caller and ignores
  # an unknown policy without failing apply.
  mk_aspm "$aspmE2" '[default] performance powersave'
  printf '{"aspm":"powersave"}\n' >"$cfgF2"
  out="$( (trap '' XFSZ; ulimit -f 0
    PKEXEC_UID="$(id -u)" rp "$psF2" "$aspmE2" "$cfgF2" 1 apply 2>&1); echo "rc=$?")"
  [[ $out == *"rc=3" ]] || fail "a refused escalated apply did not exit 3: $out"
  mk_aspm "$aspmE2" '[default] performance powersave'
  printf '{"aspm":"bogus"}\n' >"$cfgF2"
  PKEXEC_UID="$(id -u)" rp "$psF2" "$aspmE2" "$cfgF2" 1 apply 2>/dev/null \
    || fail "escalated apply errored on an unknown ASPM policy"

  : >"$pkexec_calls"
  rm -f "$aspm_lock"
  printf '{"aspm":"powersave"}\n' >"$cfgF2"
  PATH="$stubF:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 apply 2>/dev/null \
    || fail "apply did not exit 0 when firmware refused ASPM"
  [[ -s $aspm_lock ]] || fail "apply did not record the firmware lock on refusal"
  [[ $(wc -l <"$pkexec_calls") == 1 ]] || fail "apply did not invoke pkexec once before locking"

  rm -f "$aspm_lock"
  rc=0
  PATH="$stubR:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 apply 2>/dev/null || rc=$?
  [[ $rc == 126 && ! -e $aspm_lock ]] || fail "apply swallowed a dismissed prompt or locked ASPM"

  # proactive sysfs detection (#1013): empty PCIe link/ groups mean aspm_disabled=1,
  # so ASPM is hidden before any click or pkexec attempt, and stays hidden across
  # kernel updates without relying on a stale lock file.
  rm -f "$aspm_lock"
  : >"$pkexec_calls"
  sysfs_root="$tmp/sys-aspm-disabled"
  mkdir -p "$sysfs_root/bus/pci/devices/0000:00:01.0/link"
  json="$(PATH="$stubF:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 status --json)"
  [[ $(jq -r .aspm_supported <<<"$json") == false ]] || fail "empty PCIe link groups still offered ASPM"
  PATH="$stubF:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 capabilities | jq -e 'has("aspm") | not' >/dev/null \
    || fail "capabilities offered ASPM despite empty PCIe link groups"
  if PATH="$stubF:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 aspm set powersave >/dev/null 2>&1; then
    fail "aspm set succeeded despite empty PCIe link groups"
  fi
  PATH="$stubF:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 apply || fail "apply errored with disabled ASPM sysfs"
  [[ ! -s $pkexec_calls ]] || fail "proactively hidden ASPM still called pkexec"

  # When the kernel exposes an ASPM attribute (OS-controlled or pcie_aspm=force),
  # ASPM is offered again.
  : >"$sysfs_root/bus/pci/devices/0000:00:01.0/link/l1_aspm"
  json="$(PATH="$stubF:$PATH" rp "$psF2" "$aspmF2" "$cfgF2" 1 status --json)"
  [[ $(jq -r .aspm_supported <<<"$json") == true ]] || fail "PCIe link with l1_aspm hid ASPM"
  unset sysfs_root aspm_lock
fi

# --- the real user config was never created or modified -----------------------
now="absent"; [[ -e $realcfg ]] && now="$(cksum <"$realcfg")"
[[ "$now" == "$realcfg_state" ]] || fail "the real $realcfg was created or modified"

echo "power: all checks passed"
