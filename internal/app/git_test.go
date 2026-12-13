package app

import (
	"reflect"
	"testing"
)

func TestParseStatusPorcelainZ(t *testing.T) {
	output := []byte(" M .dyad/tasks/a.md\x00?? .dyad/tasks/b.md\x00R  .dyad/tasks/new.md\x00.dyad/tasks/old.md\x00 D .dyad/tasks/gone.md\x00")
	want := []string{
		".dyad/tasks/a.md",
		".dyad/tasks/b.md",
		".dyad/tasks/new.md",
		".dyad/tasks/old.md",
		".dyad/tasks/gone.md",
	}
	if got := ParseStatusPorcelainZ(output); !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseStatusPorcelainZ = %v, want %v", got, want)
	}
	if got := ParseStatusPorcelainZ(nil); len(got) != 0 {
		t.Fatalf("empty output parsed to %v", got)
	}
}
