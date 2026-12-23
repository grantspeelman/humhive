package quality

import (
	"os"
	"os/exec"
	"syscall"
)

// asRootUser makes cmd run as root (user 0) without the suite being root:
// in a user namespace of its own, where the suite's user is mapped to root.
// The command can't do anything there that the suite's user can't.
func asRootUser(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}},
	}
	return nil
}

// asUser makes cmd run as the user and group uid, which needs the suite to
// be root.
func asUser(cmd *exec.Cmd, uid int) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(uid)}}
}
