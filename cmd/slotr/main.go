package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"slotr/internal/config"
	"slotr/internal/launch"
	"slotr/internal/picker"
	"slotr/internal/resolve"
	"slotr/internal/runner"
)

const usage = `slotr - run project tasks with {{placeholders}}

Usage:
  slotr [flags]                      pick a task, resolve placeholders, run it
  slotr run [task] [flags]           run a task (picked when omitted)
  slotr list [--json|--names] [flags] list tasks applicable to --file
  slotr init                         scaffold slotr.toml for this project
  slotr edit                         open the project task file in $EDITOR
  slotr doctor                       show detected config and launchers
  slotr completions bash|zsh|fish    print a tab-completion script (completes task names)

Flags:
  --file PATH         current file (path input for placeholders); $CURRENT_FILE is the fallback
  --stdin             read the unsaved buffer contents of --file from stdin
  --buffer-file PATH  like --stdin, from a file
  --set NAME=VALUE    preset a placeholder (repeatable)
  --via WHERE         auto | inline | panel | nvim | rex | kitty   ($SLOTR_VIA)
  --pause             wait for Enter after the task (set automatically in panels)
`

type options struct {
	file       string
	stdin      bool
	bufferFile string
	rmBuffer   bool
	via        string
	pause      bool
	names      bool
	asJSON     bool
	sets       multi
	args       []string
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func parse(name string, argv []string) (*options, error) {
	o := &options{}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.file, "file", "", "")
	fs.BoolVar(&o.stdin, "stdin", false, "")
	fs.StringVar(&o.bufferFile, "buffer-file", "", "")
	fs.BoolVar(&o.rmBuffer, "rm-buffer", false, "")
	fs.StringVar(&o.via, "via", os.Getenv("SLOTR_VIA"), "")
	fs.BoolVar(&o.pause, "pause", false, "")
	fs.BoolVar(&o.asJSON, "json", false, "")
	fs.BoolVar(&o.names, "names", false, "")
	fs.Var(&o.sets, "set", "")
	// Allow flags after the task name: run build --file x
	var pos []string
	for len(argv) > 0 {
		if err := fs.Parse(argv); err != nil {
			return nil, err
		}
		argv = fs.Args()
		if len(argv) > 0 {
			pos = append(pos, argv[0])
			argv = argv[1:]
		}
	}
	o.args = pos
	if o.file == "" {
		o.file = os.Getenv("CURRENT_FILE")
	}
	if o.file != "" {
		if abs, err := filepath.Abs(o.file); err == nil {
			o.file = abs
		}
	}
	return o, nil
}

func isTTY(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func main() {
	os.Exit(realMain(os.Args[1:]))
}

func fail(err error) int {
	if errors.Is(err, picker.ErrCancelled) {
		return 130
	}
	fmt.Fprintln(os.Stderr, "slotr:", err)
	return 1
}

func realMain(args []string) int {
	cmd := "run"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "run", "list", "init", "edit", "doctor", "help", "completions":
			cmd, args = args[0], args[1:]
		default:
			// bare task name: slotr "build"
		}
	}
	if cmd == "help" {
		fmt.Print(usage)
		return 0
	}
	for _, a := range args {
		if a == "-h" || a == "--help" {
			fmt.Print(usage)
			return 0
		}
	}
	o, err := parse(cmd, args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "slotr:", err)
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	switch cmd {
	case "run":
		return cmdRun(o)
	case "list":
		return cmdList(o)
	case "init":
		return fail(cmdInit())
	case "edit":
		return fail(cmdEdit())
	case "doctor":
		return cmdDoctor(o)
	case "completions":
		return cmdCompletions(o)
	}
	return 2
}

func startDir(o *options) string {
	if o.file != "" {
		return filepath.Dir(o.file)
	}
	wd, _ := os.Getwd()
	return wd
}

func loadConfig(o *options) (*config.Config, error) {
	cfg, err := config.Load(startDir(o))
	if err != nil {
		return nil, err
	}
	if len(cfg.Files) == 0 {
		return nil, fmt.Errorf("no slotr.toml found from %s (run `slotr init`)", startDir(o))
	}
	return cfg, nil
}

func cmdList(o *options) int {
	cfg, err := loadConfig(o)
	if err != nil {
		if o.names { // completion scripts: stay silent outside a project
			return 1
		}
		return fail(err)
	}
	type row struct {
		Name string   `json:"name"`
		Run  string   `json:"run"`
		Ext  []string `json:"ext,omitempty"`
		Mode string   `json:"mode,omitempty"`
	}
	var rows []row
	for _, t := range cfg.Tasks {
		if runner.Visible(t, o.file) {
			rows = append(rows, row{t.Name, t.Run, t.Ext, t.Mode})
		}
	}
	if o.names {
		for _, r := range rows {
			fmt.Println(r.Name)
		}
		return 0
	}
	if o.asJSON {
		b, _ := json.MarshalIndent(rows, "", "  ")
		fmt.Println(string(b))
		return 0
	}
	for _, r := range rows {
		fmt.Printf("%s\t%s\n", r.Name, r.Run)
	}
	return 0
}

func cmdRun(o *options) int {
	// Panel launch happens before anything interactive: the picker must run inside the panel.
	if o.via != "inline" {
		if code, done := tryPanel(o); done {
			return code
		}
	}

	cfg, err := loadConfig(o)
	if err != nil {
		return fail(err)
	}

	var buffer []byte
	switch {
	case o.stdin:
		buffer, err = io.ReadAll(os.Stdin)
	case o.bufferFile != "":
		buffer, err = os.ReadFile(o.bufferFile)
		if o.rmBuffer {
			os.Remove(o.bufferFile)
		}
	}
	if err != nil {
		return fail(err)
	}

	task, err := chooseTask(cfg, o)
	if err != nil {
		return fail(err)
	}

	r := resolve.New(cfg, picker.Fzf{})
	if buffer != nil {
		r.Buffer = buffer
	}
	for _, s := range o.sets {
		k, v, ok := strings.Cut(s, "=")
		if !ok {
			return fail(fmt.Errorf("--set expects NAME=VALUE, got %q", s))
		}
		r.Set(k, v)
	}
	cmdline, err := runner.Build(r, task, o.file)
	if err != nil {
		if o.pause {
			fmt.Fprintln(os.Stderr, "slotr:", err)
			runner.Pause(1)
			return 1
		}
		return fail(err)
	}
	return runner.Exec(cmdline, cfg.Root, task.Mode, o.pause)
}

func chooseTask(cfg *config.Config, o *options) (config.Task, error) {
	if len(o.args) > 0 {
		name := strings.Join(o.args, " ")
		if t, ok := cfg.Task(name); ok {
			return t, nil
		}
		return config.Task{}, fmt.Errorf("unknown task %q (see `slotr list`)", name)
	}
	var names, previews []string
	for _, t := range cfg.Tasks {
		if runner.Visible(t, o.file) {
			names = append(names, t.Name)
			previews = append(previews, t.Run)
		}
	}
	if len(names) == 0 {
		return config.Task{}, fmt.Errorf("no tasks apply to %s", o.file)
	}
	sel, err := picker.Fzf{}.PickPreview("task", names, previews)
	if err != nil {
		return config.Task{}, err
	}
	t, _ := cfg.Task(sel)
	return t, nil
}

// tryPanel re-invokes slotr in a panel when not already on a terminal. done is true when handled.
func tryPanel(o *options) (code int, done bool) {
	var chain []launch.Launcher
	switch o.via {
	case "", "auto":
		if isTTY(os.Stdout) && isTTY(os.Stdin) {
			return 0, false
		}
		chain = launch.All()
	case "panel":
		chain = launch.All()
	default:
		l := launch.ByName(o.via)
		if l == nil {
			return fail(fmt.Errorf("unknown --via %q", o.via)), true
		}
		chain = []launch.Launcher{l}
	}

	self, err := os.Executable()
	if err != nil {
		return fail(err), true
	}
	argv := []string{self, "run", "--via", "inline", "--pause"}
	if o.file != "" {
		argv = append(argv, "--file", o.file)
	}
	for _, s := range o.sets {
		argv = append(argv, "--set", s)
	}
	switch {
	case o.stdin:
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fail(err), true
		}
		tmp, err := os.CreateTemp("", "slotr-buffer-*")
		if err != nil {
			return fail(err), true
		}
		tmp.Write(b)
		tmp.Close()
		argv = append(argv, "--buffer-file", tmp.Name(), "--rm-buffer")
	case o.bufferFile != "":
		argv = append(argv, "--buffer-file", o.bufferFile)
	}
	argv = append(argv, o.args...)

	wd, _ := os.Getwd()
	var errs []string
	for _, l := range chain {
		if ok, why := l.Detect(); !ok {
			errs = append(errs, l.Name()+": "+why)
			continue
		}
		if err := l.Launch(argv, wd); err != nil {
			errs = append(errs, l.Name()+": "+err.Error())
			continue
		}
		return 0, true
	}
	if o.via != "" && o.via != "auto" {
		return fail(fmt.Errorf("could not launch via %s: %s", o.via, strings.Join(errs, "; "))), true
	}
	if !isTTY(os.Stdin) || !isTTY(os.Stdout) {
		return fail(fmt.Errorf("no panel available and no terminal: %s", strings.Join(errs, "; "))), true
	}
	return 0, false
}

func cmdDoctor(o *options) int {
	cwd, _ := os.Getwd()
	root, file := config.FindProject(startDir(o))
	fmt.Println("cwd:           ", cwd)
	if file == "" {
		fmt.Println("project file:   (none found)")
	} else {
		fmt.Println("project file:  ", file)
		fmt.Println("project root:  ", root)
	}
	if _, err := os.Stat(config.GlobalFile()); err == nil {
		fmt.Println("global file:   ", config.GlobalFile())
	}
	fmt.Println("current file:  ", orNone(o.file))
	if err := picker.Available(); err != nil {
		fmt.Println("picker:         unavailable:", err)
	} else {
		fmt.Println("picker:         fzf")
	}
	fmt.Println("tty:           ", isTTY(os.Stdin) && isTTY(os.Stdout))
	fmt.Println("panel launchers:")
	for _, l := range launch.All() {
		ok, why := l.Detect()
		fmt.Printf("  %-6s %v (%s)\n", l.Name(), ok, why)
	}
	if l := launch.Auto(); l != nil {
		fmt.Println("auto picks:    ", l.Name(), "(when not run from a terminal)")
	} else {
		fmt.Println("auto picks:     inline")
	}
	return 0
}

func orNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}

func cmdEdit() error {
	wd, _ := os.Getwd()
	_, file := config.FindProject(wd)
	if file == "" {
		if err := cmdInit(); err != nil {
			return err
		}
		file = filepath.Join(wd, "slotr.toml")
	}
	ed := os.Getenv("EDITOR")
	if ed == "" {
		ed = "nvim"
	}
	c := exec.Command("sh", "-c", ed+` "$1"`, "sh", file)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}
