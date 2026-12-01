#!/bin/bash
# Root, on the VPS: full hardening proof with synthetic fixtures only.
#   run_harden_proof.sh EVIDENCE_DIR [all|egress|supervisor|root|capacity|hostfacts]
# Needs /var/lib/ryoku-inspector-proof/{harden_proof.py,src/} (fixture sources
# matching the pinned image) and the installed supervisor unit. Egress and
# supervisor stages run inside a runtime copy of ryoku-inspector-supervisor.service
# (same user and sandbox, ExecStart swapped, never enabled).
set -Eeuo pipefail
[[ $EUID -eq 0 && $# -ge 1 ]] || { echo 'usage (root): run_harden_proof.sh EVIDENCE_DIR [stage]' >&2; exit 64; }
out=$1 stage=${2:-all}
image=sha256:41c99c7e87e644dbc5e7ca452adf7844ffe9b6ab0dc382d45b737eb871be1722
foreign=sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
manifest=72b4024e14eeb1028c2b4bcfd3e92f26239ee835614188aceba86638f1beed26
audience=https://cards.ryoku.dev
proof=/var/lib/ryoku-inspector-proof
py=/opt/ryoku-inspector-supervisor/bin/python
since=$(date '+%F %T')
install -d -m 0700 "$out"
install -d -o ryoku-supervisor -g ryoku-supervisor -m 0700 "$proof/out"

as_supervisor() {
    # Runtime-only unit derived from the real supervisor unit.
    local unit=/run/systemd/system/ryoku-inspector-supervisor-proof.service
    sed -e '/^ConditionPathExists=/d;/^Restart/d;/^\[Install\]/,$d' \
        -e 's/^Type=.*/Type=oneshot/' \
        -e "s|^ExecStart=.*|ExecStart=$py -I $proof/harden_proof.py $*|" \
        -e "s|^ReadWritePaths=.*|& $proof/out|" \
        /etc/systemd/system/ryoku-inspector-supervisor.service > "$unit"
    systemctl daemon-reload
    local rc=0
    systemctl start ryoku-inspector-supervisor-proof.service || rc=$?
    rm -f "$unit"
    systemctl daemon-reload
    systemctl reset-failed ryoku-inspector-supervisor-proof.service 2>/dev/null || true
    return $rc
}

if [[ $stage == all || $stage == egress ]]; then
    rm -f "$proof/out/egress.json"
    as_supervisor egress --out "$proof/out/egress.json"
    cp "$proof/out/egress.json" "$out/egress.json"
fi
if [[ $stage == all || $stage == supervisor ]]; then
    rm -rf "$proof/out/supervisor" "$out/stop"
    "$py" -I "$proof/harden_proof.py" observe --image "$image" --stop-file "$out/stop" --out "$out/supervisor-observer.json" &
    observer=$!
    rc=0
    as_supervisor supervisor --source "$proof/src" --image "$image" --foreign-image "$foreign" \
        --renderer-manifest-sha "$manifest" --audience "$audience" --out "$proof/out/supervisor" || rc=$?
    touch "$out/stop"; wait "$observer"; rm -f "$out/stop"
    cp "$proof/out/supervisor/supervisor-proof.json" "$out/supervisor-proof.json"
    sudo_log=$(journalctl _COMM=sudo --since "$since" -o cat --no-pager | grep -c 'ryoku-supervisor : .*COMMAND=/usr/local/sbin/ryoku-inspector-run' || true)
    echo "{\"sudoLauncherInvocationsLogged\": $sudo_log}" > "$out/supervisor-sudo-log.json"
    [[ $rc -eq 0 ]]
fi
if [[ $stage == all || $stage == root ]]; then
    "$py" -I "$proof/harden_proof.py" root --source "$proof/src" --image "$image" --renderer-manifest-sha "$manifest" --out "$out/root-runtime"
fi
if [[ $stage == capacity ]]; then
    "$py" -I "$proof/harden_proof.py" root --source "$proof/src" --image "$image" --renderer-manifest-sha "$manifest" --out "$out/root-capacity" --capacity
fi
"$py" -I "$proof/harden_proof.py" hostfacts --since "$since" --out "$out/hostfacts-$stage.json"
