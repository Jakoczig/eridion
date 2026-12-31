package netcost

import (
	"runtime"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
)

var (
	clsidNetworkListManager = ole.NewGUID("{DCB00C01-570F-4A9B-8D69-199FDBA5723B}")
	iidNetworkCostManager   = ole.NewGUID("{DCB00008-570F-4A9B-8D69-199FDBA5723B}")
)

// networkCostManagerVtbl is INetworkCostManager up to the one method used.
type networkCostManagerVtbl struct {
	ole.IUnknownVtbl
	GetCost uintptr
}

// Current asks the Windows Network List Manager for the machine-wide
// connection cost (Settings › Network › Metered connection).
func Current() State {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE (already initialized) still needs the matching CoUninitialize;
	// a thread in another apartment mode is used as it is.
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err == nil {
		defer ole.CoUninitialize()
	} else if code, ok := err.(*ole.OleError); ok && code.Code() == 1 {
		defer ole.CoUninitialize()
	}
	manager, err := ole.CreateInstance(clsidNetworkListManager, iidNetworkCostManager)
	if err != nil || manager == nil {
		return Unknown
	}
	defer manager.Release()
	var cost uint32
	vtbl := (*networkCostManagerVtbl)(unsafe.Pointer(manager.RawVTable))
	hr, _, _ := syscall.SyscallN(vtbl.GetCost, uintptr(unsafe.Pointer(manager)), uintptr(unsafe.Pointer(&cost)), 0)
	if hr != 0 {
		return Unknown
	}
	return fromWindowsCost(cost)
}
