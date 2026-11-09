// AI-generated. See PROMPT.md for the prompts and model used.

//go:build integration

package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

var (
	binary string
	socket = fmt.Sprintf("stackup-it-%d", os.Getpid())
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "stackup-bin")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "stackup")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type project struct {
	t       *testing.T
	dir     string
	session string
}

func newProject(t *testing.T, services string) *project {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	dir, err := os.MkdirTemp("", "stackup-it")
	if err != nil {
		t.Fatal(err)
	}
	dir, _ = filepath.EvalSymlinks(dir)
	name := "stk-" + regexp.MustCompile(`[^A-Za-z0-9]+`).ReplaceAllString(t.Name(), "-")
	p := &project{t: t, dir: dir, session: name}
	body := "session: " + name + "\nservices:\n" + services
	if err := os.WriteFile(filepath.Join(dir, "stackup.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		tm("kill-session", "-t", "="+name)
		time.Sleep(200 * time.Millisecond)
		os.RemoveAll(dir)
	})
	return p
}

func tm(args ...string) (string, error) {
	out, err := exec.Command("tmux", append([]string{"-L", socket}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (p *project) stackup(args ...string) (string, error) {
	cmd := exec.Command(binary, args...)
	cmd.Dir = p.dir
	cmd.Env = append(os.Environ(), "STACKUP_TMUX_SOCKET="+socket)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (p *project) up(layout string) {
	p.t.Helper()
	out, err := p.stackup("-l", layout)
	if err != nil {
		p.t.Fatalf("stackup -l %s: %v\n%s", layout, err, out)
	}
}

func (p *project) running() bool {
	_, err := tm("has-session", "-t", "="+p.session)
	return err == nil
}

func (p *project) list(kind, format string) []string {
	p.t.Helper()
	out, err := tm(kind, "-t", "="+p.session+":", "-F", format)
	if kind == "list-panes" {
		out, err = tm(kind, "-s", "-t", "="+p.session+":", "-F", format)
	}
	if err != nil {
		p.t.Fatalf("%s: %v %s", kind, err, out)
	}
	return strings.Split(out, "\n")
}

func (p *project) readLog(name string) string {
	b, _ := os.ReadFile(filepath.Join(p.dir, ".stackup", "logs", name))
	return string(b)
}

func (p *project) waitLog(name, want string, timeout time.Duration) {
	p.t.Helper()
	deadline := time.Now().Add(timeout)
	for !strings.Contains(stripANSI(p.readLog(name)), want) {
		if time.Now().After(deadline) {
			p.t.Fatalf("%s never contained %q; got:\n%s", name, want, p.readLog(name))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func column(rows []string, i int) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, strings.Fields(r)[i])
	}
	return out
}

func allSame(xs []string) bool {
	return !slices.ContainsFunc(xs, func(x string) bool { return x != xs[0] })
}

const threeServices = `  a:
    cmd: echo hello-a; sleep 30
  b:
    cmd: echo hello-b; sleep 30
  c:
    cmd: echo hello-c; sleep 30
`

func TestLayouts(t *testing.T) {
	for _, layout := range []string{"grid", "horizontal", "vertical", "logs", "tabs"} {
		t.Run(layout, func(t *testing.T) {
			p := newProject(t, threeServices)
			p.up(layout)
			windows := p.list("list-windows", "#{window_name} #{window_panes}")
			panes := p.list("list-panes", "#{pane_title} #{pane_top} #{pane_left}")
			if got := column(panes, 0); !slices.Equal(got, []string{"a", "b", "c"}) {
				t.Errorf("pane titles = %v", got)
			}
			if layout == "tabs" {
				if !slices.Equal(windows, []string{"a 1", "b 1", "c 1"}) {
					t.Errorf("windows = %v", windows)
				}
			} else if len(windows) != 1 || windows[0] != "services 3" {
				t.Errorf("windows = %v", windows)
			}
			tops, lefts := column(panes, 1), column(panes, 2)
			switch layout {
			case "horizontal":
				if !allSame(tops) || allSame(lefts) {
					t.Errorf("not side by side: tops %v lefts %v", tops, lefts)
				}
			case "vertical":
				if allSame(tops) || !allSame(lefts) {
					t.Errorf("not stacked: tops %v lefts %v", tops, lefts)
				}
			case "grid", "logs":
				if allSame(tops) || allSame(lefts) {
					t.Errorf("not tiled: tops %v lefts %v", tops, lefts)
				}
			}
			for _, s := range []string{"a", "b", "c"} {
				p.waitLog("all.log", "["+s+"] hello-"+s, 15*time.Second)
			}
		})
	}
}

func TestSessionOptionsAndBinding(t *testing.T) {
	p := newProject(t, threeServices)
	p.up("grid")
	for opt, want := range map[string]string{"mouse": "on", "status-right": statusHint} {
		if got, _ := tm("show-options", "-v", "-t", "="+p.session+":", opt); got != want {
			t.Errorf("%s = %q, want %q", opt, got, want)
		}
	}
	if got, _ := tm("show-options", "-v", "-t", "="+p.session+":", "@stackup_stop"); !strings.Contains(got, " stop -f "+filepath.Join(p.dir, "stackup.yaml")) {
		t.Errorf("@stackup_stop = %q", got)
	}
	if got, _ := tm("show-options", "-wv", "-t", "="+p.session+":", "pane-border-status"); got != "top" {
		t.Errorf("pane-border-status = %q", got)
	}
	all, _ := tm("list-keys", "-T", "prefix")
	keys := ""
	for _, l := range strings.Split(all, "\n") {
		if f := strings.Fields(l); len(f) > 3 && f[3] == "X" {
			keys = l
		}
	}
	if !strings.Contains(keys, "if-shell -F") || !strings.Contains(keys, "#{@stackup_stop}") || !strings.Contains(keys, "confirm-before") {
		t.Errorf("binding = %q", keys)
	}
}

func TestLogFiles(t *testing.T) {
	p := newProject(t, `  a:
    dir: sub
    env: { MY: "yes" }
    cmd: printf 'one\r\n\n\033[2Jtwo\n'; echo err >&2; echo "env=$FORCE_COLOR,$PYTHONUNBUFFERED,$MY pwd=$(pwd)"; printf '\033[31mred\033[0m\n'; sleep 30
`)
	os.Mkdir(filepath.Join(p.dir, "sub"), 0o755)
	p.up("grid")
	p.waitLog("a.log", "red", 15*time.Second)

	wantSvc := "one\ntwo\nerr\nenv=1,1,yes pwd=" + filepath.Join(p.dir, "sub") + "\n\x1b[31mred\x1b[0m\n"
	if got := p.readLog("a.log"); got != wantSvc {
		t.Errorf("a.log = %q\nwant    %q", got, wantSvc)
	}
	all := strings.Split(strings.TrimSpace(p.readLog("all.log")), "\n")
	if len(all) != 5 {
		t.Fatalf("all.log has %d lines: %q", len(all), all)
	}
	lineRe := regexp.MustCompile(`^\d\d:\d\d:\d\d \x1b\[36m\[a\]\x1b\[0m (one|two|err|env=.*|\x1b\[31mred\x1b\[0m)$`)
	for _, l := range all {
		if !lineRe.MatchString(l) {
			t.Errorf("bad all.log line %q", l)
		}
	}
	if gi, _ := os.ReadFile(filepath.Join(p.dir, ".stackup", ".gitignore")); string(gi) != "*\n" {
		t.Errorf(".gitignore = %q", gi)
	}
}

func TestLogsCommandFilters(t *testing.T) {
	p := newProject(t, threeServices)
	p.up("grid")
	p.waitLog("all.log", "hello-c", 15*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "logs", "b", "c")
	cmd.Dir = p.dir
	out, _ := cmd.Output()
	got := stripANSI(string(out))
	if !strings.Contains(got, "[b] hello-b") || !strings.Contains(got, "[c] hello-c") || strings.Contains(got, "hello-a") {
		t.Errorf("logs b c = %q", got)
	}
	if out, err := p.stackup("logs", "ghost"); err == nil || !strings.Contains(out, `unknown service "ghost"`) {
		t.Errorf("logs ghost: %v %s", err, out)
	}
}

func TestDependsOnWaitsForPort(t *testing.T) {
	addr := freePort(t)
	p := newProject(t, fmt.Sprintf(`  db:
    cmd: sleep 60
    ready: tcp://%s
  app:
    cmd: echo app-started; sleep 30
    depends_on: [db]
`, addr))
	p.up("grid")
	p.waitLog("all.log", "[app] waiting for db…", 15*time.Second)
	time.Sleep(time.Second)
	if strings.Contains(p.readLog("all.log"), "app-started") {
		t.Fatal("app started before db was ready")
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	p.waitLog("all.log", "[app] app-started", 5*time.Second)
}

func TestStopLeavesNoSession(t *testing.T) {
	p := newProject(t, `  a:
    cmd: trap 'echo got-int; exit 0' INT; echo up-a; while true; do sleep 0.1; done
  b:
    cmd: echo up-b; sleep 60
`)
	p.up("tabs")
	p.waitLog("all.log", "up-a", 15*time.Second)
	p.waitLog("all.log", "up-b", 15*time.Second)
	start := time.Now()
	if out, err := p.stackup("stop"); err != nil {
		t.Fatalf("stop: %v %s", err, out)
	}
	if p.running() {
		t.Fatal("session still running after stop")
	}
	if elapsed := time.Since(start); elapsed > 8*time.Second {
		t.Errorf("stop took %v; Ctrl-C did not end the services", elapsed)
	}
	if !strings.Contains(p.readLog("all.log"), "got-int") {
		t.Errorf("service a never saw Ctrl-C:\n%s", p.readLog("all.log"))
	}
	if out, err := p.stackup("stop"); err == nil || !strings.Contains(out, "not running") {
		t.Errorf("second stop: %v %s", err, out)
	}
}

func TestRestartOneService(t *testing.T) {
	p := newProject(t, `  a:
    cmd: echo started-a; sleep 60
  b:
    cmd: echo started-b; sleep 60
`)
	p.up("grid")
	p.waitLog("all.log", "started-a", 15*time.Second)
	p.waitLog("all.log", "started-b", 15*time.Second)
	before := p.list("list-panes", "#{pane_id} #{@stackup_service}")

	if out, err := p.stackup("restart", "a"); err != nil {
		t.Fatalf("restart: %v %s", err, out)
	}
	deadline := time.Now().Add(15 * time.Second)
	for strings.Count(p.readLog("a.log"), "started-a") < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("a never restarted:\n%s", p.readLog("all.log"))
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !strings.Contains(p.readLog("a.log"), "[stackup] a stopped") {
		t.Errorf("a was not stopped first:\n%s", p.readLog("a.log"))
	}
	if n := strings.Count(p.readLog("b.log"), "started-b"); n != 1 {
		t.Errorf("b started %d times; it should be left alone", n)
	}
	if after := p.list("list-panes", "#{pane_id} #{@stackup_service}"); !slices.Equal(before, after) {
		t.Errorf("panes changed: %v -> %v", before, after)
	}
	if out, err := p.stackup("restart", "ghost"); err == nil || !strings.Contains(out, `unknown service "ghost"`) {
		t.Errorf("restart ghost: %v %s", err, out)
	}
}

func TestUpWhenRunningDoesNotRecreate(t *testing.T) {
	p := newProject(t, threeServices)
	p.up("grid")
	out, err := p.stackup("-l", "grid")
	if err != nil || !strings.Contains(out, "is running") {
		t.Fatalf("second up: %v %s", err, out)
	}
	if n := len(p.list("list-panes", "#{pane_id}")); n != 3 {
		t.Errorf("panes = %d", n)
	}
}

func TestBadConfigFailsClearly(t *testing.T) {
	p := newProject(t, "  a:\n    cmd: x\n    depends_on: [ghost]\n")
	out, err := p.stackup()
	if err == nil || !strings.Contains(out, `depends_on unknown service "ghost"`) {
		t.Errorf("got %v %s", err, out)
	}
	if p.running() {
		t.Error("session should not start")
	}
}
