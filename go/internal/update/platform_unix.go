//go:build !windows

package update

import "os"

func diskFull(error) bool { return false } // ENOSPC is recognised by its number

func syncFolder(path string) {
	if f, err := os.Open(path); err == nil {
		_ = f.Sync()
		f.Close()
	}
}
