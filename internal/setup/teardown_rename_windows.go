//go:build windows

package setup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func teardownNoReplaceRenameAvailable() bool { return true }

type windowsFileAttributeTagInfo struct {
	FileAttributes uint32
	ReparseTag     uint32
}

type windowsFileRenameInformation struct {
	ReplaceIfExists uint8
	RootDirectory   windows.Handle
	FileNameLength  uint32
	FileName        [1]uint16
}

func renameTeardownNoReplace(rootPath, oldRel, newRel string, expected fs.FileInfo) error {
	oldParent, oldBase := filepath.Split(filepath.Clean(oldRel))
	newParent, newBase := filepath.Split(filepath.Clean(newRel))
	if filepath.Clean(oldParent) != filepath.Clean(newParent) || oldBase == "" || newBase == "" {
		return fmt.Errorf("quarantine rename must stay in the target's parent directory")
	}
	rootHandle, rootInfo, err := openTeardownWindowsRoot(rootPath)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(rootHandle)
	if !os.SameFile(expected, rootInfo) {
		return fmt.Errorf("safety root %s changed before quarantine rename", rootPath)
	}
	parent, err := openTeardownWindowsParent(rootHandle, oldParent)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(parent)
	name, err := windows.NewNTUnicodeString(oldBase)
	if err != nil {
		return err
	}
	attributes := &windows.OBJECT_ATTRIBUTES{
		Length:        uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})),
		RootDirectory: parent,
		ObjectName:    name,
		Attributes:    windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE,
	}
	var source windows.Handle
	var iosb windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&source, windows.DELETE|windows.SYNCHRONIZE, attributes, &iosb, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN,
		windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if err != nil {
		return fmt.Errorf("open quarantine source without following reparse points: %w", err)
	}
	defer windows.CloseHandle(source)
	newName, err := windows.UTF16FromString(newBase)
	if err != nil {
		return err
	}
	nameLength := (len(newName) - 1) * 2
	var info windowsFileRenameInformation
	bufferSize := int(unsafe.Offsetof(info.FileName)) + nameLength
	buffer := make([]byte, bufferSize)
	infoPtr := (*windowsFileRenameInformation)(unsafe.Pointer(&buffer[0]))
	infoPtr.ReplaceIfExists = 0
	infoPtr.RootDirectory = parent
	infoPtr.FileNameLength = uint32(nameLength)
	copy(unsafe.Slice(&infoPtr.FileName[0], len(newName)-1), newName[:len(newName)-1])
	if err := windows.NtSetInformationFile(source, &iosb, &buffer[0], uint32(len(buffer)), windows.FileRenameInformation); err != nil {
		if status, ok := err.(windows.NTStatus); ok && status == windows.STATUS_OBJECT_NAME_COLLISION {
			return fs.ErrExist
		}
		return fmt.Errorf("rename quarantine entry without replacement: %w", err)
	}
	return nil
}

func openTeardownWindowsRoot(path string) (windows.Handle, fs.FileInfo, error) {
	pathPointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, nil, err
	}
	handle, err := windows.CreateFile(pathPointer, windows.FILE_LIST_DIRECTORY|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return windows.InvalidHandle, nil, err
	}
	statHandle := windows.InvalidHandle
	if err := windows.DuplicateHandle(windows.CurrentProcess(), handle, windows.CurrentProcess(), &statHandle, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		_ = windows.CloseHandle(handle)
		return windows.InvalidHandle, nil, err
	}
	statFile := os.NewFile(uintptr(statHandle), path)
	info, err := statFile.Stat()
	_ = statFile.Close()
	if err != nil {
		_ = windows.CloseHandle(handle)
		return windows.InvalidHandle, nil, err
	}
	if !info.IsDir() {
		_ = windows.CloseHandle(handle)
		return windows.InvalidHandle, nil, fmt.Errorf("safety root %s is not a directory", path)
	}
	tag, err := teardownWindowsTagInfo(handle)
	if err != nil {
		_ = windows.CloseHandle(handle)
		return windows.InvalidHandle, nil, err
	}
	if tag.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		_ = windows.CloseHandle(handle)
		return windows.InvalidHandle, nil, fmt.Errorf("safety root %s is a reparse point", path)
	}
	return handle, info, nil
}

func openTeardownWindowsParent(root windows.Handle, parent string) (windows.Handle, error) {
	current := windows.InvalidHandle
	err := windows.DuplicateHandle(windows.CurrentProcess(), root, windows.CurrentProcess(), &current, 0, false, windows.DUPLICATE_SAME_ACCESS)
	if err != nil {
		return windows.InvalidHandle, err
	}
	for _, component := range strings.Split(filepath.Clean(parent), string(filepath.Separator)) {
		if component == "" || component == "." {
			continue
		}
		name, err := windows.NewNTUnicodeString(component)
		if err != nil {
			_ = windows.CloseHandle(current)
			return windows.InvalidHandle, err
		}
		attributes := &windows.OBJECT_ATTRIBUTES{
			Length:        uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})),
			RootDirectory: current,
			ObjectName:    name,
			Attributes:    windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE,
		}
		var next windows.Handle
		var iosb windows.IO_STATUS_BLOCK
		err = windows.NtCreateFile(&next, windows.FILE_LIST_DIRECTORY|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE,
			attributes, &iosb, nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
			windows.FILE_OPEN, windows.FILE_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
		if err != nil {
			_ = windows.CloseHandle(current)
			return windows.InvalidHandle, fmt.Errorf("open quarantine parent component %s without following reparse points: %w", component, err)
		}
		tag, err := teardownWindowsTagInfo(next)
		if err == nil && tag.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			err = fmt.Errorf("quarantine parent component %s is a reparse point", component)
		}
		if err != nil {
			_ = windows.CloseHandle(next)
			_ = windows.CloseHandle(current)
			return windows.InvalidHandle, err
		}
		_ = windows.CloseHandle(current)
		current = next
	}
	return current, nil
}

func teardownWindowsTagInfo(handle windows.Handle) (windowsFileAttributeTagInfo, error) {
	var info windowsFileAttributeTagInfo
	err := windows.GetFileInformationByHandleEx(handle, windows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) || errors.Is(err, windows.ERROR_NOT_SUPPORTED) {
		return info, fmt.Errorf("filesystem cannot report reparse-point attributes safely: %w", err)
	}
	return info, err
}
