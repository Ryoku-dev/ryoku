package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
)

// Only the normalized clip and one public frame belong to a design. Originals,
// paths, previews and the underlying editable design never go into a video card.
type studioVideo struct {
	videoInfo
	Bytes    int    `json:"bytes"`
	PosterMS int    `json:"posterMs"`
	Revision string `json:"revision"`
	Source   string `json:"source,omitempty"`
	Poster   string `json:"poster,omitempty"`
}

const studioVideoDomain = "ryoku-local-studio-video-v1"

var errVideoChanged = errors.New("video changed, reopen the video picker")

func videoPreviewDir(id string) string {
	return filepath.Join(cacheHome(), "ryoku", "studio-video", id)
}

func videoLocalPayload(meta, clip, poster []byte) []byte {
	sum, frame := sha256.Sum256(clip), sha256.Sum256(poster)
	data := append(sum[:], frame[:]...)
	return append(data, meta...)
}

// The local signature prevents a replaced file or an editable archive from
// turning a saved preview into an unchecked player input. The sender's local
// proof and the device signature shared with a recipient are separate.
func readStudioVideo(dir string) (*studioVideo, []byte, error) {
	st, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil || !st.IsDir() {
		return nil, nil, errVideoChanged
	}
	raw, err := readBoundedFile(filepath.Join(dir, "clip"), 4096)
	if err != nil || len(raw) <= ed25519.SignatureSize {
		return nil, nil, errVideoChanged
	}
	m := new(studioVideo)
	meta := raw[ed25519.SignatureSize:]
	if json.Unmarshal(meta, m) != nil || len(m.Revision) != 24 || m.Source != "" || m.Poster != "" {
		return nil, nil, errVideoChanged
	}
	m.Source = filepath.Join(dir, "video.mp4")
	m.Poster = filepath.Join(dir, "poster.png")
	clip, err := readBoundedFile(m.Source, maxVideoBytes)
	if err != nil || len(clip) != m.Bytes || videoShape(clip) != nil {
		return nil, nil, errVideoChanged
	}
	frame, err := readPictureFile(m.Poster)
	if err != nil {
		return nil, nil, errVideoChanged
	}
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		return nil, nil, errVideoChanged
	}
	defer clear(seed)
	if !verifyDomain(badgeDevicePublic(seed), studioVideoDomain, videoLocalPayload(meta, clip, frame), raw[:ed25519.SignatureSize]) {
		return nil, nil, errVideoChanged
	}
	return m, clip, nil
}

func storeStudioVideo(dir string, info videoInfo, clip []byte, at int) (*studioVideo, error) {
	if at < 0 || at >= info.DurationMS {
		return nil, errors.New("choose a thumbnail inside the video")
	}
	frame, err := videoPoster(clip, at)
	if err != nil {
		return nil, err
	}
	if len(frame) > maxPictureBytes {
		return nil, errPictureTooLarge
	}
	var nonce [12]byte
	rand.Read(nonce[:])
	m := &studioVideo{videoInfo: info, Bytes: len(clip), PosterMS: at, Revision: hex.EncodeToString(nonce[:])}
	meta, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	seed, err := badgeDeviceSeed()
	if err != nil {
		return nil, err
	}
	defer clear(seed)
	sig := signDomain(seed, studioVideoDomain, videoLocalPayload(meta, clip, frame))
	parent := filepath.Dir(dir)
	tmp, err := os.MkdirTemp(parent, ".video-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	for file, data := range map[string][]byte{"video.mp4": clip, "poster.png": frame, "clip": append(sig, meta...)} {
		if err = os.WriteFile(filepath.Join(tmp, file), data, 0600); err != nil {
			return nil, err
		}
	}
	// Exchange the entire set so an interrupted save can't leave an old
	// poster attached to a different video.
	if st, e := os.Lstat(dir); os.IsNotExist(e) {
		err = os.Rename(tmp, dir)
	} else if e != nil || !st.IsDir() {
		return nil, errVideoChanged
	} else {
		err = unix.Renameat2(unix.AT_FDCWD, tmp, unix.AT_FDCWD, dir, unix.RENAME_EXCHANGE)
	}
	if err != nil {
		return nil, err
	}
	m.Source = filepath.Join(dir, "video.mp4")
	m.Poster = filepath.Join(dir, "poster.png")
	return m, nil
}

func duplicateStudioVideo(src, dst string) error {
	dir := filepath.Join(src, "video")
	m, _, err := readStudioVideo(dir)
	if err != nil || m == nil {
		return err
	}
	copyDir := filepath.Join(dst, "video")
	if err = os.Mkdir(copyDir, 0700); err != nil {
		return err
	}
	for name, limit := range map[string]int64{"clip": 4096, "video.mp4": maxVideoBytes, "poster.png": maxPictureBytes} {
		if err = studioCopy(filepath.Join(dir, name), filepath.Join(copyDir, name), limit); err != nil {
			return err
		}
	}
	_, _, err = readStudioVideo(copyDir)
	return err
}

// The editor and the worn card already watch this file. Notify them only
// after an atomic swap without serializing the clip into editable JSON.
func notifyVideoChange(dir string) {
	now := time.Now()
	_ = os.Chtimes(filepath.Join(dir, "project.json"), now, now)
}

func runStudioVideo(args []string) (any, error) {
	usage := errors.New("video inspect ID PATH | set ID AT_MS REVISION | get ID | remove ID REVISION | cancel ID REVISION")
	if len(args) < 2 {
		return nil, usage
	}
	id := args[1]
	dir, err := studioDir(id)
	if err != nil {
		return nil, err
	}
	preview := videoPreviewDir(id)
	saved := filepath.Join(dir, "video")
	empty := struct{}{}
	if args[0] == "get" && len(args) == 2 {
		m, _, err := readStudioVideo(saved)
		if m == nil {
			return empty, err
		}
		return m, err
	}
	var clip []byte
	var info videoInfo
	if args[0] == "inspect" && len(args) == 3 {
		clip, info, err = prepareVideo(args[2])
		if err != nil {
			return nil, fmt.Errorf("cannot prepare video: %w", err)
		}
		if err = os.MkdirAll(filepath.Dir(preview), 0700); err != nil {
			return nil, err
		}
	}
	lock, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err = unix.Flock(int(lock.Fd()), unix.LOCK_EX); err != nil {
		return nil, err
	}
	switch args[0] {
	case "inspect":
		if len(args) != 3 {
			return nil, usage
		}
		return storeStudioVideo(preview, info, clip, 0)
	case "set":
		if len(args) != 4 {
			return nil, usage
		}
		at, err := strconv.Atoi(args[2])
		if err != nil {
			return nil, usage
		}
		m, raw, err := readStudioVideo(preview)
		pending := err == nil && m != nil && m.Revision == args[3]
		if !pending {
			m, raw, err = readStudioVideo(saved)
			if err != nil || m == nil || m.Revision != args[3] {
				return nil, errVideoChanged
			}
		}
		result, err := storeStudioVideo(saved, m.videoInfo, raw, at)
		if err != nil {
			return nil, err
		}
		if pending {
			_ = studioDiscard(preview)
		}
		notifyVideoChange(dir)
		return result, nil
	case "cancel", "remove":
		if len(args) != 3 {
			return nil, usage
		}
		target := saved
		if args[0] == "cancel" {
			target = preview
		}
		m, _, err := readStudioVideo(target)
		if err != nil {
			return nil, err
		}
		if m == nil {
			return empty, nil
		}
		if m.Revision != args[2] {
			return nil, errVideoChanged
		}
		if err = studioDiscard(target); err == nil && target == saved {
			notifyVideoChange(dir)
		}
		return empty, err
	default:
		return nil, usage
	}
}
