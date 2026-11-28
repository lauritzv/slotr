// Package runner builds and executes task commands.
package runner

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"slotr/internal/config"
	"slotr/internal/resolve"
	"slotr/internal/template"
)

// Visible reports whether a task applies to file (empty file shows everything).
func Visible(t config.Task, file string) bool {
	return file == "" || resolve.MatchExt(file, t.Ext)
}

// Build resolves all placeholders of task and returns the final command line.
func Build(r *resolve.Resolver, t config.Task, file string) (string, error) {
	r.Exts = t.Ext
	r.TaskExclude = t.Exclude
	r.File = ""
	if resolve.MatchExt(file, t.Ext) {
		r.File = file
	}
	return template.Render(t.Run, r.Resolve)
}

// Exec runs the command in root. With pause, waits for Enter afterwards so a transient panel stays readable.
func Exec(cmdline, root, mode string, pause bool) int {
	cmd := exec.Command("sh", "-c", cmdline)
	cmd.Dir = root
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if mode == "background" {
		cmd.Stdin = nil
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "slotr:", err)
			return 1
		}
		return 0
	}
	if mode != "print" && !strings.HasSuffix(cmdline, "\n") {
		fmt.Fprintf(os.Stderr, "\x1b[2m$ %s\x1b[0m\n", cmdline)
	}
	code := 0
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			fmt.Fprintln(os.Stderr, "slotr:", err)
			code = 127
		}
	}
	if pause {
		Pause(code)
	}
	return code
}

// Pause shows the exit status and waits for Enter.
func Pause(code int) {
	fmt.Fprintf(os.Stderr, "\n[exit %d] press enter to close", code)
	in := os.Stdin
	if tty, err := os.Open("/dev/tty"); err == nil {
		defer tty.Close()
		in = tty
	}
	bufio.NewReader(in).ReadString('\n')
}
