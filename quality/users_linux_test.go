package quality

import (
	"os"
	"os/exec"
	"syscall"
)

// asRootUser makes cmd run as root (user 0) in a user namespace of its own,
// whoever runs the suite, so it can't do anything outside that its user
// on the machine can't: that's the suite's own user, or nobody when the
// suite runs as root, so a command that wrongly carries on as root can't
// touch the machine. Starting the command fails if the namespace can't be
// made.
func asRootUser(cmd *exec.Cmd) error {
	attr := &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWUSER}
	uid, gid := os.Getuid(), os.Getgid()
	if uid == 0 {
		// The command starts as the machine's root, which nobody's mapping
		// doesn't cover, so it also becomes root in the namespace, which is
		// nobody outside, dropping root's groups. Only a privileged suite
		// may let setgroups run there.
		uid, gid = nobody, nobody
		attr.GidMappingsEnableSetgroups = true
		attr.Credential = &syscall.Credential{Uid: 0, Gid: 0, Groups: []uint32{}}
	}
	attr.UidMappings = []syscall.SysProcIDMap{{ContainerID: 0, HostID: uid, Size: 1}}
	attr.GidMappings = []syscall.SysProcIDMap{{ContainerID: 0, HostID: gid, Size: 1}}
	cmd.SysProcAttr = attr
	return nil
}

// asUser makes cmd run as the user and group uid, which needs the suite to
// be root.
func asUser(cmd *exec.Cmd, uid int) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(uid)}}
}
