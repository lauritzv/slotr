package resolve

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func runIn(root, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = root
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func firstDir(root string, explicit string, marker string, candidates ...string) string {
	if explicit != "" {
		return explicit
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(root, c, marker)); err == nil {
			return c
		}
	}
	return candidates[0]
}

// providerTargets lists build targets of a project using the named provider.
func providerTargets(root, provider, dir string) ([]string, error) {
	switch provider {
	case "c3":
		b, err := os.ReadFile(filepath.Join(root, "project.json"))
		if err != nil {
			return nil, err
		}
		return jsonKeys(b, "targets")
	case "meson":
		d := firstDir(root, dir, "meson-info", "buildDir", "build", "builddir")
		out, err := runIn(root, "meson", "introspect", d, "--targets")
		if err != nil {
			return nil, err
		}
		var ts []struct{ Name, Type string }
		if err := json.Unmarshal(out, &ts); err != nil {
			return nil, err
		}
		var exes, all []string
		for _, t := range ts {
			all = append(all, t.Name)
			if t.Type == "executable" {
				exes = append(exes, t.Name)
			}
		}
		if len(exes) > 0 {
			return sortedUnique(exes), nil
		}
		return sortedUnique(all), nil
	case "cmake":
		d := firstDir(root, dir, "CMakeCache.txt", "build", "buildDir", "cmake-build-debug")
		out, err := runIn(root, "cmake", "--build", d, "--target", "help")
		if err != nil {
			return nil, err
		}
		skip := map[string]bool{"all": true, "clean": true, "help": true, "edit_cache": true,
			"rebuild_cache": true, "install": true, "list_install_components": true, "depend": true}
		var names []string
		for _, l := range strings.Split(string(out), "\n") {
			if f := strings.Fields(l); len(f) >= 2 && f[0] == "..." && !skip[f[1]] && !strings.HasPrefix(f[1], "install/") {
				names = append(names, f[1])
			}
		}
		return sortedUnique(names), nil
	case "cargo":
		out, err := runIn(root, "cargo", "metadata", "--no-deps", "--format-version", "1")
		if err != nil {
			return nil, err
		}
		var md struct {
			Packages []struct {
				Targets []struct {
					Name string
					Kind []string
				}
			}
		}
		if err := json.Unmarshal(out, &md); err != nil {
			return nil, err
		}
		var names []string
		for _, p := range md.Packages {
			for _, t := range p.Targets {
				for _, k := range t.Kind {
					if k == "bin" || k == "example" {
						names = append(names, t.Name)
					}
				}
			}
		}
		return sortedUnique(names), nil
	case "zig":
		out, err := runIn(root, "zig", "build", "-l")
		if err != nil {
			return nil, err
		}
		var names []string
		for _, l := range strings.Split(string(out), "\n") {
			if f := strings.Fields(l); len(f) > 0 {
				names = append(names, f[0])
			}
		}
		return names, nil
	}
	return nil, fmt.Errorf("unknown target provider %q (c3, meson, cmake, cargo, zig)", provider)
}
