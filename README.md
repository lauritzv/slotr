# slotr

Editor-agnostic task runner with pilot.nvim-style `{{placeholders}}`, a tiny task format, and an fzf picker for anything it can't resolve.

```sh
go build -o bin/slotr ./cmd/slotr     # needs fzf at runtime
slotr init            # scaffold slotr.toml (c3, meson, cargo, zig, cmake, odin detected)
slotr                 # pick a task, resolve placeholders, run
slotr run "run file" --file src/main.c
slotr doctor          # what was detected (config, fzf, panel launchers)
```

## Task file

`slotr.toml` (or `.slotr/tasks.toml`), found by walking up from the file's directory (or cwd). `~/.config/slotr/config.toml` is merged underneath. Tasks run in the project root.

```toml
exclude = ["build", "lib/vendor", "gen*"]   # hidden from all file/dir pickers (.git, node_modules always); paths or globs

[tasks]
"build all"  = "c3c build"            # one line per task
"run target" = "c3c run {{target}}"

["run file"]                          # long form, only when options are needed
run  = "c3c compile-run {{file}}"
ext  = ["c3"]                         # file picker only offers *.c3; task hidden for other files
mode = "terminal"                     # terminal (default) | print | background
exclude = ["tests"]                   # extra folders hidden from this task's pickers only
```

### Placeholders

Builtins: `file file_rel file_name file_stem file_ext dir dir_rel dir_name cwd cwd_name root env.NAME`.
`dir*`/`file*` come from `--file`/`$CURRENT_FILE`; if absent, an fzf file picker (filtered by the task's `ext`) is shown.
Values are shell-quoted; `{{x|raw}}` disables that; `{{{x}}}` is a literal `{{x}}`.

Custom placeholders: an ordered `sources` chain, the first source that yields a value wins; several candidates open fzf.

| source | yields | meaning |
|---|---|---|
| `file_regex = '...'` | value | first capture group on the first 50 lines of the current file (uses the unsaved buffer if passed); skipped without a file. `ext` limits it |
| `json_keys = "project.json:targets"` | list | keys of a JSON(C) object, or items of a string array |
| `targets = "c3\|meson\|cmake\|cargo\|zig"` | list | build targets (`dir` sets the build dir) |
| `list = "cmd"` / `run = "cmd"` | list / value | shell output (placeholders allowed inside) |
| `pick_file = ["ext"]` / `pick_dir = true` | value | fzf over the project |
| `value = "x"` | value | literal |

Extras: `default`, `prompt`, `multi = true` (multi-select). A table without `sources` is a single source:

```toml
[placeholders.package]
file_regex = '^package\s+(\w+)'

[placeholders.target]
sources = [ { file_regex = '^\s*module\s+(\w+)', ext = ["c3"] }, { targets = "c3" } ]
```

## Input and launching

`--file PATH`, `--stdin` (unsaved buffer of `--file`), `--buffer-file`, `--set NAME=VALUE`.

With a terminal, slotr runs inline. Without one (editor job, keybinding) it opens itself in the first usable panel: **nvim** (snacks float, via `$NVIM`) → **rex** (floating layer, via `$REX_BLOCK`) → **kitty** (dock, via a live remote-control socket) → error. Force with `--via nvim|rex|kitty|inline|panel` or `$SLOTR_VIA`. Panels pause on "press enter to close".

See `integration/` for the nvim keymap, kitty mapping and Zed tasks (`integration/zed/`: the active file comes from `$ZED_FILE` via `CURRENT_FILE`, saved first with `"save": "current"`), and `integration/examples/` for ports of the Justfile/pilot.json setups.

## Not verified here
The rex launcher follows the API used by tman (`rex api call … session.new_layer`) but was not run (rex is not installed on this machine). The nvim launcher was tested against a headless nvim (split fallback), not a snacks float.
