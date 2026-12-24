//go:build windows

package winapi

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	maxHandleBufferSize = 256 * 1024 * 1024
	initialHandleBuffer = 4 * 1024 * 1024

	// fileNameNormalized is GetFinalPathNameByHandle's default flag value, which x/sys/windows does not define.
	fileNameNormalized = 0
)

var procGetFileSizeEx = kernel32.NewProc("GetFileSizeEx")

// systemHandleEntry mirrors SYSTEM_HANDLE_TABLE_ENTRY_INFO_EX, 40 bytes on 64-bit Windows.
type systemHandleEntry struct {
	Object                uintptr
	UniqueProcessID       uintptr
	HandleValue           uintptr
	GrantedAccess         uint32
	CreatorBackTraceIndex uint16
	ObjectTypeIndex       uint16
	HandleAttributes      uint32
	Reserved              uint32
}

func querySystemHandles() ([]systemHandleEntry, error) {
	bufSize := uint32(initialHandleBuffer)

	for {
		buf := make([]byte, bufSize)
		var returnLength uint32

		err := windows.NtQuerySystemInformation(
			windows.SystemExtendedHandleInformation,
			unsafe.Pointer(&buf[0]),
			bufSize,
			&returnLength,
		)
		if errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) {
			bufSize *= 2
			if bufSize > maxHandleBufferSize {
				return nil, fmt.Errorf("handle info buffer exceeded %d bytes", maxHandleBufferSize)
			}
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("NtQuerySystemInformation: %w", err)
		}

		// Header on 64-bit: NumberOfHandles (ULONG_PTR) + Reserved (ULONG_PTR) = 16 bytes.
		numberOfHandles := *(*uintptr)(unsafe.Pointer(&buf[0]))
		if numberOfHandles == 0 {
			return nil, nil
		}

		count := int(numberOfHandles)
		const headerSize = unsafe.Sizeof(uintptr(0)) * 2
		entrySize := unsafe.Sizeof(systemHandleEntry{})

		required := headerSize + uintptr(count)*entrySize
		if required > uintptr(len(buf)) {
			return nil, fmt.Errorf("buffer too small: need %d, have %d", required, len(buf))
		}

		entries := make([]systemHandleEntry, count)
		for i := 0; i < count; i++ {
			src := unsafe.Pointer(uintptr(unsafe.Pointer(&buf[0])) + headerSize + uintptr(i)*entrySize)
			entries[i] = *(*systemHandleEntry)(src)
		}
		return entries, nil
	}
}

func getFileSizeEx(h windows.Handle) (int64, error) {
	var sz int64
	r, _, err := procGetFileSizeEx.Call(uintptr(h), uintptr(unsafe.Pointer(&sz)))
	if r == 0 {
		return 0, fmt.Errorf("GetFileSizeEx: %w", err)
	}
	return sz, nil
}

// expandEnvString expands Windows %VAR% placeholders, which os.ExpandEnv leaves untouched.
func expandEnvString(s string) (string, error) {
	src, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return "", fmt.Errorf("ExpandEnvironmentStringsW: %w", err)
	}
	// 4 KB of UTF-16 easily covers MAX_PATH-bounded install locations.
	buf := make([]uint16, 4096)
	n, err := windows.ExpandEnvironmentStrings(src, &buf[0], uint32(len(buf)))
	if n == 0 {
		return "", fmt.Errorf("ExpandEnvironmentStringsW: %w", err)
	}
	if int(n) > len(buf) {
		buf = make([]uint16, n)
		n, err = windows.ExpandEnvironmentStrings(src, &buf[0], uint32(len(buf)))
		if n == 0 {
			return "", fmt.Errorf("ExpandEnvironmentStringsW: %w", err)
		}
	}
	return windows.UTF16ToString(buf[:n]), nil
}

func getFinalPathName(h windows.Handle) (string, error) {
	size := uint32(512)
	for {
		buf := make([]uint16, size)
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], size, fileNameNormalized)
		if err != nil {
			return "", fmt.Errorf("GetFinalPathNameByHandle: %w", err)
		}
		if n > size {
			size = n
			continue
		}
		path := windows.UTF16ToString(buf[:n])
		return strings.TrimPrefix(path, `\\?\`), nil
	}
}

// mapFile copies size bytes of h out of a read-only view, so the result stays valid after the view is unmapped.
func mapFile(h windows.Handle, size int) ([]byte, error) {
	mapping, err := windows.CreateFileMapping(h, nil, windows.PAGE_READONLY, 0, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("CreateFileMapping: %w", err)
	}
	defer windows.CloseHandle(mapping)

	viewPtr, err := windows.MapViewOfFile(mapping, windows.FILE_MAP_READ, 0, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("MapViewOfFile: %w", err)
	}
	defer windows.UnmapViewOfFile(viewPtr)

	// viewPtr comes from MapViewOfFile, so vet's unsafe.Pointer warning is a false positive here.
	data := make([]byte, size)
	copy(data, unsafe.Slice((*byte)(unsafe.Pointer(viewPtr)), size)) //nolint:govet
	return data, nil
}
