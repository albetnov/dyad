package cli

import (
	"io"
	"os"

	"github.com/albetnov/dyad/internal/app"
	"github.com/albetnov/dyad/internal/tui"
	"github.com/spf13/cobra"
)

func newTUICommand(git gitCLI, out, errOut io.Writer) *cobra.Command {
	var start string
	cmd := &cobra.Command{
		Use:   "tui",
		Short: "Open the new Dyad workspace interface",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if start == "" {
				start = "."
			}
			session, err := defaultSessionID(cmd.Context(), git, start)
			if err != nil {
				return err
			}
			backend := app.NewBackend(git, start, session)
			return tui.Run(cmd.Context(), backend, cmd.InOrStdin(), out, tui.Options{Color: os.Getenv("NO_COLOR") == ""})
		},
	}
	cmd.Flags().StringVar(&start, "path", ".", "repository path to open")
	cmd.SetErr(errOut)
	return cmd
}
