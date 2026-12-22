package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const cardfileQRPictureMax = 16 << 20

// cardfileQRDrawHook lets a test see the command line qrencode gets.
var cardfileQRDrawHook = func([]string) {}

// cardfileQRDraw writes the QR text as a PNG. The text comes in on stdin: it holds the card's key,
// so it never goes into argv or a log.
func cardfileQRDraw(outPath, qr string) error {
	qr = strings.TrimSpace(qr)
	if !strings.HasPrefix(qr, "ryocard:2:") {
		return errors.New("that is not card QR text")
	}
	tmp, e := os.CreateTemp(filepath.Dir(outPath), ".qr-*.png")
	if e != nil {
		return e
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "qrencode", "-t", "PNG", "-s", "8", "-m", "4", "-l", "M", "-o", tmp.Name())
	cmd.Stdin = strings.NewReader(qr)
	cardfileQRDrawHook(cmd.Args)
	var msg bytes.Buffer
	cmd.Stderr = &msg
	if e = cmd.Run(); e != nil {
		if errors.Is(e, exec.ErrNotFound) {
			return errors.New("qrencode is not installed")
		}
		return fmt.Errorf("the QR picture could not be drawn: %s", cardfileOneLine(msg.String()))
	}
	return os.Rename(tmp.Name(), outPath)
}

func cardfileOneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 160 {
		s = s[:160]
	}
	return s
}

// cardfileQRRead returns the card QR text found in a picture. Nothing about the text is logged.
func cardfileQRRead(path string) (string, error) {
	st, e := os.Stat(path)
	if e != nil {
		return "", errors.New("the picture cannot be read")
	}
	if !st.Mode().IsRegular() || st.Size() > cardfileQRPictureMax {
		return "", errors.New("choose a picture file under 16 MiB")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "zbarimg", "--quiet", "--raw", "-Sdisable", "-Sqrcode.enable", path)
	out, e := cmd.Output()
	if errors.Is(e, exec.ErrNotFound) {
		return "", errors.New("zbarimg is not installed")
	}
	var found []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "ryocard:") {
			found = append(found, l)
		}
	}
	if len(found) != 1 || len(found[0]) > 1024 {
		return "", errors.New("no Ryoku card QR was found in that picture")
	}
	return found[0], nil
}
