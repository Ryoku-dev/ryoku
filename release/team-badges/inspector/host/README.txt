Inside the inspector VM

The guest's own setup. vm/provision.sh installs it while the image is built; nothing here runs on
the homelab itself, and nobody logs in to change it: rebuild the image instead (vm/README.md).

Files (destination in the guest, owner/mode)
  ryoku-inspector-run                       /usr/local/sbin/                             root 0755
  ryoku-inspector-secrets                   /usr/local/sbin/                             root 0755
  ryoku-inspector-isolation-check           /usr/local/sbin/                             root 0755
  sudoers-ryoku-inspector                   /etc/sudoers.d/ryoku-inspector               root 0440
  daemon.json                               /etc/docker/daemon.json                      root 0644
  firewall.nft, containment.conf            /etc/ryoku-inspector/                        root 0644
  ryoku-inspector-firewall.service          /etc/systemd/system/                         enabled
  ryoku-inspector-secrets.service           /etc/systemd/system/                         started by the supervisor
  ryoku-inspector-supervisor.service        /etc/systemd/system/                         enabled
  var-lib-ryoku\x2dinspector-incoming.mount /etc/systemd/system/                         enabled
  harden_proof.py                           build-time proof, removed from the image
Written by the build: /etc/ryoku-inspector/allowed-images (the one worker image ID),
/etc/ryoku-inspector/renderer-manifest-sha.

Boot
  secrets      copies the gate token, signing seed and key id, handed over by the host as systemd
               credentials (qemu_fw_cfg), to 0400 files the supervisor's account owns
  firewall     loads before networking; a failure powers the guest off
  isolation    the supervisor refuses to start if anything but the gate answers
  supervisor   --one-job: waits for a submission, checks it, exits, and the guest powers off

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

Supervisor path
  supervisor.py runs the fixed path /usr/local/sbin/ryoku-inspector-run. As a non-root
  caller the launcher execs `sudo -n` on itself; sudoers allows exactly
    --renderer sha256:<64hex> /var/lib/ryoku-inspector/incoming/inspection-XXXXXXXX/{original,canonical}.zip
    /usr/local/bin/python /opt/ryoku-inspector/worker.py {decode,render} --kind {design,hero}
  with !use_pty (binary stdout). Under sudo the launcher re-checks: caller is
  ryoku-supervisor, image is listed in /etc/ryoku-inspector/allowed-images, the input is
  owned by the caller on the incoming filesystem, command matches the worker contract.
  /var/lib/ryoku-inspector/incoming is a 1 GiB ext4 loop image mounted nodev,nosuid,noexec and
  owned ryoku-supervisor 0700; a separate filesystem cannot hard-link the guest's files.
  NoNewPrivileges stays off in the unit because the launcher is entered through sudo; the unit's
  other sandbox settings also apply to the launcher.

Network
  The guest has one route, 10.0.2.100:443, which QEMU pipes to cards.ryoku.dev. /etc/hosts names
  it, so the guest needs no DNS. firewall.nft repeats that limit inside the guest. Docker has no
  bridge and no forwarding.
