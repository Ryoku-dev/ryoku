package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// writeCard shares only the rendered pixels. The original picture and private
// profile settings must never travel with a card.
func writeCard(rendered, dst string) error {
	raw, err := readPictureFile(rendered)
	if err != nil {
		return err
	}
	img, err := decodePicture(raw)
	if err != nil {
		return fmt.Errorf("card picture: %w", err)
	}
	return writeCardPixels(img, dst)
}

func writeCardPixels(img image.Image, dst string) error {
	// A render file is still an input boundary: carrying its original bytes
	// would also share text chunks, EXIF, profiles and any trailing payload.
	var clean bytes.Buffer
	if err := png.Encode(&clean, img); err != nil {
		return fmt.Errorf("card PNG: %w", err)
	}
	card := clean.Bytes()
	if len(card) > maxPictureBytes {
		return fmt.Errorf("card PNG is too large")
	}
	if dst == "--copy-file" {
		// A chat client may wait until Send to read an earlier attachment.
		return copyCardFile("Ryoku-"+rand.Text()+".ryokucard", card)
	}
	if dst != "--copy" {
		return atomicWrite(dst, card, 0o644)
	}
	cmd := exec.Command("wl-copy", "--type", "image/png")
	cmd.Stdin = bytes.NewReader(card)
	if out, err := readLimitedCommand(cmd, 64<<10); err != nil {
		return fmt.Errorf("wl-copy: %v: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

const (
	movingCardFrames = 48
	// Discord's free upload limit is 10 MB; a moving card has to fit under it with room to spare
	movingCardBytes = 9 << 20
)

var (
	movingFrameName = regexp.MustCompile(`^frame-[0-9]{3}\.png$`)
	movingCardName  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// writeMovingCard turns the frames Settings rendered of a moving card into one GIF, which chat
// apps play. Every frame carries the card's code, and the GIF is read back as a friend's binder
// would before it is handed out, so a card that would not open is never shared.
func writeMovingCard(dir string, delay int, name, dst string) error {
	return writeMovingImage(dir, delay, name, dst, "")
}

func writeMovingImage(dir string, delay int, name, dst, signed string) error {
	if delay < 20 || delay > 1000 {
		return fmt.Errorf("frame delay must be 20 to 1000 ms")
	}
	if !movingCardName.MatchString(name) {
		return fmt.Errorf("invalid card file name")
	}
	frames, w, h, err := readMovingFrames(dir)
	if err != nil {
		return err
	}
	var gif, print []byte
	plain := signed != "" && cardPlain()
	if signed != "" && !plain {
		print, err = stampMovingFrames(signed, frames, w, h)
		if err != nil {
			return err
		}
	}
	// Try every native palette first. A signed print carries the full artwork
	// separately, so only its chat preview may shrink to fit the upload limit, as may a picture
	// with no code to keep readable.
	for _, attempt := range [...]struct{ width, colours int }{
		{w, 256}, {w, 128}, {w, 64}, {525, 128}, {420, 64},
	} {
		if attempt.width == w {
			gif, err = encodeMovingCard(frames, w, h, delay, attempt.colours)
		} else if print != nil || plain {
			gif, err = encodeMovingPreview(frames, w, h, delay, attempt.colours, attempt.width)
		} else {
			break
		}
		if err == nil && print != nil {
			gif, err = embedGIFPrint(gif, print)
		}
		if errors.Is(err, errPictureTooLarge) {
			continue
		}
		if err != nil {
			return err
		}
		if len(gif) <= movingCardBytes {
			break
		}
	}
	if errors.Is(err, errPictureTooLarge) || len(gif) > movingCardBytes {
		return fmt.Errorf("the moving card is too large to send in a chat; share the still card instead")
	}
	if !plain {
		if err = checkMovingCard(gif); err != nil {
			return err
		}
	}
	if dst != "--copy" {
		return atomicWrite(dst, gif, 0o644)
	}
	if signed != "" {
		// The chat may still be waiting to read the previous attachment.
		name = "Ryoku-" + rand.Text()
	}
	// a chat app plays a GIF only when it receives the file: an image on the clipboard pastes
	// as one still frame, so the clipboard names the file instead
	return copyCardFile(name+".gif", gif)
}

// cardShareName names a copied file after the card in it, so a chat shows "Ryoku-Moonfang.gif". The
// prefix is what cardShareFile clears out a day later.
func cardShareName(name, ext string) string {
	name = strings.Trim(cardShareWord.ReplaceAllString(name, "-"), "-")
	if name == "" {
		name = rand.Text()
	}
	return "Ryoku-" + clip(name, 60) + ext
}

var cardShareWord = regexp.MustCompile(`[^\p{L}\p{M}\p{N}]+`)

func copyCardFile(filename string, data []byte) error {
	path, err := cardShareFile(filename)
	if err != nil {
		return err
	}
	if err = atomicWrite(path, data, 0o600); err != nil {
		return err
	}
	cmd := exec.Command("wl-copy", "--type", "text/uri-list")
	cmd.Stdin = bytes.NewReader([]byte((&url.URL{Scheme: "file", Path: path}).String() + "\r\n"))
	if out, err := readLimitedCommand(cmd, 64<<10); err != nil {
		return fmt.Errorf("wl-copy: %v: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// readMovingFrames reads Settings' own renders, frame-000.png on. They are decoded here by
// Go's memory-safe PNG reader, bounded first by their headers; only their pixels go on.
func readMovingFrames(dir string) ([][]byte, int, int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0, 0, err
	}
	if len(entries) < 2 || len(entries) > movingCardFrames {
		return nil, 0, 0, fmt.Errorf("a moving card needs 2 to %d frames", movingCardFrames)
	}
	frames := make([][]byte, 0, len(entries))
	w, h := 0, 0
	for i, entry := range entries {
		if !entry.Type().IsRegular() || !movingFrameName.MatchString(entry.Name()) || entry.Name() != fmt.Sprintf("frame-%03d.png", i) {
			return nil, 0, 0, fmt.Errorf("unexpected file in the card frames: %s", entry.Name())
		}
		raw, err := readPictureFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, 0, 0, err
		}
		config, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			return nil, 0, 0, fmt.Errorf("card frame %d: %w", i, err)
		}
		if i == 0 {
			w, h = config.Width, config.Height
			if w < 560 || w > 1260 || h < 1 || h > 1760 {
				return nil, 0, 0, fmt.Errorf("card frames must be 560 to 1260 pixels wide")
			}
		} else if config.Width != w || config.Height != h {
			return nil, 0, 0, fmt.Errorf("card frames differ in size")
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, 0, 0, fmt.Errorf("card frame %d: %w", i, err)
		}
		rgba := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
		frames = append(frames, rgba.Pix)
	}
	return frames, w, h, nil
}

// encodeMovingCard has ffmpeg build the GIF from raw pixels on its stdin, so it parses no file:
// one palette for the whole loop, and each frame stores only what changed. The palette is
// counted on every other frame at half size: the full count took most of the share's time
// and gave the same colours.
func encodeMovingCard(frames [][]byte, w, h, delay, colours int) ([]byte, error) {
	return encodeMovingPreview(frames, w, h, delay, colours, w)
}

func encodeMovingPreview(frames [][]byte, w, h, delay, colours, width int) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	filter := "[0:v]"
	if width < w {
		filter += fmt.Sprintf("scale=%d:-1:flags=lanczos,", width)
	}
	filter += "split[a][b];[a]scale=iw/2:-1:flags=neighbor,select='not(mod(n\\,2))',palettegen=max_colors=" + strconv.Itoa(colours) + ":stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=5:diff_mode=rectangle"
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error",
		"-f", "rawvideo", "-pix_fmt", "rgba", "-s", fmt.Sprintf("%dx%d", w, h), "-framerate", fmt.Sprintf("1000/%d", delay), "-i", "pipe:0",
		"-filter_complex", filter, "-loop", "0", "-map_metadata", "-1", "-f", "gif", "pipe:1")
	cmd.Stdin = bytes.NewReader(bytes.Join(frames, nil))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	gif, err := readLimitedCommand(cmd, movingCardBytes)
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("sharing a moving card needs ffmpeg; update Ryoku")
	}
	if err != nil {
		return nil, fmt.Errorf("ffmpeg: %w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	return gif, nil
}

// checkMovingCard opens the GIF the way Paste a card does and expects this machine's card
func checkMovingCard(gif []byte) error {
	img, err := decodeCardPicture(gif)
	if err != nil {
		return fmt.Errorf("the moving card could not be read back: %w", err)
	}
	gift, err := openCardImage(gif, img)
	if err != nil {
		return fmt.Errorf("the moving card's code could not be read back; share the still card instead")
	}
	own, err := ownCardID()
	if err != nil {
		return err
	}
	if gift.design.cardID != own {
		return errors.New("the moving card read back as another card")
	}
	return nil
}

// Keep the last GIF and allow a day for queued playable attachments to be sent.
func cardShareFile(filename string) (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "ryoku", "card-share")
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("unsafe card share folder")
	}
	ext := filepath.Ext(filename)
	files, _ := os.ReadDir(dir)
	for _, old := range files {
		if old.Name() == filename || filepath.Ext(old.Name()) != ext || !old.Type().IsRegular() {
			continue
		}
		if ext != ".gif" || strings.HasPrefix(old.Name(), "Ryoku-") {
			st, err := old.Info()
			if err != nil || !strings.HasPrefix(old.Name(), "Ryoku-") || time.Since(st.ModTime()) < 24*time.Hour {
				continue
			}
		}
		_ = os.Remove(filepath.Join(dir, old.Name()))
	}
	return filepath.Join(dir, filename), nil
}
