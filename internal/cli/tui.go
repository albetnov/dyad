package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"
)

// TUIFunc launches the interactive dashboard.
type TUIFunc func(context.Context) error

func newTUICommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "tui",
		Short: "Open the read-only interactive dashboard",
		Long: "Open the read-only interactive dashboard.\n\n" +
			"Mouse is enabled by default; hold Shift to select terminal text while it runs, " +
			"or set DYAD_NO_MOUSE=1 to disable mouse capture. " +
			"Set DYAD_NO_MOTION=1 to disable the refresh spinner and eased scrolling. " +
			"NO_COLOR disables color. " +
			"Raster images preview inline on Kitty and Ghostty; set DYAD_NO_IMAGES=1 to disable that, " +
			"or DYAD_IMAGE_PROTOCOL=kitty on a verified session that exports no terminal marker.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return launchTUI(cmd.Context(), deps)
		},
	}
}

// launchTUI runs the configured dashboard handler.
func launchTUI(ctx context.Context, deps Deps) error {
	if deps.TUI == nil {
		return errors.New("tui command is not configured")
	}
	return deps.TUI(ctx)
}
