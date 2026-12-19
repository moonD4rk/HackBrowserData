//go:build windows && abe_embed

// Package payload embeds the ABE payload only under the abe_embed tag, so a plain go build needs no zig.
package payload

import (
	_ "embed"
	"fmt"
)

//go:generate make -C ../../.. payload

const Embedded = true

//go:embed abe_extractor_amd64.bin
var abePayloadAmd64 []byte

func Get(arch string) ([]byte, error) {
	switch arch {
	case "amd64":
		if len(abePayloadAmd64) == 0 {
			return nil, fmt.Errorf("amd64 payload is empty (build system bug)")
		}
		return abePayloadAmd64, nil
	default:
		return nil, fmt.Errorf("arch %q not supported in this build", arch)
	}
}
