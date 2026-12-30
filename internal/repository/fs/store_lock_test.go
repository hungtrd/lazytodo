//go:build darwin || linux

package fs

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.hung.rocks/lazytodo/internal/domain"
)

func TestStoreLock_Conflicts(t *testing.T) {
	previous := storeLockTimeout
	storeLockTimeout = 20 * time.Millisecond
	t.Cleanup(func() { storeLockTimeout = previous })

	for _, tc := range []struct {
		name          string
		first, second func(string) (func(), error)
		wantBlocked   bool
	}{
		{"write blocks write", LockStore, LockStore, true},
		{"write blocks read", LockStore, RLockStore, true},
		{"read blocks write", RLockStore, LockStore, true},
		{"reads share", RLockStore, RLockStore, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tasks.jsonl")
			unlock, err := tc.first(path)
			if err != nil {
				t.Fatal(err)
			}
			unlockSecond, err := tc.second(path)
			if blocked := err != nil; blocked != tc.wantBlocked {
				t.Fatalf("second lock err=%v, want blocked=%t", err, tc.wantBlocked)
			}
			if err != nil {
				if code := domain.ErrorCodeOf(err); code != domain.ErrCodeStorage {
					t.Fatalf("error code=%q", code)
				}
			} else {
				unlockSecond()
			}
			unlock()

			unlock, err = tc.second(path)
			if err != nil {
				t.Fatalf("lock after release: %v", err)
			}
			unlock()
		})
	}
}

func TestStoreLock_LeavesNoFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	path := filepath.Join(dir, "tasks.jsonl")

	unlock, err := RLockStore(path)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("reading must not create the store directory: %v", err)
	}

	unlock, err = LockStore(path)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("lock left files that git sync would commit: %v", entries)
	}
}
