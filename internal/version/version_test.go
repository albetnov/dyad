package version

import "testing"

func TestCurrentReportsABuildIdentity(t *testing.T) {
	info := Current()
	if info.Version == "" {
		t.Fatal("Current().Version is empty")
	}
	if info.Go == "" {
		t.Fatal("Current().Go is empty")
	}
}

func TestNewDyadModuleVersionSkipsClassicLine(t *testing.T) {
	tests := []struct {
		moduleVersion string
		want          string
		wantOK        bool
	}{
		{moduleVersion: "v0.5.1-0.20261207115650-0140b9e9df8f"},
		{moduleVersion: "(devel)"},
		{moduleVersion: "v1.0.0-preview.1", want: "1.0.0-preview.1", wantOK: true},
		{moduleVersion: "v2.0.0", want: "2.0.0", wantOK: true},
	}
	for _, test := range tests {
		got, ok := newDyadModuleVersion(test.moduleVersion)
		if got != test.want || ok != test.wantOK {
			t.Errorf("newDyadModuleVersion(%q) = (%q, %t), want (%q, %t)", test.moduleVersion, got, ok, test.want, test.wantOK)
		}
	}
}

func TestStringRendersAvailableDetails(t *testing.T) {
	tests := []struct {
		name string
		info Info
		want string
	}{
		{"version only", Info{Version: "0.2.0"}, "0.2.0"},
		{"full", Info{Version: "0.2.0", Commit: "17ce3e2", Date: "2026-11-02T04:16:00Z"}, "0.2.0 (commit 17ce3e2, 2026-11-02)"},
		{"long revision", Info{Version: "0.2.0", Commit: "17ce3e2aabbccddeeff00112233445566778899a"}, "0.2.0 (commit 17ce3e2)"},
		{"commit only", Info{Version: "dev", Commit: "17ce3e2"}, "dev (commit 17ce3e2)"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.info.String(); got != test.want {
				t.Fatalf("String() = %q, want %q", got, test.want)
			}
		})
	}
}
