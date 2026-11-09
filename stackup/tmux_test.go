// AI-generated. See PROMPT.md for the prompts and model used.

package main

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

type fakeTmux struct {
	calls     [][]string
	nextPane  int
	listPanes string
	missing   bool
}

func (f *fakeTmux) run(args ...string) (string, error) {
	f.calls = append(f.calls, args)
	switch {
	case args[0] == "has-session" && f.missing:
		return "", errors.New("can't find session")
	case args[0] == "list-panes":
		return f.listPanes, nil
	case slices.Contains(args, "-P"):
		id := fmt.Sprintf("%%%d", f.nextPane)
		f.nextPane++
		return id + "\n", nil
	}
	return "", nil
}

func (f *fakeTmux) interactive(args ...string) error {
	f.calls = append(f.calls, append([]string{"(interactive)"}, args...))
	return nil
}

func (f *fakeTmux) commands(name string) [][]string {
	out := [][]string{}
	for _, c := range f.calls {
		if c[0] == name {
			out = append(out, c)
		}
	}
	return out
}

func testConfig(names ...string) Config {
	services := []Service{}
	for _, n := range names {
		services = append(services, Service{Name: n, Dir: "/p/" + n, Cmd: "run " + n})
	}
	return Config{Session: "proj", Root: "/p", Services: services}
}

func runCmdFor(s Service) string { return "stackup _run " + s.Name }

func startWith(t *testing.T, layout string, names ...string) *fakeTmux {
	t.Helper()
	f := &fakeTmux{}
	if err := startSession(f, testConfig(names...), layout, runCmdFor, "stackup stop"); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestStartSessionGrid(t *testing.T) {
	f := startWith(t, "grid", "a", "b")
	want := [][]string{
		{"new-session", "-d", "-s", "proj", "-n", "services", "-c", "/p/a", "-P", "-F", "#{pane_id}"},
		{"split-window", "-d", "-t", "%0", "-c", "/p/b", "-P", "-F", "#{pane_id}"},
		{"select-layout", "-t", "%0", "tiled"},
		{"select-layout", "-t", "%0", "tiled"},
		{"set-option", "-w", "-t", "%0", "pane-border-status", "top"},
		{"set-option", "-w", "-t", "%0", "pane-border-format", " #{pane_title} "},
		{"select-pane", "-t", "%0", "-T", "a"},
		{"set-option", "-p", "-t", "%0", "allow-set-title", "off"},
		{"set-option", "-p", "-t", "%0", "@stackup_service", "a"},
		{"send-keys", "-t", "%0", "-l", "stackup _run a"},
		{"send-keys", "-t", "%0", "Enter"},
		{"select-pane", "-t", "%1", "-T", "b"},
		{"set-option", "-p", "-t", "%1", "allow-set-title", "off"},
		{"set-option", "-p", "-t", "%1", "@stackup_service", "b"},
		{"send-keys", "-t", "%1", "-l", "stackup _run b"},
		{"send-keys", "-t", "%1", "Enter"},
		{"set-option", "-t", "=proj:", "mouse", "on"},
		{"set-option", "-t", "=proj:", "status-right", "Ctrl-b d: detach · Ctrl-b X: stop all"},
		{"set-option", "-t", "=proj:", "status-right-length", "60"},
		{"set-option", "-t", "=proj:", "@stackup_stop", "stackup stop"},
		{"bind-key", "-T", "prefix", "X", "if-shell", "-F", "#{@stackup_stop}", stopBinding},
		{"select-pane", "-t", "%0"},
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Errorf("calls:\n%s\nwant:\n%s", dump(f.calls), dump(want))
	}
}

func TestStartSessionPaneLayouts(t *testing.T) {
	for layout, final := range map[string]string{"grid": "tiled", "horizontal": "even-horizontal", "vertical": "even-vertical", "logs": "tiled"} {
		f := startWith(t, layout, "a", "b", "c")
		if n := len(f.commands("split-window")); n != 2 {
			t.Errorf("%s: %d splits", layout, n)
		}
		if n := len(f.commands("new-window")); n != 0 {
			t.Errorf("%s: %d windows", layout, n)
		}
		layouts := f.commands("select-layout")
		if last := layouts[len(layouts)-1]; last[3] != final {
			t.Errorf("%s: final layout %v", layout, last)
		}
	}
}

func TestStartSessionTabs(t *testing.T) {
	f := startWith(t, "tabs", "a", "b", "c")
	if got := f.calls[0]; got[5] != "a" {
		t.Errorf("first window should be named a: %v", got)
	}
	windows := f.commands("new-window")
	want := [][]string{
		{"new-window", "-d", "-t", "=proj:", "-n", "b", "-c", "/p/b", "-P", "-F", "#{pane_id}"},
		{"new-window", "-d", "-t", "=proj:", "-n", "c", "-c", "/p/c", "-P", "-F", "#{pane_id}"},
	}
	if !reflect.DeepEqual(windows, want) {
		t.Errorf("windows = %v", windows)
	}
	if len(f.commands("split-window")) != 0 || len(f.commands("select-layout")) != 0 {
		t.Error("tabs should not split or lay out")
	}
	if n := len(f.commands("set-option")); n != 4+3*2+3*2 {
		t.Errorf("want border options per window, got %d set-options", n)
	}
	if last := f.calls[len(f.calls)-1]; !reflect.DeepEqual(last, []string{"select-window", "-t", "%0"}) {
		t.Errorf("last = %v", last)
	}
}

func TestStartSessionSplitsLastPaneToKeepFileOrder(t *testing.T) {
	f := startWith(t, "vertical", "a", "b", "c")
	splits := f.commands("split-window")
	if splits[0][3] != "%0" || splits[1][3] != "%1" {
		t.Errorf("splits = %v", splits)
	}
}

func TestStartSessionTargetsPaneIDs(t *testing.T) {
	f := startWith(t, "vertical", "a", "b", "c")
	for _, c := range f.commands("send-keys") {
		if !strings.HasPrefix(c[2], "%") {
			t.Errorf("send-keys target %q is not a pane id", c[2])
		}
	}
}

func TestStartSessionRejectsUnknownLayout(t *testing.T) {
	err := startSession(&fakeTmux{}, testConfig("a"), "diagonal", runCmdFor, "x")
	if err == nil || !strings.Contains(err.Error(), "diagonal") {
		t.Errorf("err = %v", err)
	}
}

func TestStopBindingIsGuarded(t *testing.T) {
	if !strings.Contains(stopBinding, "confirm-before") || !strings.Contains(stopBinding, "run-shell -b") {
		t.Errorf("binding = %q", stopBinding)
	}
}

func TestStopSessionInterruptsWaitsAndKills(t *testing.T) {
	f := &fakeTmux{listPanes: "%3 100\n%4 200\n"}
	polls := 0
	busy := func(pid string) bool {
		polls++
		return polls < 4
	}
	if err := stopSession(f, "proj", busy, time.Second, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"has-session", "-t", "=proj"},
		{"list-panes", "-s", "-t", "=proj:", "-F", "#{pane_id} #{pane_pid} #{@stackup_service}"},
		{"send-keys", "-t", "%3", "C-c"},
		{"send-keys", "-t", "%4", "C-c"},
		{"kill-session", "-t", "=proj"},
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Errorf("calls = %v", f.calls)
	}
	if polls < 4 {
		t.Errorf("did not wait for processes, polls = %d", polls)
	}
}

func TestStopSessionKillsAfterTimeout(t *testing.T) {
	f := &fakeTmux{listPanes: "%3 100\n"}
	start := time.Now()
	if err := stopSession(f, "proj", func(string) bool { return true }, 50*time.Millisecond, 5*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 50*time.Millisecond {
		t.Error("gave up too early")
	}
	if len(f.commands("kill-session")) != 1 || len(f.commands("kill-server")) != 0 {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestStopSessionMissing(t *testing.T) {
	f := &fakeTmux{missing: true}
	err := stopSession(f, "proj", func(string) bool { return false }, time.Second, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "not running") {
		t.Errorf("err = %v", err)
	}
}

func TestRestartServiceInterruptsWaitsAndRetypes(t *testing.T) {
	f := &fakeTmux{listPanes: "%3 100 web\n%4 200 db\n"}
	polls := 0
	busy := func(pid string) bool {
		polls++
		return pid == "200" && polls < 3
	}
	if err := restartService(f, "proj", "db", "stackup _run db", busy, time.Second, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"has-session", "-t", "=proj"},
		{"list-panes", "-s", "-t", "=proj:", "-F", "#{pane_id} #{pane_pid} #{@stackup_service}"},
		{"copy-mode", "-q", "-t", "%4"},
		{"send-keys", "-t", "%4", "C-c"},
		{"send-keys", "-t", "%4", "-l", "stackup _run db"},
		{"send-keys", "-t", "%4", "Enter"},
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Errorf("calls:\n%s", dump(f.calls))
	}
	if polls < 3 {
		t.Errorf("did not wait for the old process, polls = %d", polls)
	}
}

func TestRestartServiceGivesUpIfStillRunning(t *testing.T) {
	f := &fakeTmux{listPanes: "%4 200 db\n"}
	err := restartService(f, "proj", "db", "x", func(string) bool { return true }, 30*time.Millisecond, 5*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "did not stop") {
		t.Errorf("err = %v", err)
	}
	for _, c := range f.commands("send-keys") {
		if c[3] != "C-c" {
			t.Errorf("must not type into a running service: %v", c)
		}
	}
}

func TestRestartServiceErrors(t *testing.T) {
	missing := &fakeTmux{missing: true}
	if err := restartService(missing, "proj", "db", "x", nil, time.Second, time.Millisecond); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Errorf("missing session: %v", err)
	}
	noPane := &fakeTmux{listPanes: "%3 100 web\n"}
	if err := restartService(noPane, "proj", "db", "x", nil, time.Second, time.Millisecond); err == nil || !strings.Contains(err.Error(), `no pane for service "db"`) {
		t.Errorf("no pane: %v", err)
	}
}

func TestAttachSession(t *testing.T) {
	f := &fakeTmux{}
	attachSession(f, "proj", false)
	attachSession(f, "proj", true)
	want := [][]string{
		{"(interactive)", "attach-session", "-t", "=proj"},
		{"switch-client", "-t", "=proj"},
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Errorf("calls = %v", f.calls)
	}
}

func dump(calls [][]string) string {
	lines := make([]string, len(calls))
	for i, c := range calls {
		lines[i] = fmt.Sprintf("%q", c)
	}
	return strings.Join(lines, "\n")
}
