package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Desktop sessions do not necessarily inherit a newly installed Nix profile.
func DiscoverNix() bool {
	if _, err := exec.LookPath("nix"); err == nil {
		return true
	}
	home, _ := os.UserHomeDir()
	candidates := []string{filepath.Join(home, ".nix-profile", "bin"), "/nix/var/nix/profiles/default/bin"}
	for _, dir := range candidates {
		candidate := filepath.Join(dir, "nix")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0111 != 0 {
			_ = os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			return true
		}
	}
	return false
}

func verifyNix() error {
	if !DiscoverNix() {
		return fmt.Errorf("Nix was not found after setup. You can retry or use Flatpak only.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "nix", "--extra-experimental-features", "nix-command flakes", "store", "ping").Run(); err != nil {
		return fmt.Errorf("Nix is installed but its store is not accessible: %w. You can retry or use Flatpak only.", err)
	}
	return nil
}

// The installer is interactive for authentication; the Gio event loop never waits on it.
func EnsureNix() error {
	if DiscoverNix() {
		return verifyNix()
	}
	if os.Geteuid() == 0 {
		return fmt.Errorf("Run RyoMarket as a regular user to set up Nix.")
	}
	mode := "--daemon"
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		mode = "--no-daemon"
	}
	dir, err := os.MkdirTemp("", "ryomarket-nix-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	// Download from the official endpoint and stop if the download fails.
	script := filepath.Join(dir, "install.sh")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := exec.CommandContext(ctx, "curl", "--fail", "--silent", "--show-error", "--location", "--proto", "=https", "--proto-redir", "=https", "--output", script, "https://nixos.org/nix/install").Run(); err != nil {
		return fmt.Errorf("Could not download the official Nix installer: %w", err)
	}
	for _, terminal := range []struct {
		name string
		args []string
	}{
		{"kitty", []string{"--wait-for-single-instance-window-close"}}, {"foot", []string{}}, {"alacritty", []string{"-e"}}, {"xterm", []string{"-e"}},
	} {
		path, err := exec.LookPath(terminal.name)
		if err != nil {
			continue
		}
		args := append(append([]string{}, terminal.args...), "sh", script, mode)
		if err := exec.Command(path, args...).Run(); err != nil {
			return fmt.Errorf("Nix installer did not complete: %w. You can retry or use Flatpak only.", err)
		}
		return verifyNix()
	}
	return fmt.Errorf("No supported terminal was found for Nix authentication. Install Nix manually or use Flatpak only.")
}
