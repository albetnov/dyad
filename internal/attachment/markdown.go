package attachment

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/albetnov/dyad/internal/core"
)

// maxReadRanges bounds how many ranges one get_attachment call may request.
const maxReadRanges = 100

// MarkdownSection is one ATX heading and the line span it owns. A section runs
// from its heading through the line before the next heading of the same or
// higher level, so its subsections are included.
type MarkdownSection struct {
	ID        string
	Title     string
	Level     int
	StartLine int
	EndLine   int
}

// RangeInput selects lines or one Markdown section of a text attachment.
// Section is used alone; otherwise StartLine and EndLine select an inclusive
// 1-based line range, with EndLine defaulting to StartLine.
type RangeInput struct {
	StartLine int
	EndLine   int
	Section   string
}

// Range is one resolved range and its bytes.
type Range struct {
	// Section is the resolved Markdown section id, or empty for a line range.
	Section string
	// Title is the resolved section's heading, or empty for a line range.
	Title     string
	StartLine int
	EndLine   int
	Data      []byte
}

// markdownDocument is the cached parse of one immutable attachment revision.
type markdownDocument struct {
	lines    []string
	sections []MarkdownSection
}

// IsMarkdownMedia reports whether a media type names Markdown.
func IsMarkdownMedia(mediaType string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "text/markdown", "text/x-markdown":
		return true
	default:
		return false
	}
}

// MarkdownSections returns the section table of contents for a Markdown
// attachment. The parse is cached per revision.
func (s *Service) MarkdownSections(ctx context.Context, id core.AttachmentID) ([]MarkdownSection, error) {
	item, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !IsMarkdownMedia(item.MediaType) {
		return nil, fmt.Errorf("%w: attachment %s is not Markdown", core.ErrInvalidInput, id)
	}
	doc, err := s.loadMarkdown(ctx, item)
	if err != nil {
		return nil, err
	}
	return append([]MarkdownSection(nil), doc.sections...), nil
}

// ReadRanges returns the requested text ranges. Any text media supports line
// ranges; Markdown also resolves a section id or heading title. Each range and
// the combined payload are capped at MaxReadLimit bytes.
func (s *Service) ReadRanges(ctx context.Context, id core.AttachmentID, inputs []RangeInput) ([]Range, error) {
	if !id.Valid() {
		return nil, fmt.Errorf("%w: attachment id is required", core.ErrInvalidInput)
	}
	if len(inputs) == 0 {
		return nil, fmt.Errorf("%w: at least one range is required", core.ErrInvalidInput)
	}
	if len(inputs) > maxReadRanges {
		return nil, fmt.Errorf("%w: at most %d ranges are allowed", core.ErrInvalidInput, maxReadRanges)
	}

	item, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !IsTextMedia(item.MediaType) {
		return nil, fmt.Errorf("%w: attachment %s is not text", core.ErrInvalidInput, id)
	}

	markdown := IsMarkdownMedia(item.MediaType)
	for _, input := range inputs {
		section := strings.TrimSpace(input.Section)
		if section != "" && (input.StartLine != 0 || input.EndLine != 0) {
			return nil, fmt.Errorf("%w: a range takes either section or start_line/end_line", core.ErrInvalidInput)
		}
		if section != "" {
			if !markdown {
				return nil, fmt.Errorf("%w: section ranges require Markdown", core.ErrInvalidInput)
			}
			continue
		}
		if input.StartLine < 1 {
			return nil, fmt.Errorf("%w: start_line must be at least 1", core.ErrInvalidInput)
		}
		if input.EndLine != 0 && input.EndLine < input.StartLine {
			return nil, fmt.Errorf("%w: end_line must not be before start_line", core.ErrInvalidInput)
		}
	}

	var doc *markdownDocument
	var lines []string
	if markdown {
		doc, err = s.loadMarkdown(ctx, item)
		if err != nil {
			return nil, err
		}
		lines = doc.lines
	} else {
		content, err := s.readTextContent(ctx, item)
		if err != nil {
			return nil, err
		}
		lines = splitTextLines(content)
	}

	ranges := make([]Range, 0, len(inputs))
	total := 0
	for _, input := range inputs {
		resolved := Range{StartLine: input.StartLine, EndLine: input.EndLine}
		if section := strings.TrimSpace(input.Section); section != "" {
			found, err := doc.findSection(section)
			if err != nil {
				return nil, err
			}
			resolved.Section = found.ID
			resolved.Title = found.Title
			resolved.StartLine = found.StartLine
			resolved.EndLine = found.EndLine
		} else if resolved.EndLine == 0 {
			resolved.EndLine = resolved.StartLine
		}

		if resolved.StartLine < 1 || resolved.EndLine < resolved.StartLine || resolved.EndLine > len(lines) {
			return nil, fmt.Errorf("%w: range %d-%d is outside the %d-line attachment", core.ErrInvalidInput, resolved.StartLine, resolved.EndLine, len(lines))
		}
		data := []byte(strings.Join(lines[resolved.StartLine-1:resolved.EndLine], ""))
		if len(data) > MaxReadLimit {
			return nil, fmt.Errorf("%w: range %d-%d is %d bytes, above the %d byte limit", core.ErrInvalidInput, resolved.StartLine, resolved.EndLine, len(data), MaxReadLimit)
		}
		total += len(data)
		if total > MaxReadLimit {
			return nil, fmt.Errorf("%w: ranges total %d bytes, above the %d byte limit", core.ErrInvalidInput, total, MaxReadLimit)
		}
		resolved.Data = data
		ranges = append(ranges, resolved)
	}
	return ranges, nil
}

// loadMarkdown parses and caches a Markdown revision. Revisions are immutable,
// so the cache key is the attachment ID and no invalidation is needed until a
// hard delete.
func (s *Service) loadMarkdown(ctx context.Context, item Attachment) (*markdownDocument, error) {
	if cached, ok := s.markdownCache.Load(item.ID); ok {
		return cached.(*markdownDocument), nil
	}
	content, err := s.readTextContent(ctx, item)
	if err != nil {
		return nil, err
	}
	doc := buildMarkdownDocument(content)
	actual, _ := s.markdownCache.LoadOrStore(item.ID, doc)
	return actual.(*markdownDocument), nil
}

// readTextContent materializes a complete text revision and verifies its
// recorded size.
func (s *Service) readTextContent(ctx context.Context, item Attachment) ([]byte, error) {
	var (
		data []byte
		err  error
	)
	if item.IsDelta() {
		data, err = s.materializeChain(ctx, item)
	} else {
		data, err = s.readStored(item)
	}
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != item.Size {
		return nil, fmt.Errorf("read attachment %s: read %d bytes, recorded %d", item.ID, len(data), item.Size)
	}
	s.cacheFinal(ctx, item, data)
	return data, nil
}

// TextLines splits UTF-8 content into lines using the boundaries Markdown
// section spans address. A trailing newline does not add an empty line.
func TextLines(content []byte) []string {
	return splitTextLines(content)
}

func splitTextLines(content []byte) []string {
	if len(content) == 0 {
		return []string{""}
	}
	lines := strings.SplitAfter(string(content), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func buildMarkdownDocument(content []byte) *markdownDocument {
	lines := splitTextLines(content)
	sections := parseMarkdownHeadings(lines)

	ids := make(map[string]bool, len(sections))
	for i := range sections {
		sections[i].ID = uniqueSectionID(ids, slugify(sections[i].Title))
	}
	for i := range sections {
		end := len(lines)
		for j := i + 1; j < len(sections); j++ {
			if sections[j].Level <= sections[i].Level {
				end = sections[j].StartLine - 1
				break
			}
		}
		if end < sections[i].StartLine {
			end = sections[i].StartLine
		}
		sections[i].EndLine = end
	}
	return &markdownDocument{lines: lines, sections: sections}
}

func parseMarkdownHeadings(lines []string) []MarkdownSection {
	sections := make([]MarkdownSection, 0, 16)
	inFence := false
	var fenceChar byte
	fenceLen := 0
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if inFence {
			if count, char := fenceRun(trimmed); count >= fenceLen && char == fenceChar {
				inFence = false
			}
			continue
		}
		if count, char := fenceRun(trimmed); count >= 3 {
			inFence = true
			fenceChar = char
			fenceLen = count
			continue
		}
		level, title, ok := parseATXHeading(line)
		if !ok {
			continue
		}
		sections = append(sections, MarkdownSection{
			Title:     title,
			Level:     level,
			StartLine: i + 1,
		})
	}
	return sections
}

func fenceRun(line string) (int, byte) {
	if line == "" || (line[0] != '`' && line[0] != '~') {
		return 0, 0
	}
	char := line[0]
	count := 0
	for count < len(line) && line[count] == char {
		count++
	}
	return count, char
}

func parseATXHeading(line string) (int, string, bool) {
	text := strings.TrimRight(line, "\r\n")
	indent := 0
	for indent < len(text) && indent < 3 && text[indent] == ' ' {
		indent++
	}
	start := indent
	for indent < len(text) && text[indent] == '#' {
		indent++
	}
	level := indent - start
	if level == 0 || level > 6 {
		return 0, "", false
	}
	if indent < len(text) && text[indent] != ' ' && text[indent] != '\t' {
		return 0, "", false
	}
	title := strings.TrimSpace(text[indent:])
	// A closing hash sequence must follow whitespace; "C#" is part of the title.
	trimmed := strings.TrimRight(title, " \t")
	hashes := len(trimmed)
	for hashes > 0 && trimmed[hashes-1] == '#' {
		hashes--
	}
	if hashes < len(trimmed) {
		if hashes == 0 {
			title = ""
		} else if trimmed[hashes-1] == ' ' || trimmed[hashes-1] == '\t' {
			title = strings.TrimSpace(trimmed[:hashes])
		} else {
			title = trimmed
		}
	} else {
		title = trimmed
	}
	return level, title, true
}

func slugify(title string) string {
	var builder strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			builder.WriteRune(r)
			lastDash = false
		case !lastDash && builder.Len() > 0:
			builder.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(builder.String(), "-")
	if slug == "" {
		return "section"
	}
	return slug
}

func uniqueSectionID(seen map[string]bool, base string) string {
	candidate := base
	for suffix := 1; seen[candidate]; suffix++ {
		candidate = fmt.Sprintf("%s-%d", base, suffix)
	}
	seen[candidate] = true
	return candidate
}

func (d *markdownDocument) findSection(value string) (MarkdownSection, error) {
	query := strings.TrimSpace(value)
	query = strings.TrimSpace(strings.TrimLeft(query, "#"))
	if query == "" {
		return MarkdownSection{}, fmt.Errorf("%w: markdown section is required", core.ErrInvalidInput)
	}
	slug := slugify(query)

	var byID *MarkdownSection
	titles := make([]MarkdownSection, 0, 2)
	for i := range d.sections {
		section := &d.sections[i]
		if section.ID == query || section.ID == slug {
			byID = section
		}
		if strings.EqualFold(section.Title, query) {
			titles = append(titles, *section)
		}
	}
	if byID != nil {
		return *byID, nil
	}
	switch len(titles) {
	case 1:
		return titles[0], nil
	case 0:
		return MarkdownSection{}, fmt.Errorf("%w: markdown section %q not found; request the attachment without ranges for the table of contents", core.ErrInvalidInput, value)
	default:
		ids := make([]string, 0, len(titles))
		for _, section := range titles {
			ids = append(ids, section.ID)
		}
		return MarkdownSection{}, fmt.Errorf("%w: markdown section %q is ambiguous; use one of %s", core.ErrInvalidInput, value, strings.Join(ids, ", "))
	}
}
