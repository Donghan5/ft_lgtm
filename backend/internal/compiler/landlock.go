package compiler

import (
	"errors"
	"fmt"
	"math"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	minimumLandlockABI = 4

	accessReadFile = unix.LANDLOCK_ACCESS_FS_READ_FILE
	accessReadTree = accessReadFile | unix.LANDLOCK_ACCESS_FS_READ_DIR
	accessExecTree = accessReadTree | unix.LANDLOCK_ACCESS_FS_EXECUTE
	accessUseFile  = accessReadFile | unix.LANDLOCK_ACCESS_FS_WRITE_FILE | unix.LANDLOCK_ACCESS_FS_TRUNCATE
	accessUseTree  = accessReadTree | accessUseFile | unix.LANDLOCK_ACCESS_FS_MAKE_REG | unix.LANDLOCK_ACCESS_FS_REMOVE_FILE

	handledFS = accessExecTree | accessUseTree |
		unix.LANDLOCK_ACCESS_FS_MAKE_BLOCK | unix.LANDLOCK_ACCESS_FS_MAKE_CHAR |
		unix.LANDLOCK_ACCESS_FS_MAKE_DIR | unix.LANDLOCK_ACCESS_FS_MAKE_FIFO |
		unix.LANDLOCK_ACCESS_FS_MAKE_SOCK | unix.LANDLOCK_ACCESS_FS_MAKE_SYM |
		unix.LANDLOCK_ACCESS_FS_REMOVE_DIR | unix.LANDLOCK_ACCESS_FS_REFER
	handledNet = unix.LANDLOCK_ACCESS_NET_BIND_TCP | unix.LANDLOCK_ACCESS_NET_CONNECT_TCP
)

// pathRule grants Access beneath Path.
type pathRule struct {
	Path   string
	Access uint64
}

// restrictThread applies a Landlock domain to the calling thread. The caller must hold runtime.LockOSThread and
// exec from the same thread: the domain applies to one thread and its future children only.
func restrictThread(rules []pathRule) (err error) {
	version, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	if errno != 0 {
		return fmt.Errorf("query landlock version: %w", errno)
	}
	if version < minimumLandlockABI {
		return fmt.Errorf("landlock ABI %d is below %d", version, minimumLandlockABI)
	}
	attr := unix.LandlockRulesetAttr{Handled_access_fs: handledFS, Handled_access_net: handledNet}
	fd, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET,
		uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if errno != 0 {
		return fmt.Errorf("create ruleset: %w", errno)
	}
	ruleset := int(fd)
	unix.CloseOnExec(ruleset)
	defer func() { err = errors.Join(err, unix.Close(ruleset)) }()
	for _, rule := range rules {
		if err := addRule(ruleset, rule); err != nil {
			return fmt.Errorf("allow %s: %w", rule.Path, err)
		}
	}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return fmt.Errorf("set no_new_privs: %w", err)
	}
	if _, _, errno := unix.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, fd, 0, 0); errno != 0 {
		return fmt.Errorf("restrict thread: %w", errno)
	}
	return nil
}

func addRule(ruleset int, rule pathRule) (err error) {
	parent, err := unix.Open(rule.Path, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	defer func() { err = errors.Join(err, unix.Close(parent)) }()
	if parent < 0 || parent > math.MaxInt32 {
		return fmt.Errorf("descriptor %d does not fit the ruleset attribute", parent)
	}
	attr := unix.LandlockPathBeneathAttr{Allowed_access: rule.Access, Parent_fd: int32(parent)}
	_, _, errno := unix.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, uintptr(ruleset),
		unix.LANDLOCK_RULE_PATH_BENEATH, uintptr(unsafe.Pointer(&attr)), 0, 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}
