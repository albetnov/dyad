//go:build !linux && !darwin && !windows

package setup

import (
	"fmt"
	"os"
)

func fileIdentityAt(_ *os.Root, rel string) (string, error) {
	return "", fmt.Errorf("durable file identity is unsupported on this platform for %s", rel)
}
