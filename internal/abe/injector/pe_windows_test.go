//go:build windows

package injector

import (
	"bytes"
	"debug/pe"
	"os"
	"testing"
)

// kernel32Path is on every Windows host with a stable export table, so it serves as a real PE fixture.
const kernel32Path = `C:\Windows\System32\kernel32.dll`

func readKernel32(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(kernel32Path)
	if err != nil {
		t.Fatalf("read %s: %v", kernel32Path, err)
	}
	if len(data) == 0 {
		t.Fatalf("%s is empty", kernel32Path)
	}
	return data
}

func parseKernel32(t *testing.T) *pe.File {
	t.Helper()
	file, err := pe.NewFile(bytes.NewReader(readKernel32(t)))
	if err != nil {
		t.Fatalf("parse %s: %v", kernel32Path, err)
	}
	return file
}

// TestFindExportFileOffset_KnownExports runs the export walker on a real PE, not only on fixtures we built.
func TestFindExportFileOffset_KnownExports(t *testing.T) {
	data := readKernel32(t)
	file, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("parse %s: %v", kernel32Path, err)
	}

	// All of these have been stable kernel32 exports since Windows XP.
	exports := []string{
		"LoadLibraryA",
		"GetProcAddress",
		"VirtualAlloc",
		"VirtualProtect",
		"CreateFileW",
	}

	for _, name := range exports {
		off, err := findExportFileOffset(file, name)
		if err != nil {
			t.Errorf("%s: unexpected error: %v", name, err)
			continue
		}
		if off == 0 {
			t.Errorf("%s: got zero file offset", name)
		}
		if int(off) >= len(data) {
			t.Errorf("%s: offset %d exceeds file size %d", name, off, len(data))
		}
	}
}

func TestFindExportFileOffset_MissingExport(t *testing.T) {
	_, err := findExportFileOffset(parseKernel32(t), "HbdNoSuchExport_abcdef1234")
	if err == nil {
		t.Error("expected error for nonexistent export name")
	}
}

// TestValidateAndLocateLoader_RejectsBadPayload covers the parse, arch and export gates before any injection.
func TestValidateAndLocateLoader_RejectsBadPayload(t *testing.T) {
	data := readKernel32(t)
	if len(data) < 128 {
		t.Fatalf("kernel32 is implausibly small: %d bytes", len(data))
	}

	tests := []struct {
		name    string
		payload []byte
	}{
		{"garbage", []byte("not a PE file at all")},
		{"empty", nil},
		{"truncated past the DOS header", data[:128]},
		{"amd64 PE without a Bootstrap export", data},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := validateAndLocateLoader(tt.payload); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
