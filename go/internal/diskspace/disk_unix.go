//go:build !windows

// Package diskspace reports the free space of a volume.
package diskspace

import "golang.org/x/sys/unix"

// Free reports the bytes available to this user on the volume that
// holds path (the full offline atlas and application updates check it first).
func Free(path string) (int64, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(path, &s); err != nil {
		return 0, err
	}
	return int64(s.Bavail) * int64(s.Bsize), nil
}
