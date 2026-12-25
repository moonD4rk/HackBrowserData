//go:build windows && amd64

package injector

import (
	"encoding/binary"
	"testing"

	"github.com/moond4rk/hackbrowserdata/internal/abe/native/bootstrap"
	"github.com/moond4rk/hackbrowserdata/internal/winapi"
)

// TestEncodeBootstrapParams pins the encoding to the generated offsets, which the C side reads, not to field order.
func TestEncodeBootstrapParams(t *testing.T) {
	addresses := bootstrapAddresses{
		scratchBase:     0xDEADBEEF000,
		payloadBase:     0x111111000,
		encryptedKey:    0x222222000,
		encryptedKeyLen: 64,
		elevator:        0x333333000,
		elevatorLen:     82,
	}

	params, err := encodeBootstrapParams(addresses)
	if err != nil {
		t.Fatalf("encodeBootstrapParams: %v", err)
	}
	if len(params) != bootstrap.ParamsSize {
		t.Fatalf("params size = %d, want %d (C sizeof(BootstrapParams))", len(params), bootstrap.ParamsSize)
	}

	cases := []struct {
		name   string
		offset int
		want   uintptr
	}{
		{"scratch_base", bootstrap.ParamScratchBase, addresses.scratchBase},
		{"payload_base", bootstrap.ParamPayloadBase, addresses.payloadBase},
		{"encrypted_key", bootstrap.ParamEncryptedKey, addresses.encryptedKey},
		{"encrypted_key_len", bootstrap.ParamEncryptedKeyLen, addresses.encryptedKeyLen},
		{"elevator", bootstrap.ParamElevator, addresses.elevator},
		{"elevator_len", bootstrap.ParamElevatorLen, addresses.elevatorLen},
		{"LoadLibraryA", bootstrap.ParamLoadLibraryA, winapi.AddrLoadLibraryA()},
		{"GetProcAddress", bootstrap.ParamGetProcAddress, winapi.AddrGetProcAddress()},
		{"GetLastError", bootstrap.ParamGetLastError, winapi.AddrGetLastError()},
		{"VirtualAlloc", bootstrap.ParamVirtualAlloc, winapi.AddrVirtualAlloc()},
		{"VirtualProtect", bootstrap.ParamVirtualProtect, winapi.AddrVirtualProtect()},
		{"NtFlushInstructionCache", bootstrap.ParamNtFlushIC, winapi.AddrNtFlushInstructionCache()},
	}
	for _, tc := range cases {
		got := binary.LittleEndian.Uint64(params[tc.offset : tc.offset+8])
		if got != uint64(tc.want) {
			t.Errorf("%s at offset 0x%x = %#x, want %#x", tc.name, tc.offset, got, tc.want)
		}
		if tc.want == 0 {
			t.Errorf("%s resolved to a null address", tc.name)
		}
	}
}

func TestPutBootstrapParamBounds(t *testing.T) {
	const want = uintptr(0x0123456789ABCDEF)
	tests := []struct {
		name    string
		size    int
		offset  int
		wantErr bool
	}{
		{name: "last valid field", size: 16, offset: 8},
		{name: "negative offset", size: 8, offset: -1, wantErr: true},
		{name: "short block", size: 7, offset: 0, wantErr: true},
		{name: "one past end", size: 8, offset: 1, wantErr: true},
		{name: "maximum offset", size: 8, offset: int(^uint(0) >> 1), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := make([]byte, tt.size)
			err := putBootstrapParam(params, tt.offset, want)
			if tt.wantErr {
				if err == nil {
					t.Fatal("putBootstrapParam returned nil error")
				}
				return
			}
			if err != nil {
				t.Fatalf("putBootstrapParam: %v", err)
			}
			if got := binary.LittleEndian.Uint64(params[tt.offset:]); got != uint64(want) {
				t.Errorf("encoded value = %#x, want %#x", got, want)
			}
		})
	}
}

// TestBootstrapParamOffsetsAreDisjoint fails loudly where a stale offset would silently overwrite a neighbor.
func TestBootstrapParamOffsetsAreDisjoint(t *testing.T) {
	offsets := []int{
		bootstrap.ParamScratchBase,
		bootstrap.ParamPayloadBase,
		bootstrap.ParamEncryptedKey,
		bootstrap.ParamEncryptedKeyLen,
		bootstrap.ParamElevator,
		bootstrap.ParamElevatorLen,
		bootstrap.ParamLoadLibraryA,
		bootstrap.ParamGetProcAddress,
		bootstrap.ParamGetLastError,
		bootstrap.ParamVirtualAlloc,
		bootstrap.ParamVirtualProtect,
		bootstrap.ParamNtFlushIC,
	}
	seen := make(map[int]bool, len(offsets))
	for _, off := range offsets {
		if off%8 != 0 {
			t.Errorf("offset 0x%x is not 8-byte aligned", off)
		}
		if off < 0 || off > bootstrap.ParamsSize-bootstrapParamFieldSize {
			t.Errorf("offset 0x%x overruns params block of %d bytes", off, bootstrap.ParamsSize)
		}
		if seen[off] {
			t.Errorf("offset 0x%x used by more than one field", off)
		}
		seen[off] = true
	}
	if len(seen)*bootstrapParamFieldSize != bootstrap.ParamsSize {
		t.Errorf("%d fields cover %d bytes, but C sizeof(BootstrapParams) is %d",
			len(seen), len(seen)*bootstrapParamFieldSize, bootstrap.ParamsSize)
	}
}
