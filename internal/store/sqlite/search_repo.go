package sqlite

import (
	"context"
	"fmt"
	"strings"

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
}

// Search runs a cross-project full-text query, newest ranking first.
func (r *SearchRepository) Search(ctx context.Context, query search.Query) ([]search.Result, error) {
	match := ftsQuery(query.Text)
	if match == "" {
		return []search.Result{}, nil
	}

	statement := strings.Builder{}
	statement.WriteString(`SELECT search_index.kind AS kind, search_index.record_id AS record_id,
		COALESCE(t.number, d.number, q.number, 0) AS record_number,
		search_index.project_id AS project_id, p.name AS project_name, search_index.title AS title,
		snippet(search_index, -1, '[', ']', ' … ', 16) AS snippet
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
	statement.WriteString(" ORDER BY bm25(search_index), search_index.kind, search_index.record_id LIMIT ? OFFSET ?")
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

// ftsQuery turns user text into a safe FTS5 prefix query. Each whitespace term
// is quoted so operators in the input are never interpreted as syntax.
func ftsQuery(text string) string {
	terms := make([]string, 0, len(strings.Fields(text)))
	for _, field := range strings.Fields(text) {
		field = strings.ReplaceAll(field, `"`, `""`)
		if field == "" {
			continue
		}
		terms = append(terms, `"`+field+`"*`)
	}
	return strings.Join(terms, " ")
}
