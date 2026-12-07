package local

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"ryoku/oni/internal/gate/catalog"
)

// DeciderPreset is a decision model the local decider can download on the
// person's request, pinned to one file of one revision by its address and
// SHA-256.
type DeciderPreset struct {
	ID      string
	Name    string
	File    string
	URL     string
	SHA256  string
	Size    int64
	License string
	// Memory is what the server held with the model loaded, measured with
	// the decider's own flags and llama.cpp b13043's CPU build on
	// 2026-12-07; it frees the model after DeciderIdleSeconds.
	Memory string
}

// DeciderPresets are the decision models offered for download, smallest
// first. Both are ggml-org's GGUF builds, read from the Hugging Face API on
// 2026-12-07 and checked against the SHA-256 the API lists.
var DeciderPresets = []DeciderPreset{
	{
		ID: "julia-1-q8", Name: "Julia-1 Q8_0", File: "Julia-1-Q8_0.gguf",
		URL:    "https://huggingface.co/ggml-org/Julia-1-GGUF/resolve/28ada03933a77bd332c197dc86fc2cb24e43b8f9/Julia-1-Q8_0.gguf",
		SHA256: "ff6cbbe856f1810a8b171528ea908d3b43b5742e73f0698689467559078f347d",
		Size:   168166400, License: "Apache-2.0", Memory: "about 320 MB",
	},
	{
		ID: "laya-q8", Name: "Laya Q8_0", File: "Laya-Q8_0.gguf",
		URL:    "https://huggingface.co/ggml-org/Laya-GGUF/resolve/83d83a173ecc9a04c5360f3a051e82d498c19b69/Laya-Q8_0.gguf",
		SHA256: "ac6a51fd7a7907bc9dd61e85f7e6b989f57a635e2232a8f0345f5c51ca6cb3ea",
		Size:   449397728, License: "Apache-2.0", Memory: "about 490 MB",
	},
}

// FindPreset finds a preset by id.
func FindPreset(id string) (DeciderPreset, bool) {
	i := slices.IndexFunc(DeciderPresets, func(p DeciderPreset) bool { return p.ID == id })
	if i < 0 {
		return DeciderPreset{}, false
	}
	return DeciderPresets[i], true
}

// downloadBudget bounds one download.
const downloadBudget = 30 * time.Minute

// downloadClient fetches a preset. It follows redirects to the file host,
// but only over https and never to this computer or a private network,
// goes through no proxy, and the file is trusted only once its SHA-256
// matches the pin.
func downloadClient() *http.Client {
	dialer := &net.Dialer{Timeout: 15 * time.Second, ControlContext: catalog.DialControl}
	return &http.Client{
		Transport: &http.Transport{Proxy: nil, DialContext: dialer.DialContext, TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: time.Minute},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || req.URL.Scheme != "https" {
				return errors.New("the download was sent somewhere Oni does not follow")
			}
			return nil
		},
	}
}

// Download fetches preset into dir, checks its size and SHA-256 against the
// pin and returns the file's path. A file already there with the pinned
// hash is kept. progress, when set, hears the bytes read so far. A failed
// or cut download leaves nothing behind.
func Download(ctx context.Context, preset DeciderPreset, dir string, progress func(done, total int64)) (string, error) {
	return download(ctx, downloadClient(), preset, dir, progress)
}

func download(ctx context.Context, client *http.Client, preset DeciderPreset, dir string, progress func(done, total int64)) (string, error) {
	if preset.Size > DeciderMaxBytes {
		return "", fmt.Errorf("%s is over the %d MB a decision model may be.", preset.Name, DeciderMaxBytes/1_000_000)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("The folder for decision models cannot be made: %v.", err)
	}
	path := filepath.Join(dir, preset.File)
	if sum, err := fileSum(path); err == nil && sum == preset.SHA256 {
		return path, nil
	}
	ctx, cancel := context.WithTimeout(ctx, downloadBudget)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, preset.URL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s could not be downloaded: %v.", preset.Name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s could not be downloaded: the server answered %d.", preset.Name, resp.StatusCode)
	}
	part, err := os.CreateTemp(dir, "."+preset.File+".*.part")
	if err != nil {
		return "", fmt.Errorf("The decision model cannot be written: %v.", err)
	}
	defer os.Remove(part.Name())
	defer part.Close()
	hash := sha256.New()
	counted := &counter{total: preset.Size, progress: progress}
	n, err := io.Copy(io.MultiWriter(part, hash, counted), io.LimitReader(resp.Body, preset.Size+1))
	switch {
	case err != nil:
		return "", fmt.Errorf("%s could not be downloaded: %v.", preset.Name, err)
	case n != preset.Size:
		return "", fmt.Errorf("%s came as %d bytes, not the %d pinned.", preset.Name, n, preset.Size)
	case hex.EncodeToString(hash.Sum(nil)) != preset.SHA256:
		return "", fmt.Errorf("%s did not match its pinned SHA-256, so it was thrown away.", preset.Name)
	}
	if err := part.Chmod(0o600); err != nil {
		return "", err
	}
	if err := part.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(part.Name(), path); err != nil {
		return "", fmt.Errorf("The decision model cannot be put in place: %v.", err)
	}
	return path, nil
}

// fileSum is the SHA-256 of a file, in hex.
func fileSum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// counter tells progress how much was written, at most once a megabyte.
type counter struct {
	done, told, total int64
	progress          func(done, total int64)
}

func (c *counter) Write(p []byte) (int, error) {
	c.done += int64(len(p))
	if c.progress != nil && (c.done-c.told >= 1<<20 || c.done == c.total) {
		c.told = c.done
		c.progress(c.done, c.total)
	}
	return len(p), nil
}
