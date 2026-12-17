//go:build windows

package main

import (
	"os"

	"github.com/inconshreveable/mousetrap"
	"github.com/spf13/cobra"
	"golang.org/x/sys/windows"

	"github.com/moond4rk/hackbrowserdata/internal/abe/payload"
	"github.com/moond4rk/hackbrowserdata/internal/winapi"
)

// configureDoubleClickMode lets a double-click from Explorer run the tool with its console hidden (issue #344).
func configureDoubleClickMode() {
	if !mousetrap.StartedByExplorer() {
		return
	}

	cobra.MousetrapHelpText = ""
	winapi.HideConsoleWindow()
}

// payloadStatus is in `version` because it decides whether this build can read v20 data at all.
func payloadStatus() string {
	if payload.Embedded {
		return "payload embedded"
	}
	return "no payload (v20 data cannot be read)"
}

// exitBy ends the process with the status Windows gives a console process that Ctrl-C or closing the console ends.
func exitBy(os.Signal) {
	status := uint32(windows.STATUS_CONTROL_C_EXIT)
	os.Exit(int(int32(status)))
}
