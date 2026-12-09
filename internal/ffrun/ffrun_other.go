//go:build !linux

package ffrun

import (
	"errors"
	"os/exec"
)

// ErrNoSoportado indicates the operation is not supported on this operating system.
var ErrNoSoportado = errors.New("operation not supported on this platform")

// prepararCmd is a no-op on non-Linux systems (darwin, windows).
func prepararCmd(cmd *exec.Cmd) {
	// No platform-specific SysProcAttr.
}

// aplicarPrioridad is a no-op on non-Linux and ignores nice/ionice without returning an error.
func aplicarPrioridad(pid int, p Prioridad) error {
	return nil
}

// matarGrupo terminates the process on non-Linux systems.
func matarGrupo(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}

// pausarGrupo returns a not-supported error on non-Linux systems.
func pausarGrupo(pid int) error {
	return ErrNoSoportado
}

// reanudarGrupo returns a not-supported error on non-Linux systems.
func reanudarGrupo(pid int) error {
	return ErrNoSoportado
}

// ObtenerIOPrio returns 0 without error on non-Linux systems.
func ObtenerIOPrio(pid int) (int, error) {
	return 0, nil
}
