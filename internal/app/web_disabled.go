//go:build !dyad_web

package app

import "github.com/albetnov/dyad/internal/cli"

func (a *App) configureWeb(*cli.Deps) {}
