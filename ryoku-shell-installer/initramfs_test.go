package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestKernelsWithoutInitramfs(t *testing.T) {
	cases := []struct {
		name, distro string
		tools        []string
		modules      map[string]string // version -> pkgbase ("" for none)
		preset       string
		boot         []string
		want         []string // the build command of each bare kernel
	}{
		{name: "fedora upgrade left the new kernel bare", distro: "fedora", tools: []string{"dracut"},
			modules: map[string]string{"6.19.fc44": "", "7.3.11.fc44": ""},
			boot:    []string{"vmlinuz-6.19.fc44", "initramfs-6.19.fc44.img", "vmlinuz-7.3.11.fc44"},
			want:    []string{"dracut -f /boot/initramfs-7.3.11.fc44.img 7.3.11.fc44"}},
		{name: "leftover modules of a removed kernel", distro: "fedora", tools: []string{"dracut"},
			modules: map[string]string{"6.19.fc44": ""}},
		{name: "debian", distro: "debian",
			modules: map[string]string{"6.12-amd64": ""}, boot: []string{"vmlinuz-6.12-amd64"},
			want: []string{"update-initramfs -c -k 6.12-amd64"}},
		{name: "void with mkinitcpio", distro: "void",
			modules: map[string]string{"6.18_1": ""}, boot: []string{"vmlinuz-6.18_1"},
			want: []string{"mkinitcpio -g /boot/initramfs-6.18_1.img -k 6.18_1"}},
		{name: "arch", distro: "arch", tools: []string{"mkinitcpio"},
			modules: map[string]string{"7.0-arch1": "linux"},
			preset:  "PRESETS=('default')\ndefault_image=\"/boot/initramfs-linux.img\"\n",
			boot:    []string{"vmlinuz-linux"},
			want:    []string{"mkinitcpio -p linux"}},
		{name: "arch with a UKI preset", distro: "arch", tools: []string{"mkinitcpio"},
			modules: map[string]string{"7.0-arch1": "linux"},
			preset:  "#default_image=\"/boot/initramfs-linux.img\"\ndefault_uki=\"/efi/a.efi\"\n",
			boot:    []string{"vmlinuz-linux"}},
		{name: "arch with limine's own images", distro: "arch", tools: []string{"mkinitcpio", "limine-mkinitcpio"},
			modules: map[string]string{"7.0-arch1": "linux"},
			preset:  "default_image=/boot/initramfs-linux.img\n",
			boot:    []string{"vmlinuz-linux"}},
		{name: "arch that moved off mkinitcpio and kept a preset", distro: "arch",
			modules: map[string]string{"7.0-arch1": "linux"},
			preset:  "default_image=/boot/initramfs-linux.img\n",
			boot:    []string{"vmlinuz-linux"}},
	}
	for _, c := range cases {
		root := t.TempDir()
		write := func(path, body string) {
			path = filepath.Join(root, path)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for v, base := range c.modules {
			write(filepath.Join(installerKernelModulesDir, v, "modules.dep"), "")
			if base != "" {
				write(filepath.Join(installerKernelModulesDir, v, "pkgbase"), base+"\n")
				write("/etc/mkinitcpio.d/"+base+".preset", c.preset)
			}
		}
		for _, f := range c.boot {
			write("/boot/"+f, "x")
		}
		bare, err := kernelsWithoutInitramfs(root, c.distro,
			func(tool string) bool { return slices.Contains(c.tools, tool) },
			func(path string) (bool, error) {
				_, err := os.Stat(filepath.Join(root, path))
				return err == nil, nil
			})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var got []string
		for _, k := range bare {
			got = append(got, strings.Join(k.build, " "))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// A kernel with no initramfs is built and said so; one that still has none
// after the build must fail the install, whatever the builder's exit status.
func TestBootableKernels(t *testing.T) {
	bare := []bareKernel{{version: "7.3.11", image: "/boot/initramfs-7.3.11.img", build: []string{"dracut", "-f"}}}
	for _, c := range []struct {
		name      string
		buildMade bool
		buildErr  error
		ok        bool
	}{
		{"built", true, nil, true},
		{"the builder failed", false, errors.New("exit status 1"), false},
		{"the builder claimed success", false, nil, false},
	} {
		built := false
		made, failed := buildBareInitramfs(bare,
			func(args ...string) error { built = c.buildMade; return c.buildErr },
			func(string) (bool, error) { return built, nil })
		if ok := len(failed) == 0 && len(made) == 1; ok != c.ok {
			t.Errorf("%s: made %v failed %v", c.name, made, failed)
		}
	}
}
