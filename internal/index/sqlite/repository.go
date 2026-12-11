package sqlite

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/index"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Store) LoadParsed(ctx context.Context, path, digest string) (document.Document, []document.Diagnostic, bool, error) {
	var row parseCacheRow
	err := s.gorm.WithContext(ctx).Where("path = ? AND digest = ?", path, digest).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return document.Document{}, nil, false, nil
	}
	if err != nil {
		return document.Document{}, nil, false, err
	}
	var doc document.Document
	if err := json.Unmarshal(row.Document, &doc); err != nil {
		return document.Document{}, nil, false, nil
	}
	var diagnostics []document.Diagnostic
	if err := json.Unmarshal(row.Diagnostics, &diagnostics); err != nil {
		return document.Document{}, nil, false, nil
	}
	return doc, diagnostics, true, nil
}

func (s *Store) Synchronize(ctx context.Context, snapshot index.Snapshot) (index.State, error) {
	var state index.State
	err := s.gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		oldRoot, err := getMeta(tx, "root")
		if err != nil {
			return err
		}
		if oldRoot != "" && oldRoot != snapshot.Root {
			return fmt.Errorf("index belongs to a different worktree root; rebuild this disposable index")
		}
		oldGenerationText, err := getMeta(tx, "generation")
		if err != nil {
			return err
		}
		oldGeneration := int64(0)
		if oldGenerationText != "" {
			if _, err := fmt.Sscan(oldGenerationText, &oldGeneration); err != nil {
				return fmt.Errorf("read index generation: %w", err)
			}
		}
		oldGraphDigest, err := getMeta(tx, "graph_digest")
		if err != nil {
			return err
		}
		oldWorkspaceID, err := getMeta(tx, "workspace_id")
		if err != nil {
			return err
		}
		oldValid, err := getMeta(tx, "valid")
		if err != nil {
			return err
		}
		diagnosticsJSON, err := json.Marshal(snapshot.Diagnostics)
		if err != nil {
			return fmt.Errorf("encode validation diagnostics: %w", err)
		}
		indexDiagnosticsJSON, err := json.Marshal(snapshot.IndexDiagnostics)
		if err != nil {
			return fmt.Errorf("encode index diagnostics: %w", err)
		}
		validText := fmt.Sprint(snapshot.Valid)
		changed := snapshot.WorkspaceID != oldWorkspaceID || validText != oldValid
		oldDiagnostics, err := getMeta(tx, "diagnostics")
		if err != nil {
			return err
		}
		oldIndexDiagnostics, err := getMeta(tx, "index_diagnostics")
		if err != nil {
			return err
		}
		if string(diagnosticsJSON) != oldDiagnostics || string(indexDiagnosticsJSON) != oldIndexDiagnostics {
			changed = true
		}

		records := make([]index.FileRecord, 0, len(snapshot.Documents)+len(snapshot.Artifacts))
		records = append(records, snapshot.Documents...)
		records = append(records, snapshot.Artifacts...)
		desired := make(map[string]index.FileRecord, len(records))
		for _, record := range records {
			desired[record.Key] = record
		}
		var existing []fileRow
		if err := tx.Find(&existing).Error; err != nil {
			return fmt.Errorf("load indexed files: %w", err)
		}
		existingByKey := make(map[string]fileRow, len(existing))
		for _, row := range existing {
			existingByKey[row.Key] = row
			if _, keep := desired[row.Key]; keep {
				continue
			}
			if err := tx.Delete(&searchRow{}, "key = ?", row.Key).Error; err != nil {
				return fmt.Errorf("remove stale search entry %s: %w", row.Key, err)
			}
			if err := tx.Delete(&fileRow{}, "key = ?", row.Key).Error; err != nil {
				return fmt.Errorf("remove stale indexed file %s: %w", row.Key, err)
			}
			changed = true
		}

		cacheFiles := make(map[string]string, len(snapshot.Documents))
		for _, record := range snapshot.Documents {
			if record.Digest != "" {
				cacheFiles[record.Path] = record.Digest
				parseDiagnostics, err := json.Marshal(record.ParseDiagnostics)
				if err != nil {
					return fmt.Errorf("encode parse diagnostics for %s: %w", record.Path, err)
				}
				cacheRow := parseCacheRow{Path: record.Path, Digest: record.Digest, Document: record.ParsedJSON, Diagnostics: parseDiagnostics}
				if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "path"}, {Name: "digest"}}, DoUpdates: clause.AssignmentColumns([]string{"document", "diagnostics"})}).Create(&cacheRow).Error; err != nil {
					return fmt.Errorf("save parse cache for %s: %w", record.Path, err)
				}
			}
		}
		var cachedParses []parseCacheRow
		if err := tx.Find(&cachedParses).Error; err != nil {
			return fmt.Errorf("load parser cache entries: %w", err)
		}
		for _, cached := range cachedParses {
			if currentDigest, keep := cacheFiles[cached.Path]; !keep || currentDigest != cached.Digest {
				if err := tx.Delete(&parseCacheRow{}, "path = ? AND digest = ?", cached.Path, cached.Digest).Error; err != nil {
					return fmt.Errorf("remove stale parser cache %s: %w", cached.Path, err)
				}
			}
		}

		for _, record := range records {
			diagnosticsJSON, err := json.Marshal(record.Diagnostics)
			if err != nil {
				return fmt.Errorf("encode diagnostics for %s: %w", record.Path, err)
			}
			parseDiagnosticsJSON, err := json.Marshal(record.ParseDiagnostics)
			if err != nil {
				return fmt.Errorf("encode parse diagnostics for %s: %w", record.Path, err)
			}
			row := fileRow{
				Key: record.Key, Path: record.Path, Digest: record.Digest, Kind: record.Kind,
				RecordID: record.ID, Title: record.Title, Text: record.Text, Size: record.Size,
				ModifiedAt: record.ModifiedAt.UTC().UnixNano(), Valid: record.Valid, Sealed: record.Sealed,
				ParsedJSON: record.ParsedJSON, ParseDiagnosticsJSON: parseDiagnosticsJSON,
				DiagnosticsJSON: diagnosticsJSON,
			}
			old, exists := existingByKey[record.Key]
			if !exists || !sameFileRow(old, row) {
				if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{
					"path", "digest", "kind", "record_id", "title", "text", "size", "modified_at", "valid", "sealed", "parsed_json", "parse_diagnostics_json", "diagnostics_json",
				})}).Create(&row).Error; err != nil {
					return fmt.Errorf("update indexed file %s: %w", record.Path, err)
				}
				changed = true
			}
			if record.Valid && strings.TrimSpace(record.Text) != "" {
				search := searchRow{Key: record.Key, Path: record.Path, Kind: record.Kind, RecordID: record.ID, Title: record.Title, Body: record.Text, Sealed: record.Sealed}
				var oldSearch searchRow
				searchErr := tx.Where("key = ?", record.Key).Take(&oldSearch).Error
				if errors.Is(searchErr, gorm.ErrRecordNotFound) || (searchErr == nil && oldSearch != search) {
					if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, UpdateAll: true}).Create(&search).Error; err != nil {
						return fmt.Errorf("update full-text entry %s: %w", record.Key, err)
					}
				} else if searchErr != nil {
					return fmt.Errorf("read full-text entry %s: %w", record.Key, searchErr)
				}
			} else {
				if err := tx.Delete(&searchRow{}, "key = ?", record.Key).Error; err != nil {
					return fmt.Errorf("remove invalid full-text entry %s: %w", record.Key, err)
				}
			}
		}

		graphDigest := indexGraphDigest(snapshot.Edges)
		if graphDigest != oldGraphDigest {
			if err := tx.Exec("DELETE FROM index_edges").Error; err != nil {
				return fmt.Errorf("clear relationship index: %w", err)
			}
			if len(snapshot.Edges) > 0 {
				rows := make([]edgeRow, 0, len(snapshot.Edges))
				for _, edge := range snapshot.Edges {
					rows = append(rows, edgeRow{SourceID: edge.SourceID, TargetID: edge.TargetID, SourcePath: edge.Source, Field: edge.Field, Kind: edge.Kind})
				}
				if err := tx.CreateInBatches(rows, 200).Error; err != nil {
					return fmt.Errorf("write relationship index: %w", err)
				}
			}
			changed = true
		}

		generation := oldGeneration
		if changed {
			generation++
		}
		values := map[string]string{
			"root":              snapshot.Root,
			"workspace_id":      snapshot.WorkspaceID,
			"valid":             validText,
			"generation":        fmt.Sprint(generation),
			"last_sync":         time.Now().UTC().Format(time.RFC3339Nano),
			"diagnostics":       string(diagnosticsJSON),
			"index_diagnostics": string(indexDiagnosticsJSON),
			"graph_digest":      graphDigest,
		}
		for key, value := range values {
			if err := setMeta(tx, key, value); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return index.State{}, err
	}
	state, err = s.Status(ctx)
	if err != nil {
		return index.State{}, err
	}
	state.Fresh = true
	state.Stale = false
	state.Rebuilt = s.rebuilt
	return state, nil
}

func sameFileRow(left, right fileRow) bool {
	return left.Key == right.Key && left.Path == right.Path && left.Digest == right.Digest && left.Kind == right.Kind &&
		left.RecordID == right.RecordID && left.Title == right.Title && left.Text == right.Text && left.Size == right.Size &&
		left.ModifiedAt == right.ModifiedAt && left.Valid == right.Valid && left.Sealed == right.Sealed && string(left.ParsedJSON) == string(right.ParsedJSON) &&
		string(left.ParseDiagnosticsJSON) == string(right.ParseDiagnosticsJSON) && string(left.DiagnosticsJSON) == string(right.DiagnosticsJSON)
}

func (s *Store) Search(ctx context.Context, query string, limit int, includeArchived bool) ([]index.Hit, error) {
	expression := ftsExpression(query)
	if expression == "" {
		return nil, index.ErrInvalidQuery
	}
	type resultRow struct {
		ID      string
		Kind    string
		Path    string
		Title   string
		Snippet string
		Rank    float64
		Sealed  bool
	}
	sealedFilter := ""
	if !includeArchived {
		// COALESCE guards any legacy row whose sealed flag predates the
		// column (NULL): unsealed before sealing existed, never archived.
		sealedFilter = "AND COALESCE(d.sealed, 0) = 0"
	}
	var rows []resultRow
	err := s.gorm.WithContext(ctx).Raw(`
		SELECT d.record_id AS id, d.kind, d.path, d.title, d.sealed,
		       snippet(index_search_fts, 1, '‹', '›', '…', 18) AS snippet,
		       bm25(index_search_fts) AS rank
		FROM index_search_fts
		JOIN index_search_docs AS d ON d.rowid = index_search_fts.rowid
		WHERE index_search_fts MATCH ? `+sealedFilter+`
		ORDER BY rank ASC, d.title COLLATE NOCASE ASC, d.path ASC
		LIMIT ?`, expression, limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	hits := make([]index.Hit, 0, len(rows))
	for _, row := range rows {
		hits = append(hits, index.Hit{ID: row.ID, Kind: row.Kind, Path: row.Path, Title: row.Title, Snippet: row.Snippet, Rank: row.Rank, Sealed: row.Sealed})
	}
	return hits, nil
}

func (s *Store) Clear(ctx context.Context) error {
	return s.gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, table := range []string{"index_search_docs", "index_files", "index_parse_cache", "index_edges", "index_meta"} {
			if err := tx.Exec("DELETE FROM " + table).Error; err != nil {
				return fmt.Errorf("clear %s: %w", table, err)
			}
		}
		return nil
	})
}

func (s *Store) Status(ctx context.Context) (index.State, error) {
	values := make(map[string]string)
	var rows []metaRow
	if err := s.gorm.WithContext(ctx).Find(&rows).Error; err != nil {
		return index.State{}, err
	}
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	state := index.State{Root: values["root"], WorkspaceID: values["workspace_id"], Rebuilt: s.rebuilt}
	if _, err := fmt.Sscan(values["generation"], &state.Generation); err != nil && values["generation"] != "" {
		return index.State{}, fmt.Errorf("parse index generation: %w", err)
	}
	if value := values["last_sync"]; value != "" {
		parsed, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			return index.State{}, fmt.Errorf("parse index last-sync time: %w", err)
		}
		state.LastSync = parsed
	}
	state.Valid = values["valid"] == "true"
	if err := json.Unmarshal([]byte(values["diagnostics"]), &state.Diagnostics); err != nil && values["diagnostics"] != "" {
		return index.State{}, fmt.Errorf("decode index diagnostics: %w", err)
	}
	if err := json.Unmarshal([]byte(values["index_diagnostics"]), &state.IndexDiagnostics); err != nil && values["index_diagnostics"] != "" {
		return index.State{}, fmt.Errorf("decode index-specific diagnostics: %w", err)
	}
	var total, sealedTotal, invalid, artifacts, edges int64
	if err := s.gorm.WithContext(ctx).Model(&fileRow{}).Where("kind <> ? AND COALESCE(sealed, 0) = ?", "artifact", false).Count(&total).Error; err != nil {
		return index.State{}, err
	}
	if err := s.gorm.WithContext(ctx).Model(&fileRow{}).Where("kind <> ? AND sealed = ?", "artifact", true).Count(&sealedTotal).Error; err != nil {
		return index.State{}, err
	}
	if err := s.gorm.WithContext(ctx).Model(&fileRow{}).Where("kind <> ? AND COALESCE(sealed, 0) = ? AND valid = ?", "artifact", false, false).Count(&invalid).Error; err != nil {
		return index.State{}, err
	}
	if err := s.gorm.WithContext(ctx).Model(&fileRow{}).Where("kind = ?", "artifact").Count(&artifacts).Error; err != nil {
		return index.State{}, err
	}
	if err := s.gorm.WithContext(ctx).Model(&edgeRow{}).Count(&edges).Error; err != nil {
		return index.State{}, err
	}
	state.Documents = int(total)
	state.SealedDocuments = int(sealedTotal)
	state.InvalidDocuments = int(invalid)
	state.Artifacts = int(artifacts)
	state.Edges = int(edges)
	return state, nil
}

func getMeta(tx *gorm.DB, key string) (string, error) {
	var row metaRow
	err := tx.Where("key = ?", key).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	return row.Value, err
}

func setMeta(tx *gorm.DB, key, value string) error {
	row := metaRow{Key: key, Value: value}
	if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, UpdateAll: true}).Create(&row).Error; err != nil {
		return fmt.Errorf("update index metadata %s: %w", key, err)
	}
	return nil
}

func ftsExpression(query string) string {
	terms := strings.Fields(strings.TrimSpace(query))
	if len(terms) == 0 {
		return ""
	}
	quoted := make([]string, 0, len(terms))
	for _, term := range terms {
		term = strings.ReplaceAll(term, `"`, `""`)
		if term == "" {
			continue
		}
		quoted = append(quoted, `"`+term+`"`)
	}
	return strings.Join(quoted, " OR ")
}

func indexGraphDigest(edges []index.Edge) string {
	copyOfEdges := append([]index.Edge(nil), edges...)
	sort.Slice(copyOfEdges, func(i, j int) bool {
		left, right := copyOfEdges[i], copyOfEdges[j]
		if left.SourceID != right.SourceID {
			return left.SourceID < right.SourceID
		}
		if left.TargetID != right.TargetID {
			return left.TargetID < right.TargetID
		}
		if left.Source != right.Source {
			return left.Source < right.Source
		}
		if left.Field != right.Field {
			return left.Field < right.Field
		}
		return left.Kind < right.Kind
	})
	data, _ := json.Marshal(copyOfEdges)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

var _ index.Repository = (*Store)(nil)
