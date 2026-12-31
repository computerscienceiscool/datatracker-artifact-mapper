package minutes

import (
	"os/exec"
	"syscall"
)

// A timed-out converter may own child processes. Kill only its private group.
func configureConverterProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
