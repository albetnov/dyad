package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/tailscale/hujson"
)

func prioritizeClassicMCP(root *os.Root, location mcpLocation, spec mcpAgent) (mcpLocation, error) {
	classicPath, workspacePath := "", ""
	for _, path := range location.paths {
		if err := rejectMCPPath(root, path); err != nil {
			return location, err
		}
		data, err := root.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return location, err
		}
		classic, err := hasClassicMCPEntry(spec, data)
		if err != nil {
			return location, err
		}
		workspace, _, err := existingMCPEntry(spec, data)
		if err != nil {
			return location, err
		}
		if classic {
			if classicPath != "" {
				return location, fmt.Errorf("Classic MCP is registered in more than one configuration file; review them before migration")
			}
			classicPath = path
		}
		if workspace {
			if workspacePath != "" {
				return location, fmt.Errorf("new Dyad MCP is registered in more than one configuration file; review them before migration")
			}
			workspacePath = path
		}
	}
	if classicPath != "" && workspacePath != "" && classicPath != workspacePath {
		return location, fmt.Errorf("Classic and new Dyad MCP registrations are in different files; review them before migration")
	}
	if classicPath != "" {
		paths := []string{classicPath}
		for _, path := range location.paths {
			if path != classicPath {
				paths = append(paths, path)
			}
		}
		location.paths = paths
	}
	return location, nil
}

// migrateMCPFile replaces only the recognizable, uncustomized Classic entry.
func migrateMCPFile(plan mcpWrite) (mcpWrite, error) {
	if !plan.exists {
		return plan, nil
	}
	var entry any
	var found bool
	if plan.spec.toml {
		var root map[string]any
		if err := toml.Unmarshal(plan.before, &root); err != nil {
			return plan, err
		}
		if section, ok := root[plan.spec.container].(map[string]any); ok {
			entry, found = section["dyad"]
		}
	} else {
		root, err := decodeMCPJSONObject(plan.before)
		if err != nil {
			return plan, err
		}
		var current any = root
		for _, name := range strings.Split(plan.spec.container, "/") {
			obj, ok := current.(map[string]any)
			if !ok {
				return plan, nil
			}
			current, found = obj[name]
			if !found {
				return plan, nil
			}
		}
		obj, ok := current.(map[string]any)
		if !ok {
			return plan, nil
		}
		entry, found = obj["dyad"]
	}
	if !found {
		return plan, nil
	}
	if !isClassicMCPEntry(entry) {
		return plan, fmt.Errorf("existing dyad server has customized or unrecognized settings; review it before migration")
	}
	if plan.spec.toml {
		// Restrict textual editing to the standard standalone table emitted by Classic.
		lines := strings.SplitAfter(string(plan.before), "\n")
		start, end := -1, len(lines)
		header := "[" + plan.spec.container + ".dyad]"
		for i, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == header {
				if start >= 0 {
					return plan, fmt.Errorf("duplicate Classic MCP table")
				}
				start = i
				continue
			}
			if start >= 0 && i > start && strings.HasPrefix(trimmed, "[") {
				end = i
				break
			}
		}
		if start < 0 {
			return plan, fmt.Errorf("Classic MCP table uses an unsupported layout; review it before migration")
		}
		for _, line := range lines[start+1 : end] {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "command ") || strings.HasPrefix(line, "command=") || strings.HasPrefix(line, "args ") || strings.HasPrefix(line, "args=") {
				continue
			}
			return plan, fmt.Errorf("Classic MCP table contains custom content; review it before migration")
		}
		// Keep comments that belonged to the old table.
		var preserved []string
		for _, line := range lines[start+1 : end] {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				preserved = append(preserved, line)
			}
		}
		filtered := append(append(append([]string{}, lines[:start]...), preserved...), lines[end:]...)
		without := []byte(strings.Join(filtered, ""))
		after, err := mergeMCPToml(without, plan.spec.container, plan.command)
		if err != nil {
			return plan, err
		}
		plan.after = after
	} else {
		value, err := hujson.Parse(plan.after)
		if err != nil {
			return plan, err
		}
		pointer := ""
		for _, part := range strings.Split(plan.spec.container, "/") {
			pointer += "/" + escapeJSONPointer(part)
		}
		pointer += "/dyad"
		patch, _ := json.Marshal([]map[string]any{{"op": "remove", "path": pointer}})
		if err := value.Patch(patch); err != nil {
			return plan, err
		}
		plan.after = value.Pack()
	}
	plan.action = "switch"
	return plan, nil
}

func hasClassicMCPEntry(spec mcpAgent, data []byte) (bool, error) {
	if spec.toml {
		var root map[string]any
		if err := toml.Unmarshal(data, &root); err != nil {
			return false, err
		}
		section, _ := root[spec.container].(map[string]any)
		_, ok := section["dyad"]
		return ok, nil
	}
	root, err := decodeMCPJSONObject(data)
	if err != nil {
		return false, err
	}
	var current any = root
	for _, part := range strings.Split(spec.container, "/") {
		obj, ok := current.(map[string]any)
		if !ok {
			return false, nil
		}
		current, ok = obj[part]
		if !ok {
			return false, nil
		}
	}
	obj, _ := current.(map[string]any)
	_, ok := obj["dyad"]
	return ok, nil
}

func isClassicMCPEntry(value any) bool {
	obj, ok := value.(map[string]any)
	if !ok {
		return false
	}
	for key := range obj {
		if key != "command" && key != "args" && key != "type" {
			return false
		}
	}
	command, _ := obj["command"].(string)
	args, _ := obj["args"].([]any)
	if values, ok := obj["command"].([]any); ok && len(values) == 2 {
		command, _ = values[0].(string)
		if values[1] != "mcp" || len(args) != 0 {
			return false
		}
	} else if len(args) != 1 || args[0] != "mcp" {
		return false
	}
	base := filepath.Base(command)
	if base != "dyad" && base != "dyad.exe" && base != "dyad.classic-backup" {
		return false
	}
	if t, ok := obj["type"].(string); ok && t != "stdio" && t != "local" {
		return false
	}
	return !bytes.ContainsAny([]byte(command), "\n\r")
}
