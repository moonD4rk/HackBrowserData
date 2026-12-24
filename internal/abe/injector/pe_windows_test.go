//go:build windows

package injector

import (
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

func TestDetectPEArch_Kernel32IsAMD64(t *testing.T) {
	machine, err := detectPEArch(readKernel32(t))
	if err != nil {
		t.Fatalf("detectPEArch: %v", err)
	}
	if machine != archAMD64 {
		t.Errorf("expected %q, got %q", archAMD64, machine)
	}
}

func TestDetectPEArch_Garbage(t *testing.T) {
	_, err := detectPEArch([]byte("definitely not a PE file"))
	if err == nil {
		t.Error("expected parse error for non-PE input")
	}
}

func TestDetectPEArch_EmptyInput(t *testing.T) {
	_, err := detectPEArch(nil)
	if err == nil {
		t.Error("expected parse error for empty input")
	}
}

// TestFindExportFileOffset_KnownExports runs the export walker on a real PE, not only on fixtures we built.
func TestFindExportFileOffset_KnownExports(t *testing.T) {
	data := readKernel32(t)

	// All of these have been stable kernel32 exports since Windows XP.
	exports := []string{
		"LoadLibraryA",
		"GetProcAddress",
		"VirtualAlloc",
		"VirtualProtect",
		"CreateFileW",
	}

	for _, name := range exports {
		off, err := findExportFileOffset(data, name)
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
	data := readKernel32(t)
	_, err := findExportFileOffset(data, "HbdNoSuchExport_abcdef1234")
	if err == nil {
		t.Error("expected error for nonexistent export name")
	}
}

func TestFindExportFileOffset_GarbageInput(t *testing.T) {
	_, err := findExportFileOffset([]byte("not a PE file at all"), "LoadLibraryA")
	if err == nil {
		t.Error("expected error when parsing non-PE input")
	}
}

func TestFindExportFileOffset_TruncatedPE(t *testing.T) {
	data := readKernel32(t)
	// Chop to just the DOS stub — export directory is unreachable.
	if len(data) < 128 {
		t.Fatalf("kernel32 is implausibly small: %d bytes", len(data))
	}
	_, err := findExportFileOffset(data[:128], "LoadLibraryA")
	if err == nil {
		t.Error("expected error when PE is truncated past the DOS header")
	}
}
