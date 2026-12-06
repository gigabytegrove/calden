//go:build !linux

package backup
import "os/exec"
func configureRestoreChild(cmd *exec.Cmd){}
