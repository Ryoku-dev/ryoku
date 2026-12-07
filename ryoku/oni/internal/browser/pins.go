// Package browser gives Oni a web browser that agents drive through typed
// verbs: a pinned agent-browser (vercel-labs, Apache-2.0) attached over the
// Chrome DevTools Protocol to a headless Chromium that Oni starts itself,
// with its own profile. The browser's DevTools run on a pipe; a bridge in a
// user and network namespace of its own turns that pipe into the WebSocket
// agent-browser needs, and agent-browser runs in that namespace too, so no
// DevTools port exists on this machine's network. Nothing is downloaded
// until the person asks, everything is checked against a pinned SHA-256
// before it runs, nothing runs while browser use is off, and the person's
// own browser and profile are never touched.
package browser

import "runtime"

// Artifact is one pinned download.
type Artifact struct {
	Version string
	URL     string
	SHA256  string
	Size    int64
}

// ChromeArtifact is a pinned Chrome for Testing zip and the program in it.
type ChromeArtifact struct {
	Artifact
	// Dir is the single top folder of the zip; Exe is the program in it,
	// and ExeSHA256 its pinned hash, checked before every start.
	Dir       string
	Exe       string
	ExeSHA256 string
	// Unpacked caps the total size of the files the zip may hold.
	Unpacked int64
}

// agentBrowserPins are the static (musl) builds of agent-browser 0.45.0
// from https://github.com/vercel-labs/agent-browser/releases/tag/v0.45.0.
// The hashes were computed from the downloaded files and match the release
// page's digests.
var agentBrowserPins = map[string]Artifact{
	"amd64": {
		Version: "0.45.0",
		URL:     "https://github.com/vercel-labs/agent-browser/releases/download/v0.45.0/agent-browser-linux-musl-x64",
		SHA256:  "2f546d64dcf5faca94b8b98effa78233ffe25de1d7b78c8392ac444e6e9858b3",
		Size:    22935512,
	},
	"arm64": {
		Version: "0.45.0",
		URL:     "https://github.com/vercel-labs/agent-browser/releases/download/v0.45.0/agent-browser-linux-musl-arm64",
		SHA256:  "d219949cf44801cc9146fd346849970d858458eec8f49bcfe53c475f7c392fb3",
		Size:    19941768,
	},
}

// chromePins is Chrome for Testing's headless shell, Stable 158.0.8127.107.
// Google builds Chrome for Testing for linux64 only, so an arm64 machine
// uses a Chromium-family browser from PATH instead.
var chromePins = map[string]ChromeArtifact{
	"amd64": {
		Artifact: Artifact{
			Version: "158.0.8127.107",
			URL:     "https://storage.googleapis.com/chrome-for-testing-public/158.0.8127.107/linux64/chrome-headless-shell-linux64.zip",
			SHA256:  "a471489f6d63a8bf235009d2a74f4465e9adff3c79eb8620602775a284b999af",
			Size:    132004236,
		},
		Dir:       "chrome-headless-shell-linux64",
		Exe:       "chrome-headless-shell",
		ExeSHA256: "b47c4d3973e01c41a2cd72b36e44c9140c364fa44739e6cc59faea3c3e769614",
		Unpacked:  400 << 20,
	},
}

// hostAgentPin and hostChromePin return the pins for this machine.
func hostAgentPin() (Artifact, bool) {
	a, ok := agentBrowserPins[runtime.GOARCH]
	return a, ok
}

func hostChromePin() (ChromeArtifact, bool) {
	c, ok := chromePins[runtime.GOARCH]
	return c, ok
}
