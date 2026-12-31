//go:build !linux

package upload

import (
	"errors"
	"os"
)

func lockRecordingCorrection(string) (*os.File, error) {
	return nil, errors.New("confirmed recording correction/reconciliation is currently qualified on Linux only")
}
