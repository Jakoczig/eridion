//go:build !windows

package atlas

import "golang.org/x/sys/unix"

// freeDiskBytes reports the bytes available to this user on the volume that
// holds path (19 December: the full offline atlas checks it first).
func freeDiskBytes(path string) (int64, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(path, &s); err != nil {
		return 0, err
	}
	return int64(s.Bavail) * int64(s.Bsize), nil
}
