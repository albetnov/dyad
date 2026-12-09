package setup

import (
	"bytes"
	"testing"
)

func TestClassicMCPMigration(t *testing.T) {
	for _, tc := range []struct {
		name   string
		spec   mcpAgent
		before string
	}{
		{"json", mcpAgent{container: "mcpServers", entry: stdioMCPEntry}, "{\n // keep\n \"mcpServers\": {\"dyad\": {\"command\":\"dyad\",\"args\":[\"mcp\"],\"type\":\"stdio\"}, \"other\": {\"command\":\"other\"}}\n}\n"},
		{"toml", mcpAgent{container: "mcp_servers", toml: true, entry: plainMCPEntry}, "# keep\n[mcp_servers.dyad]\ncommand = \"dyad\"\nargs = [\"mcp\"]\n\n[mcp_servers.other]\ncommand = \"other\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := []byte(tc.before)
			var after []byte
			var err error
			if tc.spec.toml {
				after, err = mergeMCPToml(before, tc.spec.container, "dyad")
			} else {
				after, err = mergeMCPJSON(before, tc.spec.container, tc.spec.entry("dyad"), "")
			}
			if err != nil {
				t.Fatal(err)
			}
			plan, err := migrateMCPFile(mcpWrite{before: before, after: after, exists: true, spec: tc.spec, command: "dyad"})
			if err != nil {
				t.Fatal(err)
			}
			if plan.action != "switch" || !bytes.Contains(plan.after, []byte("keep")) || !bytes.Contains(plan.after, []byte("other")) {
				t.Fatalf("bad migrated config: %s", plan.after)
			}
			present, _, err := existingMCPEntry(tc.spec, plan.after)
			if err != nil || !present {
				t.Fatalf("new entry missing: %v", err)
			}
		})
	}
}

func TestClassicMCPRejectsCustomizedEntry(t *testing.T) {
	spec := mcpAgent{container: "mcpServers", entry: stdioMCPEntry}
	before := []byte(`{"mcpServers":{"dyad":{"command":"dyad","args":["mcp"],"env":{"CUSTOM":"value"}}}}`)
	after, err := mergeMCPJSON(before, spec.container, spec.entry("dyad"), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrateMCPFile(mcpWrite{before: before, after: after, exists: true, spec: spec, command: "dyad"}); err == nil {
		t.Fatal("customized registration accepted")
	}
}
