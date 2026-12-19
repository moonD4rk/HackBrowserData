//go:build windows

package winapi

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procVirtualAllocEx        = Kernel32.NewProc("VirtualAllocEx")
	procVirtualProtectEx      = Kernel32.NewProc("VirtualProtectEx")
	procFlushInstructionCache = Kernel32.NewProc("FlushInstructionCache")
	procCreateRemoteThread    = Kernel32.NewProc("CreateRemoteThread")

	// K32EnumProcesses is kernel32's copy of psapi!EnumProcesses (Windows 7+), so no psapi.dll handle is needed.
	procK32EnumProcesses          = Kernel32.NewProc("K32EnumProcesses")
	procQueryFullProcessImageName = Kernel32.NewProc("QueryFullProcessImageNameW")
)

// These procs are never called here: the injector passes their addresses to the loader in the target process.
var (
	procLoadLibraryA   = Kernel32.NewProc("LoadLibraryA")
	procGetProcAddress = Kernel32.NewProc("GetProcAddress")
	procVirtualAlloc   = Kernel32.NewProc("VirtualAlloc")
	procVirtualProtect = Kernel32.NewProc("VirtualProtect")
	procNtFlushIC      = Ntdll.NewProc("NtFlushInstructionCache")
)

func VirtualAllocEx(proc windows.Handle, size uintptr, flAllocType, flProtect uint32) (uintptr, error) {
	return CallBoolErr(procVirtualAllocEx,
		uintptr(proc), 0, size,
		uintptr(flAllocType), uintptr(flProtect),
	)
}

func VirtualProtectEx(proc windows.Handle, addr, size uintptr, flNewProtect uint32) (uint32, error) {
	var oldProtect uint32
	_, err := CallBoolErr(procVirtualProtectEx,
		uintptr(proc), addr, size,
		uintptr(flNewProtect), uintptr(unsafe.Pointer(&oldProtect)),
	)
	return oldProtect, err
}

// FlushInstructionCache is required after writing code: amd64 happens to be coherent, but the API contract is not.
func FlushInstructionCache(proc windows.Handle, addr, size uintptr) error {
	_, err := CallBoolErr(procFlushInstructionCache, uintptr(proc), addr, size)
	return err
}

// CreateRemoteThread returns a thread handle the caller must close.
func CreateRemoteThread(proc windows.Handle, startAddr, param uintptr) (windows.Handle, error) {
	h, err := CallBoolErr(procCreateRemoteThread,
		uintptr(proc), 0, 0,
		startAddr, param, 0, 0,
	)
	if err != nil {
		return 0, err
	}
	return windows.Handle(h), nil
}

// Addr* addresses are valid in the target too: KnownDlls load at the same base in every process of a boot session.

func AddrLoadLibraryA() uintptr            { return procLoadLibraryA.Addr() }
func AddrGetProcAddress() uintptr          { return procGetProcAddress.Addr() }
func AddrVirtualAlloc() uintptr            { return procVirtualAlloc.Addr() }
func AddrVirtualProtect() uintptr          { return procVirtualProtect.Addr() }
func AddrNtFlushInstructionCache() uintptr { return procNtFlushIC.Addr() }

func EnumProcesses() ([]uint32, error) {
	size := uint32(1024)
	for {
		pids := make([]uint32, size)
		var bytesReturned uint32
		r, _, err := procK32EnumProcesses.Call(
			uintptr(unsafe.Pointer(&pids[0])),
			uintptr(size*4),
			uintptr(unsafe.Pointer(&bytesReturned)),
		)
		if r == 0 {
			return nil, fmt.Errorf("K32EnumProcesses: %w", err)
		}
		n := int(bytesReturned / 4)
		// A completely filled buffer means we may have truncated — grow and retry.
		if n < int(size) {
			return pids[:n], nil
		}
		size *= 2
		if size > 1<<20 {
			return nil, fmt.Errorf("EnumProcesses: PID buffer exceeded 1M entries")
		}
	}
}

// QueryFullProcessImageName needs only PROCESS_QUERY_LIMITED_INFORMATION, which non-admin callers can get.
func QueryFullProcessImageName(h windows.Handle) (string, error) {
	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	r, _, err := procQueryFullProcessImageName.Call(
		uintptr(h),
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r == 0 {
		return "", fmt.Errorf("QueryFullProcessImageNameW: %w", err)
	}
	return windows.UTF16ToString(buf[:size]), nil
}
