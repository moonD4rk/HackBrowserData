package main

import (
	"encoding/json"
	"io"
	"path/filepath"

	"github.com/moond4rk/hackbrowserdata/internal/app"
)

// The JSON forms are what scripts read: a field may be added, but none is renamed or removed.

type summaryJSON struct {
	Results         []resultJSON         `json:"results"`
	BrowserFailures []browserFailureJSON `json:"browser_failures"`
	OutputDir       string               `json:"output_dir,omitempty"`
	Zip             string               `json:"zip,omitempty"`
	Files           []fileJSON           `json:"files"`
	KeychainError   string               `json:"keychain_error,omitempty"`
	Error           string               `json:"error,omitempty"`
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

type browserFailureJSON struct {
	Browser string `json:"browser"`
	Error   string `json:"error"`
}

type fileJSON struct {
	Name    string `json:"name"`
	Records int    `json:"records"`
}

type listJSON struct {
	Browsers        []browserJSON        `json:"browsers"`
	BrowserFailures []browserFailureJSON `json:"browser_failures"`
	Counts          []countJSON          `json:"counts,omitempty"`
}

// countJSON has no not_recovered: list counts with no key, so it cannot tell which values would decrypt.
type countJSON struct {
	Browser  string `json:"browser"`
	Profile  string `json:"profile"`
	Category string `json:"category"`
	Outcome  string `json:"outcome"`
	Records  int    `json:"records"`
	Error    string `json:"error,omitempty"`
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
		BrowserFailures: newBrowserFailuresJSON(summary.DirFailures),
		OutputDir:       summary.Exported.Dir,
		Zip:             summary.Exported.ZipName,
		Files:           files,
		KeychainError:   errorText(summary.KeychainErr),
		Error:           errorText(summary.Err),
	}
}

func newListJSON(discovery app.Discovery, counts []app.RecordCount) listJSON {
	browsers := make([]browserJSON, len(discovery.Dirs))
	for i, dir := range discovery.Dirs {
		profiles := make([]profileJSON, len(dir.Profiles))
		for j, profile := range dir.Profiles {
			profiles[j] = profileJSON{Name: profile.Name, Path: filepath.Join(dir.Path, filepath.FromSlash(profile.RelativePath))}
		}
		// Clean gives the dir this OS's separators: on Windows discovery joins it with slashes, as keys.json records it.
		browsers[i] = browserJSON{
			Browser: string(dir.ID), Name: dir.Browser.DisplayName, Path: filepath.Clean(dir.Path), Profiles: profiles,
		}
	}
	list := listJSON{Browsers: browsers, BrowserFailures: newBrowserFailuresJSON(discovery.DirFailures)}
	for _, count := range counts {
		list.Counts = append(list.Counts, countJSON{
			Browser: string(count.DirID), Profile: count.Profile.Name, Category: count.Category.String(),
			Outcome: count.Outcome.String(), Records: count.Records, Error: errorText(count.Err),
		})
	}
	return list
}

func newResultsJSON(results []app.Result) []resultJSON {
	rows := make([]resultJSON, len(results))
	for i, result := range results {
		rows[i] = resultJSON{
			Browser: string(result.DirID), Profile: result.Profile.Name, Category: result.Category.String(),
			Outcome: result.Outcome.String(), Records: result.Records, NotRecovered: result.Failures, Error: errorText(result.Err),
		}
	}
	return rows
}

func newBrowserFailuresJSON(failures []app.DirFailure) []browserFailureJSON {
	rows := make([]browserFailureJSON, len(failures))
	for i, failure := range failures {
		rows[i] = browserFailureJSON{Browser: string(failure.DirID), Error: errorText(failure.Err)}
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
