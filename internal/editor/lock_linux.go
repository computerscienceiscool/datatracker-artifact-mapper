package editor

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// The kernel releases this advisory lock on process exit, including a crash.
// The empty private lock file persists; no stale-file deletion is necessary.
func lockImportDirectory(dir string) (*os.File, error) {
	path := filepath.Join(dir, ".editor-import.lock")
	fd, err := syscall.Open(path, syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, errors.New("cannot open private editor import lock")
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		f.Close()
		return nil, errors.New("editor import lock is not a private regular file")
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("another editor import is using this plan")
	}
	return f, nil
}
