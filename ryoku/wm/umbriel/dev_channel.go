package main

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

var developmentPackages = []string{"umbriel-git", "xdg-desktop-portal-umbriel-git"}

// rosterChannel is where the compositor build comes from and what the Window
// manager page offers to do about it. Command is empty when there is nothing
// this computer can run.
type rosterChannel struct {
	Detail string `json:"detail"`
	Action string `json:"action,omitempty"`
	// Check asks upstream before Command is offered.
	Check   bool   `json:"check,omitempty"`
	Title   string `json:"title,omitempty"`
	Text    string `json:"text,omitempty"`
	Command string `json:"command,omitempty"`
}

const validateConfig = `umbriel config validate -c "${XDG_CONFIG_HOME:-$HOME/.config}/umbriel/config.toml"`

// developmentChannel offers the development packages, always as a pair: a
// portal from another build than its compositor can stop answering.
func developmentChannel() rosterChannel {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	manager, err := exec.CommandContext(ctx, "ryoku-host", "pkgmgr").Output()
	if err != nil || strings.TrimSpace(string(manager)) != "pacman" {
		return rosterChannel{Detail: "Stable build from your package manager."}
	}
	installed := exec.CommandContext(ctx, "ryoku-host", append([]string{"pkg", "installed"}, developmentPackages...)...).Run() == nil
	ch := rosterChannel{
		Detail: "Stable build.", Action: "Switch to development",
		Title: "Switch to the Umbriel development packages?",
	}
	if installed {
		ch = rosterChannel{
			Detail: "Development build.", Action: "Check for updates", Check: true,
			Title: "Rebuild Umbriel from its newest source?",
		}
	}
	ch.Text = "Save your work first. A terminal shows what the package manager will replace and asks you to agree. A development build can break your session, so sign out only after the configuration check at the end succeeds. This page has no way back to the stable packages."
	pair := " " + strings.Join(developmentPackages, " ")
	if exec.CommandContext(ctx, "pacman", append([]string{"-Si"}, developmentPackages...)...).Run() == nil {
		ch.Text += " This also updates your system packages."
		ch.Command = "sudo pacman -Syu --confirm" + pair + " && " + validateConfig
		return ch
	}
	for _, helper := range []string{"paru", "yay"} {
		if _, err := exec.LookPath(helper); err == nil {
			ch.Command = helper + " -S --aur --confirm"
			if installed {
				ch.Command += " --rebuild"
			}
			ch.Command += pair + " && " + validateConfig
			return ch
		}
	}
	return rosterChannel{Detail: ch.Detail + " The development packages are in the AUR; install paru or yay to manage them here."}
}

func developmentRevisionMatches(version, head string) (bool, error) {
	version, _, ok := strings.Cut(version, "-")
	dot := strings.LastIndexByte(version, '.')
	if !ok || dot < 0 || len(head) != 40 || strings.Trim(head, "0123456789abcdef") != "" {
		return false, fmt.Errorf("cannot compare installed version and upstream revision")
	}
	revision := version[dot+1:]
	if len(revision) < 7 || len(revision) > len(head) || strings.Trim(revision, "0123456789abcdef") != "" {
		return false, fmt.Errorf("installed package does not contain a development revision")
	}
	return strings.HasPrefix(head, revision), nil
}

func checkDevelopmentRevisions() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	changed := false
	for _, repo := range []string{"umbriel", "xdg-desktop-portal-umbriel"} {
		pkg := repo + "-git"
		version, err := exec.CommandContext(ctx, "pacman", "-Q", pkg).Output()
		fields := strings.Fields(string(version))
		if err != nil || len(fields) != 2 || fields[0] != pkg {
			return false, fmt.Errorf("could not read the installed %s version", pkg)
		}
		const main = "refs/heads/main"
		out, err := exec.CommandContext(ctx, "git", "ls-remote", "--exit-code", "https://github.com/noctalia-dev/"+repo+".git", main).Output()
		ref := strings.Fields(string(out))
		if err != nil || len(ref) != 2 || ref[1] != main {
			return false, fmt.Errorf("could not check upstream %s; no packages were changed", repo)
		}
		match, err := developmentRevisionMatches(fields[1], ref[0])
		if err != nil {
			return false, fmt.Errorf("%s: %w", pkg, err)
		}
		changed = changed || !match
	}
	return changed, nil
}
