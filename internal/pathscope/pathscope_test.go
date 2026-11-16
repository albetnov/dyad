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

func TestNormalizeFile(t *testing.T) {
	t.Parallel()

	root := "/home/dev/project"
	tests := []struct {
		name  string
		file  string
		want  string
		valid bool
	}{
		{name: "relative", file: "./src/auth/jwt_middleware.go", want: "src/auth/jwt_middleware.go", valid: true},
		{name: "backslashes", file: `src\auth\jwt_middleware.go`, want: "src/auth/jwt_middleware.go", valid: true},
		{name: "absolute inside root", file: root + "/src/auth/jwt_middleware.go", want: "src/auth/jwt_middleware.go", valid: true},
		{name: "absolute with parent", file: root + "/src/auth/../jwt_middleware.go", want: "src/jwt_middleware.go", valid: true},
		{name: "relative escape", file: "../secret.go", valid: false},
		{name: "nested relative escape", file: "src/../../secret.go", valid: false},
		{name: "absolute escape", file: "/home/dev/other/secret.go", valid: false},
		{name: "project root", file: root, valid: false},
		{name: "windows absolute", file: `C:\project\src\main.go`, valid: false},
		{name: "empty", file: " ", valid: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := NormalizeFile(root, test.file)
			if !test.valid {
				if !errors.Is(err, core.ErrInvalidInput) {
					t.Fatalf("NormalizeFile(%q) error = %v, want ErrInvalidInput", test.file, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeFile(%q) error = %v", test.file, err)
			}
			if got != test.want {
				t.Fatalf("NormalizeFile(%q) = %q, want %q", test.file, got, test.want)
			}
		})
	}
}

func TestMatch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		pattern string
		file    string
		want    bool
	}{
		{name: "single segment glob", pattern: "src/auth/*", file: "src/auth/jwt_middleware.go", want: true},
		{name: "single segment glob stops at directory", pattern: "src/auth/*", file: "src/auth/nested/jwt.go", want: false},
		{name: "recursive glob", pattern: "src/**", file: "src/auth/nested/jwt.go", want: true},
		{name: "recursive extension", pattern: "src/**/*.go", file: "src/auth/nested/jwt.go", want: true},
		{name: "recursive zero depth", pattern: "src/**/*.go", file: "src/jwt.go", want: true},
		{name: "literal", pattern: "src/auth/jwt.go", file: "src/auth/jwt.go", want: true},
		{name: "literal differs", pattern: "src/auth/jwt.go", file: "src/auth/other.go", want: false},
		{name: "outside tree", pattern: "docs/*.md", file: "src/auth/jwt.go", want: false},
		{name: "absolute file", pattern: "src/**", file: "/home/dev/project/src/auth/jwt.go", want: false},
		{name: "parent traversal", pattern: "src/**", file: "../secret.go", want: false},
		{name: "invalid pattern", pattern: "src/[", file: "src/auth/jwt.go", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := Match(test.pattern, test.file); got != test.want {
				t.Fatalf("Match(%q, %q) = %v, want %v", test.pattern, test.file, got, test.want)
			}
		})
	}
}

func TestMatchesAny(t *testing.T) {
	t.Parallel()

	scopes := []string{"docs/*.md", "src/auth/**"}
	if !MatchesAny(scopes, "src/auth/nested/jwt.go") {
		t.Fatal("MatchesAny() = false, want true")
	}
	if MatchesAny(scopes, "src/billing/invoice.go") {
		t.Fatal("MatchesAny() = true, want false")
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
		{name: "project root", left: []string{"."}, right: []string{"src/**"}, want: true},
		{name: "glob prefix", left: []string{"src/**"}, right: []string{"src/auth/*"}, want: true},
		{name: "crossing glob literals", left: []string{"src/*/api.go"}, right: []string{"src/auth/*.go"}, want: true},
		{name: "disjoint glob suffixes", left: []string{"src/**/*.go"}, right: []string{"src/**/*.md"}, want: false},
		{name: "disjoint glob directories", left: []string{"src/*/foo.go"}, right: []string{"src/*/bar.go"}, want: false},
		{name: "alternation", left: []string{"src/{api,auth}/*.go"}, right: []string{"src/auth/a*"}, want: true},
		{name: "disjoint character classes", left: []string{"src/[a-c]*"}, right: []string{"src/[d-f]*"}, want: false},
		{name: "recursive zero depth intersection", left: []string{"src/**/*.go"}, right: []string{"src/*.go"}, want: true},
		{name: "recursive intersection", left: []string{"src/**/db?.go"}, right: []string{"src/*/db[0-9].go"}, want: true},
		{name: "similar literal prefixes", left: []string{"src/foo*.go"}, right: []string{"src/foobar*.go"}, want: true},
		{name: "literal parent of glob", left: []string{"src/auth"}, right: []string{"src/auth/**/*.go"}, want: true},
		{name: "directory and file", left: []string{"src/auth"}, right: []string{"src/auth/file.go"}, want: true},
		{name: "similar names", left: []string{"src/auth"}, right: []string{"src/authentic"}, want: false},
		{name: "different trees", left: []string{"docs/*.md"}, right: []string{"src/**"}, want: false},
		{name: "star does not cross directories", left: []string{"*"}, right: []string{"src/auth"}, want: false},
		{name: "literal against glob", left: []string{"tests/foo.go"}, right: []string{"tests/*.go"}, want: true},
		{name: "literal against nested glob", left: []string{"tests/sub/foo.go"}, right: []string{"tests/*.go"}, want: false},
		{name: "recursive glob deep file", left: []string{"src/a/b/file.go"}, right: []string{"src/**/*.go"}, want: true},
		{name: "recursive glob zero depth", left: []string{"src/file.go"}, right: []string{"src/**/*.go"}, want: true},
		{name: "empty left", left: nil, right: []string{"src/**"}, want: false},
		{name: "empty right", left: []string{"src/**"}, right: nil, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := Overlaps(tt.left, tt.right); got != tt.want {
				t.Fatalf("Overlaps(%v, %v) = %v, want %v", tt.left, tt.right, got, tt.want)
			}
			if got := Overlaps(tt.right, tt.left); got != tt.want {
				t.Fatalf("Overlaps(%v, %v) = %v, want %v", tt.right, tt.left, got, tt.want)
			}
		})
	}
}
