package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
)

const (
	maxMusicBytes   = 720 << 10
	maxSongBytes    = 128 << 20
	musicBytesPerMS = 48 * 2 * 2 // 48 kHz, stereo, signed little-endian PCM16
	musicHeaderSize = 44
	musicInspect    = "music-inspect"
	musicEncode     = "music-encode"
	musicDecode     = "music-decode"
)

var errMusic = errors.New("invalid card audio")

// Only called inside the media sandbox, after applying its rlimits. The source
// is a single read-only file (MP4 may require seeking). All other input is a
// pipe. The encoder receives exactly the selected PCM samples, never the song.
func runMusicWorker(mode string) error {
	args := []string{"ffmpeg", "-nostdin", "-v", "error", "-xerror", "-threads", "1", "-filter_threads", "1"}
	switch mode {
	case musicInspect:
		args = append(args, "-protocol_whitelist", "file", "-format_whitelist", "mp3,wav,aac,mov,mp4,m4a,3gp,3g2,mj2,ogg,flac", "-i", "/input")
	case musicDecode:
		args = append(args, "-protocol_whitelist", "pipe", "-err_detect", "explode", "-f", "ogg", "-i", "pipe:0")
	case musicEncode:
		args = append(args, "-protocol_whitelist", "pipe", "-f", "s16le", "-ar", "48000", "-ac", "2", "-i", "pipe:0")
	default:
		return errMusic
	}
	args = append(args, "-map", "0:a:0", "-vn", "-sn", "-dn", "-map_metadata", "-1", "-ac", "2", "-ar", "48000")
	if mode == musicEncode {
		args = append(args, "-fflags", "+bitexact", "-flags:a", "+bitexact", "-metadata:s:a:0", "encoder=", "-c:a", "libopus", "-b:a", "96k", "-vbr", "off", "-frame_duration", "20", "-f", "opus")
	} else {
		args = append(args, "-c:a", "pcm_s16le", "-f", "s16le")
	}
	return syscall.Exec("/tools/ffmpeg", append(args, "pipe:1"), os.Environ())
}

// Stream the full source into a private temporary preview. Only the much
// shorter encoded clip and its decoded playback buffer need to live in memory.
func musicConvert(mode string, input io.Reader, out io.Writer, limit int64) error {
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return errors.New("card music requires bubblewrap")
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	args, err := mediaSandboxArgs(executable, []string{"ffmpeg"})
	if err != nil {
		return err
	}
	if mode == musicInspect {
		// Bubblewrap makes a seekable copy without exposing the source path.
		// Bound the copy even if another application appends to the file.
		args = append([]string{"--ro-bind-data", "0", "/input"}, args...)
		input = io.LimitReader(input, maxSongBytes)
	}
	ctx, cancel := context.WithTimeout(context.Background(), mediaAssetDeadline)
	defer cancel()
	cmd := mediaCommand(ctx, bwrap, append(args, mode))
	cmd.Stdin = input
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(pipe, limit+1))
	if copyErr != nil || n > limit {
		_ = cmd.Cancel()
	}
	waitErr := cmd.Wait()
	if copyErr != nil {
		return copyErr
	}
	if n > limit {
		return errors.New("song exceeds duration limit")
	}
	if waitErr != nil {
		return fmt.Errorf("could not process audio in the card sandbox: %w: %s", waitErr, cmd.Stderr)
	}
	return nil
}

func musicHeader(size int) []byte {
	header := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x02\x00\x80\xbb\x00\x00\x00\xee\x02\x00\x04\x00\x10\x00data\x00\x00\x00\x00")
	binary.LittleEndian.PutUint32(header[4:], uint32(size+36))
	binary.LittleEndian.PutUint32(header[40:], uint32(size))
	return header
}

// Accept only the encoder's one logical stream, fixed header, empty tags,
// 20 ms CBR packets and millisecond-aligned end trim. Full validation also
// requires decoding every page in isolation and matching its exact PCM size.
func musicClipDuration(raw []byte) (int, error) {
	if len(raw) > maxMusicBytes {
		return 0, errMusic
	}
	const head = "OpusHead\x01\x02\x38\x01\x80\xbb\x00\x00\x00\x00\x00"
	const tags = "OpusTags\x06\x00\x00\x00ffmpeg\x00\x00\x00\x00"
	var serial uint32
	frames := 0
	for seq := 0; len(raw) > 0; seq++ {
		if len(raw) < 27 || string(raw[:5]) != "OggS\x00" || binary.LittleEndian.Uint32(raw[18:]) != uint32(seq) {
			return 0, errMusic
		}
		if seq == 0 {
			serial = binary.LittleEndian.Uint32(raw[14:])
		}
		n := int(raw[26])
		if binary.LittleEndian.Uint32(raw[14:]) != serial || n < 1 || n > 50 || len(raw) < 27+n {
			return 0, errMusic
		}
		flags := raw[5]
		granule := binary.LittleEndian.Uint64(raw[6:])
		lengths := raw[27 : 27+n]
		raw = raw[27+n:]
		if seq < 2 {
			packet, flag := head, byte(2)
			if seq == 1 {
				packet, flag = tags, 0
			}
			if flags != flag || granule != 0 || n != 1 || int(lengths[0]) != len(packet) || !bytes.HasPrefix(raw, []byte(packet)) {
				return 0, errMusic
			}
			raw = raw[len(packet):]
			continue
		}
		for _, size := range lengths {
			if size != 240 {
				return 0, errMusic
			}
		}
		if len(raw) < n*240 {
			return 0, errMusic
		}
		raw = raw[n*240:]
		frames += n
		end := uint64(frames * 960)
		if len(raw) != 0 {
			if flags != 0 || granule != end || n != 50 {
				return 0, errMusic
			}
			continue
		}
		if flags != 4 || granule <= end-960 || granule > end {
			return 0, errMusic
		}
		samples := int(granule) - 312 // OpusHead pre-skip
		if samples < 5000*48 || samples > 60000*48 || samples%48 != 0 {
			return 0, errMusic
		}
		return samples / 48, nil
	}
	return 0, errMusic
}

func musicClipShape(raw []byte) error {
	_, err := musicClipDuration(raw)
	return err
}

func validateMusicClip(raw []byte) error {
	_, err := musicWave(raw)
	return err
}

func musicWave(raw []byte) ([]byte, error) {
	ms, err := musicClipDuration(raw)
	if err != nil {
		return nil, err
	}
	size := ms * musicBytesPerMS
	var wav bytes.Buffer
	wav.Grow(musicHeaderSize + size)
	wav.Write(musicHeader(size))
	if err = musicConvert(musicDecode, bytes.NewReader(raw), &wav, int64(size)); err != nil || wav.Len() != musicHeaderSize+size {
		return nil, errMusic
	}
	return wav.Bytes(), nil
}
