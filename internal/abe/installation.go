// Package abe retrieves a Chromium v20 app-bound key by asking the browser's own elevation service to unwrap it.
package abe

import "github.com/moond4rk/hackbrowserdata/internal/abe/native/bootstrap"

// MaxIIDs is the longest elevator IID list the payload accepts.
const MaxIIDs = bootstrap.MaxIIDs

// Installation is a browser's program and its elevation service — the ABE setup the payload needs on Windows.
type Installation struct {
	ExecutableName  string   // the program the payload is injected into, e.g. "chrome.exe"
	ExecutablePaths []string // the vendor's install locations, tried before the registry's App Paths
	Elevator        Elevator
}

// Elevator identifies a fork's elevation service for the payload, which cannot tell channels apart by exe name.
type Elevator struct {
	CLSID string   // braced, e.g. "{708860E0-F641-4611-8895-7D867DD3675B}"
	IIDs  []string // braced, newest first: the payload keeps the first one the service still answers
	Slot  uint8    // DecryptData's vtable index: Chrome/Brave/CocCoc 5, Edge 8, Avast 13
}
