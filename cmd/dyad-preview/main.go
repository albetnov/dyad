package main

import (
	"context"
	"os"

	classicmigrationcli "github.com/albetnov/dyad/internal/classicmigration/cli"
	"github.com/albetnov/dyad/internal/previewcli"
)

func main() {
	os.Exit(previewcli.ExecuteWithCommands(
		context.Background(), os.Args[1:], os.Stdout, os.Stderr,
		classicmigrationcli.NewCommand(os.Stdout),
	))
}
