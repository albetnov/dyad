//go:build linux

package setup

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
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
	var stat unix.Statx_t
	err = unix.Statx(int(file.Fd()), "", unix.AT_EMPTY_PATH|unix.AT_SYMLINK_NOFOLLOW, unix.STATX_INO|unix.STATX_BTIME, &stat)
	if err != nil {
		return "", fmt.Errorf("filesystem does not expose a durable creation identity for %s: %w", rel, err)
	}
	if stat.Mask&unix.STATX_BTIME == 0 || stat.Mask&unix.STATX_INO == 0 {
		return "", fmt.Errorf("filesystem does not expose a durable creation identity for %s", rel)
	}
	latest, err := root.Lstat(rel)
	if err != nil || !os.SameFile(info, latest) {
		if err != nil {
			return "", err
		}
		return "", fmt.Errorf("%s changed while recording file identity", rel)
	}
	return fmt.Sprintf("linux:%d:%d:%d:%d:%d", stat.Dev_major, stat.Dev_minor, stat.Ino, stat.Btime.Sec, stat.Btime.Nsec), nil
}
