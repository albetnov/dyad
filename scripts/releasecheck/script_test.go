package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The Git and Go executables are fakes: no tag or network operation occurs.
func TestReleaseScriptStopsBeforeTagOnInvalidPlan(t *testing.T) {
	for _, tc := range []struct {
		name                string
		planFail, untracked bool
		wantTag             bool
	}{
		{name: "invalid plan", planFail: true},
		{name: "untracked release", untracked: true},
		{name: "valid plan", wantTag: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			bin := filepath.Join(root, "bin")
			scripts := filepath.Join(root, "scripts")
			for _, dir := range []string{bin, scripts} {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
			}
			original, err := os.ReadFile(filepath.Join("..", "release.sh"))
			if err != nil {
				t.Fatal(err)
			}
			script := filepath.Join(scripts, "release.sh")
			if err := os.WriteFile(script, original, 0755); err != nil {
				t.Fatal(err)
			}
			git := `#!/bin/sh
printf '%s\n' "$*" >> "$TEST_GIT_LOG"
case "$*" in
  'status --porcelain') exit 0 ;;
  'rev-parse -q --verify '*) exit 1 ;;
  'rev-parse HEAD') echo 0123456789abcdef ;;
  'ls-files --error-unmatch '*) [ "${TEST_UNTRACKED:-}" != 1 ] ;;
esac
`
			goTool := `#!/bin/sh
case "$1" in
  run) [ "${TEST_PLAN_FAIL:-}" != 1 ] || exit 1; echo .dyad/releases/preview.md ;;
esac
`
			for name, content := range map[string]string{"git": git, "go": goTool, "gofmt": "#!/bin/sh\nexit 0\n"} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte(content), 0755); err != nil {
					t.Fatal(err)
				}
			}
			log := filepath.Join(root, "git.log")
			command := exec.Command("bash", script, "v1.0.0-preview.1")
			command.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "TEST_GIT_LOG="+log)
			if tc.planFail {
				command.Env = append(command.Env, "TEST_PLAN_FAIL=1")
			}
			if tc.untracked {
				command.Env = append(command.Env, "TEST_UNTRACKED=1")
			}
			out, err := command.CombinedOutput()
			if (err == nil) != tc.wantTag {
				t.Fatalf("error %v; output: %s", err, out)
			}
			events, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			tagged := strings.Contains(string(events), "tag -a ")
			pushed := strings.Contains(string(events), "push origin ")
			if tagged != tc.wantTag || pushed != tc.wantTag {
				t.Fatalf("unexpected git events: %s", events)
			}
		})
	}
}
