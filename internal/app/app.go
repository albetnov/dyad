package app

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/albetnov/dyad/internal/cli"
	"github.com/albetnov/dyad/internal/config"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/store/sqlite"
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
		Out:      a.out,
		Err:      a.errOut,
	})
	root.SetArgs(args)
	return root.ExecuteContext(ctx)
}

func (a *App) register(ctx context.Context, input project.RegisterInput) (project.Project, error) {
	if err := a.paths.Ensure(); err != nil {
		return project.Project{}, err
	}

	db, err := sqlite.Open(ctx, sqlite.Options{
		Path:  a.paths.DBPath,
		Clock: a.clock,
	})
	if err != nil {
		return project.Project{}, fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	service := project.NewService(sqlite.NewProjectRepository(db.Gorm))
	return service.Register(ctx, input)
}
