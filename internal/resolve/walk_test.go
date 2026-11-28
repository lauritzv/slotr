package resolve

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"slotr/internal/config"
)

func TestWalkExcludes(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"a.c", "build/b.c", "lib/vendor/c.c", "lib/own/d.c", "tests/e.c", ".git/x.c"} {
		p := filepath.Join(root, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, nil, 0o644)
	}
	r := New(&config.Config{Root: root, Exclude: []string{"build", "lib/vendor"}}, nil)
	got, _ := r.walk(false, []string{"c"})
	want := []string{"a.c", "lib/own/d.c", "tests/e.c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("project excludes: %v", got)
	}
	r.TaskExclude = []string{"te*", "lib"}
	got, _ = r.walk(false, []string{"c"})
	if !reflect.DeepEqual(got, []string{"a.c"}) {
		t.Fatalf("task excludes: %v", got)
	}
}
