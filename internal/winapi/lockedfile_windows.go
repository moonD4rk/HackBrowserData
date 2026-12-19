//go:build windows

package winapi

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// ReadLockedFile reads a file another process holds exclusively (Chrome's Cookies) via its handle; no admin needed.
func ReadLockedFile(path string) ([]byte, error) {
	handle, err := findFileHandle(path)
	if err != nil {
		return nil, fmt.Errorf("find file handle for %s: %w", path, err)
	}
	defer windows.CloseHandle(handle)

	data, err := readFileContent(handle)
	if err != nil {
		return nil, fmt.Errorf("read via file mapping: %w", err)
	}
	return data, nil
}

func findFileHandle(targetPath string) (windows.Handle, error) {
	targetSuffix := extractStableSuffix(targetPath)
	currentProcess := windows.CurrentProcess()

	handles, err := QuerySystemHandles()
	if err != nil {
		return 0, err
	}

	for _, h := range handles {
		pid := uint32(h.UniqueProcessID)
		if pid == 0 {
			continue
		}

		process, err := windows.OpenProcess(windows.PROCESS_DUP_HANDLE, false, pid)
		if err != nil {
			continue
		}

		var dupHandle windows.Handle
		err = windows.DuplicateHandle(
			process,
			windows.Handle(h.HandleValue),
			currentProcess,
			&dupHandle,
			0, false,
			windows.DUPLICATE_SAME_ACCESS,
		)
		_ = windows.CloseHandle(process)
		if err != nil {
			continue
		}

		if ft, _ := windows.GetFileType(dupHandle); ft != windows.FILE_TYPE_DISK {
			_ = windows.CloseHandle(dupHandle)
			continue
		}

		name, err := GetFinalPathName(dupHandle)
		if err != nil {
			_ = windows.CloseHandle(dupHandle)
			continue
		}

		if strings.HasSuffix(strings.ToLower(name), targetSuffix) {
			return dupHandle, nil
		}
		_ = windows.CloseHandle(dupHandle)
	}

	return 0, fmt.Errorf("no process has file open: %s", targetPath)
}

func readFileContent(handle windows.Handle) ([]byte, error) {
	fileSize, err := GetFileSizeEx(handle)
	if err != nil {
		return nil, err
	}
	if fileSize == 0 {
		return nil, fmt.Errorf("file is empty")
	}

	size := int(fileSize)

	if data, err := MapFile(handle, size); err == nil {
		return data, nil
	}

	// The duplicated handle shares the owner's file pointer, which may be anywhere.
	if _, err := windows.Seek(handle, 0, 0); err != nil {
		return nil, fmt.Errorf("seek to start: %w", err)
	}
	data := make([]byte, size)
	var bytesRead uint32
	if err := windows.ReadFile(handle, data, &bytesRead, nil); err != nil {
		return nil, fmt.Errorf("ReadFile: %w", err)
	}
	return data[:bytesRead], nil
}

// extractStableSuffix drops everything up to AppData\Local or Roaming, since a short name (RUNNER~1) sits before it.
func extractStableSuffix(path string) string {
	lower := strings.ToLower(path)
	for _, marker := range []string{`appdata\local\`, `appdata\roaming\`} {
		if idx := strings.Index(lower, marker); idx != -1 {
			return lower[idx+len(marker):]
		}
	}
	// Test temp dirs have no AppData, so match on the last three components.
	parts := strings.Split(lower, string(os.PathSeparator))
	if len(parts) >= 3 {
		return strings.Join(parts[len(parts)-3:], string(os.PathSeparator))
	}
	return lower
}
