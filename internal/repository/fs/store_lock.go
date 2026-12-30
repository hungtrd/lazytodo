package fs

import (
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path/filepath"
	"time"

	"go.hung.rocks/lazytodo/internal/domain"
)

const storeLockRetry = 5 * time.Millisecond

// storeLockTimeout bounds the wait so a hung process (such as a git commit
// waiting for a signing passphrase) yields an error instead of a frozen command.
// Tests override it.
var storeLockTimeout = 30 * time.Second

// LockStore takes the exclusive cross-process lock on the store holding
// tasksPath, creating its directory if needed. Hold it across a whole
// load-modify-save cycle and across git operations on the working tree.
//
// The lock is an advisory flock on the store's directory rather than on a lock
// file: git sync stages everything beside the store, and the store file itself
// is replaced on every save. The OS releases it if the process dies. It is not
// reentrant, even within one process.
func LockStore(tasksPath string) (unlock func(), err error) {
	if err := EnsureTasksDir(tasksPath); err != nil {
		return nil, domain.WrapError(domain.ErrCodeStorage, "lock task store", "", err)
	}
	return lockStoreDir(filepath.Dir(tasksPath), true)
}

// RLockStore takes the shared form of LockStore for reads. A store whose
// directory does not exist yet has nothing to protect and is not created.
func RLockStore(tasksPath string) (unlock func(), err error) {
	return lockStoreDir(filepath.Dir(tasksPath), false)
}

func lockStoreDir(dir string, exclusive bool) (func(), error) {
	file, err := os.Open(dir)
	if err != nil {
		if !exclusive && errors.Is(err, iofs.ErrNotExist) {
			return func() {}, nil
		}
		return nil, domain.WrapError(domain.ErrCodeStorage, "lock task store", "", err)
	}
	deadline := time.Now().Add(storeLockTimeout)
	for {
		acquired, err := tryLockFile(file, exclusive)
		if err != nil {
			file.Close()
			return nil, domain.WrapError(domain.ErrCodeStorage, "lock task store", "", err)
		}
		if acquired {
			return func() {
				unlockFile(file)
				file.Close()
			}, nil
		}
		if !time.Now().Before(deadline) {
			file.Close()
			return nil, domain.NewError(
				domain.ErrCodeStorage,
				fmt.Sprintf("task store %s is locked by another lazytodo process", dir),
				"Retry, or check for a stuck lazytodo or git process.",
			)
		}
		time.Sleep(storeLockRetry)
	}
}
