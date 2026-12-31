//go:build !linux

package upload

import (
	"errors"
	"os"
)

func lockMinutesIntent(string) (*os.File, error) {
	return nil, errors.New("confirmed Minutes upload/reconciliation is currently qualified on Linux only")
}
