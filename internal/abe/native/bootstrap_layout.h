#ifndef HBD_ABE_BOOTSTRAP_LAYOUT_H
#define HBD_ABE_BOOTSTRAP_LAYOUT_H

#include <stdint.h>
#include <stddef.h>

// This header avoids <windows.h> so cgo -godefs can read it on macOS and Linux to regenerate the Go constants.

// BootstrapScratch is the RW block in the target process through which the payload reports to the Go injector.

typedef struct __attribute__((packed)) BootstrapScratch {
    uint8_t  dos_header_prefix[0x28];  // 0x00..0x27

    uint8_t  marker;            // 0x28: Bootstrap progress marker
    uint8_t  key_status;        // 0x29: 0x01 = key ready
    uint8_t  extract_err_code;  // 0x2A: ABE_ERR_* category on failure
    uint8_t  _reserved_2b;      // 0x2B

    uint32_t hresult;           // 0x2C: COM HRESULT on failure (0 otherwise)
    uint32_t com_err;           // 0x30: IElevator.DecryptData out DWORD on failure
    uint32_t actual_key_len;    // 0x34: SysStringByteLen of DecryptData's BSTR on key length mismatch
    uint32_t win32_err;         // 0x38: GetLastError when link_iat fails

    uint8_t  _reserved_3c[0x40 - 0x3C];  // 0x3C..0x3F
    uint8_t  key[32];                    // 0x40..0x5F
} BootstrapScratch;

typedef struct __attribute__((packed)) BootstrapParams {
    uintptr_t scratch_base;
    uintptr_t payload_base;
    uintptr_t encrypted_key;
    uintptr_t encrypted_key_len;
    uintptr_t elevator;
    uintptr_t elevator_len;
    uintptr_t LoadLibraryA;
    uintptr_t GetProcAddress;
    uintptr_t GetLastError;
    uintptr_t VirtualAlloc;
    uintptr_t VirtualProtect;
    uintptr_t NtFlushInstructionCache;
} BootstrapParams;

// C and Go read every offset through these names (Go via cgo -godefs), so only the struct fixes the layout.
#define BOOTSTRAP_MARKER_OFFSET             offsetof(struct BootstrapScratch, marker)
#define BOOTSTRAP_KEY_STATUS_OFFSET         offsetof(struct BootstrapScratch, key_status)
#define BOOTSTRAP_KEY_STATUS_READY          0x01
#define BOOTSTRAP_EXTRACT_ERR_CODE_OFFSET   offsetof(struct BootstrapScratch, extract_err_code)
#define BOOTSTRAP_HRESULT_OFFSET            offsetof(struct BootstrapScratch, hresult)
#define BOOTSTRAP_COMERR_OFFSET             offsetof(struct BootstrapScratch, com_err)
#define BOOTSTRAP_ACTUAL_KEY_LEN_OFFSET     offsetof(struct BootstrapScratch, actual_key_len)
#define BOOTSTRAP_WIN32_ERR_OFFSET          offsetof(struct BootstrapScratch, win32_err)
#define BOOTSTRAP_KEY_OFFSET                offsetof(struct BootstrapScratch, key)
#define BOOTSTRAP_KEY_LEN                   32
#define BOOTSTRAP_SCRATCH_SIZE              sizeof(struct BootstrapScratch)

// The Go injector writes BootstrapParams by hand, so its offsets are generated too and checked by gen-layout-verify.
#define BOOTSTRAP_PARAMS_SIZE               sizeof(struct BootstrapParams)
#define BOOTSTRAP_PARAM_SCRATCH_BASE        offsetof(struct BootstrapParams, scratch_base)
#define BOOTSTRAP_PARAM_PAYLOAD_BASE        offsetof(struct BootstrapParams, payload_base)
#define BOOTSTRAP_PARAM_ENCRYPTED_KEY       offsetof(struct BootstrapParams, encrypted_key)
#define BOOTSTRAP_PARAM_ENCRYPTED_KEY_LEN   offsetof(struct BootstrapParams, encrypted_key_len)
#define BOOTSTRAP_PARAM_ELEVATOR            offsetof(struct BootstrapParams, elevator)
#define BOOTSTRAP_PARAM_ELEVATOR_LEN        offsetof(struct BootstrapParams, elevator_len)
#define BOOTSTRAP_PARAM_LOAD_LIBRARY_A      offsetof(struct BootstrapParams, LoadLibraryA)
#define BOOTSTRAP_PARAM_GET_PROC_ADDRESS    offsetof(struct BootstrapParams, GetProcAddress)
#define BOOTSTRAP_PARAM_GET_LAST_ERROR      offsetof(struct BootstrapParams, GetLastError)
#define BOOTSTRAP_PARAM_VIRTUAL_ALLOC       offsetof(struct BootstrapParams, VirtualAlloc)
#define BOOTSTRAP_PARAM_VIRTUAL_PROTECT     offsetof(struct BootstrapParams, VirtualProtect)
#define BOOTSTRAP_PARAM_NT_FLUSH_IC         offsetof(struct BootstrapParams, NtFlushInstructionCache)

// Progress markers written by Bootstrap itself (enum-like, not offsets).
#define BOOTSTRAP_MARK_IMPORTS_OK      0x05
#define BOOTSTRAP_MARK_COPIED          0x07
#define BOOTSTRAP_MARK_RELOCATED       0x08
#define BOOTSTRAP_MARK_IMPORTS_FIXED   0x09
#define BOOTSTRAP_MARK_PERMISSIONS     0x0A
#define BOOTSTRAP_MARK_CACHE_FLUSHED   0x0B
#define BOOTSTRAP_MARK_DONE            0xFF
#define BOOTSTRAP_MARK_ERR_IMPORTS     0xE3
#define BOOTSTRAP_MARK_ERR_ALLOC       0xE4
#define BOOTSTRAP_MARK_ERR_LINK        0xE5

// Failure categories abe_extractor.c writes, since many failures (bad params, bad identity) have no HRESULT.
#define ABE_ERR_OK                     0x00
#define ABE_ERR_ELEVATOR_PARSE         0x02  // elevator blob wrong length or count
#define ABE_ERR_BSTR_ALLOC             0x05  // SysAllocStringByteLen returned NULL
#define ABE_ERR_COM_CREATE             0x06  // CoCreateInstance failed for every IID
#define ABE_ERR_DECRYPT_DATA           0x07  // IElevator.DecryptData returned failure HRESULT
#define ABE_ERR_KEY_LEN                0x08  // DecryptData succeeded but wrong length
#define ABE_ERR_PROXY_BLANKET          0x09  // CoSetProxyBlanket returned failure HRESULT
#define ABE_ERR_PARAMS                 0x0A  // BootstrapParams omitted a required buffer or length

_Static_assert(sizeof(void *) == 8, "BootstrapScratch layout assumes 64-bit");
_Static_assert(offsetof(struct BootstrapScratch, marker)           == 0x28, "marker offset");
_Static_assert(offsetof(struct BootstrapScratch, key_status)       == 0x29, "key_status offset");
_Static_assert(offsetof(struct BootstrapScratch, extract_err_code) == 0x2A, "extract_err_code offset");
_Static_assert(offsetof(struct BootstrapScratch, hresult)          == 0x2C, "hresult offset");
_Static_assert(offsetof(struct BootstrapScratch, com_err)          == 0x30, "com_err offset");
_Static_assert(offsetof(struct BootstrapScratch, actual_key_len)   == 0x34, "actual_key_len offset");
_Static_assert(offsetof(struct BootstrapScratch, win32_err)        == 0x38, "win32_err offset");
_Static_assert(offsetof(struct BootstrapScratch, key)              == 0x40, "key offset");
_Static_assert(sizeof(((struct BootstrapScratch *)0)->key)         == 32, "key length");
_Static_assert(sizeof(struct BootstrapScratch)                     == 0x60, "scratch size");
_Static_assert(sizeof(struct BootstrapParams)                      == 96, "bootstrap params size");

// App-Bound Encryption contract: the elevator blob, shared by abe_extractor.c and Go (via layout.go).

#define ABE_MAX_IIDS    4                  // caps the IID list so the parsed blob fits a fixed array
#define ABE_GUID_SIZE   16

// AbeElevatorBlob is the packed elevator wire format: Go's packElevator writes it, ParseElevator reads it.
typedef struct __attribute__((packed)) AbeElevatorBlob {
    uint8_t slot;                              // 0x00: DecryptData vtable index
    uint8_t iid_count;                         // 0x01: how many IIDs follow the CLSID
    uint8_t clsid[ABE_GUID_SIZE];              // 0x02: elevator CLSID, in-memory GUID layout
    uint8_t iids[ABE_MAX_IIDS][ABE_GUID_SIZE]; // 0x12: iid_count GUIDs
} AbeElevatorBlob;

#define ABE_ELEVATOR_SLOT_OFFSET   offsetof(struct AbeElevatorBlob, slot)
#define ABE_ELEVATOR_COUNT_OFFSET  offsetof(struct AbeElevatorBlob, iid_count)
#define ABE_ELEVATOR_CLSID_OFFSET  offsetof(struct AbeElevatorBlob, clsid)
#define ABE_ELEVATOR_IIDS_OFFSET   offsetof(struct AbeElevatorBlob, iids)

_Static_assert(offsetof(struct AbeElevatorBlob, slot)       == 0x00, "elevator slot offset");
_Static_assert(offsetof(struct AbeElevatorBlob, iid_count)  == 0x01, "elevator count offset");
_Static_assert(offsetof(struct AbeElevatorBlob, clsid)      == 0x02, "elevator clsid offset");
_Static_assert(offsetof(struct AbeElevatorBlob, iids)       == 0x12, "elevator iids offset");
_Static_assert(sizeof(((struct AbeElevatorBlob *)0)->clsid) == 16,   "guid size");

#endif // HBD_ABE_BOOTSTRAP_LAYOUT_H
