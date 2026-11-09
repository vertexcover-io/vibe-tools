// AI-generated. See PROMPT.md for the prompts and model used.

package main

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

type Service struct {
	Name      string
	Dir       string
	Cmd       string
	Env       map[string]string
	DependsOn []string
	Ready     string
}

type Config struct {
	Session  string
	Root     string
	Files    []string
	Services []Service
}

type rawService struct {
	Dir       *string           `yaml:"dir"`
	Cmd       *string           `yaml:"cmd"`
	Env       map[string]string `yaml:"env"`
	DependsOn *[]string         `yaml:"depends_on"`
	Ready     *string           `yaml:"ready"`
}

type namedService struct {
	name string
	raw  rawService
}

type rawFile struct {
	session  string
	services []namedService
}

var (
	topKeys     = []string{"session", "services"}
	serviceKeys = []string{"dir", "cmd", "env", "depends_on", "ready"}
)

func (c Config) service(name string) (Service, bool) {
	i := slices.IndexFunc(c.Services, func(s Service) bool { return s.Name == name })
	if i < 0 {
		return Service{}, false
	}
	return c.Services[i], true
}

func (c Config) logDir() string {
	return filepath.Join(c.Root, ".stackup", "logs")
}

func loadConfig(paths []string) (Config, error) {
	abs := make([]string, 0, len(paths))
	files := make([]rawFile, 0, len(paths))
	for _, p := range paths {
		a, err := filepath.Abs(p)
		if err != nil {
			return Config{}, err
		}
		f, err := parseFile(a)
		if err != nil {
			return Config{}, err
		}
		abs = append(abs, a)
		files = append(files, f)
	}
	cfg := buildConfig(filepath.Dir(abs[0]), files)
	cfg.Files = abs
	return cfg, validate(cfg)
}

func parseFile(path string) (rawFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return rawFile{}, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return rawFile{}, fmt.Errorf("%s: %w", path, err)
	}
	if len(doc.Content) == 0 {
		return rawFile{}, nil
	}
	f, err := parseTop(doc.Content[0])
	if err != nil {
		return rawFile{}, fmt.Errorf("%s:%w", path, err)
	}
	return f, nil
}

func parseTop(root *yaml.Node) (rawFile, error) {
	if err := checkMapping(root, topKeys); err != nil {
		return rawFile{}, err
	}
	var f rawFile
	for i := 0; i < len(root.Content); i += 2 {
		key, val := root.Content[i], root.Content[i+1]
		switch key.Value {
		case "session":
			if err := val.Decode(&f.session); err != nil {
				return rawFile{}, lineErr(val, err.Error())
			}
		case "services":
			services, err := parseServices(val)
			if err != nil {
				return rawFile{}, err
			}
			f.services = services
		}
	}
	return f, nil
}

func parseServices(node *yaml.Node) ([]namedService, error) {
	if err := checkMapping(node, nil); err != nil {
		return nil, err
	}
	services := make([]namedService, 0, len(node.Content)/2)
	for i := 0; i < len(node.Content); i += 2 {
		name, val := node.Content[i].Value, node.Content[i+1]
		if err := checkMapping(val, serviceKeys); err != nil {
			return nil, err
		}
		var rs rawService
		if err := val.Decode(&rs); err != nil {
			return nil, lineErr(val, fmt.Sprintf("service %q: %v", name, err))
		}
		services = append(services, namedService{name, rs})
	}
	return services, nil
}

func checkMapping(node *yaml.Node, allowed []string) error {
	if node.Kind != yaml.MappingNode {
		return lineErr(node, "expected a mapping")
	}
	if allowed == nil {
		return nil
	}
	for i := 0; i < len(node.Content); i += 2 {
		k := node.Content[i]
		if !slices.Contains(allowed, k.Value) {
			return lineErr(k, fmt.Sprintf("unknown key %q (allowed: %s)", k.Value, strings.Join(allowed, ", ")))
		}
	}
	return nil
}

func lineErr(node *yaml.Node, msg string) error {
	return fmt.Errorf("%d: %s", node.Line, msg)
}

func buildConfig(root string, files []rawFile) Config {
	session := ""
	order := []string{}
	merged := map[string]rawService{}
	for _, f := range files {
		if f.session != "" {
			session = f.session
		}
		for _, s := range f.services {
			prev, seen := merged[s.name]
			if !seen {
				order = append(order, s.name)
			}
			merged[s.name] = mergeService(prev, s.raw)
		}
	}
	if session == "" {
		session = filepath.Base(root)
	}
	services := make([]Service, 0, len(order))
	for _, name := range order {
		services = append(services, resolveService(root, name, merged[name]))
	}
	return Config{Session: sanitizeSession(session), Root: root, Services: services}
}

func mergeService(base, over rawService) rawService {
	out := base
	if over.Dir != nil {
		out.Dir = over.Dir
	}
	if over.Cmd != nil {
		out.Cmd = over.Cmd
	}
	if over.DependsOn != nil {
		out.DependsOn = over.DependsOn
	}
	if over.Ready != nil {
		out.Ready = over.Ready
	}
	if over.Env != nil {
		env := map[string]string{}
		for k, v := range base.Env {
			env[k] = v
		}
		for k, v := range over.Env {
			env[k] = v
		}
		out.Env = env
	}
	return out
}

func resolveService(root, name string, rs rawService) Service {
	dir := root
	if rs.Dir != nil && filepath.IsAbs(*rs.Dir) {
		dir = *rs.Dir
	} else if rs.Dir != nil {
		dir = filepath.Join(root, *rs.Dir)
	}
	return Service{
		Name:      name,
		Dir:       dir,
		Cmd:       deref(rs.Cmd),
		Env:       rs.Env,
		DependsOn: derefSlice(rs.DependsOn),
		Ready:     deref(rs.Ready),
	}
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefSlice(p *[]string) []string {
	if p == nil {
		return nil
	}
	return *p
}

func sanitizeSession(s string) string {
	return strings.NewReplacer(".", "-", ":", "-").Replace(s)
}

func validate(c Config) error {
	if len(c.Services) == 0 {
		return errors.New("no services defined")
	}
	deps := map[string][]string{}
	names := make([]string, 0, len(c.Services))
	for _, s := range c.Services {
		if err := validateService(c, s); err != nil {
			return err
		}
		deps[s.Name] = s.DependsOn
		names = append(names, s.Name)
	}
	if cycle := findCycle(names, deps); cycle != nil {
		return fmt.Errorf("dependency cycle: %s", strings.Join(cycle, " -> "))
	}
	return nil
}

func validateService(c Config, s Service) error {
	if strings.TrimSpace(s.Cmd) == "" {
		return fmt.Errorf("service %q: cmd is empty", s.Name)
	}
	for _, d := range s.DependsOn {
		if _, ok := c.service(d); !ok {
			return fmt.Errorf("service %q: depends_on unknown service %q", s.Name, d)
		}
	}
	if s.Ready != "" && validateReady(s.Ready) != nil {
		return fmt.Errorf("service %q: bad ready %q: %v (want tcp://HOST:PORT or http(s)://…)", s.Name, s.Ready, validateReady(s.Ready))
	}
	return nil
}

func validateReady(s string) error {
	u, err := url.Parse(s)
	if err != nil {
		return err
	}
	switch u.Scheme {
	case "tcp":
		_, port, err := net.SplitHostPort(u.Host)
		if err != nil || port == "" {
			return errors.New("tcp needs HOST:PORT")
		}
		return nil
	case "http", "https":
		if u.Host == "" {
			return errors.New("missing host")
		}
		return nil
	}
	return fmt.Errorf("unsupported scheme %q", u.Scheme)
}

func findCycle(order []string, deps map[string][]string) []string {
	const (
		visiting = iota + 1
		done
	)
	state := map[string]int{}
	var path []string
	var visit func(n string) []string
	visit = func(n string) []string {
		switch state[n] {
		case done:
			return nil
		case visiting:
			start := slices.Index(path, n)
			return append(slices.Clone(path[start:]), n)
		}
		state[n] = visiting
		path = append(path, n)
		for _, d := range deps[n] {
			if c := visit(d); c != nil {
				return c
			}
		}
		path = path[:len(path)-1]
		state[n] = done
		return nil
	}
	for _, n := range order {
		if c := visit(n); c != nil {
			return c
		}
	}
	return nil
}
