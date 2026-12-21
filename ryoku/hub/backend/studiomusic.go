package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

const maxSongMS = 10 * 60 * 1000

type musicInfo struct {
	DurationMS int       `json:"durationMs"`
	Peaks      []float64 `json:"peaks"`
	Source     string    `json:"source"`
	Revision   string    `json:"revision"`
}

func musicRevision(st os.FileInfo) string {
	return strconv.FormatInt(st.ModTime().UnixNano(), 16)
}

func musicPeaks(pcm io.Reader, size int) ([]float64, error) {
	const bins = 1200
	peaks := make([]float64, bins)
	buf := make([]byte, size/bins+4)
	loudest := 1
	for i := range peaks {
		n := (size/4*(i+1)/bins - size/4*i/bins) * 4
		if _, err := io.ReadFull(pcm, buf[:n]); err != nil {
			return nil, err
		}
		peak := 0
		for j := 0; j < n; j += 2 {
			sample := int(int16(binary.LittleEndian.Uint16(buf[j:])))
			peak = max(peak, sample, -sample)
		}
		peaks[i] = float64(peak)
		loudest = max(loudest, peak)
	}
	for i := range peaks {
		peaks[i] /= float64(loudest)
	}
	return peaks, nil
}

func inspectSong(path, preview string) (musicInfo, error) {
	var info musicInfo
	if !filepath.IsAbs(path) {
		return info, errors.New("choose a local audio file")
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return info, err
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > maxSongBytes {
		return info, errors.New("choose a regular audio file up to 128 MiB")
	}
	dir := filepath.Dir(preview)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return info, err
	}
	f, err := os.CreateTemp(dir, ".preview-*")
	if err != nil {
		return info, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Seek(musicHeaderSize, io.SeekStart); err != nil {
		return info, err
	}
	if err = musicConvert(musicInspect, file, f, maxSongMS*musicBytesPerMS); err != nil {
		return info, err
	}
	st, err = f.Stat()
	if err != nil {
		return info, err
	}
	size := int(st.Size()) - musicHeaderSize
	if size < 5000*musicBytesPerMS || size%4 != 0 {
		return info, errors.New("choose a song at least 5 seconds long")
	}
	if _, err = f.WriteAt(musicHeader(size), 0); err != nil {
		return info, err
	}
	peaks, err := musicPeaks(io.NewSectionReader(f, musicHeaderSize, int64(size)), size)
	if err != nil {
		return info, err
	}
	st, err = f.Stat()
	if err != nil {
		return info, err
	}
	if err = os.Rename(f.Name(), preview); err != nil {
		return info, err
	}
	return musicInfo{size / musicBytesPerMS, peaks, preview, musicRevision(st)}, nil
}

func saveSong(preview, clip string, args []string) (musicInfo, error) {
	var info musicInfo
	start, e1 := strconv.Atoi(args[0])
	ms, e2 := strconv.Atoi(args[1])
	if e1 != nil || e2 != nil || start < 0 || ms < 5000 || ms > 60000 {
		return info, errors.New("select a clip between 5 and 60 seconds")
	}
	f, err := os.OpenFile(preview, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return info, errors.New("choose a song first")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > musicHeaderSize+maxSongMS*musicBytesPerMS || (len(args) == 3 && args[2] != musicRevision(st)) {
		return info, errors.New("song changed, select the clip again")
	}
	total := int(st.Size()) - musicHeaderSize
	var head [musicHeaderSize]byte
	if start > total/musicBytesPerMS-ms {
		return info, errors.New("clip extends past the end of the song")
	}
	if _, err = f.ReadAt(head[:], 0); err != nil || !bytes.Equal(head[:], musicHeader(total)) {
		return info, errMusic
	}
	samples := io.NewSectionReader(f, int64(musicHeaderSize+start*musicBytesPerMS), int64(ms*musicBytesPerMS))
	var encoded bytes.Buffer
	if err = musicConvert(musicEncode, samples, &encoded, maxMusicBytes); err != nil {
		return info, err
	}
	info, err = clipInfo(encoded.Bytes(), clip)
	if err != nil {
		return info, err
	}
	if info.DurationMS != ms {
		return info, errMusic
	}
	if err = atomicWrite(clip, encoded.Bytes(), 0600); err != nil {
		return info, err
	}
	if err = removeIfPresent(preview); err != nil {
		return info, err
	}
	st, err = os.Stat(clip)
	if err != nil {
		return info, err
	}
	info.Revision = musicRevision(st)
	return info, nil
}

func clipInfo(raw []byte, path string) (musicInfo, error) {
	wav, err := musicWave(raw)
	if err != nil {
		return musicInfo{}, err
	}
	pcm := wav[musicHeaderSize:]
	peaks, err := musicPeaks(bytes.NewReader(pcm), len(pcm))
	return musicInfo{DurationMS: len(pcm) / musicBytesPerMS, Peaks: peaks, Source: path}, err
}

func studioMusicBytes(id string) ([]byte, error) {
	dir, err := studioDir(id)
	if err != nil {
		return nil, err
	}
	if _, e := os.Lstat(filepath.Join(dir, "video")); !os.IsNotExist(e) {
		return nil, errVideoChanged
	}
	raw, err := readBoundedFile(filepath.Join(dir, "music.opus"), maxMusicBytes)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = validateMusicClip(raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func runStudioMusic(args []string) (any, error) {
	usage := errors.New("music inspect ID PATH | set ID START_MS DURATION_MS [REVISION] | get ID | remove ID [REVISION] | cancel ID [REVISION]")
	if len(args) < 2 {
		return nil, usage
	}
	id := args[1]
	dir, err := studioDir(id)
	if err != nil {
		return nil, err
	}
	lock, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}

	clip := filepath.Join(dir, "music.opus")
	preview := filepath.Join(cacheHome(), "ryoku", "studio-music", id+".wav")
	empty := struct{}{}
	switch args[0] {
	case "inspect":
		if len(args) != 3 {
			return nil, usage
		}
		return inspectSong(args[2], preview)
	case "set":
		if len(args) != 4 && len(args) != 5 {
			return nil, usage
		}
		return saveSong(preview, clip, args[2:])
	case "get":
		if len(args) != 2 {
			return nil, usage
		}
		st, err := os.Lstat(clip)
		if os.IsNotExist(err) {
			return empty, nil
		}
		if err != nil {
			return nil, err
		}
		raw, err := readBoundedFile(clip, maxMusicBytes)
		if err != nil {
			return nil, err
		}
		info, err := clipInfo(raw, clip)
		info.Revision = musicRevision(st)
		return info, err
	case "remove", "cancel":
		if len(args) > 3 {
			return nil, usage
		}
		path := clip
		if args[0] == "cancel" {
			path = preview
		}
		if len(args) == 3 {
			st, err := os.Lstat(path)
			if os.IsNotExist(err) {
				return empty, nil
			}
			if err != nil {
				return nil, err
			}
			if args[2] != musicRevision(st) {
				return nil, errors.New("song changed, reopen the picker")
			}
		}
		return empty, removeIfPresent(path)
	}
	return nil, usage
}
