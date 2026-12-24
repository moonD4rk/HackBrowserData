//go:build windows

package injector

import (
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/abe/native/bootstrap"
)

var abeErrNames = map[byte]string{
	bootstrap.ErrIdsMissing:  bootstrap.EnvElevator + " env var missing or oversized",
	bootstrap.ErrIdsParse:    bootstrap.EnvElevator + " malformed (base64 or length)",
	bootstrap.ErrEnvMissing:  bootstrap.EnvEncryptedKey + " env var missing or oversized",
	bootstrap.ErrBase64:      "base64 decode failed",
	bootstrap.ErrBstrAlloc:   "SysAllocStringByteLen failed",
	bootstrap.ErrComCreate:   "CoCreateInstance failed (no usable IElevator)",
	bootstrap.ErrDecryptData: "IElevator.DecryptData failed",
	bootstrap.ErrKeyLen:      "key length mismatch (want 32)",
}

// hresultNames lists only the HRESULTs seen on failure paths; formatABEError prints any other in hex.
var hresultNames = map[uint32]string{
	0x80004002: "E_NOINTERFACE",
	0x80010108: "RPC_E_DISCONNECTED",
	0x80040154: "REGDB_E_CLASSNOTREG",
	0x80070005: "E_ACCESSDENIED",
	0x800706BA: "RPC_S_SERVER_UNAVAILABLE",
}

// formatABEError keeps a fixed err=, hr=, comErr=, marker= format, so reports can be grepped.
func formatABEError(r scratchResult) string {
	errName := fmt.Sprintf("0x%02x", r.ErrCode)
	if n, ok := abeErrNames[r.ErrCode]; ok {
		errName = n
	}
	hrName := fmt.Sprintf("0x%08x", r.HResult)
	if n, ok := hresultNames[r.HResult]; ok {
		hrName = fmt.Sprintf("%s (0x%08x)", n, r.HResult)
	}
	return fmt.Sprintf("err=%s, hr=%s, comErr=0x%x, marker=0x%02x",
		errName, hrName, r.ComErr, r.Marker)
}
