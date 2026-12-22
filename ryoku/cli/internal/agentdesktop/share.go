package agentdesktop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	wm "ryoku-wm"
)

// Ways an agent hands things to the owner's own apps: a page in their
// browser with their sign-ins, the clipboard, and a saved screenshot.

// xdgOpen and wlCopy reach the desktop; tests swap them.
var xdgOpen = func(target string) error {
	cmd := exec.Command("xdg-open", target)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// wl-copy forks to keep serving the clipboard, so its output stays
// unattached or Run would wait for that child.
var wlCopy = func(mime string, data io.Reader) error {
	cmd := exec.Command("wl-copy", "--type", mime)
	cmd.Stdin = data
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the clipboard did not take it: %w", err)
	}
	return nil
}

// openTarget opens a web page, a mail draft or a file the way the owner
// would; any other scheme could start an arbitrary handler, so it is refused.
func openTarget(target string) (string, error) {
	if err := allowComputer(true); err != nil {
		return "", err
	}
	target = strings.TrimSpace(target)
	if rest, ok := strings.CutPrefix(target, "~/"); ok {
		home, _ := os.UserHomeDir()
		target = filepath.Join(home, rest)
	}
	u, err := url.Parse(target)
	switch {
	case err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "":
	case err == nil && u.Scheme == "mailto" && u.Opaque != "":
	case err == nil && u.Scheme == "file" && filepath.IsAbs(u.Path):
		if err := openable(u.Path); err != nil {
			return "", err
		}
	case filepath.IsAbs(target):
		if err := openable(target); err != nil {
			return "", err
		}
	default:
		return "", errors.New("open takes an http or https address, a mailto: link or an absolute file path")
	}
	if err := xdgOpen(target); err != nil {
		return "", err
	}
	return "opened " + target, nil
}

// openable: a document, never a launcher or a program, which opening runs
func openable(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("there is no file %s", path)
	}
	scripts := []string{".desktop", ".sh", ".bash", ".zsh", ".fish", ".py", ".pl", ".rb", ".js", ".jar", ".exe", ".msi", ".bat", ".run", ".appimage", ".flatpakref"}
	if slices.Contains(scripts, strings.ToLower(filepath.Ext(path))) || (info.Mode().IsRegular() && info.Mode()&0o111 != 0) {
		return fmt.Errorf("%s is a program; open only opens documents and pages", path)
	}
	return nil
}

// wlPaste reads the clipboard; tests swap it.
var wlPaste = func(ctx context.Context, args ...string) []byte {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	body, _ := exec.CommandContext(ctx, "wl-paste", args...).Output()
	return body
}

var plainText = regexp.MustCompile(`^(?i:text/plain(;charset=[\w-]+)?|TEXT|STRING|UTF8_STRING)$`)

// clipboardSum is the SHA-256 of a clipboard that holds plain text only. A
// page can put other words beside the plain ones, so what else is offered
// counts too, and then the sum matches no text.
func clipboardSum(ctx context.Context) string {
	types, sum := wlPaste(ctx, "--list-types"), sha256.New()
	for _, kind := range strings.Fields(string(types)) {
		if !plainText.MatchString(kind) {
			fmt.Fprintf(sum, "%s\x00%s\x00", kind, wlPaste(ctx, "-n", "-t", kind))
		}
	}
	sum.Write(wlPaste(ctx, "-n"))
	return hex.EncodeToString(sum.Sum(nil))
}

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// setClipboard copies text, or a PNG file as an image.
func setClipboard(text, image string) (string, error) {
	if err := allowComputer(true); err != nil {
		return "", err
	}
	if (text == "") == (image == "") {
		return "", errors.New("clipboard takes text or image, one of them")
	}
	if text != "" {
		return "copied the text", wlCopy("text/plain;charset=utf-8", strings.NewReader(text))
	}
	body, err := os.ReadFile(image)
	if err != nil || !bytes.HasPrefix(body, pngMagic) {
		return "", fmt.Errorf("%s is not a PNG file", image)
	}
	return "copied the image", wlCopy("image/png", bytes.NewReader(body))
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// saveScreenshot keeps what the newest screenshot shows, or a region of it
// in its pixels, at the screen's full resolution.
func saveScreenshot(ctx context.Context, region []int, name string, copyIt bool) (string, error) {
	if err := allowComputer(false); err != nil {
		return "", err
	}
	last, err := lastCapture()
	if err != nil {
		return "", err
	}
	out, err := focusedOutput(ctx, wm.Open(), last.Output)
	if err != nil {
		return "", err
	}
	x, y, w, h := last.X, last.Y, last.Width, last.Height
	if len(region) == 4 {
		if region[2] <= region[0] || region[3] <= region[1] {
			return "", errors.New("region needs x1 > x0 and y1 > y0")
		}
		lx, ly := last.logical(region[0], region[1])
		rx, ry := last.logical(region[2], region[3])
		x, y, w, h = last.X+lx, last.Y+ly, max(1, rx-lx), max(1, ry-ly)
	}
	name = strings.Trim(unsafeName.ReplaceAllString(name, "-"), "-.")
	if name == "" {
		name = "screenshot"
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Pictures", "Screenshots", "Ryoni")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name[:min(len(name), 60)]+"-"+time.Now().Format("20060102-150405")+".png")
	scale := strconv.FormatFloat(math.Max(1, out.Scale), 'f', 4, 64)
	region4 := fmt.Sprintf("%d,%d %dx%d", x, y, w, h)
	if res, err := cleanShot(ctx, "-g", region4, "-s", scale, path); err != nil {
		return "", fmt.Errorf("saving the screenshot failed: %s", strings.TrimSpace(string(res)+" "+err.Error()))
	}
	if !copyIt {
		return "saved " + path, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	return "saved and copied " + path, wlCopy("image/png", file)
}

// cleanShot runs grim with the agent's pointer and pill tucked away, so a
// picture the agent keeps or posts shows the screen, not the agent.
func cleanShot(ctx context.Context, args ...string) ([]byte, error) {
	presence := func(fn string) {
		_ = exec.CommandContext(ctx, "ryoku-shell", "ipc", "call", "agentpresence", fn).Run()
	}
	presence("tuck")
	defer presence("untuck")
	time.Sleep(tuckFrame) // the compositor drops the layers on its next frame
	return exec.CommandContext(ctx, "grim", args...).CombinedOutput()
}

var tuckFrame = 150 * time.Millisecond
