package main

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
)

// parsedFlag parses its text as cobra reads it, so a value no run could accept is reported with the command's usage.
type parsedFlag[T any] struct {
	target *T
	parse  func(text string) (T, error)
	text   string // the default until the flag is given
}

// newParsedFlag also sets target to its default, so that the help and the run cannot disagree on it.
func newParsedFlag[T any](target *T, parse func(text string) (T, error), defaultText string) *parsedFlag[T] {
	flag := &parsedFlag[T]{target: target, parse: parse}
	if err := flag.Set(defaultText); err != nil {
		panic(fmt.Sprintf("flag default %q: %v", defaultText, err))
	}
	return flag
}

func (f *parsedFlag[T]) Set(text string) error {
	value, err := f.parse(text)
	if err != nil {
		return err
	}
	*f.target, f.text = value, text
	return nil
}

func (f *parsedFlag[T]) String() string { return f.text }

// Type is what the help calls the value.
func (f *parsedFlag[T]) Type() string {
	if _, isNumber := any(f.target).(*int); isNumber {
		return "int"
	}
	return "string"
}

// addBrowserFlags defines -b and -p once, so every command that finds browsers on this machine reads them alike.
func addBrowserFlags(command *cobra.Command, available []browser.Browser, search *app.SearchOptions) {
	parse := func(text string) ([]browser.Browser, error) { return parseBrowsers(text, available) }
	command.Flags().VarP(newParsedFlag(&search.Browsers, parse, all), "browser", "b",
		"target browsers (comma-separated): "+all+"|"+browserNames(available))
	command.Flags().StringVarP(&search.ProfilePath, "profile-path", "p", "",
		"profile dir from chrome://version or about:profiles, or the dir that holds all profiles; needs one browser in -b")
}

// checkProfilePath runs before RunE, so its error comes with the command's usage.
func checkProfilePath(search app.SearchOptions) error {
	if search.ProfilePath != "" && len(search.Browsers) != 1 {
		return errors.New("-p needs -b to name exactly one browser")
	}
	return nil
}

func addCategoryFlag(command *cobra.Command, categories *[]category.Category) {
	command.Flags().VarP(newParsedFlag(categories, parseCategories, all), "category", "c",
		"data categories (comma-separated): "+all+"|"+categoryNames())
}

// addOutputFlags defines the output flags once, so dump and restore keep one wording and one set of defaults.
func addOutputFlags(command *cobra.Command, output *app.OutputOptions) {
	command.Flags().VarP(newParsedFlag(&output.Format, parseFormat, "json"), "format", "f", "output format: "+formatNames())
	command.Flags().StringVarP(&output.Dir, "dir", "d", "results", "output directory")
	command.Flags().BoolVar(&output.Zip, "zip", false, "compress output to zip")
	command.Flags().Var(newParsedFlag(&output.MaxStorageValue, parseStorageLimit, strconv.Itoa(app.DefaultMaxStorageValue)),
		"max-storage-value", "max storage value chars, 0=unlimited")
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
