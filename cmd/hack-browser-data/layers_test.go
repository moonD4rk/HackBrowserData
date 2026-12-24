package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const modulePath = "github.com/moond4rk/hackbrowserdata"

type layer struct {
	name     string
	packages []string
	// isolated packages are imported only by the layer right above them, and never by each other.
	isolated bool
}

// layers runs from the top down, and a package imports only from its own layer or a lower one. Test support sits on
// top, so only test files, which this check skips, can import it.
var layers = []layer{
	{name: "test support", packages: []string{"internal/browser/browsertest", "internal/golden"}},
	{name: "command", packages: []string{"cmd/hack-browser-data"}},
	{name: "pipeline", packages: []string{"internal/app"}},
	{name: "bases", isolated: true, packages: []string{
		"internal/browser/chromium", "internal/browser/firefox", "internal/browser/safari",
	}},
	{name: "browser table", packages: []string{"internal/browser"}},
	{name: "services", packages: []string{
		"internal/export", "internal/snapshot", "internal/masterkey", "internal/abe", "internal/keychain", "internal/crypto",
		"internal/record", "internal/category", "internal/sqlitex", "internal/timeconv", "internal/textconv",
		"internal/zipfile", "internal/atomicfile", "internal/sudo", "internal/log",
	}},
	{name: "platform", packages: []string{
		"internal/winapi", "internal/abe/injector", "internal/abe/payload", "internal/abe/native/bootstrap",
	}},
}

// TestImportsFollowTheLayers reads every build-tagged variant, so an import made only on Windows is checked on a Mac.
func TestImportsFollowTheLayers(t *testing.T) {
	layerIndex := make(map[string]int)
	for i, current := range layers {
		for _, packagePath := range current.packages {
			layerIndex[packagePath] = i
		}
	}

	moduleRoot, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	imports := moduleImports(t, moduleRoot)
	for packagePath, imported := range imports {
		from, ok := layerIndex[packagePath]
		if !assert.Truef(t, ok, "%s is in no layer; add it to layers", packagePath) {
			continue
		}
		for importedPath := range imported {
			target, listed := layerIndex[importedPath]
			if !listed {
				continue // reported once, as a package in no layer
			}
			assert.GreaterOrEqualf(t, target, from, "%s (%s) imports %s from the higher %s layer",
				packagePath, layers[from].name, importedPath, layers[target].name)
			if layers[target].isolated {
				assert.Equalf(t, target-1, from, "%s imports %s, which only the %s layer may import",
					packagePath, importedPath, layers[target-1].name)
			}
		}
	}
	for packagePath := range layerIndex {
		assert.Containsf(t, imports, packagePath, "layers lists %s, which has no Go files", packagePath)
	}
}

// moduleImports skips test files, which may import test support and the package they test.
func moduleImports(t *testing.T, moduleRoot string) map[string]map[string]bool {
	t.Helper()
	imports := make(map[string]map[string]bool)
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(moduleRoot, top), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := entry.Name()
			if entry.IsDir() {
				if name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			relativePath, err := filepath.Rel(moduleRoot, filepath.Dir(path))
			if err != nil {
				return err
			}
			packagePath := filepath.ToSlash(relativePath)
			imported, err := fileImports(path)
			if err != nil {
				return err
			}
			if imports[packagePath] == nil {
				imports[packagePath] = make(map[string]bool)
			}
			for _, importedPath := range imported {
				imports[packagePath][importedPath] = true
			}
			return nil
		})
		require.NoError(t, err)
	}
	return imports
}

func fileImports(path string) ([]string, error) {
	source, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	file, err := parser.ParseFile(token.NewFileSet(), path, source, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var imported []string
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		if relative, ok := strings.CutPrefix(importPath, modulePath+"/"); ok {
			imported = append(imported, relative)
		}
	}
	return imported, nil
}
