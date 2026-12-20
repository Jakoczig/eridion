package atlas

import "golang.org/x/sys/windows"

// freeDiskBytes reports the bytes available to this user on the volume that
// holds path (19 December: the full offline atlas checks it first).
func freeDiskBytes(path string) (int64, error) {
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
