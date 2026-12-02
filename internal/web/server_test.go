package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

type fakeLedger struct{}

func (fakeLedger) Projects(*http.Request) ([]Project, error) {
	return []Project{{ID: "PROJ-1", Name: "One"}}, nil
}
func (fakeLedger) Tasks(*http.Request, string) ([]Task, error) { return []Task{}, nil }
func (fakeLedger) AddTask(*http.Request, string, AddTaskInput) (Task, error) {
	return Task{ID: "TSK-1", Title: "Added"}, nil
}
func (fakeLedger) UpdateTaskStatus(*http.Request, string, string, StatusInput) (Task, error) {
	return Task{}, nil
}
func (fakeLedger) UpdateTask(*http.Request, string, string, UpdateTaskInput) (Task, error) {
	return Task{}, nil
}
func (fakeLedger) ClaimTask(*http.Request, string, string, ClaimInput) (Task, error) {
	return Task{}, nil
}
func (fakeLedger) UnclaimTask(*http.Request, string, string) (Task, error) { return Task{}, nil }
func (fakeLedger) DeleteTask(*http.Request, string, string) error          { return nil }
func (fakeLedger) UpdateProject(*http.Request, string, ProjectInput) (Project, error) {
	return Project{}, nil
}
func (fakeLedger) Decisions(*http.Request, string) ([]Decision, error) { return []Decision{}, nil }
func (fakeLedger) CreateDecision(*http.Request, string, DecisionInput) (Decision, error) {
	return Decision{}, nil
}
func (fakeLedger) DecisionStatus(*http.Request, string, string, string) (Decision, error) {
	return Decision{}, nil
}
func (fakeLedger) Questions(*http.Request, string) ([]Question, error) { return []Question{}, nil }
func (fakeLedger) CreateQuestion(*http.Request, string, QuestionInput) (Question, error) {
	return Question{}, nil
}
func (fakeLedger) ResolveQuestion(*http.Request, string, string, ResolveQuestionInput) (Question, error) {
	return Question{}, nil
}
func (fakeLedger) Releases(*http.Request, string) ([]Release, error) { return []Release{}, nil }
func (fakeLedger) CreateRelease(*http.Request, string, ReleaseInput) (Release, error) {
	return Release{}, nil
}
func (fakeLedger) CutRelease(*http.Request, string, string, bool) (Release, error) {
	return Release{}, nil
}
func (fakeLedger) Attachments(*http.Request, string) ([]Attachment, error) {
	return []Attachment{}, nil
}
func (fakeLedger) AddAttachment(*http.Request, string) (Attachment, error) { return Attachment{}, nil }
func (fakeLedger) AttachmentContent(*http.Request, string) (AttachmentContent, error) {
	return AttachmentContent{}, nil
}
func (fakeLedger) UpdateAttachment(*http.Request, string) (Attachment, error) {
	return Attachment{}, nil
}
func (fakeLedger) DeleteAttachment(*http.Request, string) error { return nil }

func testServer() http.Handler {
	return NewServer(Config{Ledger: fakeLedger{}, Assets: fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("ui")}}, AccessCode: "run-code"})
}

func TestAPIRouteRequiresSession(t *testing.T) {
	response := httptest.NewRecorder()
	testServer().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/projects", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", response.Code)
	}
}

func TestStaticRouteServesClientAndFallsBackToSPA(t *testing.T) {
	for _, path := range []string{"/", "/records", "/index.html"} {
		response := httptest.NewRecorder()
		testServer().ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK || response.Body.String() != "ui" {
			t.Fatalf("GET %s: status %d body %q", path, response.Code, response.Body.String())
		}
	}
}

func TestSessionCodeAndSameOriginWriteGate(t *testing.T) {
	server := testServer()
	login := httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader(`{"code":"run-code"}`))
	login.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, login)
	if response.Code != http.StatusOK {
		t.Fatalf("login status = %d, body %q", response.Code, response.Body.String())
	}
	var result map[string]bool
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || !result["authenticated"] {
		t.Fatalf("login response = %s, err = %v", response.Body.String(), err)
	}
	cookie := response.Result().Cookies()[0]

	badWrite := httptest.NewRequest(http.MethodPost, "/api/projects/PROJ-1", strings.NewReader(`{"title":"test"}`))
	badWrite.AddCookie(cookie)
	badWrite.Header.Set("X-Dyad-Request", "1")
	response = httptest.NewRecorder()
	server.ServeHTTP(response, badWrite)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin-less write status = %d, want 403", response.Code)
	}

	goodWrite := httptest.NewRequest(http.MethodPost, "/api/projects/PROJ-1", strings.NewReader(`{"title":"test"}`))
	goodWrite.AddCookie(cookie)
	goodWrite.Header.Set("Origin", "http://example.test")
	goodWrite.Host = "example.test"
	goodWrite.Header.Set("X-Dyad-Request", "1")
	response = httptest.NewRecorder()
	server.ServeHTTP(response, goodWrite)
	if response.Code != http.StatusCreated {
		t.Fatalf("same-origin write status = %d, body %q", response.Code, response.Body.String())
	}
}
