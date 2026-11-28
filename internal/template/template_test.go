package template

import "testing"

func TestRender(t *testing.T) {
	res := func(n string) (string, bool, error) {
		return map[string]string{"a": "x y", "b": "plain/path.c"}[n], false, nil
	}
	cases := map[string]string{
		"run {{b}}":          "run plain/path.c",
		"run {{a}}":          "run 'x y'",
		"run {{a|raw}}":      "run x y",
		"{{{a}}}":            "{{a}}",
		"awk '{print $2}'":   "awk '{print $2}'",
		"echo ${HOME} {{b}}": "echo ${HOME} plain/path.c",
		"{{ b }}":            "plain/path.c",
	}
	for in, want := range cases {
		got, err := Render(in, res)
		if err != nil || got != want {
			t.Errorf("Render(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestNames(t *testing.T) {
	n := Names("{{a}} {{b}} {{a}} {{{c}}}")
	if len(n) != 2 || n[0] != "a" || n[1] != "b" {
		t.Fatalf("got %v", n)
	}
}

func TestShellQuoteApostrophe(t *testing.T) {
	if got := ShellQuote("it's"); got != `'it'\''s'` {
		t.Fatal(got)
	}
}
