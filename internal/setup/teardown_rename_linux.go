//go:build linux

package setup

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func teardownNoReplaceRenameAvailable() bool { return true }

func renameTeardownNoReplace(rootPath, oldRel, newRel string, expected fs.FileInfo) error {
	oldParent, oldBase := filepath.Split(filepath.Clean(oldRel))
	newParent, newBase := filepath.Split(filepath.Clean(newRel))
	if filepath.Clean(oldParent) != filepath.Clean(newParent) || oldBase == "" || newBase == "" {
		return fmt.Errorf("quarantine rename must stay in the target's parent directory")
	}
	rootFD, err := unix.Open(rootPath, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer unix.Close(rootFD)
	checkFD, err := unix.Dup(rootFD)
	if err != nil {
		return err
	}
	rootFile := os.NewFile(uintptr(checkFD), rootPath)
	rootInfo, err := rootFile.Stat()
	_ = rootFile.Close()
	if err != nil {
		return err
	}
	if !os.SameFile(expected, rootInfo) {
		return fmt.Errorf("safety root %s changed before quarantine rename", rootPath)
	}
	parentFD, err := openTeardownParent(rootFD, oldParent)
	if err != nil {
		return err
	}
	defer unix.Close(parentFD)
	if err := unix.Renameat2(parentFD, oldBase, parentFD, newBase, unix.RENAME_NOREPLACE); err != nil {
		return err
	}
	return nil
}

func openTeardownParent(rootFD int, parent string) (int, error) {
	fd, err := unix.Dup(rootFD)
	if err != nil {
		return -1, err
	}
	for _, component := range strings.Split(filepath.Clean(parent), string(filepath.Separator)) {
		if component == "." || component == "" {
			continue
		}
		next, err := unix.Openat(fd, component, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
		_ = unix.Close(fd)
		if err != nil {
			return -1, err
		}
		fd = next
	}
	return fd, nil
}
