// Package host hides init-system and package-manager differences behind one
// command contract shared by Ryoku's runtime components.
package host

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

const (
	ExitOK          = 0
	ExitFailure     = 1
	ExitUsage       = 2
	ExitFalse       = 3
	ExitAbsent      = 4
	ExitNotProvided = 5
	ExitUnknownKey  = 6 // a repository is signed with a key this system does not have
)

type Command struct {
	Name       string
	Args       []string
	Env        []string
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
	Detached   bool
	Replace    bool
	AppendPath string
}

type Result struct {
	Code   int
	Output string
	PID    int
}

type Runner interface {
	Run(Command) Result
	LookPath(string) bool
	SignalGroup(int, syscall.Signal) error
	Alive(int) bool
}

type ExecRunner struct{}

func (ExecRunner) LookPath(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func (ExecRunner) Run(spec Command) Result {
	if spec.Replace {
		path, err := exec.LookPath(spec.Name)
		if err != nil {
			return Result{Code: ExitFailure}
		}
		env := os.Environ()
		if spec.Env != nil {
			env = append(env, spec.Env...)
		}
		if err := syscall.Exec(path, append([]string{spec.Name}, spec.Args...), env); err != nil {
			return Result{Code: ExitFailure}
		}
	}
	cmd := exec.Command(spec.Name, spec.Args...)
	if spec.Env != nil {
		cmd.Env = append(os.Environ(), spec.Env...)
	}
	cmd.Stdin = spec.Stdin
	cmd.Stdout = spec.Stdout
	cmd.Stderr = spec.Stderr
	if cmd.Stdout == nil && !spec.Detached {
		output, err := cmd.Output()
		if err == nil {
			return Result{Output: string(output)}
		}
		if exit, ok := err.(*exec.ExitError); ok {
			return Result{Code: exit.ExitCode(), Output: string(output)}
		}
		return Result{Code: ExitFailure}
	}
	if spec.Detached {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		cmd.Stdin = nil
		if spec.AppendPath != "" {
			if err := os.MkdirAll(filepath.Dir(spec.AppendPath), 0o700); err != nil {
				return Result{Code: ExitFailure}
			}
			log, err := os.OpenFile(spec.AppendPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
			if err != nil {
				return Result{Code: ExitFailure}
			}
			defer log.Close()
			cmd.Stdout, cmd.Stderr = log, log
		}
		if err := cmd.Start(); err != nil {
			return Result{Code: ExitFailure}
		}
		pid := cmd.Process.Pid
		_ = cmd.Process.Release()
		return Result{PID: pid}
	}
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return Result{Code: exit.ExitCode()}
		}
		return Result{Code: ExitFailure}
	}
	return Result{}
}

func (ExecRunner) SignalGroup(pid int, signal syscall.Signal) error {
	return syscall.Kill(-pid, signal)
}

func (ExecRunner) Alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

type Config struct {
	Runner               Runner
	Stdin                io.Reader
	Stdout               io.Writer
	Stderr               io.Writer
	Getenv               func(string) string
	HTTPClient           *http.Client
	FedoraReleasesURL    string
	OSReleasePath        string
	TerraKeyBaseURL      string
	SystemdRuntimeDir    string
	UserServiceDir       string
	SystemServiceDir     string
	SystemBootDir        string
	SystemLiveDir        string
	ServiceManifest      string
	SystemdSystemDir     string
	SystemdUserDir       string
	ServiceStateDir      string
	TurnstileEnvDir      string
	RuntimeDir           string
	PackageTable         string
	ZoneinfoDir          string
	LocaltimePath        string
	RCConfPath           string
	X11KeymapPath        string
	InitLibDir           string
	PacmanConf           string
	PacmanSyncDir        string
	PacmanLog            string
	XBPSConfigDir        string
	XBPSShippedConfig    string
	XBPSKeyDir           string
	SnapperRootConfig    string
	ProcCmdline          string
	PAMDir               string
	VendorPAMDir         string
	PAMModulePaths       []string
	UIDSet               bool
	UID                  int
	KernelModulesDir     string
	PhoneModulesLoadPath string
	PhoneModprobePath    string
	PhoneStatePath       string
	PhoneCoprDir         string
	PasswdPath           string
	GroupPath            string
	HomeRoot             string
	SkeletonDir          string
	Now                  func() time.Time
}

type App struct {
	cfg Config
	// overlay is the catalogue package table of the current pkg call, if any.
	overlay string
}

func New(cfg Config) *App {
	if cfg.Runner == nil {
		cfg.Runner = ExecRunner{}
	}
	if cfg.Stdin == nil {
		cfg.Stdin = os.Stdin
	}
	if cfg.Stdout == nil {
		cfg.Stdout = os.Stdout
	}
	if cfg.Stderr == nil {
		cfg.Stderr = os.Stderr
	}
	if cfg.Getenv == nil {
		cfg.Getenv = os.Getenv
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: fedoraReleaseTimeout}
	}
	if cfg.FedoraReleasesURL == "" {
		cfg.FedoraReleasesURL = FedoraReleasesURL
	}
	if cfg.TerraKeyBaseURL == "" {
		cfg.TerraKeyBaseURL = TerraKeyBaseURL
	}
	if cfg.SystemdRuntimeDir == "" {
		cfg.SystemdRuntimeDir = "/run/systemd/system"
	}
	if cfg.SystemServiceDir == "" {
		cfg.SystemServiceDir = "/etc/sv"
	}
	if cfg.SystemBootDir == "" {
		cfg.SystemBootDir = "/etc/runit/runsvdir/default"
	}
	if cfg.SystemLiveDir == "" {
		cfg.SystemLiveDir = "/var/service"
	}
	if cfg.ServiceManifest == "" {
		cfg.ServiceManifest = "/usr/share/ryoku/services.tsv"
	}
	if cfg.SystemdSystemDir == "" {
		cfg.SystemdSystemDir = "/usr/lib/systemd/system"
	}
	if cfg.SystemdUserDir == "" {
		cfg.SystemdUserDir = "/usr/lib/systemd/user"
	}
	if cfg.ServiceStateDir == "" {
		cfg.ServiceStateDir = "/var/lib/ryoku/service-manifest"
	}
	if cfg.PackageTable == "" {
		cfg.PackageTable = "/usr/share/ryoku/packages/void.tsv"
	}
	if cfg.ZoneinfoDir == "" {
		cfg.ZoneinfoDir = "/usr/share/zoneinfo"
	}
	if cfg.LocaltimePath == "" {
		cfg.LocaltimePath = "/etc/localtime"
	}
	if cfg.RCConfPath == "" {
		cfg.RCConfPath = "/etc/rc.conf"
	}
	if cfg.X11KeymapPath == "" {
		cfg.X11KeymapPath = "/etc/X11/xorg.conf.d/00-keyboard.conf"
	}
	if cfg.InitLibDir == "" {
		cfg.InitLibDir = "/usr/lib/ryoku/runit"
	}
	if cfg.PacmanConf == "" {
		cfg.PacmanConf = "/etc/pacman.conf"
	}
	if cfg.PacmanSyncDir == "" {
		cfg.PacmanSyncDir = "/var/lib/pacman/sync"
	}
	if cfg.PacmanLog == "" {
		cfg.PacmanLog = "/var/log/pacman.log"
	}
	if cfg.XBPSConfigDir == "" {
		cfg.XBPSConfigDir = "/etc/xbps.d"
	}
	if cfg.XBPSKeyDir == "" {
		cfg.XBPSKeyDir = "/var/db/xbps/keys"
	}
	if cfg.XBPSShippedConfig == "" {
		cfg.XBPSShippedConfig = "/usr/share/xbps.d/20-ryoku.conf"
	}
	if cfg.SnapperRootConfig == "" {
		cfg.SnapperRootConfig = "/etc/snapper/configs/root"
	}
	if cfg.ProcCmdline == "" {
		cfg.ProcCmdline = "/proc/cmdline"
	}
	if cfg.PAMDir == "" {
		cfg.PAMDir = "/etc/pam.d"
	}
	if cfg.VendorPAMDir == "" {
		cfg.VendorPAMDir = "/usr/lib/pam.d"
	}
	if len(cfg.PAMModulePaths) == 0 {
		cfg.PAMModulePaths = []string{
			"/usr/lib/security/pam_fprintd_grosshack.so",
			"/usr/lib64/security/pam_fprintd_grosshack.so",
		}
	}
	if cfg.KernelModulesDir == "" {
		cfg.KernelModulesDir = "/usr/lib/modules"
	}
	if cfg.PhoneModulesLoadPath == "" {
		cfg.PhoneModulesLoadPath = "/etc/modules-load.d/phone-v4l2loopback.conf"
	}
	if cfg.PhoneModprobePath == "" {
		cfg.PhoneModprobePath = "/etc/modprobe.d/phone-v4l2loopback.conf"
	}
	if cfg.PhoneStatePath == "" {
		cfg.PhoneStatePath = "/var/lib/ryoku/phone-packages"
	}
	if cfg.PhoneCoprDir == "" {
		cfg.PhoneCoprDir = "/etc/yum.repos.d"
	}
	if cfg.PasswdPath == "" {
		cfg.PasswdPath = "/etc/passwd"
	}
	if cfg.GroupPath == "" {
		cfg.GroupPath = "/etc/group"
	}
	if cfg.HomeRoot == "" {
		cfg.HomeRoot = "/home"
	}
	if cfg.SkeletonDir == "" {
		cfg.SkeletonDir = "/etc/skel"
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if !cfg.UIDSet && cfg.UID == 0 {
		cfg.UID = os.Geteuid()
	}
	return &App{cfg: cfg}
}

// Default returns the production host seam backed by the current process and
// the host filesystem.
func Default() *App {
	return New(Config{})
}

func (a *App) getenv(key string) string { return a.cfg.Getenv(key) }

func (a *App) home() string {
	if home := a.getenv("HOME"); home != "" {
		return home
	}
	home, _ := os.UserHomeDir()
	return home
}

func (a *App) userServiceDir() string {
	if a.cfg.UserServiceDir != "" {
		return a.cfg.UserServiceDir
	}
	if dir := a.getenv("RYOKU_USER_SERVICE_DIR"); dir != "" {
		return dir
	}
	return filepath.Join(a.home(), ".config", "service")
}

func (a *App) envDir() string {
	if a.cfg.TurnstileEnvDir != "" {
		return a.cfg.TurnstileEnvDir
	}
	if dir := a.getenv("TURNSTILE_ENV_DIR"); dir != "" {
		return dir
	}
	return filepath.Join(a.home(), ".config", "service-env")
}

func (a *App) query(name string, args ...string) Result {
	return a.cfg.Runner.Run(Command{Name: name, Args: args, Stdin: a.cfg.Stdin})
}

func (a *App) probe(name string, args ...string) Result {
	return a.cfg.Runner.Run(Command{Name: name, Args: args, Stdin: a.cfg.Stdin, Stdout: io.Discard, Stderr: io.Discard})
}

func (a *App) runtimeDir() string {
	if a.cfg.RuntimeDir != "" {
		return a.cfg.RuntimeDir
	}
	if dir := a.getenv("XDG_RUNTIME_DIR"); dir != "" {
		return dir
	}
	return filepath.Join("/tmp", "ryoku-"+strconv.Itoa(os.Getuid()))
}

func (a *App) run(name string, args ...string) Result {
	return a.cfg.Runner.Run(Command{Name: name, Args: args, Stdin: a.cfg.Stdin, Stdout: a.cfg.Stdout, Stderr: a.cfg.Stderr})
}

// hostProgram is the packaged helper. Every polkit rule that grants an action
// names this path, so a bare "ryoku-host" would let pkexec pick up a
// user-writable copy from PATH instead.
const hostProgram = "/usr/bin/ryoku-host"

// escalate asks polkit to run the packaged host again as root.
func (a *App) escalate(args ...string) Result {
	return a.run("pkexec", append([]string{hostProgram}, args...)...)
}

func (a *App) failf(format string, args ...any) int {
	fmt.Fprintf(a.cfg.Stderr, "ryoku-host: "+format+"\n", args...)
	return ExitFailure
}

func commandExit(result Result) int {
	if result.Code == 0 {
		return ExitOK
	}
	return ExitFailure
}
