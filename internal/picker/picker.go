// Package picker wraps fzf for interactive selection.
package picker

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

var (
	ErrCancelled = errors.New("selection cancelled")
	ErrNoPicker  = errors.New("no interactive picker available (need fzf and a terminal)")
)

// Picker chooses among candidates.
type Picker interface {
	Pick(prompt string, items []string, multi bool) ([]string, error)
}

// Fzf shells out to fzf. fzf reads the keyboard from /dev/tty itself, so
// slotr's stdin may be a pipe.
type Fzf struct{}

func Available() error {
	if _, err := exec.LookPath("fzf"); err != nil {
		return ErrNoPicker
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return ErrNoPicker
	}
	tty.Close()
	return nil
}

func (f Fzf) Pick(prompt string, items []string, multi bool) ([]string, error) {
	return f.pick(prompt, items, nil, multi)
}

// PickPreview is like Pick but shows previews[i] in a pane for the highlighted items[i].
func (f Fzf) PickPreview(prompt string, items, previews []string) (string, error) {
	sel, err := f.pick(prompt, items, previews, false)
	if err != nil {
		return "", err
	}
	return sel[0], nil
}

func (Fzf) pick(prompt string, items, previews []string, multi bool) ([]string, error) {
	if err := Available(); err != nil {
		return nil, fmt.Errorf("%w: cannot ask for %q", err, strings.TrimSpace(prompt))
	}
	args := []string{"--prompt", prompt + "> ", "--layout=reverse", "--height=100%"}
	if multi {
		args = append(args, "--multi")
	}
	lines := items
	if previews != nil {
		// Field 1 is shown and returned; field 2 feeds the preview (newlines encoded as \x1f).
		lines = make([]string, len(items))
		clean := strings.NewReplacer("\t", " ", "\r", "", "\n", "\x1f")
		for i, it := range items {
			lines[i] = it + "\t" + clean.Replace(previews[i])
		}
		args = append(args, "--delimiter", "\t", "--with-nth", "1",
			"--preview", `printf '%s' {2} | tr '\037' '\n'`,
			"--preview-window", "down:30%:wrap")
	}
	cmd := exec.Command("fzf", args...)
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	cmd.Stderr = os.Stderr
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && (ee.ExitCode() == 1 || ee.ExitCode() == 130) {
			return nil, ErrCancelled
		}
		return nil, err
	}
	var sel []string
	for _, l := range strings.Split(strings.TrimRight(out.String(), "\n"), "\n") {
		if l, _, _ = strings.Cut(l, "\t"); l != "" {
			sel = append(sel, l)
		}
	}
	if len(sel) == 0 {
		return nil, ErrCancelled
	}
	return sel, nil
}
