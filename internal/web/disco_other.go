//go:build !linux

package web

// espacioLibre is not available outside Linux.
func espacioLibre(string) (int64, bool) { return 0, false }
