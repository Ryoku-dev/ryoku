package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	maxVideoBytes = 8 << 20
	maxVideoInput = 256 << 20
	videoMode     = "studio-video"
)

type videoInfo struct {
	DurationMS int  `json:"durationMs"`
	Width      int  `json:"width"`
	Height     int  `json:"height"`
	Audio      bool `json:"audio"`
}

var (
	errVideoFormat  = errors.New("choose a supported MP4, MOV or WebM with one video track and at most one audio track")
	errVideoLength  = errors.New("choose a video up to 60 seconds long, including its sound")
	errVideoProcess = errors.New("could not process video within the card sandbox limits")
)

func prepareVideo(path string) ([]byte, videoInfo, error) {
	if !filepath.IsAbs(path) {
		return nil, videoInfo{}, errVideoFormat
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, videoInfo{}, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() < 12 || stat.Size() > maxVideoInput {
		return nil, videoInfo{}, errors.New("choose a local video file up to 256 MiB")
	}
	return videoConvert("encode", io.LimitReader(f, maxVideoInput+1))
}

func videoPoster(clip []byte, atMS int) ([]byte, error) {
	if err := videoShape(clip); err != nil {
		return nil, err
	}
	frame, _, err := videoConvert("poster:"+strconv.Itoa(atMS), bytes.NewReader(clip))
	return frame, err
}

func checkVideo(clip []byte) (videoInfo, error) {
	if err := videoShape(clip); err != nil {
		return videoInfo{}, err
	}
	_, info, err := videoConvert("check", bytes.NewReader(clip))
	return info, err
}

// Always give Qt a fresh local encode, even when the input has a valid signature.
func videoPlayback(clip []byte) ([]byte, error) {
	if err := videoShape(clip); err != nil {
		return nil, err
	}
	mp4, _, err := videoConvert("play", bytes.NewReader(clip))
	return mp4, err
}

// Cheap rejection only. Require the exact top-level layout of our fast-start
// MP4 writer. Stream validation and all decoding happen inside the sandbox.
func videoShape(clip []byte) error {
	return videoEnvelope(clip, maxVideoBytes)
}

func videoEnvelope(clip []byte, limit int) error {
	if len(clip) > limit || len(clip) < 12 || string(clip[8:12]) != "isom" {
		return errVideoFormat
	}
	for _, name := range []string{"ftyp", "moov", "free", "mdat"} {
		if len(clip) < 8 || string(clip[4:8]) != name {
			return errVideoFormat
		}
		n := int(binary.BigEndian.Uint32(clip))
		if n < 8 || n > len(clip) || (name != "free" && n == 8) {
			return errVideoFormat
		}
		clip = clip[n:]
	}
	if len(clip) != 0 {
		return errVideoFormat
	}
	return nil
}

func videoConvert(op string, input io.Reader) ([]byte, videoInfo, error) {
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return nil, videoInfo{}, errors.New("video cards require bubblewrap")
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, videoInfo{}, err
	}
	args, err := mediaSandboxArgs(executable, []string{"ffprobe", "ffmpeg"})
	if err != nil {
		return nil, videoInfo{}, err
	}
	// Seekable, private input. No original path, credentials or network access.
	args = append([]string{"--ro-bind-data", "0", "/input"}, args...)
	deadline, limit := mediaAssetDeadline, 0
	switch op {
	case "encode":
		deadline, limit = 110*time.Second, maxVideoBytes
	case "play":
		deadline, limit = 110*time.Second, mediaOutputLimit
	case "check":
	default:
		limit = maxPictureBytes
	}
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	cmd := mediaCommand(ctx, bwrap, append(args, videoMode, op))
	cmd.Stdin = input
	out, err := readLimitedCommand(cmd, int64(limit)+1024)
	if err != nil {
		return nil, videoInfo{}, errVideoProcess
	}
	header, data, ok := bytes.Cut(out, []byte("\n"))
	var reply struct {
		videoInfo
		Error string `json:"error"`
	}
	if !ok || len(header) > 1024 || json.Unmarshal(header, &reply) != nil {
		return nil, videoInfo{}, errVideoProcess
	}
	for _, known := range []error{errVideoFormat, errVideoLength} {
		if reply.Error == known.Error() {
			return nil, videoInfo{}, known
		}
	}
	if reply.Error != "" || len(data) > limit || reply.DurationMS < 1 || reply.DurationMS > 60000 ||
		reply.Width < 2 || reply.Width > 1280 || reply.Height < 2 || reply.Height > 1280 {
		return nil, videoInfo{}, errVideoProcess
	}
	switch op {
	case "encode", "play":
		if videoEnvelope(data, limit) != nil {
			return nil, videoInfo{}, errVideoProcess
		}
	case "check":
	default:
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != reply.Width || cfg.Height != reply.Height {
			return nil, videoInfo{}, errVideoProcess
		}
	}
	return data, reply.videoInfo, nil
}

type videoProbe struct {
	videoInfo
	fps    float64
	frames int
	input  []string
}

// Follow only the fixed MP4 container path to the data references, skipping
// media bytes. Each track must point to this file alone. This also rejects
// external references that the demuxer would silently ignore.
func localVideoTracks(f *os.File) bool {
	st, err := f.Stat()
	if err != nil {
		return false
	}
	boxes := 0
	var walk func(int64, int64, []string) bool
	walk = func(start, end int64, path []string) bool {
		found := false
		for start < end {
			boxes++
			var header [8]byte
			if boxes > 4096 || end-start < 8 {
				return false
			}
			if _, err := f.ReadAt(header[:], start); err != nil {
				return false
			}
			size := int64(binary.BigEndian.Uint32(header[:4]))
			payload := start + 8
			switch size {
			case 0: // final atom extends to end of file
				size = end - start
			case 1: // some phone cameras use a 64-bit mdat even for short clips
				var wide [8]byte
				if _, err := f.ReadAt(wide[:], payload); err != nil {
					return false
				}
				size = int64(binary.BigEndian.Uint64(wide[:]))
				payload += 8
			}
			if size < payload-start || size > end-start {
				return false
			}
			if string(header[4:]) == path[0] {
				found = true
				if len(path) > 1 {
					if !walk(payload, start+size, path[1:]) {
						return false
					}
				} else {
					// dref version 0, one 12-byte url/alias with self-contained flag.
					var data [20]byte
					_, err := f.ReadAt(data[:], payload)
					kind := string(data[12:16])
					if err != nil || start+size-payload != 20 || binary.BigEndian.Uint64(data[:8]) != 1 ||
						binary.BigEndian.Uint32(data[8:12]) != 12 || (kind != "url " && kind != "alis") ||
						binary.BigEndian.Uint32(data[16:]) != 1 {
						return false
					}
				}
			}
			start += size
		}
		return found
	}
	return walk(0, st.Size(), []string{"moov", "trak", "mdia", "minf", "dinf", "dref"})
}

// Do not let ffmpeg choose a playlist, follow external tracks, or open URLs.
func videoInput(path string, source bool) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errVideoFormat
	}
	defer f.Close()
	var head [12]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return nil, errVideoFormat
	}
	args := []string{"-max_alloc", "134217728", "-protocol_whitelist", "file"}
	if source && binary.BigEndian.Uint32(head[:]) == 0x1a45dfa3 {
		return append(args, "-f", "matroska"), nil
	}
	switch string(head[4:8]) {
	case "ftyp", "moov", "mdat", "free", "wide":
		if !localVideoTracks(f) {
			return nil, errVideoFormat
		}
		if !source {
			args = append(args, "-codec_whitelist", "h264,aac")
		}
		return append(args, "-f", "mov", "-enable_drefs", "0", "-use_absolute_path", "0"), nil
	default:
		return nil, errVideoFormat
	}
}

func probeMovie(path string, source bool) (videoProbe, error) {
	input, err := videoInput(path, source)
	if err != nil {
		return videoProbe{}, err
	}
	const entries = "format=duration:stream=codec_name,codec_type,width,height,avg_frame_rate,r_frame_rate,duration,nb_frames,pix_fmt,channels,sample_rate:stream_disposition=attached_pic"
	args := append([]string{"-v", "error", "-threads", "2", "-show_entries", entries, "-of", "json"}, input...)
	raw, err := mediaTool(context.Background(), "ffprobe", append(args, path)...)
	var result struct {
		Format  struct{ Duration string }
		Streams []struct {
			Codec                   string `json:"codec_name"`
			Kind                    string `json:"codec_type"`
			Pixels                  string `json:"pix_fmt"`
			Rate                    string `json:"avg_frame_rate"`
			RateNominal             string `json:"r_frame_rate"`
			Count                   string `json:"nb_frames"`
			Sample                  string `json:"sample_rate"`
			Width, Height, Channels int
			Duration                string
			Disposition             struct {
				Attached int `json:"attached_pic"`
			}
		}
	}
	if err != nil || json.Unmarshal(raw, &result) != nil || len(result.Streams) > 2 {
		return videoProbe{}, errVideoFormat
	}
	duration, _ := strconv.ParseFloat(result.Format.Duration, 64)
	if !(duration >= 0.001 && duration <= 60) {
		return videoProbe{}, errVideoLength
	}
	info := videoProbe{input: input}
	info.DurationMS = int(math.Round(duration * 1000))
	for _, track := range result.Streams {
		// WebM may only have a container duration. Check each declared
		// stream duration too, and re-check the complete transcode.
		if !source || track.Duration != "" {
			s, _ := strconv.ParseFloat(track.Duration, 64)
			if !(s > 0 && s <= 60) {
				return videoProbe{}, errVideoLength
			}
		}
		switch track.Kind {
		case "video":
			w, h := track.Width, track.Height
			if info.Width != 0 || track.Disposition.Attached != 0 || w < 2 || h < 2 || w > 4096 || h > 4096 || w*h > 4096*2160 {
				return videoProbe{}, errVideoFormat
			}
			switch track.Codec {
			case "h264", "hevc", "mpeg4", "vp8", "vp9", "av1", "prores":
			default:
				return videoProbe{}, errVideoFormat
			}
			if source && (track.Rate == "0/0" || track.Rate == "") {
				track.Rate = track.RateNominal
			}
			num, den, _ := strings.Cut(track.Rate, "/")
			n, _ := strconv.Atoi(num)
			d, _ := strconv.Atoi(den)
			info.fps = float64(n) / float64(d)
			info.frames, _ = strconv.Atoi(track.Count)
			if n <= 0 || d <= 0 || info.fps > 240 || info.frames > 14400 {
				return videoProbe{}, errVideoFormat
			}
			if !source && (track.Codec != "h264" || track.Pixels != "yuv420p" || w > 1280 || h > 1280 ||
				w%2 != 0 || h%2 != 0 || info.fps > 60 || info.frames < 1 || info.frames > 3600) {
				return videoProbe{}, errVideoFormat
			}
			info.Width, info.Height = w, h
		case "audio":
			rate, _ := strconv.Atoi(track.Sample)
			if info.Audio || track.Channels < 1 || track.Channels > 8 || rate <= 0 || rate > 192000 {
				return videoProbe{}, errVideoFormat
			}
			switch track.Codec {
			case "aac", "opus", "vorbis", "mp3", "alac", "pcm_s16le", "pcm_s24le", "pcm_s16be", "pcm_s24be":
			default:
				return videoProbe{}, errVideoFormat
			}
			if !source && (track.Codec != "aac" || track.Channels != 2 || rate != 48000) {
				return videoProbe{}, errVideoFormat
			}
			info.Audio = true
		default:
			return videoProbe{}, errVideoFormat
		}
	}
	if info.Width == 0 {
		return videoProbe{}, errVideoFormat
	}
	return info, nil
}

func runVideoWorker(op string) error {
	stat, err := os.Stat("/input")
	if err != nil || stat.Size() > maxVideoInput || (op != "encode" && stat.Size() > maxVideoBytes) {
		return errVideoFormat
	}
	info, err := probeMovie("/input", op == "encode")
	if err != nil {
		return err
	}
	if op == "check" {
		return json.NewEncoder(os.Stdout).Encode(info.videoInfo)
	}
	args := []string{"-v", "error", "-nostdin", "-xerror", "-err_detect", "explode", "-threads", "2", "-filter_threads", "1"}
	path, limit := "/tmp/video.mp4", mediaOutputLimit
	if strings.HasPrefix(op, "poster:") {
		at, err := strconv.Atoi(strings.TrimPrefix(op, "poster:"))
		if err != nil || at < 0 || at >= info.DurationMS {
			return errVideoLength
		}
		// Aim just before the requested frame to avoid rounding past the last one.
		frame := min(float64(info.frames-1), math.Floor(float64(at)*info.fps/1000))
		args = append(args, "-ss", fmt.Sprintf("%.6f", max(0, frame-0.01)/info.fps))
		path, limit = "/tmp/cover.png", maxPictureBytes
	} else if op == "encode" {
		limit = maxVideoBytes
	} else if op != "play" {
		return errVideoFormat
	}
	args = append(args, info.input...)
	args = append(args, "-i", "/input", "-map", "0:v:0", "-map_metadata", "-1", "-map_metadata:s", "-1", "-map_chapters", "-1", "-sn", "-dn")
	if op == "encode" || op == "play" {
		args = append(args, videoTranscode(info, op == "play")...)
	} else {
		args = append(args, "-an", "-frames:v", "1", "-threads:v", "1", "-c:v", "png", "-f", "image2", "-update", "1")
	}
	if err := workerTool("ffmpeg", append(args, path)...); err != nil {
		return errVideoProcess
	}
	payload, err := readBoundedFile(path, int64(limit))
	if err != nil {
		return errVideoProcess
	}
	if op == "encode" || op == "play" {
		fresh, err := probeMovie(path, false)
		if err != nil {
			return err
		}
		if fresh.Audio != info.Audio || math.Abs(float64(fresh.DurationMS-info.DurationMS)) > 1000 {
			return errVideoProcess
		}
		info = fresh
	}
	if err := json.NewEncoder(os.Stdout).Encode(info.videoInfo); err != nil {
		return err
	}
	_, err = os.Stdout.Write(payload)
	return err
}

func videoTranscode(info videoProbe, playback bool) []string {
	// Leave room for the AAC stream, MP4 index, and short encoder bursts.
	// Longer cards trade resolution and frame rate for detail within 8 MiB.
	limit, edge, fps, preset, quality, sound := maxVideoBytes, 1280, 60, "veryfast", "18", 128
	if playback {
		limit, preset, quality, sound = mediaOutputLimit, "ultrafast", "13", 160
	} else if info.DurationMS > 15000 {
		fps = 30
		if info.DurationMS > 25000 {
			edge = 960
		}
	}
	kbps := min(12000, (limit-limit/20)*8/(info.DurationMS+500))
	if info.Audio {
		kbps -= sound
	}
	filter := fmt.Sprintf("fps=fps='min(source_fps,%d)',scale=w='max(2,trunc(min(iw*sar,%d*min(dar,1))/2)*2)':h='max(2,trunc(min(ih,%d*min(1/dar,1))/2)*2)',setsar=1,format=yuv420p,sidedata=mode=delete", fps, edge, edge)
	return []string{
		"-map", "0:a:0?", "-vf", filter, "-c:v", "libx264", "-threads:v", "2", "-preset", preset, "-crf", quality,
		"-maxrate", strconv.Itoa(kbps) + "k", "-bufsize", strconv.Itoa(kbps/2) + "k",
		"-c:a", "aac", "-ac", "2", "-ar", "48000", "-b:a", strconv.Itoa(sound) + "k",
		"-fflags", "+bitexact", "-movflags", "+faststart", "-f", "mp4",
	}
}
