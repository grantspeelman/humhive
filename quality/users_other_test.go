//go:build !linux

package quality

import (
	"errors"
	"os/exec"
	"syscall"
)

// asRootUser can't make cmd run as root without the suite being root: that
// needs Linux's user namespaces.
func asRootUser(*exec.Cmd) error {
	return errors.New("running humhive install as root needs the suite to run as root, or on Linux")
}

// asUser makes cmd run as the user and group uid, which needs the suite to
// be root.
func asUser(cmd *exec.Cmd, uid int) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(uid)}}
}
