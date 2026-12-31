//go:build !linux

package minutes

import "os/exec"

// CommandContext still bounds the direct child on other platforms. Linux is
// the qualified host for the LibreOffice process-group cleanup path.
func configureConverterProcess(cmd *exec.Cmd) {}
