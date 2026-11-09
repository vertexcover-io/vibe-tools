// AI-generated. See PROMPT.md for the prompts and model used.

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

type tmux interface {
	run(args ...string) (string, error)
	interactive(args ...string) error
}

type execTmux struct{ socket string }

const (
	statusHint  = "Ctrl-b d: detach · Ctrl-b X: stop all"
	stopBinding = `confirm-before -p "Stop all services? (y/n)" "run-shell -b '#{@stackup_stop}'"`
)

var finalLayouts = map[string]string{
	"grid":       "tiled",
	"horizontal": "even-horizontal",
	"vertical":   "even-vertical",
	"logs":       "tiled",
	"tabs":       "",
}

func (e execTmux) args(args []string) []string {
	if e.socket == "" {
		return args
	}
	return append([]string{"-L", e.socket}, args...)
}

func (e execTmux) run(args ...string) (string, error) {
	var stderr strings.Builder
	cmd := exec.Command("tmux", e.args(args)...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("tmux %s: %v: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func (e execTmux) interactive(args ...string) error {
	cmd := exec.Command("tmux", e.args(args)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func sessionTarget(session string) string { return "=" + session + ":" }

func sessionExists(t tmux, session string) bool {
	_, err := t.run("has-session", "-t", "="+session)
	return err == nil
}

func newPane(t tmux, args ...string) (string, error) {
	out, err := t.run(append(args, "-P", "-F", "#{pane_id}")...)
	return strings.TrimSpace(out), err
}

func startSession(t tmux, cfg Config, layout string, runCmd func(Service) string, stopCmd string) error {
	final, ok := finalLayouts[layout]
	if !ok {
		return fmt.Errorf("unknown layout %q (want grid, tabs, horizontal, vertical or logs)", layout)
	}
	panes, err := createPanes(t, cfg, layout == "tabs")
	if err != nil {
		return err
	}
	cmds := [][]string{}
	windows := panes[:1]
	if layout == "tabs" {
		windows = panes
	} else {
		cmds = append(cmds, []string{"select-layout", "-t", panes[0], final})
	}
	for _, w := range windows {
		cmds = append(cmds,
			[]string{"set-option", "-w", "-t", w, "pane-border-status", "top"},
			[]string{"set-option", "-w", "-t", w, "pane-border-format", " #{pane_title} "})
	}
	for i, s := range cfg.Services {
		cmds = append(cmds,
			[]string{"select-pane", "-t", panes[i], "-T", s.Name},
			[]string{"set-option", "-p", "-t", panes[i], "allow-set-title", "off"},
			[]string{"set-option", "-p", "-t", panes[i], "@stackup_service", s.Name},
			[]string{"send-keys", "-t", panes[i], "-l", runCmd(s)},
			[]string{"send-keys", "-t", panes[i], "Enter"})
	}
	cmds = append(cmds, sessionOptions(cfg.Session, stopCmd)...)
	cmds = append(cmds, []string{focusCommand(layout), "-t", panes[0]})
	return runAll(t, cmds)
}

func createPanes(t tmux, cfg Config, tabs bool) ([]string, error) {
	first := cfg.Services[0]
	name := "services"
	if tabs {
		name = first.Name
	}
	id, err := newPane(t, "new-session", "-d", "-s", cfg.Session, "-n", name, "-c", first.Dir)
	if err != nil {
		return nil, err
	}
	panes := []string{id}
	for _, s := range cfg.Services[1:] {
		id, err := addPane(t, cfg.Session, panes[0], panes[len(panes)-1], s, tabs)
		if err != nil {
			return nil, err
		}
		panes = append(panes, id)
	}
	return panes, nil
}

func addPane(t tmux, session, first, last string, s Service, tabs bool) (string, error) {
	if tabs {
		return newPane(t, "new-window", "-d", "-t", sessionTarget(session), "-n", s.Name, "-c", s.Dir)
	}
	id, err := newPane(t, "split-window", "-d", "-t", last, "-c", s.Dir)
	if err != nil {
		return "", err
	}
	_, err = t.run("select-layout", "-t", first, "tiled")
	return id, err
}

func sessionOptions(session, stopCmd string) [][]string {
	target := sessionTarget(session)
	return [][]string{
		{"set-option", "-t", target, "mouse", "on"},
		{"set-option", "-t", target, "status-right", statusHint},
		{"set-option", "-t", target, "status-right-length", "60"},
		{"set-option", "-t", target, "@stackup_stop", stopCmd},
		{"bind-key", "-T", "prefix", "X", "if-shell", "-F", "#{@stackup_stop}", stopBinding},
	}
}

func focusCommand(layout string) string {
	if layout == "tabs" {
		return "select-window"
	}
	return "select-pane"
}

func runAll(t tmux, cmds [][]string) error {
	for _, c := range cmds {
		if _, err := t.run(c...); err != nil {
			return err
		}
	}
	return nil
}

type pane struct{ id, pid, service string }

func listPanes(t tmux, session string) ([]pane, error) {
	if !sessionExists(t, session) {
		return nil, fmt.Errorf("session %q is not running", session)
	}
	out, err := t.run("list-panes", "-s", "-t", sessionTarget(session), "-F", "#{pane_id} #{pane_pid} #{@stackup_service}")
	if err != nil {
		return nil, err
	}
	panes := []pane{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		p := pane{id: f[0], pid: f[1]}
		if len(f) > 2 {
			p.service = f[2]
		}
		panes = append(panes, p)
	}
	return panes, nil
}

func stopSession(t tmux, session string, busy func(pid string) bool, timeout, poll time.Duration) error {
	panes, err := listPanes(t, session)
	if err != nil {
		return err
	}
	pids := []string{}
	for _, p := range panes {
		if _, err := t.run("send-keys", "-t", p.id, "C-c"); err != nil {
			return err
		}
		pids = append(pids, p.pid)
	}
	waitIdle(pids, busy, timeout, poll)
	_, err = t.run("kill-session", "-t", "="+session)
	return err
}

func restartService(t tmux, session, service, runCmd string, busy func(pid string) bool, timeout, poll time.Duration) error {
	panes, err := listPanes(t, session)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(panes, func(p pane) bool { return p.service == service })
	if i < 0 {
		return fmt.Errorf("no pane for service %q in session %q", service, session)
	}
	p := panes[i]
	if err := runAll(t, [][]string{{"copy-mode", "-q", "-t", p.id}, {"send-keys", "-t", p.id, "C-c"}}); err != nil {
		return err
	}
	waitIdle([]string{p.pid}, busy, timeout, poll)
	if busy(p.pid) {
		return fmt.Errorf("service %q did not stop within %v; not restarting", service, timeout)
	}
	return runAll(t, [][]string{{"send-keys", "-t", p.id, "-l", runCmd}, {"send-keys", "-t", p.id, "Enter"}})
}

func waitIdle(pids []string, busy func(string) bool, timeout, poll time.Duration) {
	deadline := time.Now().Add(timeout)
	for anyBusy(pids, busy) && time.Now().Before(deadline) {
		time.Sleep(poll)
	}
}

func anyBusy(pids []string, busy func(string) bool) bool {
	for _, p := range pids {
		if busy(p) {
			return true
		}
	}
	return false
}

func hasChildren(pid string) bool {
	err := exec.Command("pgrep", "-P", pid).Run()
	var exit *exec.ExitError
	return err == nil || !errors.As(err, &exit)
}

func attachSession(t tmux, session string, insideTmux bool) error {
	if insideTmux {
		_, err := t.run("switch-client", "-t", "="+session)
		return err
	}
	return t.interactive("attach-session", "-t", "="+session)
}
