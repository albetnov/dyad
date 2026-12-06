package document

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"math/big"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

func parseYAMLMapping(path string, raw []byte) (map[string]any, map[string]int, []Diagnostic) {
	lines := make(map[string]int)
	diagnostics := make([]Diagnostic, 0)
	for i, line := range bytes.Split(raw, []byte("\n")) {
		for _, char := range line {
			if char == ' ' {
				continue
			}
			if char == '\t' {
				diagnostics = append(diagnostics, Diagnostic{Code: "yaml_syntax", Severity: SeverityError, Path: path, Line: i + 1, Message: "tabs are not allowed in YAML indentation", Remediation: "Replace indentation tabs with spaces."})
				return nil, lines, diagnostics
			}
			break
		}
	}

	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	var root yaml.Node
	if err := decoder.Decode(&root); err != nil {
		return nil, lines, []Diagnostic{{Code: "yaml_syntax", Severity: SeverityError, Path: path, Message: err.Error(), Remediation: "Correct the YAML frontmatter syntax."}}
	}
	if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, lines, []Diagnostic{{Code: "field_type", Severity: SeverityError, Path: path, Line: 1, Message: "frontmatter must be a YAML mapping", Remediation: "Use top-level `field: value` entries."}}
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err == nil && len(extra.Content) > 0 {
		return nil, lines, []Diagnostic{{Code: "yaml_syntax", Severity: SeverityError, Path: path, Line: extra.Line, Message: "multiple YAML documents are not allowed", Remediation: "Keep one YAML mapping in the frontmatter."}}
	} else if err != nil && err != io.EOF {
		return nil, lines, []Diagnostic{{Code: "yaml_syntax", Severity: SeverityError, Path: path, Message: err.Error(), Remediation: "Correct the YAML frontmatter syntax."}}
	}

	rootNode := root.Content[0]
	if diagnostics = append(diagnostics, checkYAMLNode(path, rootNode)...); hasErrors(diagnostics) {
		return nil, lines, diagnostics
	}
	fields, ok := nodeMapping(rootNode)
	if !ok {
		return nil, lines, []Diagnostic{{Code: "field_type", Severity: SeverityError, Path: path, Line: rootNode.Line, Message: "frontmatter must be a YAML mapping", Remediation: "Use top-level `field: value` entries."}}
	}
	for index := 0; index+1 < len(rootNode.Content); index += 2 {
		key := rootNode.Content[index]
		if key != nil && key.Kind == yaml.ScalarNode {
			lines[key.Value] = key.Line
		}
	}
	return fields, lines, diagnostics
}

func checkYAMLNode(path string, node *yaml.Node) []Diagnostic {
	var diagnostics []Diagnostic
	if node.Kind == yaml.AliasNode || node.Alias != nil {
		diagnostics = append(diagnostics, yamlDiagnostic(path, node, "yaml_alias_not_allowed", "YAML aliases are not allowed", "Inline the referenced value."))
		return diagnostics
	}
	if node.Anchor != "" {
		return []Diagnostic{yamlDiagnostic(path, node, "yaml_alias_not_allowed", "YAML anchors and aliases are not allowed", "Remove the anchor and inline the value.")}
	}
	if node.Style&yaml.TaggedStyle != 0 {
		return []Diagnostic{yamlDiagnostic(path, node, "yaml_syntax", "explicit YAML tags are not allowed", "Remove the explicit tag and use a schema-defined scalar type.")}
	}
	switch node.Kind {
	case yaml.MappingNode:
		seen := make(map[string]bool, len(node.Content)/2)
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
				diagnostics = append(diagnostics, yamlDiagnostic(path, key, "yaml_syntax", "mapping keys must be strings", "Use a plain or quoted string key."))
				continue
			}
			if key.Value == "<<" {
				diagnostics = append(diagnostics, yamlDiagnostic(path, key, "yaml_syntax", "YAML merge keys are not allowed", "Write the fields explicitly in this document."))
			}
			if seen[key.Value] {
				diagnostics = append(diagnostics, yamlDiagnostic(path, key, "yaml_duplicate_key", fmt.Sprintf("duplicate mapping key %q", key.Value), "Keep exactly one value for each field."))
			}
			seen[key.Value] = true
			diagnostics = append(diagnostics, checkYAMLNode(path, value)...)
		}
	case yaml.SequenceNode:
		for _, child := range node.Content {
			diagnostics = append(diagnostics, checkYAMLNode(path, child)...)
		}
	case yaml.ScalarNode:
		if node.Tag != "!!str" && node.Tag != "!!int" && node.Tag != "!!float" && node.Tag != "!!bool" && node.Tag != "!!null" {
			diagnostics = append(diagnostics, yamlDiagnostic(path, node, "yaml_syntax", "scalar type is outside the protocol's YAML subset", "Quote this value as a string or use a supported scalar."))
		}
	default:
		diagnostics = append(diagnostics, yamlDiagnostic(path, node, "yaml_syntax", "unsupported YAML node", "Use mappings, sequences, and scalar values."))
	}
	return diagnostics
}

func nodeMapping(node *yaml.Node) (map[string]any, bool) {
	if node.Kind != yaml.MappingNode {
		return nil, false
	}
	values := make(map[string]any, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
			continue
		}
		decoded, ok := nodeValue(value)
		if !ok {
			continue
		}
		values[key.Value] = decoded
	}
	return values, true
}

func nodeValue(node *yaml.Node) (any, bool) {
	switch node.Kind {
	case yaml.MappingNode:
		return nodeMapping(node)
	case yaml.SequenceNode:
		items := make([]any, 0, len(node.Content))
		for _, child := range node.Content {
			item, ok := nodeValue(child)
			if !ok {
				return nil, false
			}
			items = append(items, item)
		}
		return items, true
	case yaml.ScalarNode:
		switch node.Tag {
		case "!!str":
			return node.Value, true
		case "!!null":
			return nil, true
		case "!!bool":
			return strings.EqualFold(node.Value, "true"), true
		case "!!int":
			base := 10
			clean := strings.ReplaceAll(node.Value, "_", "")
			unsigned := strings.TrimPrefix(strings.TrimPrefix(clean, "+"), "-")
			if strings.HasPrefix(unsigned, "0x") || strings.HasPrefix(unsigned, "0X") || strings.HasPrefix(unsigned, "0b") || strings.HasPrefix(unsigned, "0B") || strings.HasPrefix(unsigned, "0o") || strings.HasPrefix(unsigned, "0O") {
				base = 0
			}
			number, ok := new(big.Int).SetString(clean, base)
			if !ok {
				return nil, false
			}
			if number.IsInt64() {
				return number.Int64(), true
			}
			return *number, true
		case "!!float":
			clean := strings.ReplaceAll(node.Value, "_", "")
			switch strings.ToLower(clean) {
			case ".inf", "+.inf":
				return math.Inf(1), true
			case "-.inf":
				return math.Inf(-1), true
			case ".nan", "+.nan", "-.nan":
				return math.NaN(), true
			}
			v, err := strconv.ParseFloat(clean, 64)
			if err != nil {
				return nil, false
			}
			return v, true
		}
	}
	return nil, false
}

func yamlDiagnostic(path string, node *yaml.Node, code, message, remediation string) Diagnostic {
	return Diagnostic{Code: code, Severity: SeverityError, Path: path, Line: node.Line, Column: node.Column, Message: message, Remediation: remediation}
}
