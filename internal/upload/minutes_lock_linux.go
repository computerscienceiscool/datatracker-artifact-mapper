//go:build linux

package upload

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Kernel ownership lasts through process exit; the empty private file remains.
func lockMinutesIntent(dir string) (*os.File, error) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("Minutes intent directory must be private (0700)")
	}
	path := filepath.Join(dir, ".minutes-upload.lock")
	fd, err := syscall.Open(path, syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, errors.New("cannot open Minutes intent lock")
	}
	f := os.NewFile(uintptr(fd), path)
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		f.Close()
		return nil, errors.New("Minutes intent lock must be a private regular file")
	}
	if err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("another operation is using this Minutes upload plan")
	}
	return f, nil
}
