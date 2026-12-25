//go:build windows

package winapi

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ReadLockedFile reads a file another process holds exclusively (Chrome's Cookies) via its handle; no admin needed.
func ReadLockedFile(path string) ([]byte, error) {
	file, err := openLockedFile(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return mapFile(file)
}

func openLockedFile(path string) (*os.File, error) {
	locked, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	handles, err := querySystemHandles()
	if err != nil {
		return nil, err
	}
	const readWrite = windows.FILE_READ_DATA | windows.FILE_WRITE_DATA
	for _, handle := range handles {
		// The lock's owner opens for read and write; a read-only handle, like a folder a program watches, can hang.
		if handle.GrantedAccess&readWrite != readWrite {
			continue
		}
		file, err := duplicateFile(handle, path)
		if err != nil {
			continue
		}
		if info, err := file.Stat(); err == nil && os.SameFile(info, locked) {
			return file, nil
		}
		_ = file.Close()
	}
	return os.Open(path) // no handle matched; the exclusive lock may be gone now, so a plain open can succeed
}

func duplicateFile(handle systemHandleEntry, name string) (*os.File, error) {
	process, err := windows.OpenProcess(windows.PROCESS_DUP_HANDLE, false, uint32(handle.UniqueProcessID))
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(process)

	var duplicate windows.Handle
	err = windows.DuplicateHandle(process, windows.Handle(handle.HandleValue), windows.CurrentProcess(), &duplicate,
		0, false, windows.DUPLICATE_SAME_ACCESS)
	if err != nil {
		return nil, err
	}
	if fileType, _ := windows.GetFileType(duplicate); fileType != windows.FILE_TYPE_DISK {
		_ = windows.CloseHandle(duplicate)
		return nil, errors.New("not a file on disk")
	}
	return os.NewFile(uintptr(duplicate), name), nil
}

// mapFile reads via a mapping, not the handle, so it never moves the shared file position where SQLite truncates.
func mapFile(file *os.File) ([]byte, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() == 0 {
		return nil, nil // Windows maps no empty file
	}
	mapping, err := windows.CreateFileMapping(windows.Handle(file.Fd()), nil, windows.PAGE_READONLY, 0, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("CreateFileMapping: %w", err)
	}
	defer windows.CloseHandle(mapping)

	view, err := windows.MapViewOfFile(mapping, windows.FILE_MAP_READ, 0, 0, uintptr(info.Size()))
	if err != nil {
		return nil, fmt.Errorf("MapViewOfFile: %w", err)
	}
	defer windows.UnmapViewOfFile(view)

	// view comes from MapViewOfFile, so vet's unsafe.Pointer warning is a false positive here.
	return bytes.Clone(unsafe.Slice((*byte)(unsafe.Pointer(view)), info.Size())), nil //nolint:govet
}
