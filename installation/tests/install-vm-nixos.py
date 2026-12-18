#!/usr/bin/env python3
"""Install NixOS from the universal image in a VM, then log in to the result.

  install-vm-nixos.py --iso ryoku-universal.iso --pin nixos.pin --work DIR

--pin names the Ryoku-on-NixOS and nixpkgs commits to install. Date it now, so
the installer prefers it to the published one. This checkout's NixOS steps
replace the ones in the image, and --channel stable makes the image act as a
stable one. nixos-pin.yml publishes a pin only after this passes. Needs KVM, 12 GiB of memory and about 25 GiB of disk.
"""
import argparse
import importlib.util
import os
import re
import shlex
import subprocess
import sys
import tarfile

import pexpect

HERE = os.path.dirname(os.path.abspath(__file__))
ONLINE = os.path.join(HERE, "..", "iso", "online")
spec = importlib.util.spec_from_file_location("install_vm", os.path.join(HERE, "install-vm.py"))
vm = importlib.util.module_from_spec(spec)
spec.loader.exec_module(vm)

MEMORY = 12288
HOST = "ryoku-test"
CHANNELS = {"testing": "unstable-dev", "stable": "main"}
# The apps the installer selects by default (installation/installerplan/nixos.go).
APPS = ("prompt,fastfetch,yazi,cli-tools,pavucontrol,songrec,openrgb,upscale,"
        "gamescope,gamemode,mangohud,vm,mise")


def run(child, command, timeout=120):
    """Run one command in the guest and return (exit status, output)."""
    # The quotes keep the echoed command line from matching the marker.
    child.sendline(f"echo BE''GIN; {command}; echo E''ND:$?")
    child.expect(r"BEGIN\r*\n", timeout=timeout)
    child.expect(r"END:(\d+)", timeout=timeout)
    return int(child.match.group(1)), child.before.strip()


def require(child, what, command, timeout=120):
    status, output = run(child, command, timeout)
    if status != 0:
        vm.fail(child, f"{what}: {output}")
    print(f"install-vm-nixos: {what}: ok", flush=True)


def install(args, pin, log):
    payload = os.path.join(args.work, "payload.tar")
    with tarfile.open(payload, "w") as archive:
        for name in ("nixos.sh", "nix-store.sh", "nix-disk.sh"):
            archive.add(os.path.join(ONLINE, name), arcname=name)
        archive.add(args.pin, arcname=f"nixos-{args.channel}.pin")
    command = vm.qemu_cmd(args.work, args.iso, with_iso=True, memory=args.memory)
    command += ["-drive", f"file={payload},if=virtio,format=raw,readonly=on"]
    child = vm.spawn_qemu(command, args.timeout, log, "w")
    vm.login(child)
    require(child, "universal image", "grep -Fxq universal /usr/share/ryoku/variant")
    require(child, "installer from this checkout",
            "tar -xf /dev/vdb --no-same-owner -C /usr/share/ryoku/installation/iso/online")

    require(child, f"{args.channel} channel",
            f"sed -i 's/^channel=.*/channel={args.channel}/' /usr/share/ryoku/.payload"
            f" && grep -Fxq channel={args.channel} /usr/share/ryoku/.payload")

    password = subprocess.check_output(["openssl", "passwd", "-6", "test"], text=True).strip()
    answers = {
        "RYOKU_REPO": "/usr/share/ryoku", "RYOKU_UNIVERSAL": 1, "RYOKU_ONLINE": 1,
        "RYOKU_VARIANT": "nixos", "RYOKU_KERNEL": args.kernel,
        "RYOKU_DISK": "/dev/vda", "RYOKU_CONFIRM_DISK": "/dev/vda",
        "RYOKU_DISK_STRATEGY": "whole", "RYOKU_WIPE_CONFIRMED": 1, "RYOKU_ROOT_MODE": "locked",
        "RYOKU_HOSTNAME": HOST, "RYOKU_USERNAME": "test", "RYOKU_PASSWORD_HASH": password,
        "RYOKU_TIMEZONE": "UTC", "RYOKU_LOCALE": "en_US.UTF-8", "RYOKU_XKB_LAYOUT": "us",
        "RYOKU_LOGIN_SHELL": "fish", "RYOKU_BROWSER": "firefox", "RYOKU_NIX_APPS": APPS,
        "RYOKU_COMPOSITOR": next(iter(vm.COMPOSITOR_CHECKS)),
    }
    env = " ".join(f"{key}={shlex.quote(str(value))}" for key, value in answers.items())
    print(f"install-vm-nixos: installing {pin['revision']}", flush=True)
    status, output = run(child, f"env {env} ryoku-install", args.timeout)
    if status != 0 or "@@RYOKU_DONE" not in output:
        vm.fail(child, f"the installer failed with status {status}\n{vm.serial_tail(log)}")
    if pin["revision"][:12] not in output:
        vm.fail(child, "the installer used a different version")
    print("install-vm-nixos: installed", flush=True)
    if args.memory < 8192:
        require(child, "store spilled to the disk and the space given back",
                "! lsblk -nro PARTLABEL /dev/vda | grep -qx ryoku-nix-scratch")
        if "scratch partition at the end" not in output:
            vm.fail(child, "the installer did not use the disk for its store")
    # Only the test needs a login on the serial port.
    require(child, "serial console on the installed system",
            "mount LABEL=EFI /mnt && sed -i '/^options /s/$/ console=ttyS0,115200/'"
            " /mnt/loader/entries/nixos-*.conf && umount /mnt")
    child.sendline("poweroff")
    child.expect(pexpect.EOF, timeout=180)
    vm.close_qemu(child)


def boot(args, pin, log):
    child = vm.spawn_qemu(vm.qemu_cmd(args.work, monitor=True, memory=args.memory), args.boot_timeout, log, "a")
    child.expect(rf"{HOST} login: ?")
    child.sendline("test")
    child.expect("Password: ?", timeout=60)
    child.sendline("test")
    # The login shell is fish and may drop what arrives while it starts.
    for _ in range(12):
        child.sendline("exec bash --norc")
        if child.expect([r"bash-[0-9.]+\$ ", pexpect.TIMEOUT], timeout=15) == 0:
            break
    require(child, "login", "test \"$(id -un)\" = test")
    require(child, "administrator", "echo test | sudo -S -p '' true")
    require(child, "tested versions are locked",
            f"sudo grep -q {pin['revision']} /etc/nixos/flake.lock &&"
            f" sudo grep -q {pin['nixpkgs']} /etc/nixos/flake.lock")
    require(child, f"updates follow {CHANNELS[args.channel]}",
            f"sudo grep -q 'Ryoku-dev/Ryoku-on-NixOS/{CHANNELS[args.channel]}\"' /etc/nixos/flake.nix")
    run(child, "timeout 180 systemctl is-system-running --wait", 200)
    require(child, "graphical login",
            "systemctl is-active graphical.target && systemctl is-active display-manager.service")
    print("install-vm-nixos: failed units:", run(child, "systemctl --failed --no-legend --plain")[1] or "none")
    vm.hmp_command(args.work, f"screendump {os.path.join(args.work, 'greeter.ppm')}")
    vm.convert_screendump(os.path.join(args.work, "greeter.ppm"))
    vm.close_qemu(child)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--iso", required=True)
    parser.add_argument("--pin", required=True)
    parser.add_argument("--work", required=True)
    parser.add_argument("--channel", default="testing", choices=CHANNELS)
    parser.add_argument("--kernel", default="default", choices=("default", "latest", "zen"))
    parser.add_argument("--timeout", type=int, default=2 * 3600, help="install timeout in seconds")
    parser.add_argument("--boot-timeout", type=int, default=600)
    parser.add_argument("--low-memory", action="store_true",
                        help="6 GiB of memory and a 60 GiB disk: the store spills to the disk")
    args = parser.parse_args()
    args.memory = 6144 if args.low_memory else MEMORY
    if not vm.OVMF_CODE or not vm.OVMF_VARS:
        sys.exit("install-vm-nixos: OVMF firmware not found")
    with open(args.pin) as lines:
        pin = dict(line.strip().split("=", 1) for line in lines)
    if not all(re.fullmatch("[0-9a-f]{40}", pin.get(key, "")) for key in ("revision", "nixpkgs")):
        sys.exit(f"install-vm-nixos: {args.pin} is not a valid pin")
    os.makedirs(args.work, exist_ok=True)
    log = os.path.join(args.work, "serial.log")
    # The installer promises that 40 GiB is enough.
    subprocess.run(["qemu-img", "create", "-q", "-f", "qcow2",
                    os.path.join(args.work, "target.qcow2"), "60G" if args.low_memory else "40G"], check=True)
    try:
        install(args, pin, log)
        boot(args, pin, log)
    except (pexpect.TIMEOUT, pexpect.EOF) as error:
        sys.exit(f"install-vm-nixos: {type(error).__name__}\n--- serial tail ---\n{vm.serial_tail(log)}")
    print("install-vm-nixos: PASS")


if __name__ == "__main__":
    main()
