package setup

import "strings"

// classicManagedDigest identifies unmodified files shipped by Classic setup.
// Unknown or edited content must be reviewed rather than overwritten.
func classicManagedDigest(path, hash string) bool {
	if strings.HasSuffix(path, "AGENTS.md") {
		return hash == "360fda75fc8b37a3c561a3b9fa7cf2ee1a9f13e06f7ead87376775851c7e46b6"
	}
	known := map[string]string{
		"dyad-planning/SKILL.md":            "a75bf1bad32ee3d6feb69e1af8667aeeb3e9b1f121d2c94f76dc2d2932156a13",
		"dyad-planning/agents/openai.yaml":  "1087252b3d7a22c45395cdfa3adaabc81c87584c116b4a6215be7aa7cf8896bd",
		"dyad-migration/SKILL.md":           "dc75c72c3c871edce47083cde665542068fa0287e3f508b0bbd5798a67de4514",
		"dyad-migration/agents/openai.yaml": "b190d24b2bff9dbacfc2a7d35ea193a85156a863e75e730040a79b3cf4eb63b2",
	}
	for suffix, expected := range known {
		if strings.HasSuffix(path, suffix) && hash == expected {
			return true
		}
	}
	return false
}
