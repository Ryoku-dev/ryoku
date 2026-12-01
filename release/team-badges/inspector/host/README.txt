Private card inspector VPS, host setup

Ubuntu 24.04, 4 vCPU, ~7.75 GiB RAM, no /dev/kvm, Docker 29 (docker.io), static netplan
on systemd-networkd. Raw uploads are decoded and rendered only here; Mika on Ally receives
signed, re-encoded thumbnails. Hardened 2026-12-01. Nothing here enables production
inspection or installs keys: the supervisor unit is installed but disabled.

Files (destination, owner/mode)
  ryoku-inspector-run                       /usr/local/sbin/ryoku-inspector-run          root 0755
  sudoers-ryoku-inspector                   /etc/sudoers.d/ryoku-inspector               root 0440
  sudoers-ryoku-admin                       /etc/sudoers.d/ryoku-admin                   root 0440
  daemon.json                               /etc/docker/daemon.json                      root 0644
  firewall.nft                              /etc/ryoku-inspector/firewall.nft            root 0644
  ryoku-inspector-firewall.service          /etc/systemd/system/                         enabled (sysinit)
  var-lib-ryoku\x2dinspector-incoming.mount /etc/systemd/system/                         enabled (local-fs)
  ryoku-inspector-supervisor.service        /etc/systemd/system/                         installed, DISABLED
  00-ryoku-inspector.conf                   /etc/ssh/sshd_config.d/                      root 0644
  52ryoku-inspector-security                /etc/apt/apt.conf.d/                         root 0644
  apt-daily-upgrade-ryoku-inspector.conf    /etc/systemd/system/apt-daily-upgrade.timer.d/ryoku-inspector.conf
  journald-ryoku-inspector.conf             /etc/systemd/journald.conf.d/ryoku-inspector.conf
  auditd-ryoku-inspector.rules              /etc/audit/rules.d/50-ryoku-inspector.rules  root 0640
  99-ryoku-inspector-no-network.cfg         /etc/cloud/cloud.cfg.d/                      root 0644
  containment.conf                          /etc/ryoku-inspector/containment.conf        root 0644
  harden_proof.py, run_harden_proof.sh      /var/lib/ryoku-inspector-proof/              proof only
Plus, written directly on the host: /etc/ryoku-inspector/allowed-images (the one pinned
worker image ID, root 0644), /etc/ryoku-inspector/docker-cli/ (empty docker CLI config),
/etc/cloud/cloud-init.disabled, /etc/apt/sources.list.d/gvisor.list,
/etc/apt/preferences.d/gvisor, /usr/share/keyrings/gvisor-archive-keyring.gpg.

Users
  root            no SSH shell. PermitRootLogin forced-commands-only keeps only Ally's
                  `restrict,command=exporter.py` backup key working.
  ryoku-admin     administration: the owner's admin ed25519 key, no password, NOPASSWD sudo.
  ryoku-supervisor system user, nologin, home /nonexistent, no groups (no docker, no sudo
                  group). Its only privilege is the fixed sudoers rule below.
  inspector       UID:GID the job containers run as (unchanged).
  ubuntu          cloud image leftover: locked, nologin, removed from sudo, its cloud-init
                  sudoers file deleted.

Job sandbox (ryoku-inspector-run)
  Every container: --runtime runsc (gVisor, systrap platform, runtime args --network=none
  --directfs=false --oci-seccomp=true --host-uds=none --host-fifo=none), --network none,
  read-only rootfs, --cap-drop ALL, no-new-privileges, docker-default AppArmor and built-in
  seccomp, non-root inspector UID, 2 CPUs, 64 PIDs, 1200 MiB memory=memory+swap for the
  renderer profile, tmpfs /tmp 64 MiB and /work 512 MiB (noexec,nosuid,nodev), 16 MiB shm,
  fsize/nofile/core ulimits, one input file bind-mounted read-only, pinned image ID only,
  --pull=never. Docker's default runtime is runsc too; runc remains for explicit use.
  The launcher verifies the created container's runtime/network/readonly/privileged flags
  before starting it. Wall clock: GNU timeout on the attached client plus a transient
  systemd timer (<name>-reaper) that removes the container 20 s after the deadline even if
  the launcher is SIGKILLed. Under the single-worker lock, stale managed containers and
  job.* staging dirs are removed before a new job starts.
  gVisor short-writes the donated host stdout FIFO (64 KiB per write) and the worker's
  single buffered write does not retry, so the command runs as `"$@" | /bin/cat` with bash
  pipefail inside the sandbox; exit status stays the worker's. Pinned images must contain
  /bin/bash and /bin/cat.
  Observed under runsc on this host: decode ~4-7 s, real Qt llvmpipe render ~56-72 s per
  small fixture, render container memory peak ~420 MiB, 53 PIDs.

Supervisor path
  supervisor.py runs the fixed path /usr/local/sbin/ryoku-inspector-run. As a non-root
  caller the launcher execs `sudo -n` on itself; sudoers allows exactly
    --renderer sha256:<64hex> /var/lib/ryoku-inspector/incoming/inspection-XXXXXXXX/{original,canonical}.zip
    /usr/local/bin/python /opt/ryoku-inspector/worker.py {decode,render} --kind {design,hero}
  with !use_pty (binary stdout). Under sudo the launcher re-checks: caller is
  ryoku-supervisor, image is listed in /etc/ryoku-inspector/allowed-images, the input is
  owned by the caller on the incoming filesystem, command matches the worker contract.
  Root may still call the launcher directly for operator proofs.
  /var/lib/ryoku-inspector/incoming is a 1 GiB ext4 loop image (incoming.img, root 0600),
  mounted loop,nodev,nosuid,noexec,noatime, owned ryoku-supervisor 0700. A separate
  filesystem cannot hard-link host files. /var/lib/ryoku-inspector stays root:inspector
  0750 plus ACL u:ryoku-supervisor:x. Pre-mount contents moved to legacy-incoming/.
  Supervisor code: /opt/ryoku-inspector/{supervisor,policy}.py (root 0644) with the
  /opt/ryoku-inspector-supervisor venv. The unit runs as ryoku-supervisor with
  ProtectSystem=strict (+ ReadWritePaths incoming, jobs, /run/lock for the launcher),
  ProtectHome, PrivateTmp, kernel/cgroup/clock protections, RestrictNamespaces,
  RestrictAddressFamilies, MemoryMax 1536M, TasksMax 128. NoNewPrivileges stays off
  because the launcher is entered through sudo; those sandbox settings also apply to it.
  supervisor.py accepts only private files owned by its own UID, so the production config,
  gate token and inspection seed must be ryoku-supervisor-owned 0400 files in
  /etc/ryoku-inspector/private (root:ryoku-supervisor 0750). Not created yet.

Network
  ryoku-inspector-firewall.service loads table inet ryoku_inspector before network-pre
  (never `flush ruleset`, UFW and Docker tables stay). No ExecStop: stopping the unit does
  not open the host. Inbound: SSH 22, established, loopback, ICMP; everything else dropped
  (UFW also allows only 22). Forward: drop. Output from UID ryoku-supervisor: only DNS to
  the resolved stub 127.0.0.53 and TCP 443 to Cloudflare's published ranges (ips-v4/ips-v6
  fetched 2026-12-01); anything else is logged as "ryoku-supervisor-egress-drop" (6/min,
  burst 10) and dropped, loopback included. Refresh the two sets from
  https://www.cloudflare.com/ips-v4 and /ips-v6 when Cloudflare changes them, then
  `systemctl reload ryoku-inspector-firewall`.
  Docker: bridge none, iptables/ip6tables false, ip-forward false.
  netplan/50-cloud-init.yaml is now operator-owned: static addresses and both default
  routes, accept-ra/dhcp4/dhcp6 false. cloud-init is disabled (/etc/cloud/cloud-init.disabled
  plus network config disabled): its per-boot bootcmd (rewrite PermitRootLogin yes, then
  `pkill -HUP sshd`, which failed at boot) was the cloud-init.service failure.
  systemd-networkd-wait-online now succeeds (~2 s) and is left enabled, not masked.

Updates and logs
  unattended-upgrades: Ubuntu security pockets plus the pinned gVisor repo
  (origin=Google,suite=release). apt-daily-upgrade runs 02:30 +15 min (Europe/Berlin), and
  reboots at 03:30 when required, before Ally's 03:40 UTC snapshot pull. Unused kernels
  are removed. gVisor apt key fingerprint 6F1DF85E3A71C24918E727D56FC6D554E32BD943
  (checked against keyserver.ubuntu.com before trusting it); the repo is pinned -1 for
  every package except runsc (990).
  journald: persistent, 1 GiB cap, 4 GiB keep-free, 90 days. auditd: watches sudoers,
  launcher, /etc/ryoku-inspector, /etc/docker, sshd config, root/admin authorized keys,
  units and runsc; logs every exec by ryoku-supervisor and every root exec by a logged-in
  admin.

Proof
  As root on the VPS (fixture sources matching the pinned image under
  /var/lib/ryoku-inspector-proof/src):
    /var/lib/ryoku-inspector-proof/run_harden_proof.sh EVIDENCE_DIR all
  egress and supervisor stages run inside a runtime copy of the supervisor unit (same user
  and sandbox, ExecStart swapped). Fixture transport only, not HTTPS gate authentication.
  Root-run proofs create transient root-owned inspection-* directories in incoming/; a
  leftover one makes the supervisor refuse to start ("unsafe recovery path"). Remove
  only that directory.

Before changing the host
  Run `sudo /usr/local/sbin/ryoku-inspector-prechange` on Ally first. The Ally snapshot
  allowlist (snapshot_common.py, identical on the VPS exporter and Ally) covers every
  file above that lives under /etc or /usr/local plus the UFW files; adding a host file
  means extending that list on both ends.
