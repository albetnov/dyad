package mcp

import (
	"errors"
	"fmt"

	"github.com/albetnov/dyad/internal/core"
)

func toolError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, core.ErrNotFound):
		return fmt.Errorf("record not found: %w", err)
	case errors.Is(err, core.ErrConflict):
		return fmt.Errorf("record conflict: %w", err)
	case errors.Is(err, core.ErrInvalidInput):
		return fmt.Errorf("invalid input: %w", err)
	case errors.Is(err, core.ErrInvalidTransition):
		return fmt.Errorf("invalid status transition: %w", err)
	default:
		return err
	}
}
