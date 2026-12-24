//go:build windows

package abe

import (
	"bytes"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/moond4rk/hackbrowserdata/internal/abe/native/bootstrap"
)

// TestPackElevator pins the HBD_ABE_IDS blob to the offsets abe_extractor.c reads through bootstrap_layout.h, not to
// field order, so a layout change shows as a failure here rather than as a bad decrypt only on Windows.
func TestPackElevator(t *testing.T) {
	elevator := Elevator{
		CLSID: "{708860E0-F641-4611-8895-7D867DD3675B}",
		IIDs: []string{
			"{1BF5208B-295F-4992-B5F4-3A9BB6494838}",
			"{463ABECF-410D-407F-8AF5-0DF35A005CC8}",
		},
		Slot: 5,
	}

	blob, err := packElevator(elevator)
	if err != nil {
		t.Fatalf("packElevator: %v", err)
	}

	wantLen := bootstrap.ElevatorClsidOffset + bootstrap.GUIDSize + len(elevator.IIDs)*bootstrap.GUIDSize
	if len(blob) != wantLen {
		t.Fatalf("blob length = %d, want %d", len(blob), wantLen)
	}
	if got := blob[bootstrap.ElevatorSlotOffset]; got != elevator.Slot {
		t.Errorf("slot at 0x%x = %d, want %d", bootstrap.ElevatorSlotOffset, got, elevator.Slot)
	}
	if got := int(blob[bootstrap.ElevatorCountOffset]); got != len(elevator.IIDs) {
		t.Errorf("count at 0x%x = %d, want %d", bootstrap.ElevatorCountOffset, got, len(elevator.IIDs))
	}

	wantCLSID := guidBytes(mustGUID(t, elevator.CLSID))
	if got := blob[bootstrap.ElevatorClsidOffset : bootstrap.ElevatorClsidOffset+bootstrap.GUIDSize]; !bytes.Equal(got, wantCLSID) {
		t.Errorf("CLSID at 0x%x = % x, want % x", bootstrap.ElevatorClsidOffset, got, wantCLSID)
	}
	for i, iid := range elevator.IIDs {
		off := bootstrap.ElevatorIIDsOffset + i*bootstrap.GUIDSize
		want := guidBytes(mustGUID(t, iid))
		if got := blob[off : off+bootstrap.GUIDSize]; !bytes.Equal(got, want) {
			t.Errorf("IID %d at 0x%x = % x, want % x", i, off, got, want)
		}
	}
}

func mustGUID(t *testing.T, s string) windows.GUID {
	t.Helper()
	g, err := windows.GUIDFromString(s)
	if err != nil {
		t.Fatalf("GUIDFromString(%q): %v", s, err)
	}
	return g
}
