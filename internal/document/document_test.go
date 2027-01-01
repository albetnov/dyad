package document

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseMarkdownFixtures(t *testing.T) {
	cases := []struct {
		name        string
		wantError   string
		wantWarning string
		wantKind    Kind
	}{
		{name: "valid-task.md", wantKind: KindTask},
		{name: "duplicate-key.md", wantError: "yaml_duplicate_key"},
		{name: "alias.md", wantError: "yaml_alias_not_allowed"},
		{name: "unknown-field.md", wantWarning: "unknown_field", wantKind: KindProject},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", test.name))
			if err != nil {
				t.Fatal(err)
			}
			doc, diagnostics := ParseMarkdown(".dyad/tasks/example.md", raw)
			if test.wantKind != "" && doc.Kind != test.wantKind {
				t.Fatalf("kind = %q, want %q", doc.Kind, test.wantKind)
			}
			if test.name == "valid-task.md" && string(doc.Body) != "\n## Objective\n\nPreserve optimistic state after a request timeout.\n" {
				t.Fatalf("body bytes changed: %q", doc.Body)
			}
			foundError, foundWarning := false, false
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == test.wantError && diagnostic.Severity == SeverityError {
					foundError = true
				}
				if diagnostic.Code == test.wantWarning && diagnostic.Severity == SeverityWarning {
					foundWarning = true
				}
			}
			if test.wantError != "" && !foundError {
				t.Fatalf("diagnostics = %#v, want error %q", diagnostics, test.wantError)
			}
			if test.wantWarning != "" && !foundWarning {
				t.Fatalf("diagnostics = %#v, want warning %q", diagnostics, test.wantWarning)
			}
		})
	}
}

func TestSetScalarFieldPreservesOtherFrontmatterAndBody(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "valid-task.md"))
	if err != nil {
		t.Fatal(err)
	}
	updated, err := SetScalarField(".dyad/tasks/task.md", raw, "status", "done")
	if err != nil {
		t.Fatal(err)
	}
	doc, diagnostics := ParseMarkdown(".dyad/tasks/task.md", updated)
	if hasErrors(diagnostics) {
		t.Fatalf("updated document is invalid: %#v", diagnostics)
	}
	if doc.Fields["status"] != "done" {
		t.Fatalf("status = %#v, want done", doc.Fields["status"])
	}
	if string(doc.Body) != "\n## Objective\n\nPreserve optimistic state after a request timeout.\n" {
		t.Fatalf("body changed: %q", doc.Body)
	}
	if !strings.Contains(string(updated), "title: Implement timeout handling\n") {
		t.Fatalf("unrelated frontmatter changed: %q", updated)
	}

	crlf := strings.ReplaceAll(string(raw), "\n", "\r\n")
	updatedCRLF, err := SetScalarField(".dyad/tasks/task.md", []byte(crlf), "status", "blocked")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updatedCRLF), "status: \"blocked\"\r\n") {
		t.Fatalf("updated field did not preserve CRLF: %q", updatedCRLF)
	}
	if strings.Count(string(updatedCRLF), "\r\n") != strings.Count(crlf, "\r\n") {
		t.Fatalf("line endings changed: before=%d after=%d", strings.Count(crlf, "\r\n"), strings.Count(string(updatedCRLF), "\r\n"))
	}
}

func TestSetStringListFieldPreservesOtherBytes(t *testing.T) {
	raw := []byte("---\nschema: dyad/task@1\nid: 0190a219-7c00-7000-8000-000000000005\ntitle: Scope test\nstatus: unassigned\ndepends_on: []\npath_scopes: []\nacceptance_criteria:\n  - text: Keep bytes.\n    satisfied: false\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n\nBody bytes stay.\n")
	updated, err := SetStringListField(".dyad/tasks/task.md", raw, "path_scopes", []string{"lib/**", "integration_test/flow_test.dart"})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(string(raw), "path_scopes: []\n", "path_scopes:\n  - \"lib/**\"\n  - \"integration_test/flow_test.dart\"\n", 1)
	if string(updated) != want {
		t.Fatalf("updated bytes = %q, want %q", updated, want)
	}
	updatedAgain, err := SetStringListField(".dyad/tasks/task.md", updated, "path_scopes", []string{"internal/cli"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updatedAgain), "path_scopes:\n  - \"internal/cli\"\nacceptance_criteria:") {
		t.Fatalf("block sequence was not replaced cleanly: %q", updatedAgain)
	}
	empty, err := SetStringListField(".dyad/tasks/task.md", updatedAgain, "path_scopes", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(empty), "path_scopes: []\nacceptance_criteria:") {
		t.Fatalf("empty list was not rendered as flow empty: %q", empty)
	}
	if _, err := SetStringListField(".dyad/tasks/task.md", empty, "missing", []string{"x"}); err == nil {
		t.Fatal("missing field update succeeded")
	}
}

func TestSetCriterionSatisfiedPreservesOtherBytes(t *testing.T) {
	raw := []byte("---\nschema: dyad/task@1\nid: 0190a219-7c00-7000-8000-000000000004\ntitle: Two criteria\nstatus: unassigned\ndepends_on: []\npath_scopes: []\nacceptance_criteria:\n  - text: First criterion.\n    satisfied: false\n  - text: Second criterion.\n    satisfied: false\n  - text: Third criterion.\n    satisfied: true\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n\nBody bytes stay.\n")
	updated, err := SetCriterionSatisfied(".dyad/tasks/task.md", raw, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(string(raw), "  - text: Second criterion.\n    satisfied: false", "  - text: Second criterion.\n    satisfied: true", 1)
	if string(updated) != want {
		t.Fatalf("updated bytes = %q, want %q", updated, want)
	}
	updated, err = SetCriterionSatisfied(".dyad/tasks/task.md", updated, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), "  - text: Third criterion.\n    satisfied: false") {
		t.Fatalf("third criterion was not set false: %q", updated)
	}
	if _, err := SetCriterionSatisfied(".dyad/tasks/task.md", updated, 3, true); err == nil {
		t.Fatal("out-of-range criterion index succeeded")
	}
	flow := []byte(strings.Replace(string(raw), "acceptance_criteria:\n  - text: First criterion.\n    satisfied: false\n  - text: Second criterion.\n    satisfied: false\n  - text: Third criterion.\n    satisfied: true", "acceptance_criteria: [{text: First criterion., satisfied: false}]", 1))
	if _, err := SetCriterionSatisfied(".dyad/tasks/task.md", flow, 0, true); err == nil {
		t.Fatal("flow-style criterion sequence was silently reformatted")
	}
}

func TestLifecycleStatusesRequireEventTimestamps(t *testing.T) {
	decision := []byte("---\nschema: dyad/decision@1\nid: 0190a219-7c00-7000-8000-000000000050\ntitle: Accepted without time\nstatus: accepted\ncontext: Context\noptions_considered: []\ndecision: Chosen.\nconsequences: Consequences.\ndecided_at: null\nsuperseded_at: null\nsupersedes_id: null\nsuperseded_by_id: null\npath_scopes: []\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n")
	_, diagnostics := ParseMarkdown(".dyad/decisions/example.md", decision)
	if !hasErrors(diagnostics) || !hasCode(diagnostics, "lifecycle_invalid") {
		t.Fatalf("accepted decision without decided_at diagnostics = %#v", diagnostics)
	}
	question := []byte("---\nschema: dyad/question@1\nid: 0190a219-7c00-7000-8000-000000000051\nquestion: Which behavior?\npriority: medium\nstatus: resolved\ntask_id: null\nrelease_id: null\npath_scopes: []\nresolution_decision_id: 0190a219-7c00-7000-8000-000000000050\nresolved_at: null\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n")
	_, diagnostics = ParseMarkdown(".dyad/questions/example.md", question)
	if !hasErrors(diagnostics) || !hasCode(diagnostics, "lifecycle_invalid") {
		t.Fatalf("resolved question without resolved_at diagnostics = %#v", diagnostics)
	}
}

func hasCode(diagnostics []Diagnostic, code string) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code {
			return true
		}
	}
	return false
}

func TestParseMarkdownRejectsInvalidEncodingAndFrontmatter(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
		code string
	}{
		{name: "invalid-utf8", raw: []byte{0xff}, code: "invalid_utf8"},
		{name: "bom", raw: append([]byte{0xef, 0xbb, 0xbf}, []byte("---\n---\n")...), code: "bom_not_allowed"},
		{name: "missing-frontmatter", raw: []byte("# title\n"), code: "frontmatter_missing"},
		{name: "unclosed-frontmatter", raw: []byte("---\nschema: dyad/project@1\n"), code: "frontmatter_unclosed"},
		{name: "duplicate-id", raw: []byte(strings.ReplaceAll(string(validProject), "title: Example", "id: 0190a219-7c00-7000-8000-000000000009\ntitle: Example")), code: "yaml_duplicate_key"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, diagnostics := ParseMarkdown(".dyad/PROJECT.md", test.raw)
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == test.code {
					return
				}
			}
			t.Fatalf("diagnostics = %#v, want %q", diagnostics, test.code)
		})
	}
}

func TestDirectoryContextRequiresPortableScope(t *testing.T) {
	valid := []byte("---\nschema: dyad/context@1\nid: 0190a219-7c00-7000-8000-000000000030\nscope: directory\nparent_id: 0190a219-7c00-7000-8000-000000000003\npath_scopes:\n  - src/**/*.go\n---\n")
	doc, diagnostics := ParseMarkdown(".dyad/contexts/source.md", valid)
	if doc.Kind != KindContext || hasErrors(diagnostics) {
		t.Fatalf("valid scoped context rejected: %#v", diagnostics)
	}

	unsafe := []byte(strings.Replace(string(valid), "src/**/*.go", "../private/**", 1))
	_, diagnostics = ParseMarkdown(".dyad/contexts/source.md", unsafe)
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "path_scope_invalid" {
			return
		}
	}
	t.Fatalf("unsafe path scope not rejected: %#v", diagnostics)
}

func TestParsePlannedReleaseAllowsNullCutTime(t *testing.T) {
	raw := []byte("---\nschema: dyad/release@1\nid: 0190a219-7c00-7000-8000-000000000040\nname: First preview\nversion_tag: 0.1.0\nstatus: planned\ntask_ids: []\nquestion_ids: []\nforced: false\ncut_at: null\ngit_commit: \"\"\ngit_tag: \"\"\ngit_remote_url: \"\"\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n")
	doc, diagnostics := ParseMarkdown(".dyad/releases/preview.md", raw)
	if doc.Kind != KindRelease || hasErrors(diagnostics) {
		t.Fatalf("valid planned release rejected: %#v", diagnostics)
	}
}

func TestDecisionAndQuestionOptionalEventTimes(t *testing.T) {
	decision := []byte("---\nschema: dyad/decision@1\nid: 0190a219-7c00-7000-8000-000000000050\ntitle: Proposed decision\nstatus: proposed\ncontext: Context\noptions_considered: []\ndecision: \"\"\nconsequences: \"\"\ndecided_at: null\nsuperseded_at: null\nsupersedes_id: null\nsuperseded_by_id: null\npath_scopes: []\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n")
	if _, diagnostics := ParseMarkdown(".dyad/decisions/proposed.md", decision); hasErrors(diagnostics) {
		t.Fatalf("valid proposed decision rejected: %#v", diagnostics)
	}
	question := []byte("---\nschema: dyad/question@1\nid: 0190a219-7c00-7000-8000-000000000051\nquestion: Which behavior should be used?\npriority: medium\nstatus: open\ntask_id: null\nrelease_id: null\npath_scopes: []\nresolution_decision_id: null\nresolved_at: null\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n")
	if _, diagnostics := ParseMarkdown(".dyad/questions/open.md", question); hasErrors(diagnostics) {
		t.Fatalf("valid open question rejected: %#v", diagnostics)
	}
}

func TestUnknownYAMLCoreScalarsRemainVisible(t *testing.T) {
	raw := strings.Replace(string(validProject), "title: Example\n---", "title: Example\nfuture_count: 999999999999999999999999999999999999999999999999999999\nlegacy_flag: yes\n---", 1)
	doc, diagnostics := ParseMarkdown(".dyad/PROJECT.md", []byte(raw))
	if doc.Fields["future_count"] == nil || doc.Fields["legacy_flag"] != "yes" {
		t.Fatalf("unknown scalar fields were dropped: %#v", doc.Fields)
	}
	if !hasWarning(diagnostics, "unknown_field") {
		t.Fatalf("unknown fields did not produce warnings: %#v", diagnostics)
	}
}

func TestUnknownNestedFieldsArePreservedAsWarnings(t *testing.T) {
	raw := []byte("---\nschema: dyad/task@1\nid: 0190a219-7c00-7000-8000-000000000099\ntitle: Example task\nstatus: unassigned\nparent_id: null\ndepends_on: []\ndecision_refs: []\nrelease_id: null\npath_scopes: []\nacceptance_criteria:\n  - text: The behavior is reviewable.\n    satisfied: false\n    measurement: A future extension.\nartifact_refs:\n  - path: .dyad/artifacts/example.bin\n    visibility: durable\n    future_caption: A future extension.\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n")
	doc, diagnostics := ParseMarkdown(".dyad/tasks/example.md", raw)
	if doc.Kind != KindTask || hasErrors(diagnostics) {
		t.Fatalf("future nested fields invalidated the task: %#v", diagnostics)
	}
	criteria := doc.Fields["acceptance_criteria"].([]any)
	if criteria[0].(map[string]any)["measurement"] == nil {
		t.Fatal("unknown acceptance-criterion field was dropped")
	}
	refs := doc.Fields["artifact_refs"].([]any)
	if refs[0].(map[string]any)["future_caption"] == nil {
		t.Fatal("unknown artifact-reference field was dropped")
	}
	unknownWarnings := 0
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "unknown_field" && diagnostic.Severity == SeverityWarning {
			unknownWarnings++
		}
	}
	if unknownWarnings != 2 {
		t.Fatalf("unknown-field warnings = %d, want 2: %#v", unknownWarnings, diagnostics)
	}
}

func TestYAMLTabIsAllowedInQuotedValueButNotIndentation(t *testing.T) {
	quoted := strings.Replace(string(validProject), "title: Example", "title: \"A\tB\"", 1)
	doc, diagnostics := ParseMarkdown(".dyad/PROJECT.md", []byte(quoted))
	if hasErrors(diagnostics) || doc.Fields["title"] != "A\tB" {
		t.Fatalf("quoted tab value rejected: %#v", diagnostics)
	}
	indented := strings.Replace(string(validProject), "title: Example", "\ttitle: Example", 1)
	_, diagnostics = ParseMarkdown(".dyad/PROJECT.md", []byte(indented))
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "yaml_syntax" {
			return
		}
	}
	t.Fatalf("indentation tab was not rejected: %#v", diagnostics)
}

func hasWarning(diagnostics []Diagnostic, code string) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code && diagnostic.Severity == SeverityWarning {
			return true
		}
	}
	return false
}

var validProject = []byte("---\nschema: dyad/project@1\nid: 0190a219-7c00-7000-8000-000000000002\ntitle: Example\n---\n")
