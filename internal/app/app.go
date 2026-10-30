package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/albetnov/dyad/internal/cli"
	"github.com/albetnov/dyad/internal/config"
	"github.com/albetnov/dyad/internal/core"
	dyadmcp "github.com/albetnov/dyad/internal/mcp"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/store/sqlite"
	"github.com/albetnov/dyad/internal/task"
)

// App is the composition root for the Dyad binary.
type App struct {
	paths  config.Paths
	clock  core.Clock
	out    io.Writer
	errOut io.Writer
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
		paths:  paths,
		clock:  core.SystemClock{},
		out:    out,
		errOut: errOut,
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
		},
		MCP: a.runMCP,
		Out: a.out,
		Err: a.errOut,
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
	logger := slog.New(slog.NewTextHandler(a.errOut, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	server := dyadmcp.New(currentProject.ID, taskService, logger)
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

	projectService := project.NewService(sqlite.NewProjectRepository(db.Gorm))
	currentProject, err := projectService.Resolve(ctx, "")
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("resolve project: %w", err)
	}

	return &taskRuntime{
		db:      db,
		project: currentProject,
		service: task.NewService(sqlite.NewTaskRepository(db.Gorm), a.clock),
	}, nil
}

func (r *taskRuntime) Close() error {
	return r.db.Close()
}
