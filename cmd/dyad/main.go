package main

import (
	"context"
	"os"

	classicmigrationcli "github.com/albetnov/dyad/internal/classicmigration/cli"
	"github.com/albetnov/dyad/internal/cli"
	"github.com/albetnov/dyad/internal/mcp"
)

func main() {
	os.Exit(cli.ExecuteWithCommands(
		context.Background(), os.Args[1:], os.Stdout, os.Stderr,
		classicmigrationcli.NewCommand(os.Stdout, cli.NewSetupService()), mcp.NewCommand(),
	))
}
