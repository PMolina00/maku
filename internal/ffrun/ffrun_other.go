//go:build !linux

package ffrun

import (
	"errors"
	"os/exec"
)

// ErrNoSoportado indica que la operación no está soportada en este sistema operativo.
var ErrNoSoportado = errors.New("operación no soportada en esta plataforma")

// prepararCmd es un no-op en sistemas no Linux para compatibilidad cruzada (darwin, windows).
func prepararCmd(cmd *exec.Cmd) {
	// Sin SysProcAttr dependiente de plataforma.
}

// aplicarPrioridad es un no-op en no Linux e ignora nice/ionice sin devolver error.
func aplicarPrioridad(pid int, p Prioridad) error {
	return nil
}

// matarGrupo termina el proceso en sistemas no Linux.
func matarGrupo(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}

// pausarGrupo devuelve error de no soportado en sistemas no Linux.
func pausarGrupo(pid int) error {
	return ErrNoSoportado
}

// reanudarGrupo devuelve error de no soportado en sistemas no Linux.
func reanudarGrupo(pid int) error {
	return ErrNoSoportado
}

// ObtenerIOPrio devuelve 0 sin error en sistemas no Linux.
func ObtenerIOPrio(pid int) (int, error) {
	return 0, nil
}
