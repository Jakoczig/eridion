// Package diskspace reports the free space of a volume.
package diskspace

import "golang.org/x/sys/windows"

// Free reports the bytes available to this user on the volume that
// holds path (the full offline atlas and application updates check it first).
func Free(path string) (int64, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var available, total, free uint64
	if err = windows.GetDiskFreeSpaceEx(p, &available, &total, &free); err != nil {
		return 0, err
	}
	return int64(available), nil
}
