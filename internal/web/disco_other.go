//go:build !linux

package web

// espacioLibre no está disponible fuera de Linux.
func espacioLibre(string) (int64, bool) { return 0, false }
