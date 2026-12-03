// Package web adapts Dyad's feature services to an authenticated browser UI.
package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// Project and Task are deliberately transport-shaped views; storage IDs are
// never exposed to browser clients.
type Project struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	RootPath    string `json:"rootPath"`
	Description string `json:"description"`
}

type Task struct {
	ID          string       `json:"id"`
	ProjectID   string       `json:"projectId"`
	Project     string       `json:"project"`
	Title       string       `json:"title"`
	ParentID    string       `json:"parentId,omitempty"`
	Description string       `json:"description"`
	PathScopes  []string     `json:"pathScopes"`
	Status      string       `json:"status"`
	LastSummary string       `json:"lastSummary"`
	ClaimedBy   string       `json:"claimedBy"`
	CreatedAt   time.Time    `json:"createdAt"`
	UpdatedAt   time.Time    `json:"updatedAt"`
	Criteria    []Criterion  `json:"criteria"`
	Decisions   []RecordLink `json:"decisions"`
	Questions   []RecordLink `json:"questions"`
}

type RecordLink struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

type Criterion struct {
	Text      string `json:"text"`
	Satisfied bool   `json:"satisfied"`
}

type Decision struct {
	ID           string    `json:"id"`
	ProjectID    string    `json:"projectId"`
	Title        string    `json:"title"`
	Context      string    `json:"context"`
	Decision     string    `json:"decision"`
	Consequences string    `json:"consequences"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"createdAt"`
}
type Question struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"projectId"`
	Question  string    `json:"question"`
	Context   string    `json:"context"`
	Priority  string    `json:"priority"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}
type Release struct {
	ID         string    `json:"id"`
	ProjectID  string    `json:"projectId"`
	Name       string    `json:"name"`
	VersionTag string    `json:"versionTag"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"createdAt"`
}
type Attachment struct {
	ID         string    `json:"id"`
	ProjectID  string    `json:"projectId"`
	Filename   string    `json:"filename"`
	MediaType  string    `json:"mediaType"`
	Size       int64     `json:"size"`
	Caption    string    `json:"caption"`
	URI        string    `json:"uri"`
	Superseded bool      `json:"superseded"`
	CreatedAt  time.Time `json:"createdAt"`
}
type AttachmentContent struct {
	ID        string `json:"id"`
	Filename  string `json:"filename"`
	MediaType string `json:"mediaType"`
	Size      int64  `json:"size"`
	Content   []byte `json:"content"`
}

// Ledger is implemented by the composition root using the domain services.
type Ledger interface {
	Projects(*http.Request) ([]Project, error)
	Tasks(*http.Request, string) ([]Task, error)
	AddTask(*http.Request, string, AddTaskInput) (Task, error)
	UpdateTaskStatus(*http.Request, string, string, StatusInput) (Task, error)
	UpdateTask(*http.Request, string, string, UpdateTaskInput) (Task, error)
	ClaimTask(*http.Request, string, string, ClaimInput) (Task, error)
	UnclaimTask(*http.Request, string, string) (Task, error)
	DeleteTask(*http.Request, string, string) error
	UpdateProject(*http.Request, string, ProjectInput) (Project, error)
	Decisions(*http.Request, string) ([]Decision, error)
	CreateDecision(*http.Request, string, DecisionInput) (Decision, error)
	DecisionStatus(*http.Request, string, string, string) (Decision, error)
	Questions(*http.Request, string) ([]Question, error)
	CreateQuestion(*http.Request, string, QuestionInput) (Question, error)
	ResolveQuestion(*http.Request, string, string, ResolveQuestionInput) (Question, error)
	Releases(*http.Request, string) ([]Release, error)
	CreateRelease(*http.Request, string, ReleaseInput) (Release, error)
	CutRelease(*http.Request, string, string, bool) (Release, error)
	Attachments(*http.Request, string) ([]Attachment, error)
	AddAttachment(*http.Request, string) (Attachment, error)
	AttachmentContent(*http.Request, string) (AttachmentContent, error)
	UpdateAttachment(*http.Request, string) (Attachment, error)
	DeleteAttachment(*http.Request, string) error
}

type AddTaskInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}
type StatusInput struct {
	Status  string `json:"status"`
	Summary string `json:"summary"`
}
type UpdateTaskInput struct {
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Criteria    *[]Criterion `json:"criteria"`
	PathScopes  *[]string    `json:"pathScopes"`
}
type ClaimInput struct {
	Label   string `json:"label"`
	Harness string `json:"harness"`
	Model   string `json:"model"`
}
type ProjectInput struct {
	Description string `json:"description"`
}
type DecisionInput struct {
	Title        string   `json:"title"`
	Context      string   `json:"context"`
	Options      []string `json:"options"`
	Decision     string   `json:"decision"`
	Consequences string   `json:"consequences"`
	PathScopes   []string `json:"pathScopes"`
}
type QuestionInput struct {
	Question   string   `json:"question"`
	Context    string   `json:"context"`
	Priority   string   `json:"priority"`
	PathScopes []string `json:"pathScopes"`
}
type ResolveQuestionInput struct {
	Decision     string `json:"decision"`
	Consequences string `json:"consequences"`
}
type ReleaseInput struct {
	Name       string `json:"name"`
	VersionTag string `json:"versionTag"`
}

// Config wires the live ledger, embedded assets and one-time access code.
type Config struct {
	Ledger     Ledger
	Assets     fs.FS
	AccessCode string
}

// NewServer returns the web UI and same-origin JSON API handler.
func NewServer(config Config) http.Handler {
	code := config.AccessCode
	if code == "" {
		code = "disabled-access-code"
	}
	server := &server{ledger: config.Ledger, assets: config.Assets, codeHash: sha256.Sum256([]byte(code)), sessions: map[string]struct{}{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/session", server.login)
	mux.HandleFunc("DELETE /api/session", server.logout)
	mux.Handle("/api/", server.authenticate(http.HandlerFunc(server.api)))
	mux.Handle("/", server.static())
	return securityHeaders(mux)
}

type server struct {
	ledger   Ledger
	assets   fs.FS
	codeHash [32]byte
	mu       sync.Mutex
	sessions map[string]struct{}
}

const sessionCookie = "dyad_web_session"
const csrfHeader = "X-Dyad-Request"

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Code string `json:"code"`
	}
	if decodeJSON(w, r, &input) != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	provided := sha256.Sum256([]byte(input.Code))
	if subtle.ConstantTimeCompare(provided[:], s.codeHash[:]) != 1 {
		http.Error(w, "access code rejected", http.StatusUnauthorized)
		return
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		http.Error(w, "session unavailable", http.StatusInternalServerError)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	s.mu.Lock()
	s.sessions[token] = struct{}{}
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 86400})
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		http.Error(w, "same-origin request required", http.StatusForbidden)
		return
	}
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		s.mu.Lock()
		delete(s.sessions, cookie.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		s.mu.Lock()
		_, ok := s.sessions[cookie.Value]
		s.mu.Unlock()
		if !ok {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if !s.sameOrigin(r) || r.Header.Get(csrfHeader) != "1" {
				http.Error(w, "same-origin write required", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return origin != "" && strings.EqualFold(strings.TrimPrefix(origin, "http://"), r.Host) || origin != "" && strings.EqualFold(strings.TrimPrefix(origin, "https://"), r.Host)
}

func (s *server) api(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		r.Body = http.MaxBytesReader(w, r.Body, 9<<20)
	}
	var value any
	var err error
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/projects":
		value, err = s.ledger.Projects(r)
	case len(parts) == 4 && parts[1] == "projects" && parts[3] == "tasks" && r.Method == http.MethodGet:
		value, err = s.ledger.Tasks(r, parts[2])
	case len(parts) == 3 && parts[1] == "projects" && parts[2] != "" && r.Method == http.MethodPost && r.URL.Query().Get("kind") == "":
		var input AddTaskInput
		if decodeJSON(w, r, &input) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		value, err = s.ledger.AddTask(r, parts[2], input)
	case len(parts) == 5 && parts[1] == "projects" && parts[3] == "tasks" && r.Method == http.MethodPatch:
		var input UpdateTaskInput
		if decodeJSON(w, r, &input) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		value, err = s.ledger.UpdateTask(r, parts[2], parts[4], input)
	case len(parts) == 6 && parts[1] == "projects" && parts[3] == "tasks" && parts[5] == "claim" && r.Method == http.MethodPost:
		var input ClaimInput
		if decodeJSON(w, r, &input) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		value, err = s.ledger.ClaimTask(r, parts[2], parts[4], input)
	case len(parts) == 6 && parts[1] == "projects" && parts[3] == "tasks" && parts[5] == "unclaim" && r.Method == http.MethodPost:
		value, err = s.ledger.UnclaimTask(r, parts[2], parts[4])
	case len(parts) == 5 && parts[1] == "projects" && parts[3] == "tasks" && r.Method == http.MethodDelete:
		err = s.ledger.DeleteTask(r, parts[2], parts[4])
		if err == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	case len(parts) == 6 && parts[1] == "projects" && parts[3] == "tasks" && parts[5] == "status" && r.Method == http.MethodPost:
		var input StatusInput
		if decodeJSON(w, r, &input) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		value, err = s.ledger.UpdateTaskStatus(r, parts[2], parts[4], input)
	case len(parts) == 3 && parts[1] == "projects" && parts[2] != "" && r.Method == http.MethodPatch:
		var input ProjectInput
		if decodeJSON(w, r, &input) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		value, err = s.ledger.UpdateProject(r, parts[2], input)
	case len(parts) == 4 && parts[1] == "projects" && parts[3] == "decisions" && r.Method == http.MethodGet:
		value, err = s.ledger.Decisions(r, parts[2])
	case len(parts) == 3 && parts[1] == "projects" && parts[2] != "" && r.Method == http.MethodPost && r.URL.Query().Get("kind") == "decision":
		var input DecisionInput
		if decodeJSON(w, r, &input) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		value, err = s.ledger.CreateDecision(r, parts[2], input)
	case len(parts) == 6 && parts[1] == "projects" && parts[3] == "decisions" && parts[5] == "status" && r.Method == http.MethodPost:
		var input struct {
			Status string `json:"status"`
		}
		if decodeJSON(w, r, &input) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		value, err = s.ledger.DecisionStatus(r, parts[2], parts[4], input.Status)
	case len(parts) == 4 && parts[1] == "projects" && parts[3] == "questions" && r.Method == http.MethodGet:
		value, err = s.ledger.Questions(r, parts[2])
	case len(parts) == 3 && parts[1] == "projects" && parts[2] != "" && r.Method == http.MethodPost && r.URL.Query().Get("kind") == "question":
		var input QuestionInput
		if decodeJSON(w, r, &input) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		value, err = s.ledger.CreateQuestion(r, parts[2], input)
	case len(parts) == 6 && parts[1] == "projects" && parts[3] == "questions" && parts[5] == "resolve" && r.Method == http.MethodPost:
		var input ResolveQuestionInput
		if decodeJSON(w, r, &input) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		value, err = s.ledger.ResolveQuestion(r, parts[2], parts[4], input)
	case len(parts) == 4 && parts[1] == "projects" && parts[3] == "releases" && r.Method == http.MethodGet:
		value, err = s.ledger.Releases(r, parts[2])
	case len(parts) == 3 && parts[1] == "projects" && parts[2] != "" && r.Method == http.MethodPost && r.URL.Query().Get("kind") == "release":
		var input ReleaseInput
		if decodeJSON(w, r, &input) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		value, err = s.ledger.CreateRelease(r, parts[2], input)
	case len(parts) == 6 && parts[1] == "projects" && parts[3] == "releases" && parts[5] == "cut" && r.Method == http.MethodPost:
		var input struct {
			Force bool `json:"force"`
		}
		if decodeJSON(w, r, &input) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		value, err = s.ledger.CutRelease(r, parts[2], parts[4], input.Force)
	case len(parts) == 4 && parts[1] == "projects" && parts[3] == "attachments" && r.Method == http.MethodGet:
		value, err = s.ledger.Attachments(r, parts[2])
	case len(parts) == 4 && parts[1] == "projects" && parts[3] == "attachments" && r.Method == http.MethodPost:
		value, err = s.ledger.AddAttachment(r, parts[2])
	case len(parts) == 4 && parts[1] == "attachments" && parts[3] == "content" && r.Method == http.MethodGet:
		value, err = s.ledger.AttachmentContent(r, parts[2])
	case len(parts) == 4 && parts[1] == "attachments" && parts[3] == "update" && r.Method == http.MethodPost:
		value, err = s.ledger.UpdateAttachment(r, parts[2])
	case len(parts) == 3 && parts[1] == "attachments" && r.Method == http.MethodDelete:
		err = s.ledger.DeleteAttachment(r, parts[2])
		if err == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "ledger request failed", statusFor(err))
		return
	}
	status := http.StatusOK
	if r.Method == http.MethodPost && (len(parts) == 3 && parts[1] == "projects" || len(parts) == 4 && parts[1] == "projects" && parts[3] == "attachments") {
		status = http.StatusCreated
	}
	writeJSON(w, status, value)
}

func (s *server) static() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if !fs.ValidPath(path) {
			http.NotFound(w, r)
			return
		}
		content, err := fs.ReadFile(s.assets, path)
		if err != nil {
			path = "index.html"
			content, err = fs.ReadFile(s.assets, path)
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if contentType := mime.TypeByExtension(filepath.Ext(path)); contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		if r.Method != http.MethodHead {
			_, _ = w.Write(content)
		}
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func statusFor(err error) int {
	if errors.Is(err, core.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return http.StatusNotFound
	}
	if errors.Is(err, core.ErrInvalidInput) {
		return http.StatusBadRequest
	}
	if errors.Is(err, core.ErrConflict) {
		return http.StatusConflict
	}
	return http.StatusInternalServerError
}
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
