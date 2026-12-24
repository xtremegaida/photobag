//go:build unix

package sysutil

import "golang.org/x/sys/unix"

// SameVolume reports whether two existing folders share their free space.
func SameVolume(a, b string) bool {
	var sa, sb unix.Stat_t
	if unix.Stat(a, &sa) != nil || unix.Stat(b, &sb) != nil {
		return false
	}
	return sa.Dev == sb.Dev
}
