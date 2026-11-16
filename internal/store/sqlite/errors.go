package sqlite

import (
	"errors"
	"fmt"

	"github.com/libtnb/sqlite"
	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/core"
)

func translateError(err error) error {
	if err != nil {
		err = (sqlite.Dialector{}).Translate(err)
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, gorm.ErrRecordNotFound):
		return core.ErrNotFound
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return fmt.Errorf("%w: duplicate record", core.ErrConflict)
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return fmt.Errorf("%w: referenced record does not exist", core.ErrConflict)
	default:
		return err
	}
}
