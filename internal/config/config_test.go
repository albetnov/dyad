package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMissingFile(t *testing.T) {
	paths := Paths{ConfigDir: t.TempDir()}

	file, err := Load(paths)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if file.Setup.AgentsMD != nil {
		t.Fatalf("AgentsMD = %v, want nil", *file.Setup.AgentsMD)
	}
	if file.Setup.MCPScope != "" {
		t.Fatalf("MCPScope = %q, want empty", file.Setup.MCPScope)
	}
	if len(file.Setup.Agents) != 0 {
		t.Fatalf("Agents = %v, want empty", file.Setup.Agents)
	}
}

func TestLoadSetupSection(t *testing.T) {
	paths := Paths{ConfigDir: t.TempDir()}
	body := strings.Join([]string{
		"[setup]",
		"agents_md = false",
		"skills = false",
		"mcp_scope = \"project\"",
		"",
		"[setup.agents.omp]",
		"enabled = true",
		"command = \"/opt/omp\"",
		"",
		"[setup.agents.zed]",
		"enabled = false",
		"",
		"[unknown]",
		"key = \"ignored\"",
	}, "\n")
	if err := os.WriteFile(paths.ConfigPath(), []byte(body), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	file, err := Load(paths)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if file.Setup.AgentsMD == nil || *file.Setup.AgentsMD {
		t.Fatalf("AgentsMD = %v, want false", file.Setup.AgentsMD)
	}
	if file.Setup.Skills == nil || *file.Setup.Skills {
		t.Fatalf("Skills = %v, want false", file.Setup.Skills)
	}
	if file.Setup.MCPScope != "project" {
		t.Fatalf("MCPScope = %q, want project", file.Setup.MCPScope)
	}
	omp, ok := file.Setup.Agents["omp"]
	if !ok {
		t.Fatalf("Agents[omp] missing: %v", file.Setup.Agents)
	}
	if omp.Enabled == nil || !*omp.Enabled {
		t.Fatalf("Agents[omp].Enabled = %v, want true", omp.Enabled)
	}
	if omp.Command != "/opt/omp" {
		t.Fatalf("Agents[omp].Command = %q, want /opt/omp", omp.Command)
	}
	zed, ok := file.Setup.Agents["zed"]
	if !ok {
		t.Fatalf("Agents[zed] missing: %v", file.Setup.Agents)
	}
	if zed.Enabled == nil || *zed.Enabled {
		t.Fatalf("Agents[zed].Enabled = %v, want false", zed.Enabled)
	}
}

func TestLoadMalformedConfig(t *testing.T) {
	paths := Paths{ConfigDir: t.TempDir()}
	if err := os.WriteFile(paths.ConfigPath(), []byte("[setup\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	if _, err := Load(paths); err == nil {
		t.Fatalf("Load() error = nil, want a parse failure")
	}
}

func TestConfigPath(t *testing.T) {
	paths := Paths{ConfigDir: filepath.Join("root", "dyad")}
	want := filepath.Join("root", "dyad", "config.toml")
	if got := paths.ConfigPath(); got != want {
		t.Fatalf("ConfigPath() = %q, want %q", got, want)
	}
}
