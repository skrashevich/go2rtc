//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package camera

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func tryLockSessionFile(file *os.File) (bool, error) {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}
