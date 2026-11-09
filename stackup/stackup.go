// AI-generated. See PROMPT.md for the prompts and model used.

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const usage = `stackup starts a project's dev services in one tmux session.

Usage:
  stackup [-f FILE]... [-l grid|tabs|horizontal|vertical|logs]
  stackup attach [-f FILE]...
  stackup logs [-f FILE]... [SERVICE...]
  stackup restart [-f FILE]... SERVICE...
  stackup stop [-f FILE]...

Flags:
`

type args struct {
	cmd    string
	files  []string
	layout string
	rest   []string
}

type fileList []string

func (f *fileList) String() string     { return strings.Join(*f, ",") }
func (f *fileList) Set(v string) error { *f = append(*f, v); return nil }

type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

var (
	subcommands = []string{"attach", "logs", "restart", "stop", "_run"}
	safeArg     = regexp.MustCompile(`^[A-Za-z0-9_./=:@%+,-]+$`)
)

func main() {
	err := dispatch(os.Args[1:])
	var code exitCode
	switch {
	case err == nil:
	case errors.Is(err, flag.ErrHelp):
	case errors.As(err, &code):
		os.Exit(int(code))
	default:
		fmt.Fprintln(os.Stderr, "stackup:", err)
		os.Exit(1)
	}
}

func parseArgs(argv []string, output io.Writer) (args, error) {
	a := args{cmd: "up"}
	if len(argv) > 0 && slices.Contains(subcommands, argv[0]) {
		a.cmd, argv = argv[0], argv[1:]
	}
	fs := flag.NewFlagSet("stackup", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.Usage = func() {
		fmt.Fprint(output, usage)
		fs.PrintDefaults()
	}
	var files fileList
	fs.Var(&files, "f", "config file; repeat to layer overrides (default stackup.yaml)")
	if a.cmd == "up" {
		fs.StringVar(&a.layout, "l", "grid", "layout: grid, tabs, horizontal, vertical or logs")
	}
	if err := fs.Parse(argv); err != nil {
		return args{}, err
	}
	a.files = files
	if len(a.files) == 0 {
		a.files = []string{"stackup.yaml"}
	}
	a.rest = fs.Args()
	return a, checkArgs(a)
}

func checkArgs(a args) error {
	if _, ok := finalLayouts[a.layout]; a.cmd == "up" && !ok {
		return fmt.Errorf("unknown layout %q (want grid, tabs, horizontal, vertical or logs)", a.layout)
	}
	switch a.cmd {
	case "logs":
		return nil
	case "restart":
		if len(a.rest) == 0 {
			return errors.New("restart needs at least one service")
		}
		return nil
	case "_run":
		if len(a.rest) != 1 {
			return errors.New("_run needs exactly one service")
		}
		return nil
	}
	if len(a.rest) > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(a.rest, " "))
	}
	return nil
}

func dispatch(argv []string) error {
	a, err := parseArgs(argv, os.Stderr)
	if err != nil {
		return err
	}
	cfg, err := loadConfig(a.files)
	if err != nil {
		return err
	}
	t := execTmux{socket: os.Getenv("STACKUP_TMUX_SOCKET")}
	switch a.cmd {
	case "attach":
		return cmdAttach(t, cfg)
	case "logs":
		return cmdLogs(cfg, a.rest)
	case "restart":
		return cmdRestart(t, cfg, a.rest)
	case "stop":
		return stopSession(t, cfg.Session, hasChildren, 10*time.Second, 200*time.Millisecond)
	case "_run":
		return cmdRun(cfg, a.rest[0])
	}
	return cmdUp(t, cfg, a.layout)
}

func cmdUp(t tmux, cfg Config, layout string) error {
	if sessionExists(t, cfg.Session) {
		return openView(t, cfg, layout)
	}
	if err := prepareLogs(cfg, true); err != nil {
		return err
	}
	exe := selfCommand()
	socket := os.Getenv("STACKUP_TMUX_SOCKET")
	runCmd := func(s Service) string { return runCommand(exe, cfg.Files, s.Name) }
	if err := startSession(t, cfg, layout, runCmd, stopCommand(exe, cfg.Files, socket)); err != nil {
		t.run("kill-session", "-t", "="+cfg.Session)
		return err
	}
	return openView(t, cfg, layout)
}

func openView(t tmux, cfg Config, layout string) error {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		fmt.Printf("stackup: session %q is running (no terminal, not attaching). Use: stackup attach\n", cfg.Session)
		return nil
	}
	if layout == "logs" {
		return cmdLogs(cfg, nil)
	}
	return attachSession(t, cfg.Session, os.Getenv("TMUX") != "")
}

func cmdAttach(t tmux, cfg Config) error {
	if !sessionExists(t, cfg.Session) {
		return fmt.Errorf("session %q is not running; start it with: stackup", cfg.Session)
	}
	return attachSession(t, cfg.Session, os.Getenv("TMUX") != "")
}

func checkServices(cfg Config, services []string) error {
	for _, s := range services {
		if _, ok := cfg.service(s); !ok {
			return fmt.Errorf("unknown service %q", s)
		}
	}
	return nil
}

func cmdRestart(t tmux, cfg Config, services []string) error {
	if err := checkServices(cfg, services); err != nil {
		return err
	}
	exe := selfCommand()
	for _, s := range services {
		if err := restartService(t, cfg.Session, s, runCommand(exe, cfg.Files, s), hasChildren, 10*time.Second, 200*time.Millisecond); err != nil {
			return err
		}
		fmt.Printf("stackup: restarted %s\n", s)
	}
	return nil
}

func cmdLogs(cfg Config, services []string) error {
	if err := checkServices(cfg, services); err != nil {
		return err
	}
	if err := prepareLogs(cfg, false); err != nil {
		return err
	}
	path := filepath.Join(cfg.logDir(), "all.log")
	if err := touch(path); err != nil {
		return err
	}
	lnav, err := exec.LookPath("lnav")
	if err != nil || !isTerminal(os.Stdout) {
		return followLog(context.Background(), path, services, os.Stdout, 250*time.Millisecond)
	}
	cmd := exec.Command(lnav, lnavArgs(path, services)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func lnavArgs(path string, services []string) []string {
	if len(services) == 0 {
		return []string{path}
	}
	return []string{"-c", ":filter-in " + lnavFilter(services), path}
}

func prepareLogs(cfg Config, truncate bool) error {
	if err := os.MkdirAll(cfg.logDir(), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(cfg.Root, ".stackup", ".gitignore"), []byte("*\n"), 0o644); err != nil {
		return err
	}
	if !truncate {
		return nil
	}
	logs, err := filepath.Glob(filepath.Join(cfg.logDir(), "*.log"))
	if err != nil {
		return err
	}
	for _, l := range logs {
		if err := os.Truncate(l, 0); err != nil {
			return err
		}
	}
	return nil
}

func touch(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

func isTerminal(f *os.File) bool {
	var termios syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), ioctlGetTermios, uintptr(unsafe.Pointer(&termios)))
	return errno == 0
}

func selfCommand() string {
	exe, err := os.Executable()
	if err != nil {
		return "stackup"
	}
	onPath, err := exec.LookPath("stackup")
	if err != nil || !sameFile(onPath, exe) {
		return exe
	}
	return "stackup"
}

func sameFile(a, b string) bool {
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

func quoteArg(s string) string {
	if safeArg.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func shellLine(words ...string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = quoteArg(w)
	}
	return strings.Join(quoted, " ")
}

func fileFlags(files []string) []string {
	out := []string{}
	for _, f := range files {
		out = append(out, "-f", f)
	}
	return out
}

func runCommand(exe string, files []string, service string) string {
	words := append(append([]string{exe, "_run"}, fileFlags(files)...), service)
	return shellLine(words...)
}

func stopCommand(exe string, files []string, socket string) string {
	line := shellLine(append([]string{exe, "stop"}, fileFlags(files)...)...)
	if socket == "" {
		return line
	}
	return shellLine("STACKUP_TMUX_SOCKET="+socket) + " " + line
}
