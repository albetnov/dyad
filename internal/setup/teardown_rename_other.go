//go:build !linux && !darwin && !windows

package setup

import (
	"fmt"
	"io/fs"
)

func teardownNoReplaceRenameAvailable() bool { return false }

func renameTeardownNoReplace(rootPath, oldRel, newRel string, expected fs.FileInfo) error {
	return fmt.Errorf("atomic no-replace directory quarantine is unsupported on this platform; no tree was removed")
}
