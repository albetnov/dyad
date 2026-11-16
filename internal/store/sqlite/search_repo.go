package sqlite

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/search"
)

// SearchRepository is the FTS5-backed search repository.
type SearchRepository struct {
	db *gorm.DB
}

// NewSearchRepository constructs a search repository.
func NewSearchRepository(db *gorm.DB) *SearchRepository {
	return &SearchRepository{db: db}
}

var _ search.Repository = (*SearchRepository)(nil)

type searchRow struct {
	Kind         string
	RecordID     int64
	RecordNumber int64
	ProjectID    int64
	ProjectName  string
	Title        string
	Snippet      string
	Status       string
}

// Search runs a cross-project full-text query ordered by relevance.
func (r *SearchRepository) Search(ctx context.Context, query search.Query) ([]search.Result, error) {
	match := ftsQuery(query.Text)
	if match == "" {
		return []search.Result{}, nil
	}

	statement := strings.Builder{}
	statement.WriteString(`SELECT search_index.kind AS kind, search_index.record_id AS record_id,
		COALESCE(t.number, d.number, q.number, 0) AS record_number,
		search_index.project_id AS project_id, p.name AS project_name, search_index.title AS title,
		snippet(search_index, -1, '[', ']', ' … ', 16) AS snippet,
		COALESCE(t.status, d.status, q.status, '') AS status
		FROM search_index
		JOIN projects p ON p.id = search_index.project_id
		LEFT JOIN attachments a ON search_index.kind = 'attachment' AND a.id = search_index.record_id
		LEFT JOIN tasks t ON search_index.kind = 'task' AND t.id = search_index.record_id
		LEFT JOIN decisions d ON search_index.kind = 'decision' AND d.id = search_index.record_id
		LEFT JOIN questions q ON search_index.kind = 'question' AND q.id = search_index.record_id
		WHERE search_index MATCH ?
			AND (a.id IS NULL OR a.superseded_by_id IS NULL)`)
	args := []any{match}
	if query.Kind != nil {
		statement.WriteString(" AND search_index.kind = ?")
		args = append(args, string(*query.Kind))
	}
	if query.ProjectID != nil {
		statement.WriteString(" AND search_index.project_id = ?")
		args = append(args, int64(*query.ProjectID))
	}
	statement.WriteString(" ORDER BY bm25(search_index, 0, 0, 0, 3, 1), search_index.kind, search_index.record_id LIMIT ? OFFSET ?")
	args = append(args, query.Limit, query.Offset)

	var rows []searchRow
	if err := r.db.WithContext(ctx).Raw(statement.String(), args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("query search index: %w", err)
	}

	results := make([]search.Result, 0, len(rows))
	for _, row := range rows {
		results = append(results, search.Result{
			Kind:        search.Kind(row.Kind),
			ID:          recordID(row.Kind, row.RecordID, row.RecordNumber),
			ProjectID:   core.ProjectID(row.ProjectID),
			ProjectName: row.ProjectName,
			Title:       row.Title,
			Snippet:     row.Snippet,
			Status:      row.Status,
		})
	}
	return results, nil
}

func recordID(kind string, id, number int64) string {
	switch search.Kind(kind) {
	case search.KindTask:
		return core.TaskNumber(number).String()
	case search.KindDecision:
		return core.DecisionNumber(number).String()
	case search.KindQuestion:
		return core.QuestionNumber(number).String()
	case search.KindAttachment:
		return core.AttachmentID(id).String()
	default:
		return fmt.Sprintf("%d", id)
	}
}

// ftsQuery treats input as text, never as FTS syntax. Bound the number of
// distinct terms to keep generated expressions and prefix lookups manageable.
func ftsQuery(text string) string {
	const maxTerms = 16
	terms := make([]string, 0, maxTerms)
	seen := make(map[string]bool)
	for _, field := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	}) {
		if seen[field] {
			continue
		}
		seen[field] = true
		terms = append(terms, `"`+field+`"*`)
		if len(terms) == maxTerms {
			break
		}
	}
	return strings.Join(terms, " OR ")
}
