//go:build windows

package injector

import (
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/abe/native/bootstrap"
)

var abeErrNames = map[byte]string{
	bootstrap.ErrElevatorParse: "elevator blob malformed",
	bootstrap.ErrBstrAlloc:     "SysAllocStringByteLen failed",
	bootstrap.ErrComCreate:     "CoCreateInstance failed (no usable IElevator)",
	bootstrap.ErrDecryptData:   "IElevator.DecryptData failed",
	bootstrap.ErrKeyLen:        "key length mismatch",
	bootstrap.ErrProxyBlanket:  "CoSetProxyBlanket failed",
	bootstrap.ErrParams:        "bootstrap params missing or invalid",
}

// markerNames names Bootstrap's progress and bootstrap-failure markers.
var markerNames = map[byte]string{
	bootstrap.MarkImportsOk:    "IMPORTS_OK",
	bootstrap.MarkCopied:       "COPIED",
	bootstrap.MarkRelocated:    "RELOCATED",
	bootstrap.MarkImportsFixed: "IMPORTS_FIXED",
	bootstrap.MarkPermissions:  "PERMISSIONS",
	bootstrap.MarkCacheFlushed: "CACHE_FLUSHED",
	bootstrap.MarkDone:         "DONE",
	bootstrap.MarkErrImports:   "ERR_IMPORTS",
	bootstrap.MarkErrAlloc:     "ERR_ALLOC",
	bootstrap.MarkErrLink:      "ERR_LINK",
}

// hresultNames lists only the HRESULTs seen on failure paths; formatABEError prints any other in hex.
var hresultNames = map[uint32]string{
	0x80004002: "E_NOINTERFACE",
	0x80004003: "E_POINTER",
	0x80004005: "E_FAIL",
	0x8000401E: "CO_E_SERVER_START_TIMEOUT",
	0x80010001: "RPC_E_CALL_REJECTED",
	0x80010105: "RPC_E_SERVERFAULT",
	0x80010108: "RPC_E_DISCONNECTED",
	0x80020009: "DISP_E_EXCEPTION",
	0x80040111: "CLASS_E_CLASSNOTAVAILABLE",
	0x80040154: "REGDB_E_CLASSNOTREG",
	0x80040155: "REGDB_E_IIDNOTREG",
	0x800401F0: "CO_E_NOTINITIALIZED",
	0x80070005: "E_ACCESSDENIED",
	0x8007000E: "E_OUTOFMEMORY",
	0x80070057: "E_INVALIDARG",
	0x80070421: "ERROR_SERVICE_REQUEST_TIMEOUT",
	0x80070422: "ERROR_SERVICE_DISABLED",
	0x80070424: "ERROR_SERVICE_DOES_NOT_EXIST",
	0x80070426: "ERROR_SERVICE_NOT_ACTIVE",
	0x8007042C: "ERROR_SERVICE_DEPENDENCY_FAIL",
	0x80070430: "ERROR_SERVICE_MARKED_FOR_DELETE",
	0x800706BA: "RPC_S_SERVER_UNAVAILABLE",
	0x80080005: "CO_E_SERVER_EXEC_FAILURE",
	0x80080008: "CO_E_SERVER_STOPPING",
}

// formatABEError keeps a fixed err=, hr=, comErr=, marker= format, so reports can be grepped.
func formatABEError(r scratchResult) string {
	errName := fmt.Sprintf("0x%02x", r.ErrCode)
	if n, ok := abeErrNames[r.ErrCode]; ok {
		errName = n
	}
	if r.ErrCode == bootstrap.ErrKeyLen {
		errName = fmt.Sprintf("%s (got %d, want %d)", errName, r.ActualKeyLen, bootstrap.KeyLen)
	}
	hrName := fmt.Sprintf("0x%08x", r.HResult)
	if n, ok := hresultNames[r.HResult]; ok {
		hrName = fmt.Sprintf("%s (0x%08x)", n, r.HResult)
	}
	markerName := fmt.Sprintf("0x%02x", r.Marker)
	if n, ok := markerNames[r.Marker]; ok {
		markerName = fmt.Sprintf("%s (0x%02x)", n, r.Marker)
		if r.Win32Err != 0 {
			markerName = fmt.Sprintf("%s (0x%02x win32=%d)", n, r.Marker, r.Win32Err)
		}
	}
	return fmt.Sprintf("err=%s, hr=%s, comErr=0x%x, marker=%s",
		errName, hrName, r.ComErr, markerName)
}
