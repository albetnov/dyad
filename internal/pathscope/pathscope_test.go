package pathscope

import (
	"errors"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

func TestNormalize(t *testing.T) {
	t.Parallel()

	got, err := Normalize([]string{"  src/**  ", "./tests/*.go", "src/**", `internal\store\*.go`})
	if err != nil {
		t.Fatalf("Normalize() error = %v", err)
	}
	want := []string{"src/**", "tests/*.go", "internal/store/*.go"}
	if len(got) != len(want) {
		t.Fatalf("Normalize() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Normalize()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestNormalizeRejectsInvalidScopes(t *testing.T) {
	t.Parallel()

	tests := []string{"", "  ", "/absolute", "~/secret", "src/../secret", `C:\absolute`}
	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			if _, err := Normalize([]string{input}); !errors.Is(err, core.ErrInvalidInput) {
				t.Fatalf("Normalize(%q) error = %v, want ErrInvalidInput", input, err)
			}
		})
	}
}

func TestOverlaps(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		left  []string
		right []string
		want  bool
	}{
		{name: "exact", left: []string{"src/auth"}, right: []string{"src/auth"}, want: true},
		{name: "glob prefix", left: []string{"src/**"}, right: []string{"src/auth/*"}, want: true},
		{name: "directory and file", left: []string{"src/auth"}, right: []string{"src/auth/file.go"}, want: true},
		{name: "similar names", left: []string{"src/auth"}, right: []string{"src/authentic"}, want: false},
		{name: "different trees", left: []string{"docs/*.md"}, right: []string{"src/**"}, want: false},
		{name: "star does not cross directories", left: []string{"*"}, right: []string{"src/auth"}, want: false},
		{name: "literal against glob", left: []string{"tests/foo.go"}, right: []string{"tests/*.go"}, want: true},
		{name: "literal against nested glob", left: []string{"tests/sub/foo.go"}, right: []string{"tests/*.go"}, want: false},
		{name: "empty left", left: nil, right: []string{"src/**"}, want: false},
		{name: "empty right", left: []string{"src/**"}, right: nil, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := Overlaps(tt.left, tt.right); got != tt.want {
				t.Fatalf("Overlaps(%v, %v) = %v, want %v", tt.left, tt.right, got, tt.want)
			}
		})
	}
}
