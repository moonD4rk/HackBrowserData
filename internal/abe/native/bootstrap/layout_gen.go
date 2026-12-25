//go:build ignore

// cgo -godefs turns this file into layout.go; run make gen-layout after changing bootstrap_layout.h.

package bootstrap

/*
#include "../bootstrap_layout.h"
*/
import "C"

const (
	MarkerOffset         = C.BOOTSTRAP_MARKER_OFFSET
	KeyStatusOffset      = C.BOOTSTRAP_KEY_STATUS_OFFSET
	KeyStatusReady       = C.BOOTSTRAP_KEY_STATUS_READY
	ExtractErrCodeOffset = C.BOOTSTRAP_EXTRACT_ERR_CODE_OFFSET
	HResultOffset        = C.BOOTSTRAP_HRESULT_OFFSET
	ComErrOffset         = C.BOOTSTRAP_COMERR_OFFSET
	ActualKeyLenOffset   = C.BOOTSTRAP_ACTUAL_KEY_LEN_OFFSET
	Win32ErrOffset       = C.BOOTSTRAP_WIN32_ERR_OFFSET
	KeyOffset            = C.BOOTSTRAP_KEY_OFFSET
	KeyLen               = C.BOOTSTRAP_KEY_LEN
	ScratchSize          = C.BOOTSTRAP_SCRATCH_SIZE

	ParamsSize           = C.BOOTSTRAP_PARAMS_SIZE
	ParamScratchBase     = C.BOOTSTRAP_PARAM_SCRATCH_BASE
	ParamPayloadBase     = C.BOOTSTRAP_PARAM_PAYLOAD_BASE
	ParamEncryptedKey    = C.BOOTSTRAP_PARAM_ENCRYPTED_KEY
	ParamEncryptedKeyLen = C.BOOTSTRAP_PARAM_ENCRYPTED_KEY_LEN
	ParamElevator        = C.BOOTSTRAP_PARAM_ELEVATOR
	ParamElevatorLen     = C.BOOTSTRAP_PARAM_ELEVATOR_LEN
	ParamLoadLibraryA    = C.BOOTSTRAP_PARAM_LOAD_LIBRARY_A
	ParamGetProcAddress  = C.BOOTSTRAP_PARAM_GET_PROC_ADDRESS
	ParamGetLastError    = C.BOOTSTRAP_PARAM_GET_LAST_ERROR
	ParamVirtualAlloc    = C.BOOTSTRAP_PARAM_VIRTUAL_ALLOC
	ParamVirtualProtect  = C.BOOTSTRAP_PARAM_VIRTUAL_PROTECT
	ParamNtFlushIC       = C.BOOTSTRAP_PARAM_NT_FLUSH_IC

	MarkImportsOk    = C.BOOTSTRAP_MARK_IMPORTS_OK
	MarkCopied       = C.BOOTSTRAP_MARK_COPIED
	MarkRelocated    = C.BOOTSTRAP_MARK_RELOCATED
	MarkImportsFixed = C.BOOTSTRAP_MARK_IMPORTS_FIXED
	MarkPermissions  = C.BOOTSTRAP_MARK_PERMISSIONS
	MarkCacheFlushed = C.BOOTSTRAP_MARK_CACHE_FLUSHED
	MarkDone         = C.BOOTSTRAP_MARK_DONE
	MarkErrImports   = C.BOOTSTRAP_MARK_ERR_IMPORTS
	MarkErrAlloc     = C.BOOTSTRAP_MARK_ERR_ALLOC
	MarkErrLink      = C.BOOTSTRAP_MARK_ERR_LINK

	ErrOk            = C.ABE_ERR_OK
	ErrElevatorParse = C.ABE_ERR_ELEVATOR_PARSE
	ErrBstrAlloc     = C.ABE_ERR_BSTR_ALLOC
	ErrComCreate     = C.ABE_ERR_COM_CREATE
	ErrDecryptData   = C.ABE_ERR_DECRYPT_DATA
	ErrKeyLen        = C.ABE_ERR_KEY_LEN
	ErrProxyBlanket  = C.ABE_ERR_PROXY_BLANKET
	ErrParams        = C.ABE_ERR_PARAMS

	MaxIIDs = C.ABE_MAX_IIDS

	ElevatorSlotOffset  = C.ABE_ELEVATOR_SLOT_OFFSET
	ElevatorCountOffset = C.ABE_ELEVATOR_COUNT_OFFSET
	ElevatorCLSIDOffset = C.ABE_ELEVATOR_CLSID_OFFSET
	ElevatorIIDsOffset  = C.ABE_ELEVATOR_IIDS_OFFSET
	GUIDSize            = C.ABE_GUID_SIZE
)
