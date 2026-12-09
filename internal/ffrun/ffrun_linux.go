//go:build linux

package ffrun

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
)

// prepararCmd configures the command to create a new process group on Linux.
func prepararCmd(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// aplicarPrioridad applies the nice and ionice values to the process on Linux.
func aplicarPrioridad(pid int, p Prioridad) error {
	if pid <= 0 {
		return nil
	}

	// 1. Apply nice with setpriority.
	if err := syscall.Setpriority(syscall.PRIO_PROCESS, pid, p.Nice); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		// Without privileges the priority cannot be raised above the inherited one (e.g. under
		// systemd with Nice=5 and nice 0 requested): the process keeps the inherited one, not a failure.
		if !errors.Is(err, syscall.EACCES) && !errors.Is(err, syscall.EPERM) {
			return fmt.Errorf("applying nice %d to pid %d: %w", p.Nice, pid, err)
		}
	}

	// 2. Apply ionice with ioprio_set if specified.
	if p.IOPrio != 0 {
		_, _, errno := syscall.RawSyscall(
			syscall.SYS_IOPRIO_SET,
			uintptr(1), // IOPRIO_WHO_PROCESS
			uintptr(pid),
			uintptr(p.IOPrio),
		)
		if errno != 0 {
			if errors.Is(errno, syscall.ESRCH) {
				return nil
			}
			return fmt.Errorf("applying ionice %d to pid %d: %w", p.IOPrio, pid, errno)
		}
	}

	return nil
}

// matarGrupo kills the whole process group (-pid) with SIGKILL and SIGCONT.
func matarGrupo(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	pid := cmd.Process.Pid
	if pid <= 0 {
		return nil
	}
	err := syscall.Kill(-pid, syscall.SIGKILL)
	_ = syscall.Kill(-pid, syscall.SIGCONT)
	if err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("killing group %d: %w", pid, err)
	}
	return nil
}

// pausarGrupo sends SIGSTOP to the process group (-pid) on Linux.
func pausarGrupo(pid int) error {
	if pid <= 0 {
		return nil
	}
	if err := syscall.Kill(-pid, syscall.SIGSTOP); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return fmt.Errorf("pausing group %d with SIGSTOP: %w", pid, err)
	}
	return nil
}

// reanudarGrupo sends SIGCONT to the process group (-pid) on Linux.
func reanudarGrupo(pid int) error {
	if pid <= 0 {
		return nil
	}
	if err := syscall.Kill(-pid, syscall.SIGCONT); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return fmt.Errorf("resuming group %d with SIGCONT: %w", pid, err)
	}
	return nil
}

// ObtenerIOPrio queries the process's current ionice value via ioprio_get.
func ObtenerIOPrio(pid int) (int, error) {
	r1, _, errno := syscall.RawSyscall(
		syscall.SYS_IOPRIO_GET,
		uintptr(1), // IOPRIO_WHO_PROCESS
		uintptr(pid),
		0,
	)
	if errno != 0 {
		return 0, fmt.Errorf("querying ioprio_get for pid %d: %w", pid, errno)
	}
	return int(r1), nil
}
