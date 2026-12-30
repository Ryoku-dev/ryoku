package main

// A distro's kernel hook can fail and leave the package transaction green: the
// boot menu then offers a kernel that cannot start. Verify looks for that.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type bareKernel struct {
	version, image string
	build          []string // the command that makes the image
}

var presetImageRe = regexp.MustCompile(`(?m)^\s*default_image=["']?([^"'\s]+)`)

// kernelsWithoutInitramfs lists installed kernels that sit in /boot with no
// initramfs beside them. exists answers for paths under /boot, which may be
// root-only; root prefixes the world-readable trees so tests can fake them.
// Kernels that only live in a UKI or an ESP layout are not judged.
func kernelsWithoutInitramfs(root, distro string, has func(string) bool, exists func(string) (bool, error)) ([]bareKernel, error) {
	// Arch is judged by mkinitcpio's presets, which mean nothing once another
	// builder has replaced it, or when limine-mkinitcpio keeps its own images.
	if distro == "arch" && (!has("mkinitcpio") || has("limine-mkinitcpio")) {
		return nil, nil
	}
	modules, err := os.ReadDir(filepath.Join(root, installerKernelModulesDir))
	if err != nil {
		return nil, err
	}
	var bare []bareKernel
	for _, m := range modules {
		v := m.Name()
		k := bareKernel{version: v}
		name := v
		switch distro {
		case "arch":
			base, err := os.ReadFile(filepath.Join(root, installerKernelModulesDir, v, "pkgbase"))
			if err != nil {
				continue
			}
			name = strings.TrimSpace(string(base))
			preset, err := os.ReadFile(filepath.Join(root, "/etc/mkinitcpio.d", name+".preset"))
			if err != nil {
				continue
			}
			image := presetImageRe.FindSubmatch(preset)
			if image == nil {
				continue
			}
			k.image = string(image[1])
			k.build = []string{"mkinitcpio", "-p", name}
		case "debian":
			k.image = "/boot/initrd.img-" + v
			k.build = []string{"update-initramfs", "-c", "-k", v}
		default:
			k.image = "/boot/initramfs-" + v + ".img"
			if has("dracut") {
				k.build = []string{"dracut", "-f", k.image, v}
			} else {
				k.build = []string{"mkinitcpio", "-g", k.image, "-k", v}
			}
		}
		kernel, err := exists("/boot/vmlinuz-" + name)
		if err != nil {
			return nil, err
		}
		if !kernel {
			continue // leftover modules: the boot menu has nothing to offer
		}
		found, err := exists(k.image)
		if err != nil {
			return nil, err
		}
		if !found {
			bare = append(bare, k)
		}
	}
	return bare, nil
}

// buildBareInitramfs runs each kernel's builder and sorts the outcome by what
// is on disk afterwards, not by the builder's exit status.
func buildBareInitramfs(bare []bareKernel, run func(...string) error, exists func(string) (bool, error)) (made, failed []bareKernel) {
	for _, k := range bare {
		err := run(k.build...)
		if found, statErr := exists(k.image); err == nil && statErr == nil && found {
			made = append(made, k)
		} else {
			failed = append(failed, k)
		}
	}
	return made, failed
}
