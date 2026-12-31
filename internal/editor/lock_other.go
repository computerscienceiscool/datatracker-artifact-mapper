//go:build !linux

package editor

import (
	"errors"
	"os"
)

func lockImportDirectory(string) (*os.File, error) {
	return nil, errors.New("editor import is currently qualified on Linux only")
}
