// AI-generated. See PROMPT.md for the prompts and model used.

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

func cmdRun(cfg Config, name string) error {
	svc, ok := cfg.service(name)
	if !ok {
		return fmt.Errorf("unknown service %q", name)
	}
	if err := prepareLogs(cfg, false); err != nil {
		return err
	}
	svcLog, err := openAppend(filepath.Join(cfg.logDir(), name+".log"))
	if err != nil {
		return err
	}
	defer svcLog.Close()
	allLog, err := openAppend(filepath.Join(cfg.logDir(), "all.log"))
	if err != nil {
		return err
	}
	defer allLog.Close()
	index := slices.IndexFunc(cfg.Services, func(s Service) bool { return s.Name == name })
	sink := &logSink{svc: svcLog, all: allLog, tag: colorTag(name, index), now: time.Now}
	out := io.MultiWriter(os.Stdout, sink)
	if err := waitForDeps(context.Background(), cfg, svc, out); err != nil {
		return err
	}
	return runService(svc, out, sink)
}

func openAppend(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

func waitForDeps(ctx context.Context, cfg Config, svc Service, out io.Writer) error {
	for _, name := range svc.DependsOn {
		dep, _ := cfg.service(name)
		if dep.Ready == "" || checkReady(ctx, dep.Ready) {
			continue
		}
		fmt.Fprintf(out, "waiting for %s…\n", name)
		if err := waitReady(ctx, dep.Ready, 500*time.Millisecond); err != nil {
			return err
		}
	}
	return nil
}

func runService(svc Service, out io.Writer, sink *logSink) error {
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer r.Close()
	cmd := exec.Command("bash", "-c", svc.Cmd)
	cmd.Dir = svc.Dir
	cmd.Env = serviceEnv(os.Environ(), svc.Env)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, w, w
	signal.Notify(make(chan os.Signal, 1), syscall.SIGINT)
	if err := cmd.Start(); err != nil {
		w.Close()
		return err
	}
	w.Close()
	io.Copy(out, r)
	sink.Flush()
	return reportExit(svc.Name, cmd.Wait(), out)
}

func reportExit(name string, err error, out io.Writer) error {
	status := "exited"
	if err != nil {
		status = err.Error()
	}
	fmt.Fprintf(out, "[stackup] %s stopped (%s)\n", name, status)
	fmt.Println("[stackup] press ↑ then Enter to restart")
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exitCode(max(exit.ExitCode(), 1))
	}
	return err
}

func serviceEnv(base []string, extra map[string]string) []string {
	env := append(slices.Clone(base), "FORCE_COLOR=1", "PYTHONUNBUFFERED=1")
	for _, k := range slices.Sorted(maps.Keys(extra)) {
		env = append(env, k+"="+extra[k])
	}
	return env
}

func followLog(ctx context.Context, path string, services []string, w io.Writer, poll time.Duration) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	var partial strings.Builder
	var offset int64
	for {
		chunk, err := reader.ReadString('\n')
		offset += int64(len(chunk))
		partial.WriteString(chunk)
		if err == nil {
			if line := partial.String(); lineMatches(line, services) {
				io.WriteString(w, line)
			}
			partial.Reset()
			continue
		}
		if !errors.Is(err, io.EOF) {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(poll):
		}
		if info, err := f.Stat(); err == nil && info.Size() < offset {
			f.Seek(0, io.SeekStart)
			reader.Reset(f)
			partial.Reset()
			offset = 0
		}
	}
}
