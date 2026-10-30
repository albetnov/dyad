package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

func runUninstall(cmd *cobra.Command, deps Deps, clear bool) error {
	reader := bufio.NewReader(cmd.InOrStdin())

	removeBinary, err := confirmUninstall(cmd, reader, "Remove the Dyad binary? [y/N] ")
	if err != nil {
		return err
	}
	if !removeBinary {
		_, err := fmt.Fprintln(cmd.ErrOrStderr(), "Uninstall cancelled.")
		return err
	}

	clearConfig := clear
	if !clear {
		clearConfig, err = confirmUninstall(cmd, reader, "Delete all local Dyad config and data? [y/N] ")
		if err != nil {
			return err
		}
	}

	if deps.Uninstall == nil {
		return fmt.Errorf("uninstall is not configured")
	}
	if err := deps.Uninstall(cmd.Context(), UninstallOptions{
		RemoveBinary: true,
		ClearConfig:  clearConfig,
	}); err != nil {
		return err
	}

	if clearConfig {
		_, err = fmt.Fprintln(cmd.OutOrStdout(), "Dyad uninstalled.")
	} else {
		_, err = fmt.Fprintln(cmd.OutOrStdout(), "Dyad binary removed; config retained.")
	}
	return err
}

func confirmUninstall(cmd *cobra.Command, reader *bufio.Reader, question string) (bool, error) {
	if _, err := fmt.Fprint(cmd.ErrOrStderr(), question); err != nil {
		return false, err
	}

	answer, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("read confirmation: %w", err)
	}

	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true, nil
	default:
		return false, nil
	}
}
