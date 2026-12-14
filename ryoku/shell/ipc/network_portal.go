package main

import (
	"os/exec"
	"strings"
	"syscall"
)

// Guest networks (a campus, an office, a hotel) answer every plain web request
// with their own sign-in page until someone signs in. NetworkManager notices
// that as "portal" connectivity; this opens the page, by itself the first time
// and on network.openPortal after that.

// portalWatch opens the page once per sign-in: the request ends when the
// network lets the computer online or is left.
type portalWatch struct{ waiting bool }

func (p *portalWatch) arrived(connectivity string) bool {
	switch connectivity {
	case "portal":
		first := !p.waiting
		p.waiting = true
		return first
	case "full", "none":
		p.waiting = false
	}
	return false
}

// portalURL is the address NetworkManager checks, so the browser meets the same
// redirect. It has to be plain http: a portal cannot answer for an https site.
func portalURL(checkURI string) string {
	if strings.HasPrefix(checkURI, "http://") {
		return checkURI
	}
	return "http://neverssl.com/"
}

func (n *networkState) openPortal() error {
	url := portalURL(n.stringProp(n.obj(nmPath), nmIface+".ConnectivityCheckUri"))
	cmd := exec.Command("ryoku-host", "app", "--label", "browser", "--", "xdg-open", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
