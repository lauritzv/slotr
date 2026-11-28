// Package config loads slotr task files.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type Task struct {
	Name string
	Run  string
	Ext  []string // acceptable file extensions (no dot); empty = any
	Mode string   // terminal (default) | print | background
	// Exclude lists extra folders hidden from this task's pickers, on top of the project-wide exclude.
	Exclude []string
}

// Source is one step in a placeholder's resolution chain; exactly one kind field is set.
type Source struct {
	FileRegex string   // regex over the current file; first capture group is the value
	JSONKeys  string   // "file.json:path.to.object" -> keys (or string array items)
	List      string   // shell command, one candidate per line
	Run       string   // shell command, single value
	Value     string   // literal
	Targets   string   // provider: c3 | meson | cmake | cargo | zig
	Dir       string   // build dir for target providers
	PickFile  bool     // pick a project file
	PickDir   bool     // pick a project directory
	Ext       []string // restricts file_regex/pick_file to these extensions
}

type Placeholder struct {
	Sources []Source
	Default string
	Prompt  string
	Multi   bool
}

type Config struct {
	Root         string
	Files        []string
	Exclude      []string
	Tasks        []Task
	Placeholders map[string]Placeholder
}

func (c *Config) Task(name string) (Task, bool) {
	for _, t := range c.Tasks {
		if t.Name == name {
			return t, true
		}
	}
	return Task{}, false
}

var projectFiles = []string{"slotr.toml", ".slotr/tasks.toml"}

// FindProject walks up from dir looking for a project task file.
func FindProject(dir string) (root, file string) {
	for d := dir; ; d = filepath.Dir(d) {
		for _, f := range projectFiles {
			p := filepath.Join(d, f)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return d, p
			}
		}
		if filepath.Dir(d) == d {
			return "", ""
		}
	}
}

func GlobalFile() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "slotr", "config.toml")
}

// Load reads the global config (if any) and the project config found from dir; project entries override global ones.
func Load(dir string) (*Config, error) {
	cfg := &Config{Root: dir, Placeholders: map[string]Placeholder{}}
	if g := GlobalFile(); fileExists(g) {
		if err := cfg.merge(g); err != nil {
			return nil, err
		}
	}
	if root, file := FindProject(dir); file != "" {
		cfg.Root = root
		if err := cfg.merge(file); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

var reserved = map[string]bool{"tasks": true, "placeholders": true, "exclude": true}

func (c *Config) merge(path string) error {
	var raw map[string]any
	md, err := toml.DecodeFile(path, &raw)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	c.Files = append(c.Files, path)

	if ex, err := strList(raw["exclude"]); err != nil {
		return fmt.Errorf("%s: exclude: %w", path, err)
	} else if ex != nil {
		c.Exclude = ex
	}

	// Document order of task names: [tasks] entries and top-level long-form tables.
	for _, key := range md.Keys() {
		var name string
		var val any
		switch {
		case len(key) == 2 && key[0] == "tasks":
			name = key[1]
			val = raw["tasks"].(map[string]any)[name]
		case len(key) == 1 && !reserved[key[0]]:
			name, val = key[0], raw[key[0]]
		default:
			continue
		}
		t, err := parseTask(name, val)
		if err != nil {
			return fmt.Errorf("%s: task %q: %w", path, name, err)
		}
		c.setTask(t)
	}

	if ph, ok := raw["placeholders"].(map[string]any); ok {
		for name, v := range ph {
			p, err := parsePlaceholder(v)
			if err != nil {
				return fmt.Errorf("%s: placeholder %q: %w", path, name, err)
			}
			c.Placeholders[name] = p
		}
	}
	return nil
}

func (c *Config) setTask(t Task) {
	for i := range c.Tasks {
		if c.Tasks[i].Name == t.Name {
			c.Tasks[i] = t
			return
		}
	}
	c.Tasks = append(c.Tasks, t)
}

func parseTask(name string, v any) (Task, error) {
	switch x := v.(type) {
	case string:
		return Task{Name: name, Run: x}, nil
	case map[string]any:
		t := Task{Name: name}
		t.Run, _ = x["run"].(string)
		t.Mode, _ = x["mode"].(string)
		if t.Run == "" {
			return t, fmt.Errorf("missing 'run'")
		}
		switch t.Mode {
		case "", "terminal", "print", "background":
		default:
			return t, fmt.Errorf("unknown mode %q", t.Mode)
		}
		ext, err := strList(x["ext"])
		if err != nil {
			return t, fmt.Errorf("ext: %w", err)
		}
		t.Ext = normExt(ext)
		if t.Exclude, err = strList(x["exclude"]); err != nil {
			return t, fmt.Errorf("exclude: %w", err)
		}
		return t, nil
	}
	return Task{}, fmt.Errorf("must be a string or a table")
}

func parsePlaceholder(v any) (Placeholder, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return Placeholder{}, fmt.Errorf("must be a table")
	}
	p := Placeholder{}
	p.Default, _ = m["default"].(string)
	p.Prompt, _ = m["prompt"].(string)
	p.Multi, _ = m["multi"].(bool)
	if list, ok := m["sources"].([]map[string]any); ok {
		for _, sm := range list {
			s, err := parseSource(sm)
			if err != nil {
				return p, err
			}
			p.Sources = append(p.Sources, s)
		}
		return p, nil
	}
	if list, ok := m["sources"].([]any); ok {
		for _, e := range list {
			sm, ok := e.(map[string]any)
			if !ok {
				return p, fmt.Errorf("sources entries must be tables")
			}
			s, err := parseSource(sm)
			if err != nil {
				return p, err
			}
			p.Sources = append(p.Sources, s)
		}
		return p, nil
	}
	// Shorthand: the placeholder table itself is a single source.
	s, err := parseSource(m)
	if err != nil {
		return p, err
	}
	p.Sources = []Source{s}
	return p, nil
}

func parseSource(m map[string]any) (Source, error) {
	var s Source
	n := 0
	str := func(key string, dst *string) {
		if v, ok := m[key].(string); ok {
			*dst = v
			n++
		}
	}
	str("file_regex", &s.FileRegex)
	str("json_keys", &s.JSONKeys)
	str("list", &s.List)
	str("run", &s.Run)
	str("value", &s.Value)
	str("targets", &s.Targets)
	s.Dir, _ = m["dir"].(string)

	if v, ok := m["pick_file"]; ok {
		n++
		s.PickFile = true
		if l, err := strList(v); err == nil {
			s.Ext = normExt(l)
		}
	}
	if b, _ := m["pick_dir"].(bool); b {
		n++
		s.PickDir = true
	}
	if l, err := strList(m["ext"]); err != nil {
		return s, fmt.Errorf("ext: %w", err)
	} else if l != nil {
		s.Ext = normExt(l)
	}
	if n != 1 {
		return s, fmt.Errorf("a source needs exactly one of file_regex, json_keys, list, run, value, targets, pick_file, pick_dir")
	}
	return s, nil
}

func strList(v any) ([]string, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		return []string{x}, nil
	case []string:
		return x, nil
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			s, ok := e.(string)
			if !ok {
				return nil, fmt.Errorf("expected a list of strings")
			}
			out = append(out, s)
		}
		return out, nil
	case bool:
		return nil, nil
	}
	return nil, fmt.Errorf("expected a string or a list of strings")
}

func normExt(in []string) []string {
	var out []string
	for _, e := range in {
		if e = strings.TrimPrefix(e, "."); e != "" {
			out = append(out, e)
		}
	}
	return out
}
