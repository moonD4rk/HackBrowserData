//go:build windows

package abe

import (
	"bytes"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/moond4rk/hackbrowserdata/internal/abe/native/bootstrap"
)

// TestPackElevator checks that each field lands at the offset bootstrap_layout.h names, so Go's packing and
// abe_extractor.c's reading agree on the wire format.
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

	wantLen := bootstrap.ElevatorIIDsOffset + len(elevator.IIDs)*bootstrap.GUIDSize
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
	if got := blob[bootstrap.ElevatorCLSIDOffset : bootstrap.ElevatorCLSIDOffset+bootstrap.GUIDSize]; !bytes.Equal(got, wantCLSID) {
		t.Errorf("CLSID at 0x%x = % x, want % x", bootstrap.ElevatorCLSIDOffset, got, wantCLSID)
	}
	for i, iid := range elevator.IIDs {
		off := bootstrap.ElevatorIIDsOffset + i*bootstrap.GUIDSize
		want := guidBytes(mustGUID(t, iid))
		if got := blob[off : off+bootstrap.GUIDSize]; !bytes.Equal(got, want) {
			t.Errorf("IID %d at 0x%x = % x, want % x", i, off, got, want)
		}
	}
}

func mustGUID(t *testing.T, raw string) windows.GUID {
	t.Helper()
	guid, err := windows.GUIDFromString(raw)
	if err != nil {
		t.Fatalf("GUIDFromString(%q): %v", raw, err)
	}
	return guid
}
