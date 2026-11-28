package resolve

import (
	"reflect"
	"testing"
)

func TestJSONKeysJSONC(t *testing.T) {
	src := []byte(`{
  // comment with "quotes" and , }
  "targets": {
    "b_target": { "type": "executable", /* inline */ "sources": ["a/*.c3",], },
    "a_target": {},
  },
  "list": ["x", "y",],
}`)
	got, err := jsonKeys(src, "targets")
	if err != nil || !reflect.DeepEqual(got, []string{"b_target", "a_target"}) {
		t.Fatalf("targets: %v %v", got, err)
	}
	got, err = jsonKeys(src, "list")
	if err != nil || !reflect.DeepEqual(got, []string{"x", "y"}) {
		t.Fatalf("list: %v %v", got, err)
	}
	if _, err := jsonKeys(src, "missing"); err == nil {
		t.Fatal("expected error")
	}
}
