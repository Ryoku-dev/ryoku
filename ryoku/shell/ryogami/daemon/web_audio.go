package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"os/exec"
	"syscall"
	"time"
)

const (
	webAudioRate   = 48000
	webAudioBands  = 64
	webAudioWindow = 1024
)

// startWebAudioLocked launches one PulseAudio monitor capture while any web
// wallpaper host is running; caller holds m.mu. Spectrum frames are fanned out
// to every helper as `A<json>` lines, matching Wallpaper Engine's
// wallpaperRegisterAudioListener(128-float array) contract.
func (m *webManager) ensureAudioLocked() {
	if m.paused || m.audioCancel != nil || m.helper == nil || len(m.slots) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.audioCancel = cancel
	go m.audioLoop(ctx)
}

func (m *webManager) stopAudioLocked() {
	if m.audioCancel != nil {
		m.audioCancel()
		m.audioCancel = nil
	}
}

func (m *webManager) audioLoop(ctx context.Context) {
	analyzer := newSpectrumAnalyzer()
	buf := make([]byte, webAudioWindow*2*4)
	left := make([]float64, webAudioWindow)
	right := make([]float64, webAudioWindow)
	for ctx.Err() == nil {
		bin, err := exec.LookPath("parec")
		if err != nil {
			if !sleepCtx(ctx, 2*time.Second) {
				return
			}
			continue
		}
		cmd := exec.CommandContext(ctx, bin,
			"--device=@DEFAULT_MONITOR@",
			"--format=float32le",
			"--rate=48000",
			"--channels=2",
			"--raw",
			"--latency-msec=20",
		)
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			sleepCtx(ctx, 2*time.Second)
			continue
		}
		if err := cmd.Start(); err != nil {
			sleepCtx(ctx, 2*time.Second)
			continue
		}
		for {
			if _, err := io.ReadFull(stdout, buf); err != nil {
				break
			}
			if ctx.Err() != nil {
				break
			}
			decodeStereoF32(buf, left, right)
			bands := make([]float64, webAudioBands*2)
			copy(bands[:webAudioBands], analyzer.bands(left))
			copy(bands[webAudioBands:], analyzer.bands(right))
			for i, v := range bands {
				bands[i] = math.Round(v*1000) / 1000
			}
			payload, err := json.Marshal(bands)
			if err != nil {
				continue
			}
			m.sendAudio("A" + string(payload))
		}
		_ = cmd.Wait()
		if ctx.Err() != nil {
			return
		}
		sleepCtx(ctx, 2*time.Second)
	}
}

func (m *webManager) sendAudio(line string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.paused || m.helper == nil || len(m.slots) == 0 {
		return
	}
	m.helper.enqueue(line, false)
}

func decodeStereoF32(buf []byte, left, right []float64) {
	for i := range left {
		off := i * 8
		left[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[off:])))
		right[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[off+4:])))
	}
}

var (
	spectrumWindow = func() []float64 {
		w := make([]float64, webAudioWindow)
		for i := range w {
			w[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(webAudioWindow-1))
		}
		return w
	}()
	spectrumBandsRange = func() [][2]int {
		ranges := make([][2]int, webAudioBands)
		nyquist := float64(webAudioRate) / 2
		lowF, highF := 40.0, 16000.0
		ratio := highF / lowF
		for b := 0; b < webAudioBands; b++ {
			f0 := lowF * math.Pow(ratio, float64(b)/float64(webAudioBands))
			f1 := lowF * math.Pow(ratio, float64(b+1)/float64(webAudioBands))
			k0 := int(math.Floor(f0 / nyquist * float64(webAudioWindow/2)))
			k1 := int(math.Ceil(f1 / nyquist * float64(webAudioWindow/2)))
			if k0 < 1 {
				k0 = 1
			}
			if k1 <= k0 {
				k1 = k0 + 1
			}
			if k1 > webAudioWindow/2 {
				k1 = webAudioWindow / 2
			}
			ranges[b] = [2]int{k0, k1}
		}
		return ranges
	}()
)

type spectrumAnalyzer struct {
	re, im, mag []float64
	out         []float64
}

func newSpectrumAnalyzer() *spectrumAnalyzer {
	return &spectrumAnalyzer{
		re:  make([]float64, webAudioWindow),
		im:  make([]float64, webAudioWindow),
		mag: make([]float64, webAudioWindow/2+1),
		out: make([]float64, webAudioBands),
	}
}

// bands folds a 1024-point Hann-windowed FFT into 64 log-spaced bands from
// 40 Hz to 16 kHz, normalised to approximate linear amplitude (0..1).
func (a *spectrumAnalyzer) bands(samples []float64) []float64 {
	n := webAudioWindow
	for i := 0; i < n; i++ {
		a.re[i] = samples[i] * spectrumWindow[i]
		a.im[i] = 0
	}
	fft(a.re, a.im)
	for k := 0; k <= n/2; k++ {
		a.mag[k] = math.Hypot(a.re[k], a.im[k]) * 4 / float64(n)
	}
	for b, r := range spectrumBandsRange {
		k0, k1 := r[0], r[1]
		if k0 >= k1 {
			a.out[b] = 0
			continue
		}
		energy := 0.0
		for k := k0; k < k1; k++ {
			energy += a.mag[k] * a.mag[k]
		}
		v := math.Sqrt(energy/float64(k1-k0)) * 2
		if v > 1 {
			v = 1
		}
		a.out[b] = v
	}
	return a.out
}

func spectrumBands(samples []float64) []float64 {
	a := newSpectrumAnalyzer()
	return append([]float64(nil), a.bands(samples)...)
}

// fft is an in-place radix-2 Cooley-Tukey FFT (len must be a power of two).
func fft(re, im []float64) {
	n := len(re)
	j := 0
	for i := 1; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for length := 2; length <= n; length <<= 1 {
		angle := -2 * math.Pi / float64(length)
		wlenRe, wlenIm := math.Cos(angle), math.Sin(angle)
		for i := 0; i < n; i += length {
			wRe, wIm := 1.0, 0.0
			for k := 0; k < length/2; k++ {
				uRe, uIm := re[i+k], im[i+k]
				vRe := re[i+k+length/2]*wRe - im[i+k+length/2]*wIm
				vIm := re[i+k+length/2]*wIm + im[i+k+length/2]*wRe
				re[i+k], im[i+k] = uRe+vRe, uIm+vIm
				re[i+k+length/2], im[i+k+length/2] = uRe-vRe, uIm-vIm
				wRe, wIm = wRe*wlenRe-wIm*wlenIm, wRe*wlenIm+wIm*wlenRe
			}
		}
	}
}
