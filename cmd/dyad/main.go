package main

import (
	"context"
	"fmt"
	"os"

	"github.com/albetnov/dyad/internal/app"
)

func main() {
	application, err := app.New(os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "dyad: %v\n", err)
		os.Exit(1)
	}

	if err := application.Run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "dyad: %v\n", err)
		os.Exit(1)
	}
}
