package agentdesktop

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	wm "ryoku-wm"
)

// Head tracking moves the pointer with the owner's head, as easyspeak's
// experimental plugin does, without its PyTorch pose model: OpenCV's YuNet
// face detector finds the nose tip in each webcam frame, and the pointer
// follows it from where it rested at calibration. Frames stay in the helper;
// only the nose position crosses the pipe.

const (
	headModelURL = "https://github.com/opencv/opencv_zoo/raw/main/models/face_detection_yunet/face_detection_yunet_2023mar.onnx"
	headModelSum = "8f2383e4dd3cfbb4553ea8718107fc0423210dc964f9f4280604804ed2552fa4"
	// a nose that moves a twenty-fourth of the frame reaches the edge: on a
	// laptop webcam a comfortable turn moved it about a thirtieth. head_gain
	// in agent.conf tunes it for a camera nearer or farther
	headGain = 12.0
)

const headHelper = `import sys, time
try:
    import cv2
except ImportError:
    sys.exit("Head tracking needs OpenCV for Python: install python-opencv")
model, source = sys.argv[1], sys.argv[2]
cap = cv2.VideoCapture(int(source) if source.isdigit() else source)
if not cap.isOpened():
    sys.exit("No camera at " + source)
pace = 0 if source.isdigit() else 1 / (cap.get(cv2.CAP_PROP_FPS) or 15)
det = None
while True:
    ok, frame = cap.read()
    if not ok:
        break
    h, w = frame.shape[:2]
    if det is None:
        det = cv2.FaceDetectorYN_create(model, "", (w, h), 0.7)
    _, faces = det.detect(frame)
    if faces is None:
        print("-", flush=True)
    else:
        f = max(faces, key=lambda f: f[2] * f[3])
        print(f"{f[8] / w:.4f} {f[9] / h:.4f}", flush=True)
    time.sleep(pace)
`

func headPID() string {
	dir, err := agentRuntime()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "head.pid")
}

// headProcess is the running tracker, or nil.
func headProcess() *os.Process {
	body, err := os.ReadFile(headPID())
	if err != nil {
		return nil
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(body)))
	if err != nil || pid <= 0 {
		return nil
	}
	proc, _ := os.FindProcess(pid)
	if proc.Signal(syscall.Signal(0)) != nil {
		return nil
	}
	return proc
}

func headModel() (string, error) {
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, _ := os.UserHomeDir()
		data = filepath.Join(home, ".local", "share")
	}
	path := filepath.Join(data, "ryoku", "agent", "face_detection_yunet_2023mar.onnx")
	if body, err := os.ReadFile(path); err == nil && sha(body) == headModelSum {
		return path, nil
	}
	client := http.Client{Timeout: time.Minute}
	resp, err := client.Get(headModelURL)
	if err != nil {
		return "", fmt.Errorf("could not download the face model: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil || resp.StatusCode != http.StatusOK || sha(body) != headModelSum {
		return "", errors.New("the face model download failed or did not match")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path+".tmp", body, 0o644); err != nil {
		return "", err
	}
	return path, os.Rename(path+".tmp", path)
}

func sha(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// headPoint maps the nose to the output: mirrored, so turning right moves right.
func headPoint(center, nose [2]float64, gain float64, width, height int) (int, int) {
	x := float64(width)/2 + (center[0]-nose[0])*gain*float64(width)
	y := float64(height)/2 + (nose[1]-center[1])*gain*float64(height)
	return min(max(int(x), 0), width-1), min(max(int(y), 0), height-1)
}

var headSignals = map[string]syscall.Signal{"stop": syscall.SIGTERM, "freeze": syscall.SIGUSR1, "go": syscall.SIGUSR2, "recalibrate": syscall.SIGHUP}

// headControl starts the tracker or signals the running one, for the CLI and voice.
var headControl = func(action, camera string) (string, error) {
	proc := headProcess()
	if action == "start" {
		if proc != nil {
			return "Head tracking is already on", nil
		}
		return "Head tracking on. Hold still while it finds the middle, then say click, freeze or stop tracking", startHead(camera)
	}
	if proc == nil {
		return "Head tracking is off", nil
	}
	signal, ok := headSignals[action]
	if !ok {
		return "", fmt.Errorf("unknown head tracking action %q", action)
	}
	replies := map[string]string{"stop": "Head tracking off", "freeze": "Frozen. Say go to move again", "go": "Moving", "recalibrate": "Hold still, finding the middle"}
	return replies[action], proc.Signal(signal)
}

func startHead(camera string) error {
	if _, err := headModel(); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := agentRuntime()
	if err != nil {
		return err
	}
	logPath := filepath.Join(dir, "head.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer logFile.Close()
	cmd := exec.Command(exe, "agent", "head", "run", "--camera", camera)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
		body, _ := os.ReadFile(logPath)
		lines := strings.Split(strings.TrimSpace(string(body)), "\n")
		return fmt.Errorf("head tracking stopped: %s", lines[len(lines)-1])
	case <-time.After(3 * time.Second):
		return nil
	}
}

func headVoice(action string) func(context.Context, *voiceRun, []string) (string, error) {
	return func(_ context.Context, v *voiceRun, _ []string) (string, error) {
		v.op = "head." + action
		return headControl(action, "0")
	}
}

func runHead(args []string, out io.Writer) error {
	camera := "0"
	if len(args) >= 3 && args[1] == "--camera" {
		camera = args[2]
	}
	if len(args) == 0 {
		return errors.New("use ryoku agent head start|stop|freeze|go|recalibrate [--camera <number or video file>]")
	}
	if args[0] == "run" {
		return trackHead(camera)
	}
	reply, err := headControl(args[0], camera)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, reply)
	return err
}

func trackHead(camera string) error {
	ownerSpeaking = true
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	model, err := headModel()
	if err != nil {
		return err
	}
	session, err := pointerOnOutput(ctx, wm.Open(), "")
	if err != nil {
		return err
	}
	defer session.close()
	helper := exec.CommandContext(ctx, "python3", "-P", "-c", headHelper, model, camera)
	helper.Stderr = os.Stderr
	pipe, err := helper.StdoutPipe()
	if err != nil {
		return err
	}
	if err := helper.Start(); err != nil {
		return err
	}
	if err := os.WriteFile(headPID(), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return err
	}
	defer os.Remove(headPID())
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT, syscall.SIGUSR1, syscall.SIGUSR2, syscall.SIGHUP)
	noses := make(chan [2]float64)
	go func() {
		defer close(noses)
		scan := bufio.NewScanner(pipe)
		for scan.Scan() {
			var nose [2]float64
			if _, err := fmt.Sscan(scan.Text(), &nose[0], &nose[1]); err == nil {
				noses <- nose
			}
		}
	}()
	gain := headGain
	if g, err := strconv.ParseFloat(agentSetting("head_gain"), 64); err == nil && g > 0 {
		gain = g
	}
	w, h := session.shot.ImageWidth, session.shot.ImageHeight
	var center, sum [2]float64
	calibrating, frozen := 0, false
	x, y := float64(w)/2, float64(h)/2
	lastX, lastY := -1, -1
	for {
		select {
		case s := <-signals:
			switch s {
			case syscall.SIGUSR1:
				frozen = true
			case syscall.SIGUSR2:
				frozen = false
			case syscall.SIGHUP:
				calibrating, sum = 0, [2]float64{}
			default:
				return nil
			}
		case nose, ok := <-noses:
			if !ok {
				return helper.Wait()
			}
			// the first ten sightings are where the head rests
			if calibrating < 10 {
				sum[0], sum[1] = sum[0]+nose[0], sum[1]+nose[1]
				if calibrating++; calibrating == 10 {
					center = [2]float64{sum[0] / 10, sum[1] / 10}
				}
				continue
			}
			if frozen {
				continue
			}
			tx, ty := headPoint(center, nose, gain, w, h)
			x, y = x+0.4*(float64(tx)-x), y+0.4*(float64(ty)-y)
			if px, py := int(x), int(y); abs(px-lastX)+abs(py-lastY) >= 2 {
				if err := session.move(px, py); err != nil {
					return err
				}
				lastX, lastY = px, py
			}
		}
	}
}

func abs(n int) int { return max(n, -n) }
