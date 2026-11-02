package attachment

import (
	"bytes"
	"strings"
	"testing"
)

func TestDeltaRoundTrip(t *testing.T) {
	base := "alpha\nbeta\ngamma\ndelta\nepsilon\n"
	tests := []struct {
		name   string
		target string
	}{
		{name: "identical", target: base},
		{name: "append", target: base + "zeta\neta\n"},
		{name: "insert middle", target: "alpha\nalpha-two\nbeta\ngamma\ndelta\nepsilon\n"},
		{name: "replace line", target: "alpha\nbeta\nGAMMA\ndelta\nepsilon\n"},
		{name: "drop middle", target: "alpha\nbeta\nepsilon\n"},
		{name: "no trailing newline", target: "alpha\nbeta\nomega"},
		{name: "empty target", target: ""},
		{name: "empty base", target: "one\ntwo\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			delta, err := buildDelta([]byte(base), []byte(tt.target))
			if err != nil {
				t.Fatalf("buildDelta() error = %v", err)
			}
			got, err := applyDelta([]byte(base), delta)
			if err != nil {
				t.Fatalf("applyDelta() error = %v", err)
			}
			if string(got) != tt.target {
				t.Fatalf("applyDelta() = %q, want %q", got, tt.target)
			}
		})
	}
}

func TestDeltaCompressionRoundTrip(t *testing.T) {
	base := strings.Repeat("line of the specification\n", 64)
	target := strings.Replace(base, "line of", "revision of", 3)

	delta, err := buildDelta([]byte(base), []byte(target))
	if err != nil {
		t.Fatalf("buildDelta() error = %v", err)
	}
	compressed, err := compressDelta(delta)
	if err != nil {
		t.Fatalf("compressDelta() error = %v", err)
	}
	if len(compressed) >= len(target) {
		t.Fatalf("compressed delta = %d bytes, target = %d", len(compressed), len(target))
	}

	restored, err := decompressDelta(compressed)
	if err != nil {
		t.Fatalf("decompressDelta() error = %v", err)
	}
	if !bytes.Equal(restored, delta) {
		t.Fatal("decompressDelta() did not restore the delta")
	}
}

func TestDeltaRejectsMalformedStreams(t *testing.T) {
	base := []byte("alpha\nbeta\n")
	valid, err := buildDelta(base, []byte("alpha\nbeta\ngamma\n"))
	if err != nil {
		t.Fatalf("buildDelta() error = %v", err)
	}

	tests := []struct {
		name  string
		delta []byte
	}{
		{name: "empty", delta: nil},
		{name: "bad header", delta: []byte("NOPE")},
		{name: "truncated", delta: valid[:len(valid)-3]},
		{name: "trailing bytes", delta: append(append([]byte(nil), valid...), 0x00)},
		{name: "copy out of range", delta: encodeDelta([]deltaOp{{kind: deltaOpCopy, start: 9, count: 2}})},
		{name: "unknown operation", delta: append(append([]byte(nil), valid...), 0x07)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := applyDelta(base, tt.delta); err == nil {
				t.Fatal("applyDelta() error = nil, want error")
			}
		})
	}
}

func TestSplitLinesKeepsBytes(t *testing.T) {
	tests := []string{
		"",
		"one line",
		"one\n",
		"one\ntwo\n",
		"one\n\ntwo",
		"\n",
	}

	for _, value := range tests {
		if got := joinLines(splitLines([]byte(value))); string(got) != value {
			t.Fatalf("round trip = %q, want %q", got, value)
		}
	}
}
