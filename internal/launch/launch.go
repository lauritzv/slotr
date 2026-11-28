// Package launch opens slotr in the best available terminal surface.
package launch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Launcher starts argv (a slotr re-invocation) in a panel.
type Launcher interface {
	Name() string
	// Detect reports whether the launcher is usable, with a human-readable reason.
	Detect() (bool, string)
	Launch(argv []string, cwd string) error
}

// Panel launchers in auto-detection order.
func All() []Launcher { return []Launcher{Nvim{}, Rex{}, Kitty{}} }

func ByName(name string) Launcher {
	for _, l := range All() {
		if l.Name() == name {
			return l
		}
	}
	return nil
}

// Auto returns the first usable panel launcher, or nil for inline.
func Auto() Launcher {
	for _, l := range All() {
		if ok, _ := l.Detect(); ok {
			return l
		}
	}
	return nil
}

func run(name string, stdin string, args ...string) error {
	cmd := exec.Command(name, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(out.String()))
	}
	return nil
}

// ---- nvim: floating snacks terminal in the running instance ----

type Nvim struct{}

func (Nvim) Name() string { return "nvim" }

func (Nvim) Detect() (bool, string) {
	srv := os.Getenv("NVIM")
	if srv == "" {
		return false, "$NVIM not set"
	}
	if _, err := exec.LookPath("nvim"); err != nil {
		return false, "nvim not in PATH"
	}
	return true, "server " + srv
}

const nvimLua = `(function(a) ` +
	`local ok, s = pcall(require, "snacks"); ` +
	`if ok and s.terminal then s.terminal.open(a.cmd, {cwd = a.cwd, win = {style = "float"}}) ` +
	`else vim.cmd("botright 15split"); vim.fn.termopen(a.cmd, {cwd = a.cwd}); vim.cmd("startinsert") end ` +
	`return 1 end)(vim.json.decode(_A))`

func (Nvim) Launch(argv []string, cwd string) error {
	payload, _ := json.Marshal(map[string]any{"cmd": argv, "cwd": cwd})
	expr := fmt.Sprintf("luaeval('%s', '%s')", nvimLua, strings.ReplaceAll(string(payload), "'", "''"))
	return run("nvim", "", "--server", os.Getenv("NVIM"), "--remote-expr", expr)
}

// ---- rex: floating layer in the current window ----

// rexScript runs argv through sh so quoting is exact, keeps the pane open on a non-zero exit.
func rexScript(argv []string) string {
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(q, " ") + `; s=$?; ` +
		`if [ $s -ne 0 ]; then printf '\n[slotr exited %s] press enter to close' "$s"; read -r _; fi`
}

type Rex struct{}

func (Rex) Name() string { return "rex" }

func (Rex) Detect() (bool, string) {
	b := os.Getenv("REX_BLOCK")
	if b == "" {
		return false, "$REX_BLOCK not set"
	}
	if _, err := exec.LookPath("rex"); err != nil {
		return false, "rex not in PATH"
	}
	return true, "block " + b
}

func (Rex) Launch(argv []string, cwd string) error {
	block := os.Getenv("REX_BLOCK")
	inspect := exec.Command("rex", "block", "inspect", block, "--json")
	out, err := inspect.Output()
	if err != nil {
		return fmt.Errorf("rex block inspect: %w", err)
	}
	var info struct {
		Block struct {
			WindowID string `json:"window_id"`
		} `json:"block"`
	}
	if err := json.Unmarshal(out, &info); err != nil || info.Block.WindowID == "" {
		return fmt.Errorf("rex did not report a window for block %s", block)
	}
	payload, _ := json.Marshal(map[string]any{
		"window_id": info.Block.WindowID,
		"bounds":    []float64{0.06, 0.06, 0.8, 0.8},
		"focus":     true,
		"layout": map[string]any{"block": map[string]any{
			"flavor": "com.superlogical.terminal.shell",
			"label":  "slotr",
			"options": map[string]any{
				"command": []string{"/bin/sh", "-c", rexScript(argv), "slotr"},
				"cwd":     cwd,
			},
		}},
	})
	return run("rex", string(payload), "api", "call", "-s", block, "session.new_layer", "-")
}

// ---- kitty: dock/window through remote control ----

type Kitty struct{}

func (Kitty) Name() string { return "kitty" }

// socket returns a live remote-control socket; a stale $KITTY_LISTEN_ON (e.g.
// inherited by a long-lived multiplexer) falls back to /tmp/kitty*.
func socket() (string, bool) {
	if s := strings.TrimPrefix(os.Getenv("KITTY_LISTEN_ON"), "unix:"); s != "" && s != os.Getenv("KITTY_LISTEN_ON") {
		if _, err := os.Stat(s); err == nil {
			return "", true // $KITTY_LISTEN_ON is live; kitten picks it up itself
		}
	}
	live, _ := filepath.Glob("/tmp/kitty*")
	for i := len(live) - 1; i >= 0; i-- {
		if st, err := os.Stat(live[i]); err == nil && st.Mode()&os.ModeSocket != 0 {
			return "unix:" + live[i], true
		}
	}
	return "", false
}

func (Kitty) Detect() (bool, string) {
	if _, err := exec.LookPath("kitten"); err != nil {
		return false, "kitten not in PATH"
	}
	to, ok := socket()
	if !ok {
		return false, "no live kitty remote-control socket (need allow_remote_control + listen_on)"
	}
	if to == "" {
		return true, "$KITTY_LISTEN_ON"
	}
	return true, to
}

func (Kitty) Launch(argv []string, cwd string) error {
	to, ok := socket()
	if !ok {
		return fmt.Errorf("no live kitty socket")
	}
	base := []string{"@"}
	if to != "" {
		base = append(base, "--to", to)
	}
	mk := func(kind string) []string {
		a := append([]string{}, base...)
		a = append(a, "launch", "--type="+kind, "--copy-env", "--cwd="+cwd, "--env", "PATH="+os.Getenv("PATH"))
		if kind == "window-dock" {
			a = append(a, "--dock-edge=bottom", "--dock-size=40%")
		}
		return append(a, argv...)
	}
	err := run("kitten", "", mk("window-dock")...)
	if err != nil { // stock kitty has no window-dock
		if err2 := run("kitten", "", mk("overlay")...); err2 == nil {
			return nil
		}
	}
	return err
}
