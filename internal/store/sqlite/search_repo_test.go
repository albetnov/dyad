package sqlite

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/search"
	"github.com/albetnov/dyad/internal/task"
)

func createTestProject(t *testing.T, repo *ProjectRepository, name, root string) project.Project {
	t.Helper()

	registered, err := repo.Upsert(context.Background(), project.Project{Name: name, RootPath: root})
	if err != nil {
		t.Fatalf("register project: %v", err)
	}
	return registered
}

func TestForgivingSearchRelevance(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	projects := NewProjectRepository(db.Gorm)
	alpha := createTestProject(t, projects, "Alpha", "/tmp/relevance-alpha")
	beta := createTestProject(t, projects, "Beta", "/tmp/relevance-beta")
	tasks := NewTaskRepository(db.Gorm)
	strong := createTestTask(t, tasks, task.Task{ProjectID: alpha.ID, Title: "Authentication token validation", Description: "Gateway policy"})
	weak := createTestTask(t, tasks, task.Task{ProjectID: alpha.ID, Title: "Token inventory", Description: "Office supplies"})
	createTestTask(t, tasks, task.Task{ProjectID: beta.ID, Title: "Authentication token expiration validation middleware"})
	decisionRecord := createTestDecisionRecord(t, NewDecisionRepository(db.Gorm), decision.Decision{ProjectID: alpha.ID, Title: "Middleware expiration policy", Context: "Validate authentication tokens", Decision: "Reject expired tokens", Status: decision.StatusAccepted})
	service := search.NewService(NewSearchRepository(db.Gorm))
	query := "authentication token expiration validation middleware"
	// Compare against the former implicit-AND expression on the same fixture.
	var before int64
	if err := db.Gorm.Raw(`SELECT count(*) FROM search_index WHERE search_index MATCH ? AND project_id = ?`, `"authentication"* "token"* "expiration"* "validation"* "middleware"*`, alpha.ID).Scan(&before).Error; err != nil {
		t.Fatal(err)
	}
	results, err := service.Search(ctx, search.Input{Text: query, ProjectID: &alpha.ID})
	if err != nil {
		t.Fatal(err)
	}
	if before != 0 || len(results) != 3 {
		t.Fatalf("before=%d after=%+v", before, results)
	}
	if results[0].ID != strong.ID.String() || results[1].ID != decisionRecord.ID.String() || results[2].ID != weak.ID.String() {
		t.Fatalf("relevance order = %+v", results)
	}
	if results[1].Status != string(decision.StatusAccepted) {
		t.Fatalf("status = %q", results[1].Status)
	}
	duplicate, err := service.Search(ctx, search.Input{Text: query + " TOKEN authentication", ProjectID: &alpha.ID})
	if err != nil || !reflect.DeepEqual(results, duplicate) {
		t.Fatalf("duplicate search = %+v, %v", duplicate, err)
	}
	limited, err := service.Search(ctx, search.Input{Text: query, ProjectID: &alpha.ID, Limit: 2})
	if err != nil || !reflect.DeepEqual(results[:2], limited) {
		t.Fatalf("limited = %+v, %v", limited, err)
	}
	page, err := service.Search(ctx, search.Input{Text: query, ProjectID: &alpha.ID, Limit: 2, Offset: 2})
	if err != nil || !reflect.DeepEqual(results[2:], page) {
		t.Fatalf("page = %+v, %v", page, err)
	}
}

func TestFTSQuerySafetyAndBounds(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"  token\tTOKEN  validation ", `"token"* OR "validation"*`},
		{`token OR (validation)* "foo-bar"`, `"token"* OR "or"* OR "validation"* OR "foo"* OR "bar"*`},
		{"!?*\"", ""},
	} {
		if got := ftsQuery(tc.input); got != tc.want {
			t.Errorf("ftsQuery(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
	if got := ftsQuery("one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen"); strings.Contains(got, "seventeen") || strings.Count(got, " OR ") != 15 {
		t.Fatalf("term limit = %q", got)
	}
	db := openTestDB(t)
	service := search.NewService(NewSearchRepository(db.Gorm))
	for _, input := range []string{"", " \t\n"} {
		if _, err := service.Search(context.Background(), search.Input{Text: input}); err == nil {
			t.Errorf("expected invalid input for %q", input)
		}
	}
	for _, input := range []string{`" OR (token)*`, "!?*"} {
		if _, err := service.Search(context.Background(), search.Input{Text: input}); err != nil {
			t.Errorf("search %q: %v", input, err)
		}
	}
}

func TestSearchRepositoryAcrossProjects(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	projectRepo := NewProjectRepository(db.Gorm)
	alpha := createTestProject(t, projectRepo, "Alpha", "/tmp/alpha")
	beta := createTestProject(t, projectRepo, "Beta", "/tmp/beta")

	taskRepo := NewTaskRepository(db.Gorm)
	createdTask := createTestTask(t, taskRepo, task.Task{
		ProjectID:   alpha.ID,
		Title:       "OAuth middleware",
		Description: "Rotate refresh tokens in the gateway.",
	})
	createTestTask(t, taskRepo, task.Task{
		ProjectID: beta.ID,
		Title:     "Unrelated billing work",
	})

	decisionRepo := NewDecisionRepository(db.Gorm)
	createTestDecisionRecord(t, decisionRepo, decision.Decision{
		ProjectID: beta.ID,
		Title:     "Use signed cookies",
		Context:   "The OAuth callback needs a stateless session.",
		Decision:  "Sign session cookies with the gateway key.",
		Status:    decision.StatusAccepted,
	})

	questionRepo := NewQuestionRepository(db.Gorm)
	if _, err := questionRepo.Create(ctx, question.Question{
		ProjectID: beta.ID,
		Question:  "How do we rotate OAuth secrets?",
		Priority:  question.PriorityHigh,
		Status:    question.StatusOpen,
		CreatedAt: testNow,
		UpdatedAt: testNow,
	}); err != nil {
		t.Fatalf("create question: %v", err)
	}

	attachmentRepo := NewAttachmentRepository(db.Gorm)
	if _, err := attachmentRepo.Create(ctx, attachment.Attachment{
		ProjectID: alpha.ID,
		TaskID:    &createdTask.ID,
		Filename:  "discovery.json",
		Path:      "/tmp/alpha/discovery.json",
		MediaType: "application/json",
		Size:      42,
		Caption:   "OAuth discovery document",
		CreatedAt: testNow,
	}, `{"issuer":"https://auth.example"}`); err != nil {
		t.Fatalf("create attachment: %v", err)
	}

	service := search.NewService(NewSearchRepository(db.Gorm))

	results, err := service.Search(ctx, search.Input{Text: "oauth"})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(results) != 4 {
		t.Fatalf("results = %+v, want four OAuth matches", results)
	}

	projectsSeen := map[core.ProjectID]bool{}
	kindsSeen := map[search.Kind]bool{}
	for _, result := range results {
		projectsSeen[result.ProjectID] = true
		kindsSeen[result.Kind] = true
		if result.ProjectName == "" || result.Title == "" {
			t.Fatalf("incomplete result = %+v", result)
		}
	}
	if !projectsSeen[alpha.ID] || !projectsSeen[beta.ID] {
		t.Fatalf("projects = %v, want both Alpha and Beta", projectsSeen)
	}
	for _, kind := range []search.Kind{search.KindTask, search.KindDecision, search.KindQuestion, search.KindAttachment} {
		if !kindsSeen[kind] {
			t.Fatalf("kind %q missing from %+v", kind, results)
		}
	}
}

func TestSearchRepositoryFiltersAndReindexes(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	projectRepo := NewProjectRepository(db.Gorm)
	alpha := createTestProject(t, projectRepo, "Alpha", "/tmp/alpha")
	beta := createTestProject(t, projectRepo, "Beta", "/tmp/beta")

	taskRepo := NewTaskRepository(db.Gorm)
	alphaTask := createTestTask(t, taskRepo, task.Task{
		ProjectID: alpha.ID,
		Title:     "Rotate tokens",
	})
	createTestTask(t, taskRepo, task.Task{
		ProjectID: beta.ID,
		Title:     "Rotate billing keys",
	})

	service := search.NewService(NewSearchRepository(db.Gorm))

	kind := search.KindTask
	filtered, err := service.Search(ctx, search.Input{
		Text:      "rotate",
		Kind:      string(kind),
		ProjectID: &beta.ID,
	})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(filtered) != 1 || filtered[0].ProjectID != beta.ID || filtered[0].Kind != search.KindTask {
		t.Fatalf("filtered = %+v", filtered)
	}

	if err := db.Gorm.WithContext(ctx).
		Exec("UPDATE tasks SET title = ? WHERE id = ?", "Completely different subject", int64(alphaTask.ID)).
		Error; err != nil {
		t.Fatalf("update task title: %v", err)
	}

	stale, err := service.Search(ctx, search.Input{Text: "rotate", Kind: string(kind), ProjectID: &alpha.ID})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(stale) != 0 {
		t.Fatalf("stale results = %+v", stale)
	}

	fresh, err := service.Search(ctx, search.Input{Text: "different", Kind: string(kind)})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(fresh) != 1 || fresh[0].ID != alphaTask.ID.String() {
		t.Fatalf("fresh = %+v", fresh)
	}
}

func TestSearchRepositorySnippetsAndLimits(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	projectRepo := NewProjectRepository(db.Gorm)
	alpha := createTestProject(t, projectRepo, "Alpha", "/tmp/alpha")

	taskRepo := NewTaskRepository(db.Gorm)
	for range 3 {
		createTestTask(t, taskRepo, task.Task{
			ProjectID:   alpha.ID,
			Title:       "Gateway work",
			Description: "Refresh-token rotation details",
			CreatedAt:   testNow,
		})
	}

	service := search.NewService(NewSearchRepository(db.Gorm))
	results, err := service.Search(ctx, search.Input{Text: "rotation", Limit: 2})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("limit = %d, want 2", len(results))
	}
	if results[0].Snippet == "" {
		t.Fatalf("snippet is empty: %+v", results[0])
	}
}
