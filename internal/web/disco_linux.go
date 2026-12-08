//go:build linux

package web

import "syscall"

// espacioLibre devuelve los bytes libres del disco que contiene dir.
func espacioLibre(dir string) (int64, bool) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return 0, false
	}
	return int64(s.Bavail) * int64(s.Bsize), true
}
