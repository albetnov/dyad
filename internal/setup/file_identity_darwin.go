//go:build darwin

package setup

import (
	"fmt"
	"os"
	"syscall"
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
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Birthtimespec.Sec == 0 && stat.Birthtimespec.Nsec == 0 {
		return "", fmt.Errorf("filesystem does not expose a durable creation identity for %s", rel)
	}
	latest, err := root.Lstat(rel)
	if err != nil || !os.SameFile(info, latest) {
		if err != nil {
			return "", err
		}
		return "", fmt.Errorf("%s changed while recording file identity", rel)
	}
	return fmt.Sprintf("darwin:%d:%d:%d:%d", stat.Dev, stat.Ino, stat.Birthtimespec.Sec, stat.Birthtimespec.Nsec), nil
}
