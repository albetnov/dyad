//go:build windows

package setup

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

func fileIdentityAt(root *os.Root, rel string) (string, error) {
	file, err := root.Open(rel)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", rel)
	}
	var handleInfo windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &handleInfo); err != nil {
		return "", fmt.Errorf("read durable file identity for %s: %w", rel, err)
	}
	fileID := uint64(handleInfo.FileIndexHigh)<<32 | uint64(handleInfo.FileIndexLow)
	created := handleInfo.CreationTime.Nanoseconds()
	if fileID == 0 || created == 0 {
		return "", fmt.Errorf("filesystem does not expose a durable creation identity for %s", rel)
	}
	latest, err := root.Lstat(rel)
	if err != nil || !os.SameFile(info, latest) {
		if err != nil {
			return "", err
		}
		return "", fmt.Errorf("%s changed while recording file identity", rel)
	}
	return fmt.Sprintf("windows:%d:%d:%d", handleInfo.VolumeSerialNumber, fileID, created), nil
}
