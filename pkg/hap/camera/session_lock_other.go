//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package camera

import "os"

func tryLockSessionFile(*os.File) (bool, error) { return false, os.ErrInvalid }
