package main

import (
	"fmt"
	"os"
	"path/filepath"
)

const common = `# Tasks: "name" = "command". {{placeholders}} are resolved from --file / the picker.
# Builtins: file file_rel file_name file_stem file_ext dir dir_rel dir_name cwd cwd_name env.NAME
# Long form: ["name"] run = "..." ext = ["ext"] mode = "terminal|print|background"
`

var templates = []struct {
	marker string
	body   string
}{
	{"project.json", `exclude = ["build", "lib"]

[tasks]
"build all"   = "c3c build"
"run target"  = "c3c run {{target}}"
"test"        = "c3c compile-test"

["run file"]
run = "c3c compile-run {{file}}"
ext = ["c3"]

[placeholders.target]
sources = [
  { file_regex = '^\s*module\s+(\w+)', ext = ["c3"] },   # module of the current file
  { targets = "c3" },                                    # else pick from project.json
]
`},
	{"meson.build", `exclude = ["buildDir", "build", "subprojects"]

[tasks]
"configure"   = "meson setup buildDir --reconfigure"
"compile"     = "meson compile -C buildDir"
"run target"  = "meson compile -C buildDir && ./buildDir/{{target}}"

[placeholders.target]
targets = "meson"
`},
	{"Cargo.toml", `[tasks]
"build"       = "cargo build"
"test"        = "cargo test"
"run target"  = "cargo run --bin {{target}}"

[placeholders.target]
targets = "cargo"
`},
	{"build.zig", `[tasks]
"build"      = "zig build"
"run step"   = "zig build {{step}}"

["run file"]
run = "zig run {{file}}"
ext = ["zig"]

[placeholders.step]
targets = "zig"
`},
	{"CMakeLists.txt", `exclude = ["build"]

[tasks]
"configure"   = "cmake -S . -B build"
"build target" = "cmake --build build --target {{target}}"

[placeholders.target]
targets = "cmake"
`},
}

const odinTemplate = `[tasks]
"run package" = "odin run {{dir_rel}}"
"debug build" = "odin build {{dir_rel}} -debug"

["run file"]
run = "odin run {{file_rel}} -file"
ext = ["odin"]

["package name"]
run  = "echo {{package}}"
ext  = ["odin"]
mode = "print"

[placeholders.package]
file_regex = '^package\s+(\w+)'
`

func cmdInit() error {
	wd, _ := os.Getwd()
	path := filepath.Join(wd, "slotr.toml")
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	}
	body := `[tasks]
"hello" = "echo {{file_name}}"
`
	for _, t := range templates {
		if _, err := os.Stat(filepath.Join(wd, t.marker)); err == nil {
			body = t.body
			break
		}
	}
	if matches, _ := filepath.Glob(filepath.Join(wd, "*.odin")); len(matches) > 0 {
		body = odinTemplate
	} else if m, _ := filepath.Glob(filepath.Join(wd, "*", "*.odin")); len(m) > 0 {
		body = odinTemplate
	}
	if err := os.WriteFile(path, []byte(common+"\n"+body), 0o644); err != nil {
		return err
	}
	fmt.Println("created", path)
	return nil
}
