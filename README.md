# slotr

Editor-agnostic task runner with [pilot.nvim](https://github.com/pewpewnor/pilot.nvim)-style `{{placeholders}}`, a tiny task format, and an fzf picker for anything it can't resolve.

## Install

Requirements:

- **Go** (see `go` in `go.mod`) to build. Go dependencies (only `github.com/BurntSushi/toml`) are fetched automatically on build.
- **fzf** at runtime for the pickers: `brew install fzf` (macOS) or your package manager.
- Optional: `kitten` (kitty), `rex`, or nvim with snacks, only for the panel launchers.

Build and put it on your `PATH`:

```sh
git clone https://github.com/lauritzv/slotr.git && cd slotr
go mod download                         # optional; go build does this too
go build -o bin/slotr ./cmd/slotr

# symlink (rebuilding updates the installed binary) ...
mkdir -p ~/.local/bin
ln -sf "$PWD/bin/slotr" ~/.local/bin/slotr
# ... or copy
install -m 755 bin/slotr ~/.local/bin/slotr
```

Make sure `~/.local/bin` is on `PATH` (e.g. `export PATH="$HOME/.local/bin:$PATH"` in your shell profile), or use `/usr/local/bin` with `sudo`. Alternatively `go install ./cmd/slotr` installs to `$(go env GOPATH)/bin`. Editors and kitty/Rex panels start with their own environment, so the directory must be on the `PATH` they see (a login-shell profile is best). Verify with `slotr doctor`.

## Usage

```sh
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

### Task modes

`mode` in the long task form controls how the command runs:

| mode | explanation |
|---|---|
| `terminal` (default) | echoes the command (dimmed `$ cmd` on stderr), runs it attached to the terminal, waits and returns its exit code |
| `print` | like `terminal` but without the echoed `$ cmd` line, for quiet tasks whose output is used directly (e.g. `echo {{file_stem}}`) |
| `background` | starts the command with no stdin and returns immediately without waiting and without the exit code, so use it for GUI/launcher commands (stdout/stderr still go to the terminal) |

### Placeholders

Use placeholders in a task as `{{name}}`. Built-in placeholders:

| placeholder | explanation |
|---|---|
| `{{file}}` | absolute path of the current file (`--file`, `$CURRENT_FILE`, or picked with fzf) |
| `{{file_rel}}` | file path relative to the project root |
| `{{file_name}}` | file name with extension (`main.c`) |
| `{{file_stem}}` | file name without extension (`main`) |
| `{{file_ext}}` | extension without the dot (`c`) |
| `{{dir}}` | absolute directory of the file |
| `{{dir_rel}}` | directory of the file relative to the project root |
| `{{dir_name}}` | name of the file's directory only |
| `{{cwd}}` / `{{root}}` | project root (where `slotr.toml` was found); tasks run here |
| `{{cwd_name}}` | name of the project root directory |
| `{{env.NAME}}` | value of environment variable `NAME` (empty if unset) |

`file*` and `dir*` use the file passed by the editor; if there is none, an fzf file picker (filtered by the task's `ext`) opens.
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

### Creating a custom placeholder

Any `{{name}}` that is not built in must be defined under `[placeholders.name]` in the project's `slotr.toml`.

1. **Use it in a task.** Example: a .NET solution with several projects.

   ```toml
   [tasks]
   "run project"  = "dotnet run --project {{project}}"
   "test project" = "dotnet test {{project}}"
   ```

2. **Define where its value comes from.** Add a `[placeholders.project]` table with one or more sources. Sources are tried in order; the first that yields a value wins. If a source yields several candidates, an fzf picker opens; if none yields anything, `default` is used.

   ```toml
   [placeholders.project]
   prompt = "Project"
   list = "find . -name '*.csproj' -not -path '*/obj/*' -not -path '*/bin/*'"
   ```

   `slotr` lists every `.csproj`, you pick one, and `dotnet run --project ./Api/Api.csproj` runs. A single match is used without asking.

   Django is the same idea: pick an app and a management command from lists.

   ```toml
   [tasks]
   "manage"   = "python manage.py {{command}}"
   "test app" = "python manage.py test {{app}}"

   [placeholders.app]
   list = "find . -name apps.py -not -path './.venv/*' -exec dirname {} \\; | sed 's|^\\./||'"
   multi = true                      # tab-select several apps; they are passed space-separated

   [placeholders.command]
   list = "printf '%s\\n' runserver migrate makemigrations shell test"
   ```

3. **Pick the source type:** `file_regex` (parse the current buffer), `json_keys` (keys from a JSON file), `targets` (build targets from c3/meson/cmake/cargo/zig), `list`/`run` (shell output), `pick_file`/`pick_dir` (fzf over the project), `value` (literal). See the table above.
4. **Options:** `default`, `prompt`, `multi = true` for multi-select (values are joined with spaces).
5. **Test it** without an editor: `slotr run "run project"`, or bare `slotr` to be asked. Use `--set project=./Api/Api.csproj` to override a value non-interactively. `slotr doctor` shows what was detected.

Placeholders can also be defined once in `~/.config/slotr/config.toml` to share across projects; a project definition with the same name overrides it.

## Input and launching

`--file PATH`, `--stdin` (unsaved buffer of `--file`), `--buffer-file`, `--set NAME=VALUE`.

With a terminal, slotr runs inline. Without one (editor job, keybinding) it opens itself in the first usable panel: **nvim** (snacks float, via `$NVIM`) → **rex** (floating layer, via `$REX_BLOCK`) → **kitty** (dock, via a live remote-control socket) → error. Force with `--via nvim|rex|kitty|inline|panel` or `$SLOTR_VIA`. Panels pause on "press enter to close".

See [Integrations](#integrations) for kitty, nvim and Zed, and `integration/examples/` for ports of the Justfile/pilot.json setups.

## Shell completion

`slotr <TAB>` and `slotr run <TAB>` complete the **tasks of the current project** (read live from `slotr.toml`, filtered by `--file` when given), plus subcommands and flags. Outside a project only the subcommands and flags are offered.

```sh
# zsh: add to ~/.zshrc after compinit
eval "$(slotr completions zsh)"
# bash: add to ~/.bashrc
eval "$(slotr completions bash)"
# fish
slotr completions fish > ~/.config/fish/completions/slotr.fish
```

Task names containing spaces are escaped for you. The scripts call `slotr list --names`, which you can also use in your own tooling.

## Integrations

All integrations follow one contract: pass the active file with `--file`, optionally the unsaved buffer with `--stdin`, and let slotr resolve the rest with its pickers. Files are in `integration/`.

### Kitty (docked panel)

Two ways to use kitty; both open a dock at the bottom of the OS window, so your editor stays visible above it.

**1. Keybinding (works anywhere in kitty).** Add to `kitty.conf`; copy it from `integration/kitty.conf`:

```conf
map kitty_mod+j launch --type=window-dock --dock-edge=bottom --dock-size=40% --cwd=current --copy-env slotr run --via inline --pause
```

- `--cwd=current` starts the dock in the focused window's directory, so slotr finds the right `slotr.toml`.
- `--copy-env` copies the focused window's environment (including `PATH`). If slotr is not found, use a login shell or set `PATH` explicitly: `launch ... bash -lc 'slotr run --via inline --pause'`.
- The dock is a real terminal, so slotr runs inline: pick a task (the preview pane shows its template), answer placeholder pickers, the task runs, and `--pause` waits for Enter before the dock closes.
- Without a file the file picker opens (filtered by the task's `ext`); the `current file` is not known to kitty.

**2. Launched from another program (automatic).** When slotr runs without a terminal (editor job, script) and no nvim/rex is detected, it docks itself through remote control. Requirements in `kitty.conf`:

```conf
allow_remote_control socket-only
listen_on unix:/tmp/kitty
```

`kitten` must be on `PATH`. slotr uses `$KITTY_LISTEN_ON`, or falls back to the newest live `/tmp/kitty*` socket. It launches `kitten @ launch --type=window-dock --dock-edge=bottom --dock-size=40% --copy-env --cwd=<cwd>` and falls back to `--type=overlay` on stock kitty (which has no `window-dock`). Force it with `--via kitty`; check with `slotr doctor`.

Workflow: press the key, choose a task, (choose a file), watch output, press Enter to close.

### Neovim

`integration/nvim.lua` needs no plugin. Copy it into your config (e.g. `lua/config/slotr.lua` and `require("config.slotr")`, or paste into `keymaps.lua`):

```lua
vim.keymap.set("n", "<leader>Rr", function() run() end, { desc = "slotr: pick task" })
```

What it does: runs `slotr run [task] --file <buffer path> --stdin` with the **unsaved buffer** on stdin, in `vim.fn.getcwd()`. slotr has no terminal there, so it picks a panel itself: because `$NVIM` is set in nvim, it opens a snacks terminal float inside this nvim (falls back to a split if snacks is missing). Unsaved edits are therefore used by `file_regex` sources (e.g. `package` from the buffer) and the temp copy is deleted afterwards. Bind a specific task with `run("run file")`. Non-zero exits from slotr itself show as a notification. Requires `slotr` on nvim's `PATH`.

### Zed

Zed tasks run in the integrated terminal (a real TTY), so slotr runs inline there.

1. Copy `integration/zed/tasks.json` to `~/.config/zed/tasks.json` (all projects) or `<project>/.zed/tasks.json`.
2. Merge `integration/zed/keymap.json` into `~/.config/zed/keymap.json`.
3. Use `alt-r` to run the `slotr` task for the active file, or `alt-shift-r` for `slotr: pick file` (ignores the open file and always asks).

How the buffer is fed: Zed cannot pipe a buffer over stdin, so the task sets `CURRENT_FILE=${ZED_FILE:}` (slotr reads `$CURRENT_FILE` when `--file` is absent) and uses `"save": "current"` so the file on disk is up to date. `${ZED_FILE:}` is empty when no file is open, then slotr falls back to its picker. `reevaluate_context` in the keymap re-reads the file on each run. Zed's task terminal is reused (`use_new_terminal: false`); use the task's `reveal` and `allow_concurrent_runs` options to adjust. This integration is untested in a live Zed.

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

Caveats: the payload matches the schemas from `rex api describe session.new_layer` and `rex block types --json` and was run against a real Rex; it may need adjusting for other Rex versions. Check `rex __internal skill` / `rex api --help` for the current API.

## Not verified here
The Zed integration, the fish completion script and the cmake/zig target providers are untested. The nvim launcher was tested against a headless nvim (split fallback), not a snacks float.
