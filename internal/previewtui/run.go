package previewtui

import (
	"context"
	"io"

	tea "charm.land/bubbletea/v2"
)

// Run starts the workspace interface until the user quits or ctx is cancelled.
func Run(ctx context.Context, backend Backend, input io.Reader, output io.Writer, options Options) error {
	program := tea.NewProgram(New(ctx, backend, options), tea.WithContext(ctx), tea.WithInput(input), tea.WithOutput(output))
	_, err := program.Run()
	return err
}
