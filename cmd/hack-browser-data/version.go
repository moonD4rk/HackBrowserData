package main

import (
	"fmt"
	"runtime"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// Releases set these with -ldflags -X; a source build keeps them, and version reads the module's build info instead.
var (
	version   = "dev"
	commit    = "none"
	buildDate = "unknown"
)

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Run: func(command *cobra.Command, _ []string) {
			build := readBuildInfo()
			stdout := command.OutOrStdout()
			fmt.Fprintf(stdout, "hack-browser-data %s\n  commit: %s\n  built:  %s\n  go:     %s %s/%s\n",
				build.version, build.commit, build.date, runtime.Version(), runtime.GOOS, runtime.GOARCH)
			if status := payloadStatus(); status != "" {
				fmt.Fprintf(stdout, "  abe:    %s\n", status)
			}
		},
	}
}

type buildInfo struct {
	version, commit, date string
}

func readBuildInfo() buildInfo {
	build := buildInfo{version: version, commit: commit, date: buildDate}
	if version != "dev" {
		return build
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return build
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		build.version = info.Main.Version
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			if len(setting.Value) > 8 {
				build.commit = setting.Value[:8]
			} else if setting.Value != "" {
				build.commit = setting.Value
			}
		case "vcs.time":
			if setting.Value != "" {
				build.date = setting.Value
			}
		}
	}
	return build
}
