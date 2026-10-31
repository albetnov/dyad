package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/cli"
	"github.com/albetnov/dyad/internal/config"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	dyadmcp "github.com/albetnov/dyad/internal/mcp"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/store/sqlite"
	"github.com/albetnov/dyad/internal/task"
)

// App is the composition root for the Dyad binary.
type App struct {
	paths      config.Paths
	clock      core.Clock
	in         io.Reader
	out        io.Writer
	errOut     io.Writer
	executable func() (string, error)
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
		Register: a.register,
		Tasks: cli.TaskDeps{
			Add:          a.addTask,
			List:         a.listTasks,
			Claim:        a.claimTask,
			UpdateStatus: a.updateTaskStatus,
			UpdateInfo:   a.updateTaskInfo,
			Delete:       a.deleteTask,
			Bundle:       a.taskBundle,
		},
		Decisions: cli.DecisionDeps{
			Create:    a.createDecision,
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
		MCP:       a.runMCP,
		Uninstall: a.uninstall,
		In:        a.in,
		Out:       a.out,
		Err:       a.errOut,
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

	service := project.NewService(sqlite.NewProjectRepository(db.Gorm))
	return service.Register(ctx, input)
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

	service := task.NewService(sqlite.NewTaskRepository(db.Gorm), a.clock)
	return service.Claim(ctx, input)
}

func (a *App) updateTaskStatus(ctx context.Context, input task.UpdateStatusInput) (task.Task, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return task.Task{}, err
	}
	defer db.Close()

	service := task.NewService(sqlite.NewTaskRepository(db.Gorm), a.clock)
	return service.UpdateStatus(ctx, input)
}

func (a *App) updateTaskInfo(ctx context.Context, input task.UpdateInfoInput) (task.Task, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return task.Task{}, err
	}
	defer db.Close()

	service := task.NewService(sqlite.NewTaskRepository(db.Gorm), a.clock)
	return service.UpdateInfo(ctx, input)
}

func (a *App) deleteTask(ctx context.Context, id core.TaskID) error {
	db, err := a.openDB(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	service := task.NewService(sqlite.NewTaskRepository(db.Gorm), a.clock)
	return service.Delete(ctx, id)
}

func (a *App) taskBundle(ctx context.Context, id core.TaskID) (bundle.Bundle, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return bundle.Bundle{}, err
	}
	defer db.Close()

	taskService := task.NewService(sqlite.NewTaskRepository(db.Gorm), a.clock)
	decisionService := decision.NewService(sqlite.NewDecisionRepository(db.Gorm), a.clock)
	questionService := question.NewService(sqlite.NewQuestionRepository(db.Gorm), taskService, decisionService, a.clock)
	return bundle.Build(ctx, id, taskService, decisionService, questionService)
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

	service := decision.NewService(sqlite.NewDecisionRepository(db.Gorm), a.clock)
	return service.Create(ctx, input)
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

	service := decision.NewService(sqlite.NewDecisionRepository(db.Gorm), a.clock)
	return service.List(ctx, input)
}

func (a *App) getDecision(ctx context.Context, id core.DecisionID) (decision.Decision, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return decision.Decision{}, err
	}
	defer db.Close()

	service := decision.NewService(sqlite.NewDecisionRepository(db.Gorm), a.clock)
	return service.Get(ctx, id)
}

func (a *App) acceptDecision(ctx context.Context, id core.DecisionID) (decision.Decision, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return decision.Decision{}, err
	}
	defer db.Close()

	service := decision.NewService(sqlite.NewDecisionRepository(db.Gorm), a.clock)
	return service.Accept(ctx, id)
}

func (a *App) rejectDecision(ctx context.Context, id core.DecisionID) (decision.Decision, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return decision.Decision{}, err
	}
	defer db.Close()

	service := decision.NewService(sqlite.NewDecisionRepository(db.Gorm), a.clock)
	return service.Reject(ctx, id)
}

func (a *App) supersedeDecision(ctx context.Context, id, supersededBy core.DecisionID) (decision.Decision, error) {
	db, err := a.openDB(ctx)
	if err != nil {
		return decision.Decision{}, err
	}
	defer db.Close()

	service := decision.NewService(sqlite.NewDecisionRepository(db.Gorm), a.clock)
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

func (a *App) questionService(db *sqlite.DB) *question.Service {
	taskService := task.NewService(sqlite.NewTaskRepository(db.Gorm), a.clock)
	decisionService := decision.NewService(sqlite.NewDecisionRepository(db.Gorm), a.clock)
	return question.NewService(sqlite.NewQuestionRepository(db.Gorm), taskService, decisionService, a.clock)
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

func (a *App) runMCPTransport(ctx context.Context, transport mcpgo.Transport) error {
	db, err := a.openDB(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	projectService := project.NewService(sqlite.NewProjectRepository(db.Gorm))
	currentProject, err := projectService.Resolve(ctx, "")
	if err != nil {
		return fmt.Errorf("resolve project: %w", err)
	}

	taskService := task.NewService(sqlite.NewTaskRepository(db.Gorm), a.clock)
	decisionService := decision.NewService(sqlite.NewDecisionRepository(db.Gorm), a.clock)
	questionService := question.NewService(sqlite.NewQuestionRepository(db.Gorm), taskService, decisionService, a.clock)
	logger := slog.New(slog.NewTextHandler(a.errOut, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	server := dyadmcp.New(currentProject.ID, taskService, decisionService, questionService, logger)
	return server.Run(ctx, transport)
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
		service: task.NewService(sqlite.NewTaskRepository(db.Gorm), a.clock),
	}, nil
}

func (a *App) resolveProject(ctx context.Context, db *sqlite.DB) (project.Project, error) {
	projectService := project.NewService(sqlite.NewProjectRepository(db.Gorm))
	currentProject, err := projectService.Resolve(ctx, "")
	if err != nil {
		return project.Project{}, fmt.Errorf("resolve project: %w", err)
	}
	return currentProject, nil
}

func (r *taskRuntime) Close() error {
	return r.db.Close()
}
