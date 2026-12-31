//go:build !linux

package upload

import (
	"errors"
	"os"
)

func lockRecordingIntent(string) (*os.File, error) {
	return nil, errors.New("confirmed recording creation/reconciliation is currently qualified on Linux only")
}
