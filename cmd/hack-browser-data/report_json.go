package main

import (
	"encoding/json"
	"io"
	"path/filepath"

	"github.com/moond4rk/hackbrowserdata/internal/app"
)

// The JSON forms are what scripts read: a field may be added, but none is renamed or removed.

type summaryJSON struct {
	Results         []resultJSON  `json:"results"`
	BrowserFailures []failureJSON `json:"browser_failures"`
	KeyFailures     []failureJSON `json:"key_failures"`
	OutputDir       string        `json:"output_dir,omitempty"`
	Zip             string        `json:"zip,omitempty"`
	Files           []fileJSON    `json:"files"`
	KeychainError   string        `json:"keychain_error,omitempty"`
	Error           string        `json:"error,omitempty"`
}

type resultJSON struct {
	Browser      string `json:"browser"`
	Profile      string `json:"profile"`
	Category     string `json:"category"`
	Outcome      string `json:"outcome"`
	Records      int    `json:"records"`
	NotRecovered int    `json:"not_recovered"`
	Error        string `json:"error,omitempty"`
}

type failureJSON struct {
	Browser string `json:"browser"`
	Error   string `json:"error"`
}

type fileJSON struct {
	Name    string `json:"name"`
	Records int    `json:"records"`
}

// listJSON counts records with no key, so its not_recovered leaves out the values that stay encrypted.
type listJSON struct {
	Browsers        []browserJSON `json:"browsers"`
	BrowserFailures []failureJSON `json:"browser_failures"`
	Counts          []resultJSON  `json:"counts,omitempty"`
}

type browserJSON struct {
	Browser  string        `json:"browser"`
	Name     string        `json:"name"`
	Path     string        `json:"path"`
	Profiles []profileJSON `json:"profiles"`
}

type profileJSON struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func newSummaryJSON(summary app.Summary) summaryJSON {
	files := make([]fileJSON, len(summary.Exported.Files))
	for i, file := range summary.Exported.Files {
		files[i] = fileJSON{Name: file.Name, Records: file.Count}
	}
	return summaryJSON{
		Results:         newResultsJSON(summary.Results),
		BrowserFailures: newFailuresJSON(summary.DirFailures),
		KeyFailures:     newFailuresJSON(summary.KeyFailures),
		OutputDir:       summary.Exported.Dir,
		Zip:             summary.Exported.ZipName,
		Files:           files,
		KeychainError:   errorText(summary.KeychainErr),
		Error:           errorText(summary.Err),
	}
}

func newListJSON(discovery app.Discovery, results []app.Result) listJSON {
	browsers := make([]browserJSON, len(discovery.Dirs))
	for i, dir := range discovery.Dirs {
		profiles := make([]profileJSON, len(dir.Profiles))
		for j, profile := range dir.Profiles {
			profiles[j] = profileJSON{Name: profile.Name, Path: filepath.Join(dir.Path, filepath.FromSlash(profile.RelativePath))}
		}
		browsers[i] = browserJSON{Browser: string(dir.ID), Name: dir.Browser.DisplayName, Path: dir.Path, Profiles: profiles}
	}
	return listJSON{Browsers: browsers, BrowserFailures: newFailuresJSON(discovery.DirFailures), Counts: newResultsJSON(results)}
}

func newResultsJSON(results []app.Result) []resultJSON {
	rows := make([]resultJSON, len(results))
	for i, result := range results {
		rows[i] = resultJSON{
			Browser: string(result.DirID), Profile: result.Profile.Name, Category: result.Category.String(),
			Outcome: result.Outcome.String(), Records: result.Records, NotRecovered: result.NotRecovered, Error: errorText(result.Err),
		}
	}
	return rows
}

func newFailuresJSON(failures []app.DirFailure) []failureJSON {
	rows := make([]failureJSON, len(failures))
	for i, failure := range failures {
		rows[i] = failureJSON{Browser: string(failure.DirID), Error: errorText(failure.Err)}
	}
	return rows
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func writeJSON(out io.Writer, document any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(document)
}
