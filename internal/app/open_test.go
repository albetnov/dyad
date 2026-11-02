package app

import "testing"

func TestOpenCommand(t *testing.T) {
	tests := []struct {
		goos string
		path string
		name string
		args []string
	}{
		{goos: "linux", path: "/home/dev/.config/dyad/attachments/proj_1/ab12-oauth.md", name: "xdg-open", args: []string{"/home/dev/.config/dyad/attachments/proj_1"}},
		{goos: "darwin", path: "/Users/dev/oauth.md", name: "open", args: []string{"-R", "/Users/dev/oauth.md"}},
		{goos: "windows", path: `C:\dev\oauth.md`, name: "explorer.exe", args: []string{`/select,C:\dev\oauth.md`}},
	}
	for _, tt := range tests {
		name, args := openCommand(tt.goos, tt.path)
		if name != tt.name || len(args) != len(tt.args) {
			t.Fatalf("%s command = %q %v, want %q %v", tt.goos, name, args, tt.name, tt.args)
		}
		for i := range tt.args {
			if args[i] != tt.args[i] {
				t.Fatalf("%s command = %q %v, want %q %v", tt.goos, name, args, tt.name, tt.args)
			}
		}
	}
}
