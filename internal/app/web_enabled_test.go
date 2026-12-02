//go:build dyad_web

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/web"
)

func TestWebURLsRespectSpecificBindAddresses(t *testing.T) {
	tests := []struct {
		name    string
		address net.TCPAddr
		want    string
	}{
		{name: "loopback", address: net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}, want: "http://localhost:8080"},
		{name: "specific interface", address: net.TCPAddr{IP: net.ParseIP("192.0.2.4"), Port: 8080}, want: "http://192.0.2.4:8080"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := webURLs(&test.address)
			if len(got) != 1 || got[0] != test.want {
				t.Fatalf("webURLs() = %v, want [%s]", got, test.want)
			}
		})
	}
}

func TestWebURLPrefillsAccessCode(t *testing.T) {
	got := withAccessCode("http://localhost:3923", "code with+symbols")
	want := "http://localhost:3923?access_code=code+with%2Bsymbols"
	if got != want {
		t.Fatalf("withAccessCode() = %q, want %q", got, want)
	}
}

func TestWebAPIServesAndWritesProjectTaskRecords(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	application, err := New(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	registered, err := application.register(context.Background(), project.RegisterInput{Path: repo})
	if err != nil {
		t.Fatal(err)
	}
	db, err := application.openDB(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := web.NewServer(web.Config{Ledger: newAppWebLedger(application, db), Assets: os.DirFS("../web/ui/dist/client"), AccessCode: "session-code"})
	login := httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader(`{"code":"session-code"}`))
	login.Header.Set("Content-Type", "application/json")
	loginResponse := httptest.NewRecorder()
	handler.ServeHTTP(loginResponse, login)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login: %d %s", loginResponse.Code, loginResponse.Body.String())
	}
	cookie := loginResponse.Result().Cookies()[0]
	request := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.AddCookie(cookie)
		req.Host = "dyad.local"
		req.Header.Set("Origin", "http://dyad.local")
		if method != http.MethodGet {
			req.Header.Set("X-Dyad-Request", "1")
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	created := request(http.MethodPost, "/api/projects/"+registered.ID.String(), `{"title":"Web task","description":"Live from the phone"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create task: %d %s", created.Code, created.Body.String())
	}
	var row web.Task
	if err := json.Unmarshal(created.Body.Bytes(), &row); err != nil {
		t.Fatal(err)
	}
	if row.ID != "TSK-1" || row.ProjectID != registered.ID.String() {
		t.Fatalf("created task = %+v", row)
	}
	listed := request(http.MethodGet, "/api/projects/"+registered.ID.String()+"/tasks", "")
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), "Live from the phone") {
		t.Fatalf("list tasks: %d %s", listed.Code, listed.Body.String())
	}
	var reads sync.WaitGroup
	readErrors := make(chan string, 8)
	for range 8 {
		reads.Add(1)
		go func() {
			defer reads.Done()
			response := request(http.MethodGet, "/api/projects/"+registered.ID.String()+"/tasks", "")
			if response.Code != http.StatusOK {
				readErrors <- response.Body.String()
			}
		}()
	}
	reads.Wait()
	close(readErrors)
	for err := range readErrors {
		t.Errorf("concurrent task list: %s", err)
	}
	updated := request(http.MethodPatch, "/api/projects/"+registered.ID.String()+"/tasks/TSK-1", `{"title":"Updated on phone","description":"Saved","criteria":[],"pathScopes":[]}`)
	if updated.Code != http.StatusOK || !strings.Contains(updated.Body.String(), "Updated on phone") {
		t.Fatalf("update task: %d %s", updated.Code, updated.Body.String())
	}
	if response := request(http.MethodPost, "/api/projects/"+registered.ID.String()+"/tasks/TSK-1/claim", `{"label":"phone user"}`); response.Code != http.StatusOK {
		t.Fatalf("claim task: %d %s", response.Code, response.Body.String())
	}
	if response := request(http.MethodPost, "/api/projects/"+registered.ID.String()+"/tasks/TSK-1/status", `{"status":"awaiting_review","summary":"Ready from phone"}`); response.Code != http.StatusOK {
		t.Fatalf("change status: %d %s", response.Code, response.Body.String())
	}
	if response := request(http.MethodPost, "/api/projects/"+registered.ID.String()+"/tasks/TSK-1/unclaim", `{}`); response.Code != http.StatusOK {
		t.Fatalf("unclaim task: %d %s", response.Code, response.Body.String())
	}

	decision := request(http.MethodPost, "/api/projects/"+registered.ID.String()+"?kind=decision", `{"title":"Browser decision","context":"Test context","options":[],"decision":"Use the shared service","consequences":"No alternate data path.","pathScopes":[]}`)
	if decision.Code != http.StatusCreated {
		t.Fatalf("create decision: %d %s", decision.Code, decision.Body.String())
	}
	if response := request(http.MethodPost, "/api/projects/"+registered.ID.String()+"/decisions/DEC-1/status", `{"status":"accepted"}`); response.Code != http.StatusOK {
		t.Fatalf("accept decision: %d %s", response.Code, response.Body.String())
	}
	question := request(http.MethodPost, "/api/projects/"+registered.ID.String()+"?kind=question", `{"question":"Can the web write?","context":"End-to-end test","priority":"medium","pathScopes":[]}`)
	if question.Code != http.StatusCreated {
		t.Fatalf("create question: %d %s", question.Code, question.Body.String())
	}
	if response := request(http.MethodPost, "/api/projects/"+registered.ID.String()+"/questions/Q-1/resolve", `{"decision":"The browser uses domain services","consequences":"Rules remain consistent."}`); response.Code != http.StatusOK {
		t.Fatalf("resolve question: %d %s", response.Code, response.Body.String())
	}
	release := request(http.MethodPost, "/api/projects/"+registered.ID.String()+"?kind=release", `{"name":"Web milestone","versionTag":"v0.1"}`)
	if release.Code != http.StatusCreated {
		t.Fatalf("create release: %d %s", release.Code, release.Body.String())
	}
	if response := request(http.MethodPost, "/api/projects/"+registered.ID.String()+"/releases/REL-1/cut", `{"force":false}`); response.Code != http.StatusOK {
		t.Fatalf("cut release: %d %s", response.Code, response.Body.String())
	}

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("file", "notes.md")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Write([]byte("attachment from the web UI"))
	_ = form.WriteField("caption", "Smoke attachment")
	_ = form.Close()
	upload := httptest.NewRequest(http.MethodPost, "/api/projects/"+registered.ID.String()+"/attachments", &body)
	upload.Header.Set("Content-Type", form.FormDataContentType())
	upload.Header.Set("Origin", "http://dyad.local")
	upload.Header.Set("X-Dyad-Request", "1")
	upload.Host = "dyad.local"
	upload.AddCookie(cookie)
	uploadResponse := httptest.NewRecorder()
	handler.ServeHTTP(uploadResponse, upload)
	if uploadResponse.Code != http.StatusCreated {
		t.Fatalf("upload attachment: %d %s", uploadResponse.Code, uploadResponse.Body.String())
	}
	var attachment struct {
		ID       string `json:"id"`
		Filename string `json:"filename"`
	}
	if err := json.Unmarshal(uploadResponse.Body.Bytes(), &attachment); err != nil {
		t.Fatal(err)
	}
	if attachment.Filename != "notes.md" {
		t.Fatalf("attachment filename = %q", attachment.Filename)
	}
	if response := request(http.MethodGet, "/api/attachments/"+attachment.ID+"/content", ""); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "YXR0YWNobWVudCBmcm9tIHRoZSB3ZWIgVUk=") {
		t.Fatalf("read attachment: %d %s", response.Code, response.Body.String())
	}
	if response := request(http.MethodDelete, "/api/attachments/"+attachment.ID, ""); response.Code != http.StatusNoContent {
		t.Fatalf("delete attachment: %d %s", response.Code, response.Body.String())
	}
}
