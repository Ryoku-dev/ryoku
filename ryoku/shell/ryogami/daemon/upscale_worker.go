package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The enhance pipeline runs OUTSIDE the daemon, in this worker child process.
// waifu2x-ncnn-vulkan and ffmpeg are heavy Vulkan/IO children; run from the
// daemon's own goroutine, a wedged or panicking job could take the whole
// daemon -- and the picker with it -- down, and a crash would leave the job
// lock wedged. As a child process the job is fully isolable: the daemon only
// ever parses the worker's stdout, a crash mid-job is just a failed verdict,
// and a kill takes the worker's whole process group (its children inherit it),
// so nothing keeps burning the GPU behind a dead daemon.

// upscaleSpec is one job: the file, its kind, the scale factor, and (for
// videos) the frame folder the daemon made and owns.
type upscaleSpec struct {
	Input string
	Kind  string
	Scale int
	Work  string
}

// workerEvent is one NDJSON line on the worker's stdout: a relayed Upscaler
// progress event, or the final verdict (always the last line).
type workerEvent struct {
	Event   string                 `json:"event,omitempty"`
	Data    map[string]interface{} `json:"data,omitempty"`
	Verdict map[string]interface{} `json:"verdict,omitempty"`
}

// workerProcess is one running job child: its event stream (closed at exit),
// a channel closed when the child is reaped, the group kill, and the pid.
type workerProcess struct {
	events <-chan workerEvent
	done   <-chan struct{}
	kill   func()
	pid    int
}

// workerBinaryPath is the worker program seam; tests run a tiny script instead
// of a whole daemon binary.
var workerBinaryPath = os.Executable

// workerPipeGrace caps how long the reaper waits, once the worker has exited,
// for the stdout reader to reach EOF on its own before closing the pipe. A
// healthy worker closes stdout first; only a tool that outlives it holds the
// pipe open past that.
var workerPipeGrace = 3 * time.Second

// spawnWorkerProcess is the production worker seam: the daemon's own binary
// re-invoked in upscale-worker mode, in its own process group, with stdin
// held open so the worker can detect a daemon death (EOF) and tear itself
// down instead of orphaning waifu2x on the GPU.
func spawnWorkerProcess(spec upscaleSpec) (workerProcess, error) {
	bin, err := workerBinaryPath()
	if err != nil {
		return workerProcess{}, err
	}
	argv := []string{"upscale-worker", spec.Input, spec.Kind, strconv.Itoa(spec.Scale)}
	if spec.Work != "" {
		argv = append(argv, spec.Work)
	}
	cmd := exec.Command(bin, argv...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return workerProcess{}, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return workerProcess{}, err
	}
	// waifu2x's device banner and ffmpeg's noise land in the daemon's log.
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return workerProcess{}, err
	}

	events := make(chan workerEvent, 64)
	readDone := make(chan struct{})
	go func() {
		defer close(events)
		defer close(readDone)
		scan := bufio.NewScanner(stdout)
		scan.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scan.Scan() {
			var ev workerEvent
			if json.Unmarshal(scan.Bytes(), &ev) != nil {
				continue
			}
			events <- ev
		}
	}()
	done := make(chan struct{}, 1)
	go func() {
		// cmd.Wait closes the pipe under the reader, which can swallow the
		// worker's last line, its verdict, and a job runs for minutes. Wait on
		// the process alone first: it touches nothing. Only once the worker is
		// gone does the grace start, and a tool that outlives it is what can
		// hold the pipe open then.
		_, _ = cmd.Process.Wait()
		select {
		case <-readDone:
		case <-time.After(workerPipeGrace):
		}
		stdout.Close()
		stdin.Close()
		close(done)
	}()
	pid := cmd.Process.Pid
	return workerProcess{
		events: events,
		done:   done,
		pid:    pid,
		kill: func() {
			// negative pid: the whole group, waifu2x/ffmpeg included.
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		},
	}, nil
}

// runUpscaleWorker is the worker entry: one enhance job, events on stdout.
// stdout is the only channel back to the daemon, so nothing the pipeline does
// can wedge the parent.
func runUpscaleWorker(args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: ryogami upscale-worker <input> <kind> <scale> [workdir]")
	}
	input, kind := args[0], args[1]
	scale, err := strconv.Atoi(args[2])
	if err != nil || scale <= 0 {
		scale = defaultUpscaleScale
	}
	work := ""
	if len(args) > 3 {
		work = args[3]
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The daemon may die first (KillMode=process): a progress line to its
	// closed stdout would SIGPIPE us dead before the frame-folder defers run.
	// Notify, not Ignore: an ignored SIGPIPE is inherited by ffmpeg and waifu2x.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	// The daemon holds our stdin for the job's life; its death (crash,
	// restart, kill) closes the pipe and cancels the run.
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		cancel()
	}()
	u := NewUpscaler(stateHome(), workerEmit)
	var verdict map[string]interface{}
	if kind == upscaleKindVideo {
		verdict = u.enhanceVideo(ctx, input, scale, work)
	} else {
		verdict = u.enhanceImage(ctx, input, scale)
	}
	return json.NewEncoder(os.Stdout).Encode(workerEvent{Verdict: verdict})
}

// workerEmit streams the job's progress events to the daemon as NDJSON.
func workerEmit(ev string, data map[string]interface{}) {
	if !strings.HasSuffix(ev, "upscale.progress") && !strings.HasSuffix(ev, "upscale.finished") {
		return
	}
	_ = json.NewEncoder(os.Stdout).Encode(workerEvent{Event: ev, Data: data})
}
