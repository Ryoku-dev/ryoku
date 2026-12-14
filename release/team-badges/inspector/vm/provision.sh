#!/bin/bash
# Guest, root, once, while the image is built: the only time this system has a network.
set -Eeuo pipefail
proof=/var/lib/ryoku-inspector-proof
save_proof() { [[ ! -d $proof ]] || tar -C "$proof" --exclude=venv --exclude=src -cf /dev/vdc .; }
# cloud-init copies this output to the serial console; the pause lets the last lines reach it
trap 'echo "RYOKU-INSPECTOR-FAILED line $LINENO"; save_proof; sync; sleep 5; poweroff -f' ERR
base_image=python:3.13-slim-trixie@sha256:168d3a5d10f2152f8e8d77b6843ac82c22a846cfefeef7afdf9aa630404e82a7
gvisor_key=6F1DF85E3A71C24918E727D56FC6D554E32BD943
export DEBIAN_FRONTEND=noninteractive HOME=/root
mkdir -p /root/payload
tar -C /root/payload -xzf /run/seed/payload.tgz
kit=/root/payload/kit

apt-get update -q
apt-get -qy dist-upgrade
# qemu_fw_cfg, how the host hands over the keys
apt-get -qy install --no-install-recommends "linux-modules-extra-$(find /lib/modules -mindepth 1 -maxdepth 1 -printf '%f\n' | sort -V | tail -1)"
curl -fsSL https://gvisor.dev/archive.key | gpg --dearmor > /usr/share/keyrings/gvisor.gpg
[[ $(gpg --show-keys --with-colons /usr/share/keyrings/gvisor.gpg | awk -F: '$1=="fpr"{print $10; exit}') == "$gvisor_key" ]]
echo 'deb [arch=amd64 signed-by=/usr/share/keyrings/gvisor.gpg] https://storage.googleapis.com/gvisor/releases release main' > /etc/apt/sources.list.d/gvisor.list
apt-get update -q
apt-get -qy install --no-install-recommends docker.io docker-buildx runsc nftables python3-venv apparmor acl

useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin ryoku-supervisor
useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin inspector
install -d -o root -g inspector -m 0750 /var/lib/ryoku-inspector
setfacl -m u:ryoku-supervisor:x /var/lib/ryoku-inspector
install -d -m 0700 /var/lib/ryoku-inspector/jobs
install -d -m 0755 /etc/ryoku-inspector /etc/ryoku-inspector/docker-cli /opt/ryoku-inspector
install -m 0644 "$kit"/{supervisor,policy}.py /opt/ryoku-inspector/
python3 -m venv /opt/ryoku-inspector-supervisor
/opt/ryoku-inspector-supervisor/bin/pip install -q -r "$kit/requirements-supervisor.txt"

(umask 077; truncate -s 1G /var/lib/ryoku-inspector/incoming.img)
mkfs.ext4 -q /var/lib/ryoku-inspector/incoming.img
install -m 0644 "$kit"/host/var-lib-*.mount "$kit"/host/*.service /etc/systemd/system/
install -m 0755 "$kit"/host/ryoku-inspector-{run,secrets,isolation-check} /usr/local/sbin/
install -m 0440 "$kit/host/sudoers-ryoku-inspector" /etc/sudoers.d/ryoku-inspector
visudo -cqf /etc/sudoers.d/ryoku-inspector
install -m 0644 "$kit/host/firewall.nft" "$kit/host/containment.conf" /etc/ryoku-inspector/
systemctl daemon-reload
systemctl enable --now 'var-lib-ryoku\x2dinspector-incoming.mount'
install -d -o ryoku-supervisor -g ryoku-supervisor -m 0700 /var/lib/ryoku-inspector/incoming
rmdir /var/lib/ryoku-inspector/incoming/lost+found

docker pull -q "$base_image"
docker buildx build --network host --build-arg "BASE_IMAGE=$base_image" \
    --build-context private_renderer=/root/payload/private_renderer --load --tag ryoku-inspector:private "$kit"
install -m 0644 "$kit/host/daemon.json" /etc/docker/daemon.json
systemctl restart docker
image=$(docker image inspect --format '{{.Id}}' ryoku-inspector:private)
echo "$image" > /etc/ryoku-inspector/allowed-images
head -c 32 /dev/zero > /var/lib/ryoku-inspector/incoming/inert
renderer=$(ryoku-inspector-run --renderer "$image" /var/lib/ryoku-inspector/incoming/inert /usr/local/bin/python -c \
    'from pathlib import Path; import hashlib; print(hashlib.sha256(Path("/opt/ryoku-inspector/renderer/manifest.json").read_bytes()).hexdigest())')
rm /var/lib/ryoku-inspector/incoming/inert
echo "$renderer" > /etc/ryoku-inspector/renderer-manifest-sha

# Proof, with the real containers: good fixtures pass, hostile ones do not, and the supervisor
# user can start its own jobs and nothing else.
install -d -m 0755 "$proof" "$proof/src"
install -d -o ryoku-supervisor -g ryoku-supervisor -m 0700 "$proof/out"
install -m 0644 "$kit"/*.py "$proof/src/"
install -m 0644 "$kit/host/harden_proof.py" "$proof/"
python3 -m venv "$proof/venv"
"$proof/venv/bin/pip" install -q -r "$kit/requirements-supervisor.txt" Pillow==12.0.0
"$proof/venv/bin/python" -I "$proof/harden_proof.py" root --source "$proof/src" --image "$image" --renderer-manifest-sha "$renderer" --out "$proof/root"
runuser -u ryoku-supervisor -- env -C "$proof/out" "$proof/venv/bin/python" -I "$proof/harden_proof.py" supervisor --source "$proof/src" \
    --image "$image" --foreign-image "sha256:$(printf foreign | sha256sum | cut -c1-64)" --renderer-manifest-sha "$renderer" --out "$proof/out/supervisor"
save_proof

# From here on: one network route, no remote login, nothing left from the build.
cat > /etc/netplan/50-cloud-init.yaml <<'YAML'
network: {version: 2, ethernets: {gate: {match: {name: "en*"}, dhcp4: true, dhcp6: false, link-local: [], dhcp4-overrides: {use-dns: false}}}}
YAML
chmod 0600 /etc/netplan/50-cloud-init.yaml
echo '10.0.2.100 cards.ryoku.dev' >> /etc/hosts
touch /etc/cloud/cloud-init.disabled
apt-get -qy purge openssh-server snapd unattended-upgrades docker-buildx modemmanager udisks2 apport rsyslog multipath-tools open-iscsi
systemctl mask --now serial-getty@ttyS0.service getty@tty1.service apt-daily.timer apt-daily-upgrade.timer motd-news.timer fwupd-refresh.timer systemd-timesyncd.service
install -d /etc/systemd/journald.conf.d
printf '[Journal]\nStorage=volatile\nMaxLevelConsole=info\n' > /etc/systemd/journald.conf.d/ryoku-inspector.conf
install -d /etc/systemd/system/ryoku-inspector-supervisor.service.d
printf '[Service]\nStandardOutput=journal+console\nStandardError=journal+console\n' > /etc/systemd/system/ryoku-inspector-supervisor.service.d/console.conf
systemctl enable ryoku-inspector-firewall.service ryoku-inspector-supervisor.service
passwd -l root; passwd -l ubuntu || true
docker builder prune -af >/dev/null || true
rm -rf "$proof" /root/payload /var/lib/apt/lists/* /var/cache/apt/archives/*.deb
apt-get clean
fstrim -a || true
echo "RYOKU-INSPECTOR-BUILT image=$image renderer=$renderer"
sync; sleep 2
poweroff
