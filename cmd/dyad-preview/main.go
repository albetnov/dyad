package main

import (
	"context"
	"os"

	"github.com/albetnov/dyad/internal/previewcli"
)

func main() {
	os.Exit(previewcli.Execute(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}
