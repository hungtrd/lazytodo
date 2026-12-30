//go:build !darwin && !linux

package fs

import "os"

// Releases target darwin and linux only; elsewhere the store builds and works
// without cross-process protection.
func tryLockFile(*os.File, bool) (bool, error) { return true, nil }

func unlockFile(*os.File) {}
