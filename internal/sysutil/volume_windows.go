package sysutil

import (
	"strings"

	"golang.org/x/sys/windows"
)

// SameVolume reports whether two existing folders share their free space.
func SameVolume(a, b string) bool {
	va, vb := volume(a), volume(b)
	return va != "" && strings.EqualFold(va, vb)
}

// volume returns where the volume holding dir is mounted (a drive, or a
// folder a volume is mounted on).
func volume(dir string) string {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return ""
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	if err := windows.GetVolumePathName(p, &buf[0], uint32(len(buf))); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf)
}
