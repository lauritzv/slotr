// Package resolve turns placeholder names into values.
package resolve

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"slotr/internal/config"
	"slotr/internal/picker"
	"slotr/internal/template"
)

type Resolver struct {
	Cfg    *config.Config
	File   string // absolute path of the current file; "" when unknown
	Buffer []byte // unsaved contents of File; nil means read from disk
	Exts   []string
	// TaskExclude adds per-task folder excludes to the project-wide ones.
	TaskExclude []string
	Picker      picker.Picker

	cache map[string]result
	stack []string
}

type result struct {
	val string
	pre bool
}

func New(cfg *config.Config, p picker.Picker) *Resolver {
	return &Resolver{Cfg: cfg, Picker: p, cache: map[string]result{}}
}

// Set presets a placeholder value (from --set).
func (r *Resolver) Set(name, val string) { r.cache[name] = result{val: val} }

// Resolve satisfies template.Resolver.
func (r *Resolver) Resolve(name string) (string, bool, error) {
	if res, ok := r.cache[name]; ok {
		return res.val, res.pre, nil
	}
	for _, s := range r.stack {
		if s == name {
			return "", false, fmt.Errorf("placeholder cycle: %s -> %s", strings.Join(r.stack, " -> "), name)
		}
	}
	r.stack = append(r.stack, name)
	defer func() { r.stack = r.stack[:len(r.stack)-1] }()

	var res result
	var err error
	if ph, ok := r.Cfg.Placeholders[name]; ok {
		res, err = r.custom(name, ph)
	} else if v, ok, e := r.builtin(name); ok {
		res, err = result{val: v}, e
	} else {
		err = fmt.Errorf("unknown placeholder %q (surround with extra {} to escape it)", name)
	}
	if err != nil {
		return "", false, err
	}
	r.cache[name] = res
	return res.val, res.pre, nil
}

func (r *Resolver) builtin(name string) (string, bool, error) {
	root := r.Cfg.Root
	rel := func(p string) string {
		if x, err := filepath.Rel(root, p); err == nil {
			return x
		}
		return p
	}
	if strings.HasPrefix(name, "env.") {
		return os.Getenv(strings.TrimPrefix(name, "env.")), true, nil
	}
	switch name {
	case "cwd", "root":
		return root, true, nil
	case "cwd_name":
		return filepath.Base(root), true, nil
	}
	if !strings.HasPrefix(name, "file") && !strings.HasPrefix(name, "dir") {
		return "", false, nil
	}
	if name == "file" {
		if r.File != "" {
			return r.File, true, nil
		}
		f, err := r.pickFile()
		if err == nil {
			r.File = f // later file_regex sources read the picked file
		}
		return f, true, err
	}
	file, _, err := r.Resolve("file")
	if err != nil {
		return "", true, err
	}
	dir := filepath.Dir(file)
	base := filepath.Base(file)
	ext := strings.TrimPrefix(filepath.Ext(base), ".")
	switch name {
	case "file_rel":
		return rel(file), true, nil
	case "file_name":
		return base, true, nil
	case "file_stem":
		return strings.TrimSuffix(base, filepath.Ext(base)), true, nil
	case "file_ext":
		return ext, true, nil
	case "dir":
		return dir, true, nil
	case "dir_rel":
		return rel(dir), true, nil
	case "dir_name":
		return filepath.Base(dir), true, nil
	}
	return "", false, nil
}

func (r *Resolver) custom(name string, ph config.Placeholder) (result, error) {
	res, ok, err := r.trySources(name, ph)
	if ok || err != nil {
		return res, err
	}
	if ph.Default != "" {
		return result{val: ph.Default}, nil
	}
	// file_regex sources are skipped without a file: pick one and retry.
	if r.File == "" && hasFileRegex(ph) {
		if _, _, err := r.Resolve("file"); err != nil {
			return result{}, fmt.Errorf("placeholder %q: %w", name, err)
		}
		if res, ok, err := r.trySources(name, ph); ok || err != nil {
			return res, err
		}
	}
	return result{}, fmt.Errorf("could not resolve placeholder %q", name)
}

func hasFileRegex(ph config.Placeholder) bool {
	for _, s := range ph.Sources {
		if s.FileRegex != "" {
			return true
		}
	}
	return false
}

func (r *Resolver) trySources(name string, ph config.Placeholder) (result, bool, error) {
	for _, src := range ph.Sources {
		single, cands, err := r.source(src)
		if err != nil {
			return result{}, false, fmt.Errorf("placeholder %q: %w", name, err)
		}
		if single != "" {
			return result{val: single}, true, nil
		}
		switch len(cands) {
		case 0:
			continue
		case 1:
			return result{val: cands[0]}, true, nil
		}
		prompt := ph.Prompt
		if prompt == "" {
			prompt = name
		}
		sel, err := r.Picker.Pick(prompt, cands, ph.Multi)
		if err != nil {
			return result{}, false, fmt.Errorf("placeholder %q: %w", name, err)
		}
		if ph.Multi {
			q := make([]string, len(sel))
			for i, s := range sel {
				q[i] = template.ShellQuote(s)
			}
			return result{val: strings.Join(q, " "), pre: true}, true, nil
		}
		return result{val: sel[0]}, true, nil
	}
	return result{}, false, nil
}

// render expands placeholders inside a source definition string.
func (r *Resolver) render(s string, quote bool) (string, error) {
	return template.Render(s, func(n string) (string, bool, error) {
		v, pre, err := r.Resolve(n)
		return v, pre || !quote, err
	})
}

// source returns either a single value or a list of candidates.
func (r *Resolver) source(s config.Source) (single string, cands []string, err error) {
	switch {
	case s.Value != "":
		return s.Value, nil, nil
	case s.FileRegex != "":
		if r.File == "" || (len(s.Ext) > 0 && !MatchExt(r.File, s.Ext)) {
			return "", nil, nil
		}
		re, err := regexp.Compile(s.FileRegex)
		if err != nil {
			return "", nil, err
		}
		content := r.Buffer
		if content == nil {
			if content, err = os.ReadFile(r.File); err != nil {
				return "", nil, err
			}
		}
		lines := strings.Split(string(content), "\n")
		if len(lines) > 50 {
			lines = lines[:50]
		}
		for _, l := range lines {
			if m := re.FindStringSubmatch(l); m != nil {
				if len(m) > 1 {
					return m[1], nil, nil
				}
				return m[0], nil, nil
			}
		}
		return "", nil, nil
	case s.JSONKeys != "":
		spec, err := r.render(s.JSONKeys, false)
		if err != nil {
			return "", nil, err
		}
		file, path, _ := strings.Cut(spec, ":")
		b, err := os.ReadFile(filepath.Join(r.Cfg.Root, file))
		if err != nil {
			return "", nil, err
		}
		keys, err := jsonKeys(b, path)
		return "", keys, err
	case s.List != "":
		out, err := r.shell(s.List)
		return "", lines(out), err
	case s.Run != "":
		out, err := r.shell(s.Run)
		return strings.TrimSpace(out), nil, err
	case s.Targets != "":
		dir, err := r.render(s.Dir, false)
		if err != nil {
			return "", nil, err
		}
		t, err := providerTargets(r.Cfg.Root, s.Targets, dir)
		return "", t, err
	case s.PickFile || s.PickDir:
		exts := s.Ext
		if len(exts) == 0 {
			exts = r.Exts
		}
		items, err := r.walk(s.PickDir, exts)
		if err != nil {
			return "", nil, err
		}
		if len(items) == 0 {
			return "", nil, fmt.Errorf("no matching %s found under %s", map[bool]string{false: "files", true: "directories"}[s.PickDir], r.Cfg.Root)
		}
		if len(items) > 1 {
			prompt := map[bool]string{false: "file", true: "dir"}[s.PickDir]
			sel, err := r.Picker.Pick(prompt, items, false)
			if err != nil {
				return "", nil, err
			}
			items = sel
		}
		return filepath.Join(r.Cfg.Root, items[0]), nil, nil
	}
	return "", nil, nil
}

func (r *Resolver) shell(cmdline string) (string, error) {
	c, err := r.render(cmdline, true)
	if err != nil {
		return "", err
	}
	cmd := exec.Command("sh", "-c", c)
	cmd.Dir = r.Cfg.Root
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%q failed: %w: %s", c, err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// pickFile resolves the builtin "file" placeholder through the picker.
func (r *Resolver) pickFile() (string, error) {
	items, err := r.walk(false, r.Exts)
	if err != nil {
		return "", err
	}
	if len(items) == 0 {
		return "", fmt.Errorf("no %s files found under %s", extDesc(r.Exts), r.Cfg.Root)
	}
	if len(items) == 1 {
		return filepath.Join(r.Cfg.Root, items[0]), nil
	}
	sel, err := r.Picker.Pick("file", items, false)
	if err != nil {
		return "", err
	}
	return filepath.Join(r.Cfg.Root, sel[0]), nil
}

func extDesc(e []string) string {
	if len(e) == 0 {
		return "matching"
	}
	return "*." + strings.Join(e, "/*.")
}

// walk lists project files (or directories) relative to the root, honouring excludes and extensions.
func (r *Resolver) walk(dirs bool, exts []string) ([]string, error) {
	root := r.Cfg.Root
	patterns := []string{".git", "node_modules"}
	patterns = append(patterns, r.Cfg.Exclude...)
	patterns = append(patterns, r.TaskExclude...)
	excluded := func(rel, name string) bool {
		for _, p := range patterns {
			p = filepath.Clean(p)
			if p == rel {
				return true
			}
			if ok, _ := filepath.Match(p, rel); ok {
				return true
			}
			if ok, _ := filepath.Match(p, name); ok {
				return true
			}
		}
		return false
	}
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() {
			if rel != "." && excluded(rel, d.Name()) {
				return filepath.SkipDir
			}
			if dirs {
				out = append(out, rel)
			}
			return nil
		}
		if !dirs && (len(exts) == 0 || MatchExt(p, exts)) {
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// MatchExt reports whether path has one of the extensions (no dot).
func MatchExt(path string, exts []string) bool {
	if len(exts) == 0 {
		return true
	}
	e := strings.TrimPrefix(filepath.Ext(path), ".")
	for _, x := range exts {
		if x == e {
			return true
		}
	}
	return false
}
