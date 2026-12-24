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
	KeyOffset            = C.BOOTSTRAP_KEY_OFFSET
	KeyLen               = C.BOOTSTRAP_KEY_LEN
	ScratchSize          = C.BOOTSTRAP_SCRATCH_SIZE

	ParamsSize          = C.BOOTSTRAP_PARAMS_SIZE
	ParamScratchBase    = C.BOOTSTRAP_PARAM_SCRATCH_BASE
	ParamLoadLibraryA   = C.BOOTSTRAP_PARAM_LOAD_LIBRARY_A
	ParamGetProcAddress = C.BOOTSTRAP_PARAM_GET_PROC_ADDRESS
	ParamVirtualAlloc   = C.BOOTSTRAP_PARAM_VIRTUAL_ALLOC
	ParamVirtualProtect = C.BOOTSTRAP_PARAM_VIRTUAL_PROTECT
	ParamNtFlushIC      = C.BOOTSTRAP_PARAM_NT_FLUSH_IC

	ErrOk          = C.ABE_ERR_OK
	ErrIdsMissing  = C.ABE_ERR_IDS_MISSING
	ErrIdsParse    = C.ABE_ERR_IDS_PARSE
	ErrEnvMissing  = C.ABE_ERR_ENV_MISSING
	ErrBase64      = C.ABE_ERR_BASE64
	ErrBstrAlloc   = C.ABE_ERR_BSTR_ALLOC
	ErrComCreate   = C.ABE_ERR_COM_CREATE
	ErrDecryptData = C.ABE_ERR_DECRYPT_DATA
	ErrKeyLen      = C.ABE_ERR_KEY_LEN

	EnvEncryptedKey = C.ABE_ENV_ENC_B64
	EnvElevator     = C.ABE_ENV_IDS
	MaxIIDs         = C.ABE_MAX_IIDS

	ElevatorSlotOffset  = C.ABE_ELEVATOR_SLOT_OFFSET
	ElevatorCountOffset = C.ABE_ELEVATOR_COUNT_OFFSET
	ElevatorCLSIDOffset = C.ABE_ELEVATOR_CLSID_OFFSET
	ElevatorIIDsOffset  = C.ABE_ELEVATOR_IIDS_OFFSET
	GUIDSize            = C.ABE_GUID_SIZE
)
