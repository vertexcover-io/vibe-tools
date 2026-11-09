// AI-generated. See PROMPT.md for the prompts and model used.

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func serviceNames(c Config) []string {
	names := []string{}
	for _, s := range c.Services {
		names = append(names, s.Name)
	}
	return names
}

const sampleConfig = `
session: theo
services:
  cortex:
    dir: src
    cmd: python main.py
    env: { CONFIG_FILE: configs/local.ini }
    depends_on: [db]
  client:
    dir: horizon/client
    cmd: npm start
  db:
    cmd: cloud-sql-proxy x --port 3306
    ready: tcp://127.0.0.1:3306
`

func TestLoadConfigParsesInFileOrder(t *testing.T) {
	dir := t.TempDir()
	cfg, err := loadConfig([]string{writeFile(t, dir, "stackup.yaml", sampleConfig)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Session != "theo" {
		t.Errorf("session = %q", cfg.Session)
	}
	if cfg.Root != dir {
		t.Errorf("root = %q, want %q", cfg.Root, dir)
	}
	if got := serviceNames(cfg); !reflect.DeepEqual(got, []string{"cortex", "client", "db"}) {
		t.Errorf("order = %v", got)
	}
	cortex := cfg.Services[0]
	if cortex.Dir != filepath.Join(dir, "src") {
		t.Errorf("dir = %q", cortex.Dir)
	}
	if cortex.Env["CONFIG_FILE"] != "configs/local.ini" || !reflect.DeepEqual(cortex.DependsOn, []string{"db"}) {
		t.Errorf("cortex = %+v", cortex)
	}
	if cfg.Services[1].Dir != filepath.Join(dir, "horizon/client") {
		t.Errorf("client dir = %q", cfg.Services[1].Dir)
	}
	if cfg.Services[2].Dir != dir || cfg.Services[2].Ready != "tcp://127.0.0.1:3306" {
		t.Errorf("db = %+v", cfg.Services[2])
	}
}

func TestLoadConfigDefaultsSessionToFolderName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my.app")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig([]string{writeFile(t, dir, "stackup.yaml", "services:\n  a:\n    cmd: echo hi\n")})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Session != "my-app" {
		t.Errorf("session = %q", cfg.Session)
	}
}

func TestLoadConfigMergesLaterFiles(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "override")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	base := writeFile(t, dir, "stackup.yaml", `
services:
  a:
    dir: one
    cmd: echo a
    env: { X: "1", Y: "2" }
  b:
    cmd: echo b
    ready: tcp://127.0.0.1:1
`)
	over := writeFile(t, sub, "local.yaml", `
session: custom
services:
  c:
    cmd: echo c
  a:
    env: { Y: "3" }
    depends_on: [b]
  b:
    ready: http://127.0.0.1:2/health
`)
	cfg, err := loadConfig([]string{base, over})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Session != "custom" {
		t.Errorf("session = %q", cfg.Session)
	}
	if got := serviceNames(cfg); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("order = %v", got)
	}
	a := cfg.Services[0]
	if a.Cmd != "echo a" || a.Dir != filepath.Join(dir, "one") {
		t.Errorf("a lost base fields: %+v", a)
	}
	if !reflect.DeepEqual(a.Env, map[string]string{"X": "1", "Y": "3"}) {
		t.Errorf("env = %v", a.Env)
	}
	if !reflect.DeepEqual(a.DependsOn, []string{"b"}) {
		t.Errorf("depends_on = %v", a.DependsOn)
	}
	if cfg.Services[1].Ready != "http://127.0.0.1:2/health" || cfg.Services[1].Cmd != "echo b" {
		t.Errorf("b = %+v", cfg.Services[1])
	}
	if cfg.Services[2].Dir != dir {
		t.Errorf("c dir should be relative to first file: %q", cfg.Services[2].Dir)
	}
}

func TestLoadConfigErrors(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		"unknown top key":     {"sesion: x\nservices:\n  a:\n    cmd: x\n", `unknown key "sesion"`},
		"unknown service key": {"services:\n  a:\n    cmd: x\n    port: 1\n", `unknown key "port"`},
		"empty cmd":           {"services:\n  a:\n    cmd: \"  \"\n", `service "a": cmd is empty`},
		"missing cmd":         {"services:\n  a:\n    dir: x\n", `service "a": cmd is empty`},
		"unknown dep":         {"services:\n  a:\n    cmd: x\n    depends_on: [nope]\n", `service "a": depends_on unknown service "nope"`},
		"cycle":               {"services:\n  a:\n    cmd: x\n    depends_on: [b]\n  b:\n    cmd: x\n    depends_on: [c]\n  c:\n    cmd: x\n    depends_on: [a]\n", "dependency cycle: a -> b -> c -> a"},
		"self cycle":          {"services:\n  a:\n    cmd: x\n    depends_on: [a]\n", "dependency cycle: a -> a"},
		"bad ready scheme":    {"services:\n  a:\n    cmd: x\n    ready: ftp://x:1\n", `service "a": bad ready "ftp://x:1"`},
		"bad ready port":      {"services:\n  a:\n    cmd: x\n    ready: tcp://localhost\n", `service "a": bad ready "tcp://localhost"`},
		"no services":         {"session: x\n", "no services defined"},
		"bad yaml":            {"services: [\n", "yaml"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := loadConfig([]string{writeFile(t, t.TempDir(), "stackup.yaml", tc.body)})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestLoadConfigMissingFile(t *testing.T) {
	_, err := loadConfig([]string{filepath.Join(t.TempDir(), "nope.yaml")})
	if err == nil {
		t.Fatal("want error")
	}
}

func TestFindCycle(t *testing.T) {
	deps := map[string][]string{"a": {"b"}, "b": {}, "c": {"a", "b"}}
	if got := findCycle([]string{"a", "b", "c"}, deps); got != nil {
		t.Errorf("unexpected cycle %v", got)
	}
	deps["b"] = []string{"c"}
	if got := findCycle([]string{"a", "b", "c"}, deps); !reflect.DeepEqual(got, []string{"a", "b", "c", "a"}) {
		t.Errorf("cycle = %v", got)
	}
}
