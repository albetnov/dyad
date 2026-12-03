//go:build dyad_web

package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/cli"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/store/sqlite"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/web"
)

func (a *App) configureWeb(deps *cli.Deps) { deps.WebServe = a.runWeb }

func (a *App) runWeb(ctx context.Context, address string) error {
	var codeBytes [9]byte
	if _, err := rand.Read(codeBytes[:]); err != nil {
		return fmt.Errorf("generate web access code: %w", err)
	}
	code := hex.EncodeToString(codeBytes[:])
	db, err := a.openDB(ctx)
	if err != nil {
		return fmt.Errorf("open web ledger: %w", err)
	}
	defer db.Close()
	ledger := newAppWebLedger(a, db)
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}
	defer listener.Close()

	server := &http.Server{Handler: web.NewServer(web.Config{Ledger: ledger, Assets: web.StaticAssets(), AccessCode: code}), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 2 * time.Minute}
	urls := webURLs(listener.Addr())
	for _, url := range urls {
		_, _ = fmt.Fprintf(a.out, "Dyad web: %s\n", withAccessCode(url, code))
	}
	_, _ = fmt.Fprintf(a.out, "Access code (valid for this run): %s\n", code)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("serve web UI: %w", err)
	}
	return nil
}

func withAccessCode(rawURL, code string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	query := parsed.Query()
	query.Set("access_code", code)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func webURLs(address net.Addr) []string {
	tcp, ok := address.(*net.TCPAddr)
	if !ok {
		return []string{"http://" + address.String()}
	}
	if len(tcp.IP) > 0 && !tcp.IP.IsUnspecified() {
		if tcp.IP.IsLoopback() {
			return []string{fmt.Sprintf("http://localhost:%d", tcp.Port)}
		}
		return []string{"http://" + tcp.String()}
	}
	seen := map[string]bool{}
	urls := []string{fmt.Sprintf("http://localhost:%d", tcp.Port)}
	for _, raw := range urls {
		seen[raw] = true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return urls
	}
	for _, value := range addrs {
		ipNet, ok := value.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() {
			continue
		}
		ipv4 := ipNet.IP.To4()
		if ipv4 == nil {
			continue
		}
		url := "http://" + net.JoinHostPort(ipv4.String(), fmt.Sprintf("%d", tcp.Port))
		if !seen[url] {
			urls = append(urls, url)
			seen[url] = true
		}
	}
	return urls
}

type appWebLedger struct {
	projects    *project.Service
	tasks       *task.Service
	decisions   *decision.Service
	questions   *question.Service
	releases    *release.Service
	attachments *attachment.Service
}

func newAppWebLedger(app *App, db *sqlite.DB) appWebLedger {
	return appWebLedger{
		projects:    app.projectService(db),
		tasks:       app.taskService(db),
		decisions:   app.decisionService(db),
		questions:   app.questionService(db),
		releases:    app.releaseService(db),
		attachments: app.attachmentService(db),
	}
}

func (l appWebLedger) Projects(r *http.Request) ([]web.Project, error) {
	projects, err := l.projects.List(r.Context())
	if err != nil {
		return nil, err
	}
	result := make([]web.Project, 0, len(projects))
	for _, item := range projects {
		result = append(result, webProject(item))
	}
	return result, nil
}

func (l appWebLedger) Tasks(r *http.Request, projectID string) ([]web.Task, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return nil, err
	}
	project, err := l.projects.Get(r.Context(), id)
	if err != nil {
		return nil, err
	}
	tasks, err := l.tasks.List(r.Context(), task.ListInput{ProjectID: id})
	if err != nil {
		return nil, err
	}
	decisionRows, err := l.decisions.List(r.Context(), decision.ListInput{ProjectID: id})
	if err != nil {
		return nil, err
	}
	decisionByNumber := make(map[core.DecisionNumber]web.RecordLink, len(decisionRows))
	for _, row := range decisionRows {
		decisionByNumber[row.Number] = web.RecordLink{ID: row.Number.String(), Title: row.Title, Status: row.Status.String()}
	}
	result := make([]web.Task, 0, len(tasks))
	for _, item := range tasks {
		view := webTask(project.Name, item)
		for _, number := range item.DecisionNumbers {
			if link, ok := decisionByNumber[number]; ok {
				view.Decisions = append(view.Decisions, link)
			}
		}
		matched, matchErr := l.questions.Matching(r.Context(), id, item.ID, item.ReleaseID, item.PathScopes)
		if matchErr != nil {
			return nil, matchErr
		}
		for _, question := range matched {
			view.Questions = append(view.Questions, web.RecordLink{ID: question.Number.String(), Title: question.Question, Status: string(question.Priority)})
		}
		result = append(result, view)
	}
	return result, nil
}

func (l appWebLedger) AddTask(r *http.Request, projectID string, input web.AddTaskInput) (web.Task, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Task{}, err
	}
	p, err := l.projects.Get(r.Context(), id)
	if err != nil {
		return web.Task{}, err
	}
	created, err := l.tasks.Add(r.Context(), task.AddInput{ProjectID: id, Title: input.Title, Description: input.Description})
	if err != nil {
		return web.Task{}, err
	}
	return webTask(p.Name, created), nil
}

func (l appWebLedger) UpdateTaskStatus(r *http.Request, projectID, number string, input web.StatusInput) (web.Task, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Task{}, err
	}
	n, err := core.ParseTaskNumber(number)
	if err != nil {
		return web.Task{}, err
	}
	p, err := l.projects.Get(r.Context(), id)
	if err != nil {
		return web.Task{}, err
	}
	service := l.tasks
	found, err := service.GetByNumber(r.Context(), id, n)
	if err != nil {
		return web.Task{}, err
	}
	status, err := task.ParseStatus(input.Status)
	if err != nil {
		return web.Task{}, err
	}
	updated, err := service.UpdateStatus(r.Context(), task.UpdateStatusInput{TaskID: found.ID, Status: status, Summary: input.Summary})
	if err != nil {
		return web.Task{}, err
	}
	return webTask(p.Name, updated), nil
}

func (l appWebLedger) UpdateTask(r *http.Request, projectID, number string, input web.UpdateTaskInput) (web.Task, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Task{}, err
	}
	n, err := core.ParseTaskNumber(number)
	if err != nil {
		return web.Task{}, err
	}
	p, err := l.projects.Get(r.Context(), id)
	if err != nil {
		return web.Task{}, err
	}
	service := l.tasks
	found, err := service.GetByNumber(r.Context(), id, n)
	if err != nil {
		return web.Task{}, err
	}
	var criteria *[]task.AcceptanceCriterion
	if input.Criteria != nil {
		converted := make([]task.AcceptanceCriterion, 0, len(*input.Criteria))
		for _, item := range *input.Criteria {
			converted = append(converted, task.AcceptanceCriterion{Text: item.Text, Satisfied: item.Satisfied})
		}
		criteria = &converted
	}
	updated, err := service.UpdateInfo(r.Context(), task.UpdateInfoInput{TaskID: found.ID, Title: &input.Title, Description: &input.Description, PathScopes: input.PathScopes, AcceptanceCriteria: criteria})
	if err != nil {
		return web.Task{}, err
	}
	return webTask(p.Name, updated), nil
}

func (l appWebLedger) ClaimTask(r *http.Request, projectID, number string, input web.ClaimInput) (web.Task, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Task{}, err
	}
	n, err := core.ParseTaskNumber(number)
	if err != nil {
		return web.Task{}, err
	}
	p, err := l.projects.Get(r.Context(), id)
	if err != nil {
		return web.Task{}, err
	}
	service := l.tasks
	found, err := service.GetByNumber(r.Context(), id, n)
	if err != nil {
		return web.Task{}, err
	}
	updated, err := service.Claim(r.Context(), task.ClaimInput{TaskID: found.ID, Agent: task.AgentInfo{Label: input.Label, Harness: input.Harness, Model: input.Model}})
	if err != nil {
		return web.Task{}, err
	}
	return webTask(p.Name, updated), nil
}

func (l appWebLedger) UnclaimTask(r *http.Request, projectID, number string) (web.Task, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Task{}, err
	}
	n, err := core.ParseTaskNumber(number)
	if err != nil {
		return web.Task{}, err
	}
	p, err := l.projects.Get(r.Context(), id)
	if err != nil {
		return web.Task{}, err
	}
	service := l.tasks
	found, err := service.GetByNumber(r.Context(), id, n)
	if err != nil {
		return web.Task{}, err
	}
	updated, err := service.Unclaim(r.Context(), found.ID)
	if err != nil {
		return web.Task{}, err
	}
	return webTask(p.Name, updated), nil
}

func (l appWebLedger) DeleteTask(r *http.Request, projectID, number string) error {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return err
	}
	n, err := core.ParseTaskNumber(number)
	if err != nil {
		return err
	}
	service := l.tasks
	found, err := service.GetByNumber(r.Context(), id, n)
	if err != nil {
		return err
	}
	return service.Delete(r.Context(), found.ID)
}

func (l appWebLedger) UpdateProject(r *http.Request, projectID string, input web.ProjectInput) (web.Project, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Project{}, err
	}
	updated, err := l.projects.UpdateDescription(r.Context(), id, input.Description)
	if err != nil {
		return web.Project{}, err
	}
	return webProject(updated), nil
}

func (l appWebLedger) Decisions(r *http.Request, projectID string) ([]web.Decision, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return nil, err
	}
	rows, err := l.decisions.List(r.Context(), decision.ListInput{ProjectID: id})
	if err != nil {
		return nil, err
	}
	result := make([]web.Decision, 0, len(rows))
	for _, row := range rows {
		result = append(result, web.Decision{ID: row.Number.String(), ProjectID: row.ProjectID.String(), Title: row.Title, Context: row.Context, Decision: row.Decision, Consequences: row.Consequences, Status: row.Status.String(), CreatedAt: row.CreatedAt})
	}
	return result, nil
}

func (l appWebLedger) CreateDecision(r *http.Request, projectID string, input web.DecisionInput) (web.Decision, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Decision{}, err
	}
	row, err := l.decisions.Create(r.Context(), decision.CreateInput{ProjectID: id, Title: input.Title, Context: input.Context, OptionsConsidered: input.Options, Decision: input.Decision, Consequences: input.Consequences, PathScopes: input.PathScopes})
	if err != nil {
		return web.Decision{}, err
	}
	return web.Decision{ID: row.Number.String(), ProjectID: row.ProjectID.String(), Title: row.Title, Context: row.Context, Decision: row.Decision, Consequences: row.Consequences, Status: row.Status.String(), CreatedAt: row.CreatedAt}, nil
}

func (l appWebLedger) DecisionStatus(r *http.Request, projectID, number, status string) (web.Decision, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Decision{}, err
	}
	n, err := core.ParseDecisionNumber(number)
	if err != nil {
		return web.Decision{}, err
	}
	service := l.decisions
	row, err := service.GetByNumber(r.Context(), id, n)
	if err != nil {
		return web.Decision{}, err
	}
	var updated decision.Decision
	switch decision.Status(status) {
	case decision.StatusAccepted:
		updated, err = service.Accept(r.Context(), row.ID)
	case decision.StatusRejected:
		updated, err = service.Reject(r.Context(), row.ID)
	default:
		return web.Decision{}, fmt.Errorf("%w: invalid decision status", core.ErrInvalidInput)
	}
	if err != nil {
		return web.Decision{}, err
	}
	return web.Decision{ID: updated.Number.String(), ProjectID: updated.ProjectID.String(), Title: updated.Title, Context: updated.Context, Decision: updated.Decision, Consequences: updated.Consequences, Status: updated.Status.String(), CreatedAt: updated.CreatedAt}, nil
}

func (l appWebLedger) Questions(r *http.Request, projectID string) ([]web.Question, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return nil, err
	}
	rows, err := l.questions.List(r.Context(), question.ListInput{ProjectID: id})
	if err != nil {
		return nil, err
	}
	result := make([]web.Question, 0, len(rows))
	for _, row := range rows {
		result = append(result, web.Question{ID: row.Number.String(), ProjectID: row.ProjectID.String(), Question: row.Question, Context: row.Context, Priority: string(row.Priority), Status: string(row.Status), CreatedAt: row.CreatedAt})
	}
	return result, nil
}

func (l appWebLedger) CreateQuestion(r *http.Request, projectID string, input web.QuestionInput) (web.Question, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Question{}, err
	}
	row, err := l.questions.Create(r.Context(), question.CreateInput{ProjectID: id, Question: input.Question, Context: input.Context, Priority: question.Priority(input.Priority), PathScopes: input.PathScopes})
	if err != nil {
		return web.Question{}, err
	}
	return web.Question{ID: row.Number.String(), ProjectID: row.ProjectID.String(), Question: row.Question, Context: row.Context, Priority: string(row.Priority), Status: string(row.Status), CreatedAt: row.CreatedAt}, nil
}

func (l appWebLedger) ResolveQuestion(r *http.Request, projectID, number string, input web.ResolveQuestionInput) (web.Question, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Question{}, err
	}
	n, err := core.ParseQuestionNumber(number)
	if err != nil {
		return web.Question{}, err
	}
	service := l.questions
	row, err := service.GetByNumber(r.Context(), id, n)
	if err != nil {
		return web.Question{}, err
	}
	resolved, err := service.Resolve(r.Context(), question.ResolveInput{QuestionID: row.ID, Decision: input.Decision, Consequences: input.Consequences})
	if err != nil {
		return web.Question{}, err
	}
	row = resolved.Question
	return web.Question{ID: row.Number.String(), ProjectID: row.ProjectID.String(), Question: row.Question, Context: row.Context, Priority: string(row.Priority), Status: string(row.Status), CreatedAt: row.CreatedAt}, nil
}

func (l appWebLedger) Releases(r *http.Request, projectID string) ([]web.Release, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return nil, err
	}
	rows, err := l.releases.List(r.Context(), release.ListInput{ProjectID: id})
	if err != nil {
		return nil, err
	}
	result := make([]web.Release, 0, len(rows))
	for _, row := range rows {
		result = append(result, web.Release{ID: row.Number.String(), ProjectID: row.ProjectID.String(), Name: row.Name, VersionTag: row.VersionTag, Status: row.Status.String(), CreatedAt: row.CreatedAt})
	}
	return result, nil
}

func (l appWebLedger) CreateRelease(r *http.Request, projectID string, input web.ReleaseInput) (web.Release, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Release{}, err
	}
	row, err := l.releases.Declare(r.Context(), release.DeclareInput{ProjectID: id, Name: input.Name, VersionTag: input.VersionTag})
	if err != nil {
		return web.Release{}, err
	}
	return web.Release{ID: row.Number.String(), ProjectID: row.ProjectID.String(), Name: row.Name, VersionTag: row.VersionTag, Status: row.Status.String(), CreatedAt: row.CreatedAt}, nil
}

func (l appWebLedger) CutRelease(r *http.Request, projectID, number string, force bool) (web.Release, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Release{}, err
	}
	n, err := core.ParseReleaseNumber(number)
	if err != nil {
		return web.Release{}, err
	}
	service := l.releases
	row, err := service.GetByNumber(r.Context(), id, n)
	if err != nil {
		return web.Release{}, err
	}
	updated, err := service.Cut(r.Context(), release.CutInput{ReleaseID: row.ID, Force: force})
	if err != nil {
		return web.Release{}, err
	}
	return web.Release{ID: updated.Number.String(), ProjectID: updated.ProjectID.String(), Name: updated.Name, VersionTag: updated.VersionTag, Status: updated.Status.String(), CreatedAt: updated.CreatedAt}, nil
}

func (l appWebLedger) Attachments(r *http.Request, projectID string) ([]web.Attachment, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return nil, err
	}
	rows, err := l.attachments.List(r.Context(), attachment.ListInput{ProjectID: id})
	if err != nil {
		return nil, err
	}
	result := make([]web.Attachment, 0, len(rows))
	for _, row := range rows {
		result = append(result, webAttachment(row))
	}
	return result, nil
}

func (l appWebLedger) AddAttachment(r *http.Request, projectID string) (web.Attachment, error) {
	id, err := core.ParseProjectID(projectID)
	if err != nil {
		return web.Attachment{}, err
	}
	if err := r.ParseMultipartForm(9 << 20); err != nil {
		return web.Attachment{}, fmt.Errorf("%w: invalid attachment upload", core.ErrInvalidInput)
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return web.Attachment{}, fmt.Errorf("%w: attachment file is required", core.ErrInvalidInput)
	}
	defer file.Close()
	name := filepath.Base(header.Filename)
	if name == "." || name == string(os.PathSeparator) || strings.ContainsRune(name, 0) {
		return web.Attachment{}, fmt.Errorf("%w: invalid filename", core.ErrInvalidInput)
	}
	tempDir, err := os.MkdirTemp("", "dyad-web-upload-*")
	if err != nil {
		return web.Attachment{}, err
	}
	defer os.RemoveAll(tempDir)
	tmp, err := os.OpenFile(filepath.Join(tempDir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return web.Attachment{}, err
	}
	if _, err := io.Copy(tmp, io.LimitReader(file, 8<<20+1)); err != nil {
		_ = tmp.Close()
		return web.Attachment{}, err
	}
	if err := tmp.Close(); err != nil {
		return web.Attachment{}, err
	}
	if info, err := os.Stat(tmp.Name()); err != nil || info.Size() > 8<<20 {
		return web.Attachment{}, fmt.Errorf("%w: attachment exceeds 8 MiB", core.ErrInvalidInput)
	}
	var taskID *core.TaskID
	if value := strings.TrimSpace(r.FormValue("task")); value != "" {
		number, parseErr := core.ParseTaskNumber(value)
		if parseErr != nil {
			return web.Attachment{}, parseErr
		}
		taskRow, getErr := l.tasks.GetByNumber(r.Context(), id, number)
		if getErr != nil {
			return web.Attachment{}, getErr
		}
		taskID = &taskRow.ID
	}
	created, err := l.attachments.Add(r.Context(), attachment.AddInput{ProjectID: id, TaskID: taskID, SourcePath: tmp.Name(), Caption: r.FormValue("caption")})
	if err != nil {
		return web.Attachment{}, err
	}
	return webAttachment(created), nil
}

func (l appWebLedger) AttachmentContent(r *http.Request, value string) (web.AttachmentContent, error) {
	id, err := core.ParseAttachmentID(value)
	if err != nil {
		return web.AttachmentContent{}, err
	}
	service := l.attachments
	item, err := service.Get(r.Context(), id)
	if err != nil {
		return web.AttachmentContent{}, err
	}
	var content []byte
	offset := int64(0)
	for {
		result, readErr := service.Read(r.Context(), attachment.ReadInput{ID: id, Offset: offset, Limit: attachment.MaxReadLimit})
		if readErr != nil {
			return web.AttachmentContent{}, readErr
		}
		content = append(content, result.Data...)
		offset = result.NextOffset
		if !result.Truncated || len(result.Data) == 0 {
			break
		}
	}
	return web.AttachmentContent{ID: id.String(), Filename: item.Filename, MediaType: item.MediaType, Size: item.Size, Content: content}, nil
}

func (l appWebLedger) UpdateAttachment(r *http.Request, value string) (web.Attachment, error) {
	id, err := core.ParseAttachmentID(value)
	if err != nil {
		return web.Attachment{}, err
	}
	if err := r.ParseMultipartForm(9 << 20); err != nil {
		return web.Attachment{}, fmt.Errorf("%w: invalid attachment upload", core.ErrInvalidInput)
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return web.Attachment{}, fmt.Errorf("%w: attachment file is required", core.ErrInvalidInput)
	}
	defer file.Close()
	name := filepath.Base(header.Filename)
	if name == "." || name == string(os.PathSeparator) || strings.ContainsRune(name, 0) {
		return web.Attachment{}, fmt.Errorf("%w: invalid filename", core.ErrInvalidInput)
	}
	tempDir, err := os.MkdirTemp("", "dyad-web-revision-*")
	if err != nil {
		return web.Attachment{}, err
	}
	defer os.RemoveAll(tempDir)
	tmp, err := os.OpenFile(filepath.Join(tempDir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return web.Attachment{}, err
	}
	if _, err := io.Copy(tmp, io.LimitReader(file, 8<<20+1)); err != nil {
		_ = tmp.Close()
		return web.Attachment{}, err
	}
	if err := tmp.Close(); err != nil {
		return web.Attachment{}, err
	}
	if info, err := os.Stat(tmp.Name()); err != nil || info.Size() > 8<<20 {
		return web.Attachment{}, fmt.Errorf("%w: attachment exceeds 8 MiB", core.ErrInvalidInput)
	}
	caption := r.FormValue("caption")
	updated, err := l.attachments.Update(r.Context(), attachment.UpdateInput{ID: id, SourcePath: tmp.Name(), Caption: &caption})
	if err != nil {
		return web.Attachment{}, err
	}
	return webAttachment(updated), nil
}

func (l appWebLedger) DeleteAttachment(r *http.Request, value string) error {
	id, err := core.ParseAttachmentID(value)
	if err != nil {
		return err
	}
	_, err = l.attachments.Delete(r.Context(), id)
	return err
}

func webProject(p project.Project) web.Project {
	return web.Project{ID: p.ID.String(), Name: p.Name, RootPath: p.RootPath, Description: p.Description}
}
func webAttachment(item attachment.Attachment) web.Attachment {
	return web.Attachment{ID: item.ID.String(), ProjectID: item.ProjectID.String(), Filename: item.Filename, MediaType: item.MediaType, Size: item.Size, Caption: item.Caption, URI: item.URI(), Superseded: item.Superseded(), CreatedAt: item.CreatedAt}
}
func webTask(projectName string, t task.Task) web.Task {
	criteria := make([]web.Criterion, 0, len(t.AcceptanceCriteria))
	for _, c := range t.AcceptanceCriteria {
		criteria = append(criteria, web.Criterion{Text: c.Text, Satisfied: c.Satisfied})
	}
	claim := "Unclaimed"
	if t.ClaimedBy != nil {
		claim = *t.ClaimedBy
	}
	parentID := ""
	if t.ParentNumber != nil {
		parentID = t.ParentNumber.String()
	}
	return web.Task{ID: t.Number.String(), ProjectID: t.ProjectID.String(), Project: projectName, Title: t.Title, ParentID: parentID, Description: t.Description, PathScopes: t.PathScopes, Status: t.Status.String(), LastSummary: t.LastSummary, ClaimedBy: claim, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, Criteria: criteria}
}
