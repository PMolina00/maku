//go:build linux

package ffrun

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
)

// prepararCmd configura el comando para que cree un nuevo grupo de procesos en Linux.
func prepararCmd(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// aplicarPrioridad aplica los valores de nice e ionice al proceso en Linux.
func aplicarPrioridad(pid int, p Prioridad) error {
	if pid <= 0 {
		return nil
	}

	// 1. Aplicar nice con setpriority
	if err := syscall.Setpriority(syscall.PRIO_PROCESS, pid, p.Nice); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		// Sin privilegios no se puede subir la prioridad por encima de la heredada (p. ej. bajo
		// systemd con Nice=5 y nice 0 pedido): el proceso se queda con la heredada, no es un fallo.
		if !errors.Is(err, syscall.EACCES) && !errors.Is(err, syscall.EPERM) {
			return fmt.Errorf("aplicando nice %d a pid %d: %w", p.Nice, pid, err)
		}
	}

	// 2. Aplicar ionice con ioprio_set si se especificó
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
			return fmt.Errorf("aplicando ionice %d a pid %d: %w", p.IOPrio, pid, errno)
		}
	}

	return nil
}

// matarGrupo mata a todo el grupo de procesos (-pid) con SIGKILL y SIGCONT.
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
		return fmt.Errorf("matando grupo %d: %w", pid, err)
	}
	return nil
}

// pausarGrupo envía SIGSTOP al grupo de procesos (-pid) en Linux.
func pausarGrupo(pid int) error {
	if pid <= 0 {
		return nil
	}
	if err := syscall.Kill(-pid, syscall.SIGSTOP); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return fmt.Errorf("pausando grupo %d con SIGSTOP: %w", pid, err)
	}
	return nil
}

// reanudarGrupo envía SIGCONT al grupo de procesos (-pid) en Linux.
func reanudarGrupo(pid int) error {
	if pid <= 0 {
		return nil
	}
	if err := syscall.Kill(-pid, syscall.SIGCONT); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return fmt.Errorf("reanudando grupo %d con SIGCONT: %w", pid, err)
	}
	return nil
}

// ObtenerIOPrio consulta el valor actual de ionice del proceso vía ioprio_get.
func ObtenerIOPrio(pid int) (int, error) {
	r1, _, errno := syscall.RawSyscall(
		syscall.SYS_IOPRIO_GET,
		uintptr(1), // IOPRIO_WHO_PROCESS
		uintptr(pid),
		0,
	)
	if errno != 0 {
		return 0, fmt.Errorf("consultando ioprio_get para pid %d: %w", pid, errno)
	}
	return int(r1), nil
}
