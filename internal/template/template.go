// Package template implements pilot.nvim style {{placeholder}} interpolation.
package template

import (
	"regexp"
	"strings"
)

var pattern = regexp.MustCompile(`(\{+)([^}]+)(\}+)`)

// Resolver returns the value for a placeholder name. preQuoted values (e.g.
// multi-selections) are already shell-quoted and inserted verbatim.
type Resolver func(name string) (value string, preQuoted bool, err error)

// Segment is either literal text or a placeholder reference.
type Segment struct {
	Text string // literal text (when Name is empty)
	Name string
	Raw  bool // {{name|raw}} disables shell escaping
}

// Parse splits s into literal and placeholder segments.
//
// Rules (same as pilot.nvim): exactly two braces on each side interpolate;
// fewer is literal; more than two on both sides is an escape that yields the
// literal text with one brace removed per side.
func Parse(s string) []Segment {
	var segs []Segment
	add := func(t string) {
		if t != "" {
			segs = append(segs, Segment{Text: t})
		}
	}
	cursor := 0
	for _, m := range pattern.FindAllStringSubmatchIndex(s, -1) {
		add(s[cursor:m[0]])
		open, name, closing := s[m[2]:m[3]], s[m[4]:m[5]], s[m[6]:m[7]]
		switch {
		case len(open) > 2 && len(closing) > 2:
			add(open[1:] + name + closing[1:])
		case len(open) < 2 || len(closing) < 2:
			add(open + name + closing)
		default:
			add(open[2:])
			segs = append(segs, parseName(name))
			add(closing[2:])
		}
		cursor = m[1]
	}
	add(s[cursor:])
	return segs
}

func parseName(n string) Segment {
	n = strings.TrimSpace(n)
	if base, mod, ok := strings.Cut(n, "|"); ok && strings.TrimSpace(mod) == "raw" {
		return Segment{Name: strings.TrimSpace(base), Raw: true}
	}
	return Segment{Name: n}
}

// Names returns the distinct placeholder names in order of first use.
func Names(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, seg := range Parse(s) {
		if seg.Name != "" && !seen[seg.Name] {
			seen[seg.Name] = true
			out = append(out, seg.Name)
		}
	}
	return out
}

// Render interpolates s, shell-escaping resolved values unless marked raw.
func Render(s string, resolve Resolver) (string, error) {
	var b strings.Builder
	for _, seg := range Parse(s) {
		if seg.Name == "" {
			b.WriteString(seg.Text)
			continue
		}
		v, pre, err := resolve(seg.Name)
		if err != nil {
			return "", err
		}
		if seg.Raw || pre {
			b.WriteString(v)
		} else {
			b.WriteString(ShellQuote(v))
		}
	}
	return b.String(), nil
}

var safe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// ShellQuote quotes v for POSIX sh, leaving simple words untouched.
func ShellQuote(v string) string {
	if safe.MatchString(v) {
		return v
	}
	return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'"
}
