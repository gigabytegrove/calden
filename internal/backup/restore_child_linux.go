//go:build linux

package backup
import (
 "os/exec"
 "syscall"
)
func configureRestoreChild(cmd *exec.Cmd){cmd.SysProcAttr=&syscall.SysProcAttr{Pdeathsig:syscall.SIGKILL}}
