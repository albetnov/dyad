package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"github.com/mattn/go-isatty"
	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/cli"
	"github.com/albetnov/dyad/internal/config"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/export"
	"github.com/albetnov/dyad/internal/ledgersync"
	dyadmcp "github.com/albetnov/dyad/internal/mcp"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/search"
	"github.com/albetnov/dyad/internal/setup"
	"github.com/albetnov/dyad/internal/store/sqlite"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui"
	globaltui "github.com/albetnov/dyad/internal/tui/global"
	"github.com/albetnov/dyad/internal/tui/termimage"
	"github.com/albetnov/dyad/internal/version"
	"github.com/albetnov/dyad/internal/workflow"
)

// App is the composition root for the Dyad binary.
type App struct {
	paths      config.Paths
	clock      core.Clock
	in         io.Reader
	out        io.Writer
	errOut     io.Writer
	executable func() (string, error)
	syncMu     sync.Mutex
}

// New constructs the application without opening the database.
func New(out, errOut io.Writer) (*App, error) {
	if out == nil {
		out = os.Stdout
	}
	if errOut == nil {
		errOut = os.Stderr
	}

	paths, err := config.ResolvePaths()
	if err != nil {
		return nil, err
	}

	return &App{
		paths:      paths,
		clock:      core.SystemClock{},
		in:         os.Stdin,
		out:        out,
		errOut:     errOut,
		executable: os.Executable,
	}, nil
}

// Run executes the CLI with the supplied arguments.
func (a *App) Run(ctx context.Context, args []string) error {
	root := cli.NewRootCommand(cli.Deps{
		Version:  version.Current(),
		Register: a.register,
		Projects: cli.ProjectDeps{
			Current:           a.currentProject,
			UpdateDescription: a.updateProjectDescription,
		},
		Tasks: cli.TaskDeps{
			Add:          a.addTask,
			Get:          a.getTask,
			List:         a.listTasks,
			Claim:        a.claimTask,
			Start:        a.startTask,
			Complete:     a.completeTask,
			UpdateStatus: a.updateTaskStatus,
			UpdateInfo:   a.updateTaskInfo,
			Delete:       a.deleteTask,
			Bundle:       a.taskBundle,
		},
		Decisions: cli.DecisionDeps{
			Create:    a.createDecision,
			Record:    a.recordDecision,
			List:      a.listDecisions,
			Get:       a.getDecision,
			Accept:    a.acceptDecision,
			Reject:    a.rejectDecision,
			Supersede: a.supersedeDecision,
		},
		Questions: cli.QuestionDeps{
			Create:  a.createQuestion,
			List:    a.listQuestions,
			Get:     a.getQuestion,
			Resolve: a.resolveQuestion,
		},
		Releases: cli.ReleaseDeps{
			Declare:  a.declareRelease,
			List:     a.listReleases,
			Get:      a.getRelease,
			Blockers: a.releaseBlockers,
			Cut:      a.cutRelease,
		},
		Attachments: cli.AttachmentDeps{
			Add:       a.attachFile,
			List:      a.listAttachments,
			Get:       a.getAttachment,
			Read:      a.readAttachment,
			Download:  a.downloadAttachment,
			Update:    a.updateAttachment,
			Supersede: a.supersedeAttachment,
			Delete:    a.deleteAttachment,
		},
		Search: cli.SearchDeps{
			Search: a.searchRecords,
		},
		Portability: cli.PortabilityDeps{
			Export: a.exportProject,
			Import: a.importProject,
		},
		Sync: cli.SyncDeps{
			Enable:  a.enableSync,
			Disable: a.disableSync,
		},
		Resolve: cli.ResolveDeps{
			Task:     a.resolveTaskNumber,
			Decision: a.resolveDecisionNumber,
			Question: a.resolveQuestionNumber,
			Release:  a.resolveReleaseNumber,
		},
		MCP:        a.runMCP,
		MCPVersion: a.runMCPVersion,
		TUI:        a.runTUI,
		GlobalTUI:  a.runGlobalTUI,
		Setup:      a.runSetup,
		Uninstall:  a.uninstall,
		In:         a.in,
		Out:        a.out,
		Err:        a.errOut,
	})
	root.SetArgs(args)
	return root.ExecuteContext(ctx)
}

func (a *App) register(ctx context.Context, input project.RegisterInput) (project.Project, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return project.Project{}, err
	}
	defer db.Close()

	service := a.projectService(db)
	return service.Register(ctx, input)
}

// currentProject resolves the project registered for the working directory.
func (a *App) currentProject(ctx context.Context) (project.Project, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return project.Project{}, err
	}
	defer db.Close()

	return a.resolveProject(ctx, db)
}

// updateProjectDescription replaces the project's Markdown cover.
func (a *App) updateProjectDescription(ctx context.Context, id core.ProjectID, description string) (project.Project, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return project.Project{}, err
	}
	defer db.Close()

	service := a.projectService(db)
	return service.UpdateDescription(ctx, id, description)
}

func (a *App) addTask(ctx context.Context, input task.AddInput) (task.Task, error) {
	runtime, err := a.openTaskRuntime(ctx)
	if err != nil {
		return task.Task{}, err
	}
	defer runtime.Close()

	input.ProjectID = runtime.project.ID
	return runtime.service.Add(ctx, input)
}

func (a *App) getTask(ctx context.Context, id core.TaskID) (task.Task, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return task.Task{}, err
	}
	defer db.Close()
	return a.taskService(db).Get(ctx, id)
}

func (a *App) listTasks(ctx context.Context, input task.ListInput) ([]task.Task, error) {
	runtime, err := a.openTaskRuntime(ctx)
	if err != nil {
		return nil, err
	}
	defer runtime.Close()

	input.ProjectID = runtime.project.ID
	return runtime.service.List(ctx, input)
}

func (a *App) claimTask(ctx context.Context, input task.ClaimInput) (task.Task, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return task.Task{}, err
	}
	defer db.Close()

	service := a.taskService(db)
	return service.Claim(ctx, input)
}

func (a *App) startTask(ctx context.Context, id core.TaskID, requestID string, agent task.AgentInfo) (bundle.Bundle, error) {
	runtime, err := a.openTaskRuntime(ctx)
	if err != nil {
		return bundle.Bundle{}, err
	}
	defer runtime.Close()
	service := workflow.New(sqlite.NewWorkflowRunner(runtime.db.Gorm, a.clock))
	service.SetChangeHook(a.changeHook(runtime.db))
	_, contextBundle, err := service.Start(ctx, workflow.StartInput{ProjectID: runtime.project.ID, TaskID: id, RequestID: requestID, Agent: agent})
	return contextBundle, err
}

func (a *App) completeTask(ctx context.Context, id core.TaskID, requestID, summary string) (task.Task, error) {
	runtime, err := a.openTaskRuntime(ctx)
	if err != nil {
		return task.Task{}, err
	}
	defer runtime.Close()
	service := workflow.New(sqlite.NewWorkflowRunner(runtime.db.Gorm, a.clock))
	service.SetChangeHook(a.changeHook(runtime.db))
	return service.Complete(ctx, workflow.CompleteInput{ProjectID: runtime.project.ID, TaskID: id, RequestID: requestID, Summary: summary})
}

func (a *App) updateTaskStatus(ctx context.Context, input task.UpdateStatusInput) (task.Task, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return task.Task{}, err
	}
	defer db.Close()

	service := a.taskService(db)
	return service.UpdateStatus(ctx, input)
}

func (a *App) updateTaskInfo(ctx context.Context, input task.UpdateInfoInput) (task.Task, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return task.Task{}, err
	}
	defer db.Close()

	service := a.taskService(db)
	return service.UpdateInfo(ctx, input)
}

func (a *App) deleteTask(ctx context.Context, id core.TaskID) error {
	db, err := a.openDB(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	service := a.taskService(db)
	return service.Delete(ctx, id)
}

func (a *App) taskBundle(ctx context.Context, id core.TaskID) (bundle.Bundle, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return bundle.Bundle{}, err
	}
	defer db.Close()

	return bundle.Build(ctx, id, a.taskService(db), a.questionService(db), a.attachmentService(db))
}

func (a *App) createDecision(ctx context.Context, input decision.CreateInput) (decision.Decision, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return decision.Decision{}, err
	}
	defer db.Close()

	currentProject, err := a.resolveProject(ctx, db)
	if err != nil {
		return decision.Decision{}, err
	}
	input.ProjectID = currentProject.ID

	service := a.decisionService(db)
	return service.Create(ctx, input)
}

func (a *App) recordDecision(ctx context.Context, input workflow.RecordDecisionInput) (decision.Decision, error) {
	runtime, err := a.openTaskRuntime(ctx)
	if err != nil {
		return decision.Decision{}, err
	}
	defer runtime.Close()
	input.ProjectID = runtime.project.ID
	input.Create.ProjectID = runtime.project.ID
	service := workflow.New(sqlite.NewWorkflowRunner(runtime.db.Gorm, a.clock))
	service.SetChangeHook(a.changeHook(runtime.db))
	return service.RecordDecision(ctx, input)
}

func (a *App) listDecisions(ctx context.Context, input decision.ListInput) ([]decision.Decision, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	currentProject, err := a.resolveProject(ctx, db)
	if err != nil {
		return nil, err
	}
	input.ProjectID = currentProject.ID

	service := a.decisionService(db)
	return service.List(ctx, input)
}

func (a *App) getDecision(ctx context.Context, id core.DecisionID) (decision.Decision, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return decision.Decision{}, err
	}
	defer db.Close()

	service := a.decisionService(db)
	return service.Get(ctx, id)
}

func (a *App) acceptDecision(ctx context.Context, id core.DecisionID) (decision.Decision, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return decision.Decision{}, err
	}
	defer db.Close()

	service := a.decisionService(db)
	return service.Accept(ctx, id)
}

func (a *App) rejectDecision(ctx context.Context, id core.DecisionID) (decision.Decision, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return decision.Decision{}, err
	}
	defer db.Close()

	service := a.decisionService(db)
	return service.Reject(ctx, id)
}

func (a *App) supersedeDecision(ctx context.Context, id, supersededBy core.DecisionID) (decision.Decision, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return decision.Decision{}, err
	}
	defer db.Close()

	service := a.decisionService(db)
	return service.Supersede(ctx, id, supersededBy)
}

func (a *App) createQuestion(ctx context.Context, input question.CreateInput) (question.Question, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return question.Question{}, err
	}
	defer db.Close()

	currentProject, err := a.resolveProject(ctx, db)
	if err != nil {
		return question.Question{}, err
	}
	input.ProjectID = currentProject.ID

	return a.questionService(db).Create(ctx, input)
}

func (a *App) listQuestions(ctx context.Context, input question.ListInput) ([]question.Question, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	currentProject, err := a.resolveProject(ctx, db)
	if err != nil {
		return nil, err
	}
	input.ProjectID = currentProject.ID

	return a.questionService(db).List(ctx, input)
}

func (a *App) getQuestion(ctx context.Context, id core.QuestionID) (question.Question, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return question.Question{}, err
	}
	defer db.Close()

	return a.questionService(db).Get(ctx, id)
}

func (a *App) resolveQuestion(ctx context.Context, input question.ResolveInput) (question.Resolution, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return question.Resolution{}, err
	}
	defer db.Close()

	return a.questionService(db).Resolve(ctx, input)
}

func (a *App) declareRelease(ctx context.Context, input release.DeclareInput) (release.Release, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return release.Release{}, err
	}
	defer db.Close()

	currentProject, err := a.resolveProject(ctx, db)
	if err != nil {
		return release.Release{}, err
	}
	input.ProjectID = currentProject.ID

	return a.releaseService(db).Declare(ctx, input)
}

func (a *App) listReleases(ctx context.Context, input release.ListInput) ([]release.Release, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	currentProject, err := a.resolveProject(ctx, db)
	if err != nil {
		return nil, err
	}
	input.ProjectID = currentProject.ID

	return a.releaseService(db).List(ctx, input)
}

func (a *App) getRelease(ctx context.Context, id core.ReleaseID) (release.Release, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return release.Release{}, err
	}
	defer db.Close()

	return a.releaseService(db).Get(ctx, id)
}

func (a *App) releaseBlockers(ctx context.Context, id core.ReleaseID) ([]release.Blocker, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	return a.releaseService(db).Blockers(ctx, id)
}

func (a *App) cutRelease(ctx context.Context, input release.CutInput) (release.Release, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return release.Release{}, err
	}
	defer db.Close()

	return a.releaseService(db).Cut(ctx, input)
}

func (a *App) attachFile(ctx context.Context, input attachment.AddInput) (attachment.Attachment, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return attachment.Attachment{}, err
	}
	defer db.Close()

	currentProject, err := a.resolveProject(ctx, db)
	if err != nil {
		return attachment.Attachment{}, err
	}
	input.ProjectID = currentProject.ID

	return a.attachmentService(db).Add(ctx, input)
}

func (a *App) listAttachments(ctx context.Context, input attachment.ListInput) ([]attachment.Attachment, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	currentProject, err := a.resolveProject(ctx, db)
	if err != nil {
		return nil, err
	}
	input.ProjectID = currentProject.ID

	return a.attachmentService(db).List(ctx, input)
}

func (a *App) getAttachment(ctx context.Context, id core.AttachmentID) (attachment.Attachment, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return attachment.Attachment{}, err
	}
	defer db.Close()

	return a.attachmentService(db).Get(ctx, id)
}

func (a *App) readAttachment(ctx context.Context, input attachment.ReadInput) (attachment.Content, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return attachment.Content{}, err
	}
	defer db.Close()

	return a.attachmentService(db).Read(ctx, input)
}

func (a *App) downloadAttachment(ctx context.Context, id core.AttachmentID, dir string) (attachment.Download, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return attachment.Download{}, err
	}
	defer db.Close()

	return a.attachmentService(db).Download(ctx, id, dir)
}

func (a *App) updateAttachment(ctx context.Context, input attachment.UpdateInput) (attachment.Attachment, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return attachment.Attachment{}, err
	}
	defer db.Close()

	return a.attachmentService(db).Update(ctx, input)
}

func (a *App) deleteAttachment(ctx context.Context, id core.AttachmentID) (attachment.DeleteResult, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return attachment.DeleteResult{}, err
	}
	defer db.Close()

	return a.attachmentService(db).Delete(ctx, id)
}

func (a *App) supersedeAttachment(ctx context.Context, id, supersededBy core.AttachmentID) (attachment.Attachment, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return attachment.Attachment{}, err
	}
	defer db.Close()

	return a.attachmentService(db).Supersede(ctx, id, supersededBy)
}

func (a *App) searchRecords(ctx context.Context, input search.Input) ([]search.Result, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	return a.searchService(db).Search(ctx, input)
}

func (a *App) exportProject(ctx context.Context, input export.ExportInput) (export.ExportResult, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return export.ExportResult{}, err
	}
	defer db.Close()

	current, err := a.resolveProject(ctx, db)
	if err != nil {
		return export.ExportResult{}, err
	}
	input.ProjectID = current.ID

	service := export.NewService(sqlite.NewExportRepository(db.Gorm), a.attachmentService(db), a.clock, a.paths.AttachmentsDir)
	if input.Raw {
		return service.Export(ctx, input)
	}
	if input.JSON && strings.TrimSpace(input.Path) == "" {
		return service.Export(ctx, input)
	}

	path := strings.TrimSpace(input.Path)
	if path == "" {
		path = a.defaultExportPath(current)
	}
	result, err := writeSnapshotFile(path, func(writer io.Writer) (export.ExportResult, error) {
		input.Writer = writer
		return service.Export(ctx, input)
	})
	if err != nil {
		return export.ExportResult{}, err
	}
	result.Path = path
	return result, nil
}

func (a *App) importProject(ctx context.Context, input export.ImportInput) (export.ImportResult, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return export.ImportResult{}, err
	}
	defer db.Close()

	service := export.NewService(sqlite.NewExportRepository(db.Gorm), a.attachmentService(db), a.clock, a.paths.AttachmentsDir)
	info, err := service.Inspect(ctx, input.Path)
	if err != nil {
		return export.ImportResult{}, err
	}

	projectService := a.projectService(db)
	current, err := projectService.Resolve(ctx, "")
	if errors.Is(err, core.ErrNotFound) {
		current, err = projectService.Register(ctx, project.RegisterInput{Name: info.ProjectName})
	}
	if err != nil {
		return export.ImportResult{}, fmt.Errorf("resolve import project: %w", err)
	}

	input.ProjectID = current.ID
	result, err := service.Import(ctx, input)
	if err != nil {
		return export.ImportResult{}, err
	}
	a.syncProject(ctx, db, input.ProjectID)
	return result, nil
}

func (a *App) defaultExportPath(current project.Project) string {
	name := snapshotName(current.Name)
	return filepath.Join(
		a.paths.ExportsDir,
		fmt.Sprintf("dyad-snapshot-%s-%s%s", name, a.clock.Now().Format("20060102"), export.ArchiveExtension),
	)
}

func snapshotName(name string) string {
	var builder strings.Builder
	previousDash := false
	for _, char := range strings.ToLower(strings.TrimSpace(name)) {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			builder.WriteRune(char)
			previousDash = false
			continue
		}
		if !previousDash && builder.Len() > 0 {
			builder.WriteByte('-')
			previousDash = true
		}
	}
	value := strings.Trim(builder.String(), "-")
	if value == "" {
		return "project"
	}
	return value
}

// writeSnapshotFile writes through a temporary file in the destination
// directory so a failed export never leaves a partial archive behind.
func writeSnapshotFile(
	path string,
	write func(io.Writer) (export.ExportResult, error),
) (export.ExportResult, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return export.ExportResult{}, fmt.Errorf("create export directory: %w", err)
	}
	file, err := os.CreateTemp(dir, ".dyad-snapshot-*")
	if err != nil {
		return export.ExportResult{}, fmt.Errorf("create snapshot file: %w", err)
	}
	temporary := file.Name()
	result, writeErr := write(file)
	closeErr := file.Close()
	if writeErr != nil {
		_ = os.Remove(temporary)
		return export.ExportResult{}, writeErr
	}
	if closeErr != nil {
		_ = os.Remove(temporary)
		return export.ExportResult{}, fmt.Errorf("close snapshot file: %w", closeErr)
	}
	if err := os.Rename(temporary, path); err != nil {
		_ = os.Remove(temporary)
		return export.ExportResult{}, fmt.Errorf("write snapshot %s: %w", path, err)
	}
	return result, nil
}

func (a *App) projectService(db *sqlite.DB) *project.Service {
	service := project.NewService(sqlite.NewProjectRepository(db.Gorm))
	service.SetChangeHook(a.changeHook(db))
	return service
}

func (a *App) taskService(db *sqlite.DB) *task.Service {
	service := task.NewService(sqlite.NewTaskRepository(db.Gorm), a.decisionService(db), a.releaseRepo(db), a.clock)
	service.SetChangeHook(a.changeHook(db))
	return service
}

func (a *App) decisionService(db *sqlite.DB) *decision.Service {
	service := decision.NewService(sqlite.NewDecisionRepository(db.Gorm), a.clock)
	service.SetChangeHook(a.changeHook(db))
	return service
}

func (a *App) questionService(db *sqlite.DB) *question.Service {
	service := question.NewService(
		sqlite.NewQuestionRepository(db.Gorm),
		a.taskService(db),
		a.releaseRepo(db),
		a.decisionService(db),
		a.clock,
	)
	service.SetChangeHook(a.changeHook(db))
	return service
}

func (a *App) releaseRepo(db *sqlite.DB) *sqlite.ReleaseRepository {
	return sqlite.NewReleaseRepository(db.Gorm)
}

func (a *App) releaseService(db *sqlite.DB) *release.Service {
	service := release.NewService(a.releaseRepo(db), a.questionService(db), a.clock)
	service.SetChangeHook(a.changeHook(db))
	return service
}

func (a *App) attachmentService(db *sqlite.DB) *attachment.Service {
	service := attachment.NewService(sqlite.NewAttachmentRepository(db.Gorm), a.taskService(db), a.clock, a.paths.AttachmentsDir)
	service.SetChangeHook(a.changeHook(db))
	return service
}

// changeHook synchronizes the project's raw ledger after a successful mutation.
func (a *App) changeHook(db *sqlite.DB) core.ChangeHook {
	return func(ctx context.Context, projectID core.ProjectID) {
		a.syncProject(ctx, db, projectID)
	}
}

// syncProject never fails a ledger mutation: a synchronization error is
// reported and the next write or explicit sync retries.
func (a *App) syncProject(ctx context.Context, db *sqlite.DB, projectID core.ProjectID) {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	if err := a.ledgerSyncService(db).SyncProject(ctx, projectID); err != nil {
		fmt.Fprintf(a.errOut, "dyad: sync ledger: %v\n", err)
	}
}

func (a *App) ledgerSyncService(db *sqlite.DB) *ledgersync.Service {
	exporter := export.NewService(
		sqlite.NewExportRepository(db.Gorm),
		a.attachmentService(db),
		a.clock,
		a.paths.AttachmentsDir,
	)
	return ledgersync.NewService(
		sqlite.NewSyncSettingsRepository(db.Gorm),
		a.projectService(db),
		exporter,
	)
}

func (a *App) enableSync(ctx context.Context, input ledgersync.EnableInput) (ledgersync.EnableResult, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return ledgersync.EnableResult{}, err
	}
	defer db.Close()

	current, err := a.resolveProject(ctx, db)
	if err != nil {
		return ledgersync.EnableResult{}, err
	}
	input.ProjectID = current.ID
	return a.ledgerSyncService(db).Enable(ctx, input)
}

func (a *App) disableSync(ctx context.Context) (project.Project, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return project.Project{}, err
	}
	defer db.Close()

	current, err := a.resolveProject(ctx, db)
	if err != nil {
		return project.Project{}, err
	}
	if err := a.ledgerSyncService(db).Disable(ctx, current.ID); err != nil {
		return project.Project{}, err
	}
	return current, nil
}

func (a *App) searchService(db *sqlite.DB) *search.Service {
	return search.NewService(sqlite.NewSearchRepository(db.Gorm))
}

func (a *App) uninstall(ctx context.Context, options cli.UninstallOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if options.RemoveBinary {
		executable, err := a.executable()
		if err != nil {
			return fmt.Errorf("resolve executable: %w", err)
		}
		if err := os.Remove(executable); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove binary %s: %w", executable, err)
		}
	}

	if options.ClearConfig {
		if err := os.RemoveAll(a.paths.ConfigDir); err != nil {
			return fmt.Errorf("remove config directory %s: %w", a.paths.ConfigDir, err)
		}
	}
	return nil
}

func (a *App) runMCP(ctx context.Context) error {
	return a.runMCPTransport(ctx, &mcpgo.StdioTransport{})
}

func (a *App) runMCPVersion(ctx context.Context, apiVersion string) error {
	return a.runMCPVersionTransport(ctx, apiVersion, &mcpgo.StdioTransport{})
}

func (a *App) runMCPTransport(ctx context.Context, transport mcpgo.Transport) error {
	return a.runMCPVersionTransport(ctx, "1", transport)
}

func (a *App) runMCPVersionTransport(ctx context.Context, apiVersion string, transport mcpgo.Transport) error {
	if apiVersion != "1" && apiVersion != "2" {
		return fmt.Errorf("unsupported MCP API version %q", apiVersion)
	}
	db, err := a.openDB(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	projectService := a.projectService(db)
	currentProject, err := projectService.Resolve(ctx, "")
	if err != nil {
		return fmt.Errorf("resolve project: %w", err)
	}

	taskService := a.taskService(db)
	decisionService := a.decisionService(db)
	questionService := a.questionService(db)
	logger := slog.New(slog.NewTextHandler(a.errOut, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	server := dyadmcp.NewVersioned(
		ctx,
		apiVersion,
		currentProject.ID,
		projectService,
		taskService,
		decisionService,
		questionService,
		a.releaseService(db),
		a.attachmentService(db),
		a.searchService(db),
		logger,
	)
	workflowService := workflow.New(sqlite.NewWorkflowRunner(db.Gorm, a.clock))
	workflowService.SetChangeHook(a.changeHook(db))
	server.SetWorkflowService(workflowService)
	return server.Run(ctx, transport)
}

func (a *App) runTUI(ctx context.Context) error {
	file, ok := a.out.(*os.File)
	if !ok || (!isatty.IsTerminal(file.Fd()) && !isatty.IsCygwinTerminal(file.Fd())) {
		return fmt.Errorf("%w: dyad tui requires a terminal", core.ErrInvalidInput)
	}

	if err := a.ensureRegistered(ctx); err != nil {
		return err
	}

	db, err := a.openDB(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	current, err := a.resolveProject(ctx, db)
	if err != nil {
		return err
	}
	return a.runProjectTUI(ctx, db, current)
}

func (a *App) runGlobalTUI(ctx context.Context) error {
	file, ok := a.out.(*os.File)
	if !ok || (!isatty.IsTerminal(file.Fd()) && !isatty.IsCygwinTerminal(file.Fd())) {
		return fmt.Errorf("%w: dyad global requires a terminal", core.ErrInvalidInput)
	}
	db, err := a.openDB(ctx)
	if err != nil {
		return err
	}
	projects := a.projectService(db)
	tasks := a.taskService(db)
	backend := globaltui.Funcs{
		ListProjects: projects.List,
		ListTasks: func(ctx context.Context, id core.ProjectID) ([]task.Task, error) {
			return tasks.List(ctx, task.ListInput{ProjectID: id})
		},
		RegisterPath: projects.Register,
	}
	selected, runErr := globaltui.Run(ctx, backend, a.out, globaltui.Options{
		Color: tuiColorEnabled(os.Getenv),
		Mouse: os.Getenv("DYAD_NO_MOUSE") == "",
	})
	closeErr := db.Close()
	if runErr != nil {
		return runErr
	}
	if closeErr != nil {
		return closeErr
	}
	if !selected.Valid() {
		return nil
	}
	return a.runTUIForProject(ctx, selected)
}

func (a *App) runTUIForProject(ctx context.Context, id core.ProjectID) error {
	db, err := a.openDB(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	current, err := a.projectService(db).Get(ctx, id)
	if err != nil {
		return err
	}
	return a.runProjectTUI(ctx, db, current)
}

func (a *App) runProjectTUI(ctx context.Context, db *sqlite.DB, current project.Project) error {

	loader := tuiLoader{
		current:     current,
		projects:    a.projectService(db),
		tasks:       a.taskService(db),
		decisions:   a.decisionService(db),
		questions:   a.questionService(db),
		releases:    a.releaseService(db),
		attachments: a.attachmentService(db),
		searching:   a.searchService(db),
	}
	color := tuiColorEnabled(os.Getenv)
	if previous, ok := os.LookupEnv("NO_COLOR"); ok && color {
		// The renderer's profile detection honours NO_COLOR too; an explicit
		// DYAD_COLOR=always has to reach both the styles and the renderer.
		os.Unsetenv("NO_COLOR")
		defer func() { _ = os.Setenv("NO_COLOR", previous) }()
	}
	agent := task.AgentInfo{Label: os.Getenv("USER"), Harness: "dyad tui"}
	return tui.Run(ctx, tui.Backend{
		Loader:   loader,
		Editor:   loader,
		Catalog:  loader,
		Projects: loader,
		Opener:   loader,
	}, a.out, tui.Options{
		Color:  color,
		Mouse:  os.Getenv("DYAD_NO_MOUSE") == "",
		Motion: os.Getenv("DYAD_NO_MOTION") == "",
		Agent:  agent,
		Images: termimage.Detect(os.Getenv),
	})
}

// runSetup registers the repository and configures agent CLIs.
func (a *App) runSetup(ctx context.Context, options cli.SetupOptions) error {
	file, err := config.Load(a.paths)
	if err != nil {
		return err
	}
	settings, err := toSetupConfig(file)
	if err != nil {
		return err
	}
	root, err := project.FindRoot("")
	if err != nil {
		return err
	}

	db, err := a.openDB(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	service := setup.NewService(setup.Options{
		ProjectRoot:   root,
		Projects:      a.projectService(db),
		Config:        settings,
		ServerCommand: a.mcpServerCommand(),
	})
	return cli.RunSetup(ctx, cli.SetupDeps{
		Service: service,
		In:      a.in,
		Out:     a.out,
		Err:     a.errOut,
	}, options)
}

// ensureRegistered runs the setup wizard when the working directory has no
// registered project. A wizard failure is reported and does not stop the caller:
// the dashboard launch surfaces the leftover resolution error itself.
func (a *App) ensureRegistered(ctx context.Context) error {
	db, err := a.openDB(ctx)
	if err != nil {
		return err
	}
	_, resolveErr := a.resolveProject(ctx, db)
	closeErr := db.Close()
	switch {
	case resolveErr == nil:
		return closeErr
	case !errors.Is(resolveErr, core.ErrNotFound):
		return resolveErr
	}

	if setupErr := a.runSetup(ctx, cli.SetupOptions{}); setupErr != nil {
		fmt.Fprintf(a.errOut, "dyad: %v\n", setupErr)
	}
	return nil
}

// mcpServerCommand resolves the executable agent CLIs should launch.
func (a *App) mcpServerCommand() string {
	if path, err := exec.LookPath("dyad"); err == nil && path != "" {
		return path
	}
	if path, err := a.executable(); err == nil && path != "" {
		return path
	}
	return "dyad"
}

// toSetupConfig converts the user configuration file into wizard settings.
func toSetupConfig(file config.File) (setup.Config, error) {
	settings := setup.Config{
		AgentsMD: true,
		Skills:   true,
		MCPScope: setup.ScopeUser,
		Agents:   make(map[setup.AgentID]setup.AgentConfig, len(file.Setup.Agents)),
	}
	if file.Setup.AgentsMD != nil {
		settings.AgentsMD = *file.Setup.AgentsMD
	}
	if file.Setup.Skills != nil {
		settings.Skills = *file.Setup.Skills
	}
	if value := strings.TrimSpace(file.Setup.MCPScope); value != "" {
		scope, err := setup.ParseScope(value)
		if err != nil {
			return setup.Config{}, fmt.Errorf("config.toml: %w", err)
		}
		settings.MCPScope = scope
	}
	for id, agent := range file.Setup.Agents {
		settings.Agents[setup.AgentID(id)] = setup.AgentConfig{
			Enabled: agent.Enabled,
			Command: agent.Command,
		}
	}
	return settings, nil
}

// tuiColorEnabled resolves colour from the environment. NO_COLOR disables it;
// DYAD_COLOR is the explicit override, so a user whose shell exports NO_COLOR
// can still ask for colour without unpicking their profile.
func tuiColorEnabled(getenv func(string) string) bool {
	switch strings.ToLower(strings.TrimSpace(getenv("DYAD_COLOR"))) {
	case "always", "1", "true", "yes":
		return true
	case "never", "0", "false", "no":
		return false
	}
	return getenv("NO_COLOR") == ""
}

// tuiLoader adapts Dyad's feature services to the dashboard's data and
// mutation needs over a single database connection.
type tuiLoader struct {
	current     project.Project
	projects    *project.Service
	tasks       *task.Service
	decisions   *decision.Service
	questions   *question.Service
	releases    *release.Service
	attachments *attachment.Service
	searching   *search.Service
}

// Load returns the current project and all of its tasks. The project profile
// is re-read so a cover edited in the shell survives refreshes, and a CLI edit
// becomes visible on the next refresh.
func (l tuiLoader) Load(ctx context.Context) (project.Project, []task.Task, error) {
	current := l.current
	if l.projects != nil {
		fresh, err := l.projects.Get(ctx, l.current.ID)
		if err != nil {
			return project.Project{}, nil, err
		}
		current = fresh
	}
	tasks, err := l.tasks.List(ctx, task.ListInput{ProjectID: current.ID})
	if err != nil {
		return project.Project{}, nil, err
	}
	return current, tasks, nil
}

// Detail returns the execution bundle already rendered by bundle.Build.
func (l tuiLoader) Detail(ctx context.Context, taskID core.TaskID) (bundle.Bundle, error) {
	return bundle.Build(ctx, taskID, l.tasks, l.questions, l.attachments)
}

// Decisions lists every decision in the current project for the ADR drawer.
func (l tuiLoader) Decisions(ctx context.Context) ([]decision.Decision, error) {
	return l.decisions.List(ctx, decision.ListInput{ProjectID: l.current.ID})
}

// Questions lists every question in the current project for its drawer.
func (l tuiLoader) Questions(ctx context.Context) ([]question.Question, error) {
	return l.questions.List(ctx, question.ListInput{ProjectID: l.current.ID})
}

// UpdateProjectDescription saves the Glance cover through the project service.
func (l tuiLoader) UpdateProjectDescription(ctx context.Context, id core.ProjectID, description string) (project.Project, error) {
	if l.projects == nil {
		return project.Project{}, fmt.Errorf("project profile is unavailable")
	}
	return l.projects.UpdateDescription(ctx, id, description)
}

// AddProjectFile copies a file into the store for the project itself.
func (l tuiLoader) AddProjectFile(ctx context.Context, id core.ProjectID, path, caption string) (attachment.Attachment, error) {
	return l.attachments.Add(ctx, attachment.AddInput{
		ProjectID:  id,
		SourcePath: path,
		Caption:    caption,
	})
}

// Attachments lists every stored file in the current project for Glance.
func (l tuiLoader) Attachments(ctx context.Context) ([]attachment.Attachment, error) {
	return l.attachments.List(ctx, attachment.ListInput{ProjectID: l.current.ID})
}

// PreviewAttachment reads the bounded text window the drawer renders.
func (l tuiLoader) PreviewAttachment(ctx context.Context, id core.AttachmentID) (attachment.Preview, error) {
	return l.attachments.Preview(ctx, id, attachment.DefaultPreviewLimit)
}

// PreviewImageAttachment normalizes a raster image for the reader.
func (l tuiLoader) PreviewImageAttachment(ctx context.Context, id core.AttachmentID) (attachment.ImagePreview, error) {
	return l.attachments.PreviewImage(ctx, id)
}

// OpenAttachment reveals a stored file in the desktop file manager.
func (l tuiLoader) OpenAttachment(ctx context.Context, item attachment.Attachment) error {
	path, err := l.attachments.FinalPath(ctx, item.ID)
	if err != nil {
		return err
	}
	return openAttachmentInSystem(ctx, path)
}

// Releases lists every release with the blockers that affect its cut.
func (l tuiLoader) Releases(ctx context.Context) ([]release.Detail, error) {
	return l.releases.Details(ctx, l.current.ID)
}

// CutRelease applies the drawer's cut or forced cut.
func (l tuiLoader) CutRelease(ctx context.Context, input release.CutInput) (release.Release, error) {
	return l.releases.Cut(ctx, input)
}

// Search runs the cross-project full-text query behind the finder.
func (l tuiLoader) Search(ctx context.Context, query string, limit int) ([]search.Result, error) {
	return l.searching.Search(ctx, search.Input{Text: query, Limit: limit})
}

// AddTask creates a task from the TUI form.
func (l tuiLoader) AddTask(ctx context.Context, input task.AddInput) (task.Task, error) {
	return l.tasks.Add(ctx, input)
}

// UpdateTaskInfo applies edited task metadata from the TUI form.
func (l tuiLoader) UpdateTaskInfo(ctx context.Context, input task.UpdateInfoInput) (task.Task, error) {
	return l.tasks.UpdateInfo(ctx, input)
}

// UpdateTaskStatus applies the TUI status picker.
func (l tuiLoader) UpdateTaskStatus(ctx context.Context, input task.UpdateStatusInput) (task.Task, error) {
	return l.tasks.UpdateStatus(ctx, input)
}

// ClaimTask records the TUI's self-reported claim metadata.
func (l tuiLoader) ClaimTask(ctx context.Context, input task.ClaimInput) (task.Task, error) {
	return l.tasks.Claim(ctx, input)
}

// UnclaimTask clears the TUI's selected claim and reopens the task.
func (l tuiLoader) UnclaimTask(ctx context.Context, id core.TaskID) (task.Task, error) {
	return l.tasks.Unclaim(ctx, id)
}

// DeleteTask removes the selected leaf task from the dashboard.
func (l tuiLoader) DeleteTask(ctx context.Context, id core.TaskID) error {
	return l.tasks.Delete(ctx, id)
}

func (a *App) openDB(ctx context.Context) (*sqlite.DB, error) {
	if err := a.paths.Ensure(); err != nil {
		return nil, err
	}

	db, err := sqlite.Open(ctx, sqlite.Options{
		Path:  a.paths.DBPath,
		Clock: a.clock,
	})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return db, nil
}

type taskRuntime struct {
	db      *sqlite.DB
	project project.Project
	service *task.Service
}

func (a *App) openTaskRuntime(ctx context.Context) (*taskRuntime, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return nil, err
	}

	currentProject, err := a.resolveProject(ctx, db)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	return &taskRuntime{
		db:      db,
		project: currentProject,
		service: a.taskService(db),
	}, nil
}

func (a *App) resolveTaskNumber(ctx context.Context, number core.TaskNumber) (core.TaskID, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	current, err := a.resolveProject(ctx, db)
	if err != nil {
		return 0, err
	}
	found, err := a.taskService(db).GetByNumber(ctx, current.ID, number)
	if err != nil {
		return 0, err
	}
	return found.ID, nil
}

func (a *App) resolveDecisionNumber(ctx context.Context, number core.DecisionNumber) (core.DecisionID, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	current, err := a.resolveProject(ctx, db)
	if err != nil {
		return 0, err
	}
	found, err := a.decisionService(db).GetByNumber(ctx, current.ID, number)
	if err != nil {
		return 0, err
	}
	return found.ID, nil
}

func (a *App) resolveQuestionNumber(ctx context.Context, number core.QuestionNumber) (core.QuestionID, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	current, err := a.resolveProject(ctx, db)
	if err != nil {
		return 0, err
	}
	found, err := a.questionService(db).GetByNumber(ctx, current.ID, number)
	if err != nil {
		return 0, err
	}
	return found.ID, nil
}

func (a *App) resolveReleaseNumber(ctx context.Context, number core.ReleaseNumber) (core.ReleaseID, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	current, err := a.resolveProject(ctx, db)
	if err != nil {
		return 0, err
	}
	found, err := a.releaseService(db).GetByNumber(ctx, current.ID, number)
	if err != nil {
		return 0, err
	}
	return found.ID, nil
}

func (a *App) resolveProject(ctx context.Context, db *sqlite.DB) (project.Project, error) {
	projectService := a.projectService(db)
	currentProject, err := projectService.Resolve(ctx, "")
	if err != nil {
		return project.Project{}, fmt.Errorf("resolve project: %w", err)
	}
	return currentProject, nil
}

func (r *taskRuntime) Close() error {
	return r.db.Close()
}
