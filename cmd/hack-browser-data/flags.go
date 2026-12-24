package main

import (
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/export"
)

// addBrowserFlags defines -b and -p once, so every command that finds browsers on this machine reads them alike.
func addBrowserFlags(command *cobra.Command, browsers, profilePath *string) {
	command.Flags().StringVarP(browsers, "browser", "b", "all", "target browsers (comma-separated): all|"+browserNames())
	command.Flags().StringVarP(profilePath, "profile-path", "p", "",
		"profile dir from chrome://version or about:profiles, or the dir that holds all profiles; needs one browser in -b")
}

// addOutputFlags defines the output flags once, so dump and restore keep one wording and one set of defaults.
func addOutputFlags(command *cobra.Command, flags *app.OutputFlags) {
	command.Flags().StringVarP(&flags.Format, "format", "f", export.JSON.String(), "output format: "+formatNames())
	command.Flags().StringVarP(&flags.Dir, "dir", "d", "results", "output directory")
	command.Flags().BoolVar(&flags.Zip, "zip", false, "compress output to zip")
	command.Flags().IntVar(&flags.MaxStorageValue, "max-storage-value", app.DefaultMaxStorageValue, "max storage value chars, 0=unlimited")
}

// plainBool hides IsBoolFlag from pflag, whose help otherwise prints every boolean flag as --name[=true|false].
type plainBool struct{ pflag.Value }

func printBoolFlagsPlainly(command *cobra.Command) {
	command.InitDefaultHelpFlag()
	plain := func(flag *pflag.Flag) {
		if _, wrapped := flag.Value.(plainBool); !wrapped && flag.Value.Type() == "bool" {
			flag.Value = plainBool{flag.Value}
		}
	}
	command.Flags().VisitAll(plain)
	command.PersistentFlags().VisitAll(plain)
}
