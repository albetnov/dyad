// Command dyad-gui is the Dyad desktop companion: a native MyGo window
// over the same workspace, index, and coordination services as the
// dyad CLI and TUI. It is a separate binary from cmd/dyad and shares the
// core through internal/app; .dyad/ Markdown remains the only source of
// truth.
package main

import (
	"context"
	"log"
	"os"
	"strings"

	"github.com/albetnov/dyad/internal/app"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// startPath resolves the workspace path from --path/-path flags or a
// positional argument, defaulting to the current directory.
func startPath(args []string) string {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case strings.HasPrefix(arg, "--path="):
			return strings.TrimPrefix(arg, "--path=")
		case strings.HasPrefix(arg, "-path="):
			return strings.TrimPrefix(arg, "-path=")
		case arg == "--path" || arg == "-path":
			if i+1 < len(args) {
				return args[i+1]
			}
		case !strings.HasPrefix(arg, "-"):
			return arg
		}
	}
	return "."
}

func main() {
	session, err := app.WorktreeSessionID(context.Background(), app.GitCLI{}, startPath(os.Args[1:]))
	if err != nil || session == "" {
		session = "dyad-gui"
	}
	factory := func(path string) backendIface {
		return app.NewBackend(app.GitCLI{}, path, session)
	}
	m := newModel(factory, startPath(os.Args[1:]), session)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "Dyad",
			Width:     1220,
			Height:    800,
			MinWidth:  760,
			MinHeight: 500,
			// Opens where the user left it last time.
			StateKey: "main",
			// The window shows the interface MyGo draws, not a web page.
			Content: ui.View(m.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
