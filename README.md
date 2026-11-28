# slotr

Editor-agnostic task runner with [pilot.nvim](https://github.com/pewpewnor/pilot.nvim)-style `{{placeholders}}`, a tiny task format, and an fzf picker for anything it can't resolve.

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

### Rex floating panel

How it works:

1. **Detection.** The rex launcher is usable only when `$REX_BLOCK` is set (Rex sets it for every shell running in a Rex pane) and `rex` is on `$PATH`. It is tried after nvim and before kitty. So it is only picked when slotr is started from a Rex pane *without* a terminal on stdin/stdout (an editor keybinding, a background job), or when forced with `--via rex`. Run `slotr doctor` to see the detection result.
2. **Finding the window.** slotr runs `rex block inspect $REX_BLOCK --json` and reads `block.window_id`. It does this on every launch because the pane can be moved to another tab or window.
3. **Opening the float.** slotr calls `rex api call -s $REX_BLOCK session.new_layer -` with a JSON payload on stdin: a new layer in that window with bounds `[0.06, 0.06, 0.8, 0.8]` (relative x, y, width, height), focused, containing a `com.superlogical.terminal.shell` block labelled `slotr`. Its command is slotr itself, re-invoked as `slotr run --via inline --pause [--file F] [--buffer-file TMP --rm-buffer] [task]`, with `cwd` set to the directory slotr was started in. Rex runs it through your login shell, so PATH comes from your profile. `interactive` must not be set: with it the pane exits immediately and the float vanishes.
4. **Inside the float.** The pane is a real terminal, so slotr runs inline: the fzf task and placeholder pickers work, the task runs, and `--pause` shows `[exit N] press enter to close` so output stays readable. An unsaved buffer passed via `--stdin` is written to a temp file and deleted after reading.

Use it:

```sh
slotr run --via rex                  # force the Rex float from a Rex pane
SLOTR_VIA=rex slotr run --file "$F"  # same, via env (useful in editor configs)
```

If the launch fails, `--via rex` reports the error; in auto mode slotr falls through to kitty, then to running inline if a terminal is attached.

Caveats: this follows the `session.new_layer` call used by the `tman` project. It was verified against Rex via `rex api describe session.new_layer` and `rex block types --json`; the payload may need adjusting for other Rex versions. Check `rex __internal skill` / `rex api --help` for the current API.

## Not verified here
The rex launcher follows the API used by tman (`rex api call … session.new_layer`) but was not run (rex is not installed on this machine). The nvim launcher was tested against a headless nvim (split fallback), not a snacks float.
