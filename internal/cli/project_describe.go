package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
)

func newProjectDescribeCommand(deps Deps) *cobra.Command {
	var (
		file   string
		clear  bool
		asJSON bool
	)

	cmd := &cobra.Command{
		Use:   "describe [TEXT...]",
		Short: "Set the project's Markdown cover description",
		Long: "Replace the project description with inline text, the contents of --file, " +
			"or nothing with --clear. Run project show to read it back.",
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if deps.Projects.Current == nil || deps.Projects.UpdateDescription == nil {
				return errProjectProfileUnavailable
			}
			changed := 0
			var description string
			switch {
			case len(args) > 0:
				description = strings.Join(args, " ")
				changed++
			case cmd.Flags().Changed("file"):
				content, err := readDescriptionFile(cmd.InOrStdin(), file)
				if err != nil {
					return err
				}
				description = content
				changed++
			}
			if clear {
				changed++
			}
			switch {
			case clear && (len(args) > 0 || cmd.Flags().Changed("file")):
				return fmt.Errorf("%w: --clear cannot be combined with text or --file", core.ErrInvalidInput)
			case changed == 0:
				return fmt.Errorf("%w: provide text, --file, or --clear", core.ErrInvalidInput)
			}

			current, err := deps.Projects.Current(cmd.Context())
			if err != nil {
				return err
			}
			updated, err := deps.Projects.UpdateDescription(cmd.Context(), current.ID, description)
			if err != nil {
				return err
			}
			return writeProjectProfile(cmd.OutOrStdout(), updated, asJSON)
		},
	}

	cmd.Flags().StringVar(&file, "file", "", "read the description from a file, or - for stdin")
	cmd.Flags().BoolVar(&clear, "clear", false, "remove the project description")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}

func readDescriptionFile(stdin io.Reader, path string) (string, error) {
	if path == "-" {
		content, err := io.ReadAll(stdin)
		if err != nil {
			return "", fmt.Errorf("read description from stdin: %w", err)
		}
		return string(content), nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read description file %s: %w", path, err)
	}
	return string(content), nil
}
