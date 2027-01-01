// Package document defines and parses the new Dyad's versioned Markdown documents.
package document

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Kind identifies a managed document schema.
type Kind string

const (
	KindProject  Kind = "project"
	KindContext  Kind = "context"
	KindTask     Kind = "task"
	KindDecision Kind = "decision"
	KindQuestion Kind = "question"
	KindRelease  Kind = "release"
)

// Severity is the impact level of a validation diagnostic.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Diagnostic describes a stable, source-located document problem.
type Diagnostic struct {
	Code        string   `json:"code"`
	Severity    Severity `json:"severity"`
	Path        string   `json:"path"`
	Line        int      `json:"line,omitempty"`
	Column      int      `json:"column,omitempty"`
	Field       string   `json:"field,omitempty"`
	Message     string   `json:"message"`
	Remediation string   `json:"remediation"`
}

// SetScalarField updates one existing top-level scalar while preserving every
// other frontmatter line and the complete Markdown body byte-for-byte.
func SetScalarField(path string, raw []byte, field, value string) ([]byte, error) {
	doc, diagnostics := ParseMarkdown(path, raw)
	if hasErrors(diagnostics) {
		return nil, fmt.Errorf("cannot update invalid document %s", path)
	}
	if _, ok := doc.Fields[field]; !ok {
		return nil, fmt.Errorf("document %s has no top-level field %q", path, field)
	}
	lines := bytes.SplitAfter(raw, []byte{'\n'})
	frontmatter := false
	updated := false
	for index, line := range lines {
		content := bytes.TrimSuffix(line, []byte{'\n'})
		content = bytes.TrimSuffix(content, []byte{'\r'})
		if !frontmatter {
			if bytes.Equal(content, []byte("---")) {
				frontmatter = true
			}
			continue
		}
		if bytes.Equal(content, []byte("---")) {
			break
		}
		name, _, found := strings.Cut(string(content), ":")
		if !found || strings.TrimSpace(name) != field || strings.TrimSpace(name) != name {
			continue
		}
		ending := []byte{}
		if bytes.HasSuffix(line, []byte("\n")) {
			ending = []byte{'\n'}
			if bytes.HasSuffix(line, []byte("\r\n")) {
				ending = []byte("\r\n")
			}
		}
		lines[index] = append([]byte(field+": "+strconv.Quote(value)), ending...)
		updated = true
		break
	}
	if !updated {
		return nil, fmt.Errorf("cannot locate top-level field %q in document %s", field, path)
	}
	result := bytes.Join(lines, nil)
	if _, diagnostics := ParseMarkdown(path, result); hasErrors(diagnostics) {
		return nil, fmt.Errorf("updated field %q produced invalid document %s", field, path)
	}
	return result, nil
}

// SetStringListField replaces one existing top-level block sequence of strings
// while preserving every other frontmatter line and the complete Markdown
// body byte-for-byte. Rendered items use the protocol's block layout.
func SetStringListField(path string, raw []byte, field string, values []string) ([]byte, error) {
	doc, diagnostics := ParseMarkdown(path, raw)
	if hasErrors(diagnostics) {
		return nil, fmt.Errorf("cannot update invalid document %s", path)
	}
	if _, ok := doc.Fields[field]; !ok {
		return nil, fmt.Errorf("document %s has no top-level field %q", path, field)
	}
	lines := bytes.SplitAfter(raw, []byte{'\n'})
	frontmatter := false
	start, end := -1, -1
	newline := "\n"
	for i, line := range lines {
		content := bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"))
		if !frontmatter {
			if bytes.Equal(content, []byte("---")) {
				frontmatter = true
			}
			continue
		}
		if bytes.Equal(content, []byte("---")) {
			if start >= 0 && end < 0 {
				end = i
			}
			break
		}
		if start < 0 {
			name, rest, found := strings.Cut(string(content), ":")
			if found && name == field {
				start = i
				if bytes.HasSuffix(line, []byte("\r\n")) {
					newline = "\r\n"
				}
				if strings.TrimSpace(rest) != "" {
					end = i + 1
				}
			}
			continue
		}
		if end < 0 && len(content) > 0 && content[0] != ' ' && content[0] != '\t' {
			end = i
		}
	}
	if start < 0 || end < 0 {
		return nil, fmt.Errorf("cannot locate top-level field %q in document %s", field, path)
	}
	var replacement bytes.Buffer
	if len(values) == 0 {
		replacement.WriteString(field + ": []" + newline)
	} else {
		replacement.WriteString(field + ":" + newline)
		for _, value := range values {
			replacement.WriteString("  - " + strconv.Quote(value) + newline)
		}
	}
	result := bytes.Join([][]byte{bytes.Join(lines[:start], nil), replacement.Bytes(), bytes.Join(lines[end:], nil)}, nil)
	if _, diagnostics := ParseMarkdown(path, result); hasErrors(diagnostics) {
		return nil, fmt.Errorf("updated field %q produced invalid document %s", field, path)
	}
	return result, nil
}

// SetCriterionSatisfied updates the boolean satisfied value of one acceptance
// criterion in a task document while preserving every other frontmatter byte
// and the complete Markdown body. Criteria use the block sequence layout shown
// in the protocol; flow-style sequences are rejected rather than reformatted.
func SetCriterionSatisfied(path string, raw []byte, index int, satisfied bool) ([]byte, error) {
	doc, diagnostics := ParseMarkdown(path, raw)
	if hasErrors(diagnostics) {
		return nil, fmt.Errorf("cannot update invalid document %s", path)
	}
	if doc.Kind != KindTask {
		return nil, fmt.Errorf("document %s is not a task", path)
	}
	items, ok := doc.Fields["acceptance_criteria"].([]any)
	if !ok || index < 0 || index >= len(items) {
		return nil, fmt.Errorf("document %s has no acceptance criterion %d", path, index+1)
	}
	lines := bytes.SplitAfter(raw, []byte{'\n'})
	frontmatter := false
	criteriaLine := -1
	closing := -1
	for i, line := range lines {
		content := bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"))
		if !frontmatter {
			if bytes.Equal(content, []byte("---")) {
				frontmatter = true
			}
			continue
		}
		if bytes.Equal(content, []byte("---")) {
			closing = i
			break
		}
		if criteriaLine < 0 {
			if name, _, found := strings.Cut(string(content), ":"); found && name == "acceptance_criteria" {
				criteriaLine = i
			}
		}
	}
	if criteriaLine < 0 || closing < 0 {
		return nil, fmt.Errorf("cannot locate acceptance_criteria in document %s", path)
	}
	itemIndent := -1
	var starts []int
	for i := criteriaLine + 1; i < closing; i++ {
		content := string(bytes.TrimSuffix(bytes.TrimSuffix(lines[i], []byte("\n")), []byte("\r")))
		left := strings.TrimLeft(content, " ")
		if left == content {
			break
		}
		indent := len(content) - len(left)
		if strings.HasPrefix(left, "- ") || left == "-" {
			if itemIndent < 0 {
				itemIndent = indent
			}
			if indent == itemIndent {
				starts = append(starts, i)
			}
		}
	}
	if index >= len(starts) {
		return nil, fmt.Errorf("cannot locate block sequence item for acceptance criterion %d in %s", index+1, path)
	}
	end := closing
	if index+1 < len(starts) {
		end = starts[index+1]
	}
	for i := starts[index]; i < end; i++ {
		line := lines[i]
		content := string(bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r")))
		ending := ""
		if bytes.HasSuffix(line, []byte("\n")) {
			ending = "\n"
			if bytes.HasSuffix(line, []byte("\r\n")) {
				ending = "\r\n"
			}
		}
		left := strings.TrimLeft(content, " ")
		indent := len(content) - len(left)
		prefix := strings.Repeat(" ", indent)
		body := left
		if i == starts[index] {
			if strings.HasPrefix(body, "- ") {
				prefix += "- "
				body = strings.TrimPrefix(body, "- ")
			} else if body == "-" {
				continue
			}
		}
		name, _, found := strings.Cut(body, ":")
		if !found || strings.TrimSpace(name) != "satisfied" {
			continue
		}
		lines[i] = []byte(prefix + "satisfied: " + strconv.FormatBool(satisfied) + ending)
		result := bytes.Join(lines, nil)
		if _, diagnostics := ParseMarkdown(path, result); hasErrors(diagnostics) {
			return nil, fmt.Errorf("updated criterion produced invalid document %s", path)
		}
		return result, nil
	}
	return nil, fmt.Errorf("acceptance criterion %d in %s has no satisfied field", index+1, path)
}

// Document is a parsed Markdown document. RawHeader and Body preserve the exact
// source bytes; readers never rewrite them as a side effect of parsing.
type Document struct {
	Path       string
	Kind       Kind
	Schema     string
	ID         string
	Fields     map[string]any
	FieldLines map[string]int
	RawHeader  []byte
	Body       []byte
}

// ParseMarkdown parses one frontmatter document without modifying its source.
func ParseMarkdown(path string, raw []byte) (Document, []Diagnostic) {
	doc := Document{Path: path}
	diagnostics := validateEncoding(path, raw)
	if hasErrors(diagnostics) {
		return doc, diagnostics
	}

	header, body, code, line := splitFrontmatter(raw)
	if code != "" {
		diagnostics = append(diagnostics, Diagnostic{
			Code: code, Severity: SeverityError, Path: path, Line: line,
			Message: frontmatterMessage(code), Remediation: "Add one YAML mapping between opening and closing `---` lines.",
		})
		return doc, diagnostics
	}

	fields, fieldLines, yamlDiagnostics := ParseYAMLMapping(path, header)
	for field, fieldLine := range fieldLines {
		fieldLines[field] = fieldLine + 1
	}
	for index := range yamlDiagnostics {
		if yamlDiagnostics[index].Line > 0 {
			yamlDiagnostics[index].Line++
		}
	}
	diagnostics = append(diagnostics, yamlDiagnostics...)
	if hasErrors(yamlDiagnostics) {
		return doc, diagnostics
	}
	doc.Fields = fields
	doc.FieldLines = fieldLines
	doc.RawHeader = append([]byte(nil), header...)
	doc.Body = append([]byte(nil), body...)

	schema, ok := fields["schema"].(string)
	if !ok {
		diagnostics = append(diagnostics, fieldDiagnostic(path, fieldLines, "schema", "field_type", "`schema` must be a string", "Set `schema` to a supported `dyad/<kind>@1` value."))
		return doc, diagnostics
	}
	doc.Schema = schema
	doc.Kind, ok = kindForSchema(schema)
	if !ok {
		diagnostics = append(diagnostics, fieldDiagnostic(path, fieldLines, "schema", "schema_unsupported", fmt.Sprintf("unsupported document schema %q", schema), "Use one of the schema versions listed in docs/protocol/v1.md."))
		return doc, diagnostics
	}

	id, ok := fields["id"].(string)
	if !ok || !isCanonicalUUIDv7(id) {
		diagnostics = append(diagnostics, fieldDiagnostic(path, fieldLines, "id", "id_invalid", "`id` must be a canonical lowercase UUIDv7", "Create a new UUIDv7 ID; do not derive identity from the file path or title."))
		return doc, diagnostics
	}
	doc.ID = id
	diagnostics = append(diagnostics, validateFields(doc)...)

	for field := range fields {
		if !knownField(doc.Kind, field) {
			diagnostic := fieldDiagnostic(path, fieldLines, field, "unknown_field", fmt.Sprintf("unknown field %q is preserved but not interpreted", field), "Check the document schema version; remove the field only if it is not needed by another tool.")
			diagnostic.Severity = SeverityWarning
			diagnostics = append(diagnostics, diagnostic)
		}
	}

	return doc, diagnostics
}

// ParseYAMLMapping parses the protocol's safe YAML subset into a mapping.
// It rejects duplicate keys, aliases, anchors, tags, merge keys, and multiple
// documents while preserving field source locations for diagnostics.
func ParseYAMLMapping(path string, raw []byte) (map[string]any, map[string]int, []Diagnostic) {
	return parseYAMLMapping(path, raw)
}

func validateEncoding(path string, raw []byte) []Diagnostic {
	if !utf8.Valid(raw) {
		return []Diagnostic{{Code: "invalid_utf8", Severity: SeverityError, Path: path, Message: "document is not valid UTF-8", Remediation: "Save the document as UTF-8."}}
	}
	if bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		return []Diagnostic{{Code: "bom_not_allowed", Severity: SeverityError, Path: path, Message: "UTF-8 byte-order marks are not allowed", Remediation: "Remove the byte-order mark and keep the document as UTF-8."}}
	}
	return nil
}

func splitFrontmatter(raw []byte) (header, body []byte, code string, line int) {
	firstEnd := bytes.IndexByte(raw, '\n')
	first := raw
	if firstEnd >= 0 {
		first = raw[:firstEnd]
	}
	first = bytes.TrimSuffix(first, []byte{'\r'})
	if !bytes.Equal(first, []byte("---")) {
		return nil, nil, "frontmatter_missing", 1
	}
	if firstEnd < 0 {
		return nil, nil, "frontmatter_unclosed", 1
	}

	headerStart := firstEnd + 1
	lineStart := headerStart
	lineNumber := 2
	for lineStart <= len(raw) {
		lineEnd := bytes.IndexByte(raw[lineStart:], '\n')
		if lineEnd < 0 {
			lineEnd = len(raw)
		} else {
			lineEnd += lineStart
		}
		candidate := bytes.TrimSuffix(raw[lineStart:lineEnd], []byte{'\r'})
		if bytes.Equal(candidate, []byte("---")) {
			bodyStart := lineEnd
			if bodyStart < len(raw) && raw[bodyStart] == '\n' {
				bodyStart++
			}
			return raw[headerStart:lineStart], raw[bodyStart:], "", 0
		}
		if lineEnd == len(raw) {
			break
		}
		lineStart = lineEnd + 1
		lineNumber++
	}
	return nil, nil, "frontmatter_unclosed", lineNumber
}

func kindForSchema(schema string) (Kind, bool) {
	switch schema {
	case "dyad/project@1":
		return KindProject, true
	case "dyad/context@1":
		return KindContext, true
	case "dyad/task@1":
		return KindTask, true
	case "dyad/decision@1":
		return KindDecision, true
	case "dyad/question@1":
		return KindQuestion, true
	case "dyad/release@1":
		return KindRelease, true
	default:
		return "", false
	}
}

func isCanonicalUUIDv7(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id.Version() == 7 && id.String() == value
}

func knownField(kind Kind, field string) bool {
	common := map[string]bool{"schema": true, "id": true, "legacy_id": true, "artifact_refs": true}
	fields := map[Kind]map[string]bool{
		KindProject:  {"title": true},
		KindContext:  {"scope": true, "parent_id": true, "path_scopes": true},
		KindTask:     {"title": true, "status": true, "parent_id": true, "depends_on": true, "decision_refs": true, "release_id": true, "path_scopes": true, "acceptance_criteria": true, "created_at": true, "updated_at": true, "completion_ratio": true, "partial_reason_decision_id": true, "last_summary": true},
		KindDecision: {"title": true, "status": true, "context": true, "options_considered": true, "decision": true, "consequences": true, "decided_at": true, "superseded_at": true, "supersedes_id": true, "superseded_by_id": true, "path_scopes": true, "created_at": true, "updated_at": true},
		KindQuestion: {"question": true, "priority": true, "status": true, "task_id": true, "release_id": true, "path_scopes": true, "resolution_decision_id": true, "resolved_at": true, "created_at": true, "updated_at": true},
		KindRelease:  {"name": true, "version_tag": true, "status": true, "task_ids": true, "question_ids": true, "forced": true, "cut_at": true, "git_commit": true, "git_tag": true, "git_remote_url": true, "created_at": true, "updated_at": true},
	}
	return common[field] || fields[kind][field]
}

func frontmatterMessage(code string) string {
	if code == "frontmatter_missing" {
		return "managed Markdown must begin with a YAML frontmatter block"
	}
	return "managed Markdown has no closing frontmatter delimiter"
}

func fieldDiagnostic(path string, lines map[string]int, field, code, message, remediation string) Diagnostic {
	return Diagnostic{Code: code, Severity: SeverityError, Path: path, Line: lines[field], Field: field, Message: message, Remediation: remediation}
}

func hasErrors(diagnostics []Diagnostic) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == SeverityError {
			return true
		}
	}
	return false
}
