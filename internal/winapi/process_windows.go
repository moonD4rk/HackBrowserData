//go:build windows

package winapi

import (
	"fmt"

	"golang.org/x/sys/windows"
)

var (
	procVirtualAllocEx        = kernel32.NewProc("VirtualAllocEx")
	procFlushInstructionCache = kernel32.NewProc("FlushInstructionCache")
	procCreateRemoteThread    = kernel32.NewProc("CreateRemoteThread")
)

// These procs are never called here: the injector passes their addresses to the loader in the target process.
var (
	procLoadLibraryA   = kernel32.NewProc("LoadLibraryA")
	procGetProcAddress = kernel32.NewProc("GetProcAddress")
	procGetLastError   = kernel32.NewProc("GetLastError")
	procVirtualAlloc   = kernel32.NewProc("VirtualAlloc")
	procVirtualProtect = kernel32.NewProc("VirtualProtect")
	procNtFlushIC      = ntdll.NewProc("NtFlushInstructionCache")
)

func VirtualAllocEx(proc windows.Handle, size uintptr, flAllocType, flProtect uint32) (uintptr, error) {
	return callBoolErr(procVirtualAllocEx,
		uintptr(proc), 0, size,
		uintptr(flAllocType), uintptr(flProtect),
	)
}

// FlushInstructionCache is required after writing code: amd64 happens to be coherent, but the API contract is not.
func FlushInstructionCache(proc windows.Handle, addr, size uintptr) error {
	_, err := callBoolErr(procFlushInstructionCache, uintptr(proc), addr, size)
	return err
}

// CreateRemoteThread returns a thread handle the caller must close.
func CreateRemoteThread(proc windows.Handle, startAddr, param uintptr) (windows.Handle, error) {
	h, err := callBoolErr(procCreateRemoteThread,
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
func AddrGetLastError() uintptr            { return procGetLastError.Addr() }
func AddrVirtualAlloc() uintptr            { return procVirtualAlloc.Addr() }
func AddrVirtualProtect() uintptr          { return procVirtualProtect.Addr() }
func AddrNtFlushInstructionCache() uintptr { return procNtFlushIC.Addr() }

func enumProcesses() ([]uint32, error) {
	size := uint32(1024)
	for {
		pids := make([]uint32, size)
		var bytesReturned uint32
		if err := windows.EnumProcesses(pids, &bytesReturned); err != nil {
			return nil, fmt.Errorf("EnumProcesses: %w", err)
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

// queryFullProcessImageName needs only PROCESS_QUERY_LIMITED_INFORMATION, which non-admin callers can get.
func queryFullProcessImageName(h windows.Handle) (string, error) {
	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return "", fmt.Errorf("QueryFullProcessImageName: %w", err)
	}
	return windows.UTF16ToString(buf[:size]), nil
}
