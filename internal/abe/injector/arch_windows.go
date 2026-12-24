//go:build windows

package injector

import (
	"bytes"
	"debug/pe"
	"fmt"
)

type arch string

const (
	archAMD64   arch = "amd64"
	arch386     arch = "386"
	archUnknown arch = "unknown"
)

func detectPEArch(peBytes []byte) (arch, error) {
	f, err := pe.NewFile(bytes.NewReader(peBytes))
	if err != nil {
		return archUnknown, fmt.Errorf("parse PE: %w", err)
	}
	switch f.Machine {
	case pe.IMAGE_FILE_MACHINE_AMD64:
		return archAMD64, nil
	case pe.IMAGE_FILE_MACHINE_I386:
		return arch386, nil
	default:
		return archUnknown, nil
	}
}
