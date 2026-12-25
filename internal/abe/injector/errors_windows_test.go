//go:build windows

package injector

import (
	"strings"
	"testing"

	"github.com/moond4rk/hackbrowserdata/internal/abe/native/bootstrap"
)

func TestFormatABEError(t *testing.T) {
	cases := []struct {
		name   string
		result scratchResult
		wants  []string
	}{
		{
			name: "known err code with known HRESULT",
			result: scratchResult{
				Marker:  bootstrap.MarkDone,
				Status:  0x00,
				ErrCode: bootstrap.ErrDecryptData,
				HResult: 0x80070005,
				ComErr:  0,
			},
			wants: []string{
				"err=IElevator.DecryptData failed",
				"hr=E_ACCESSDENIED (0x80070005)",
				"comErr=0x0",
				"marker=DONE (0xff)",
			},
		},
		{
			name: "disabled elevation service HRESULT is named",
			result: scratchResult{
				Marker:  bootstrap.MarkDone,
				ErrCode: bootstrap.ErrComCreate,
				HResult: 0x80070422,
			},
			wants: []string{
				"err=CoCreateInstance failed (no usable IElevator)",
				"hr=ERROR_SERVICE_DISABLED (0x80070422)",
				"marker=DONE (0xff)",
			},
		},
		{
			name: "key length mismatch reports the actual length",
			result: scratchResult{
				Marker:       bootstrap.MarkDone,
				ErrCode:      bootstrap.ErrKeyLen,
				ActualKeyLen: 16,
			},
			wants: []string{
				"err=key length mismatch (got 16, want 32)",
				"marker=DONE (0xff)",
			},
		},
		{
			name: "link failure reports GetLastError",
			result: scratchResult{
				Marker:   bootstrap.MarkErrLink,
				Win32Err: 126,
			},
			wants: []string{
				"err=0x00",
				"marker=ERR_LINK (0xe5 win32=126)",
			},
		},
		{
			name: "known err code, unknown HRESULT falls back to hex",
			result: scratchResult{
				Marker:  0xff,
				Status:  0x00,
				ErrCode: bootstrap.ErrBstrAlloc,
				HResult: 0x12345678,
			},
			wants: []string{
				"err=SysAllocStringByteLen failed",
				"hr=0x12345678",
			},
		},
		{
			name: "unknown err code falls back to hex",
			result: scratchResult{
				Marker:  0xaa,
				ErrCode: 0xaa,
				HResult: 0,
			},
			wants: []string{
				"err=0xaa",
				"hr=0x00000000",
				"marker=0xaa",
			},
		},
		{
			name: "err code zero (ok) also renders",
			result: scratchResult{
				ErrCode: bootstrap.ErrOk,
			},
			wants: []string{
				"err=0x00",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := formatABEError(tc.result)
			for _, want := range tc.wants {
				if !strings.Contains(got, want) {
					t.Errorf("formatABEError missing %q\n  got: %s", want, got)
				}
			}
		})
	}
}
