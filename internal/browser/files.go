package browser

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/category"
)

// FileSpec says where a browser keeps one of its files, or a LevelDB directory. Its paths are slash-separated, and only
// the first that is on disk is read, so a newer version's goes first. A * ends a path component and stands for every
// directory that completes it.
type FileSpec struct {
	Paths           []string
	EncryptedPaths  []string // tried after Paths; hold data encrypted with the user data dir's master keys
	FromUserDataDir bool     // the paths start at the user data dir, not at the profile
	Optional        bool     // the extraction still runs without it
}

// FoundFile is a file on disk that a FileSpec led to. A path with a * can lead to many.
type FoundFile struct {
	SpecPath     string // the FileSpec path that led to it, by which an extractor tells its files apart
	RelativePath string // slash-separated, relative to the user data dir
	Encrypted    bool   // SpecPath is one of EncryptedPaths
}

// CopiedFile is the copy of a FoundFile that an extractor reads, since the browser may go on writing the original.
type CopiedFile struct {
	FoundFile
	Path string // of the copy; "" when Err is set
	Err  error  // why the file could not be copied
}

// FindFiles returns profile's files that are on disk. Its error is fs.ErrNotExist when a required one is missing, or all
// of them are.
func FindFiles(dirPath string, profile Profile, specs []FileSpec) ([]FoundFile, error) {
	var found []FoundFile
	for _, spec := range specs {
		matches, err := spec.find(dirPath, profile)
		if spec.Optional && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		found = append(found, matches...)
	}
	if len(found) == 0 && len(specs) > 0 {
		return nil, fs.ErrNotExist
	}
	return found, nil
}

func (s FileSpec) find(dirPath string, profile Profile) ([]FoundFile, error) {
	for _, specPath := range s.Paths {
		if found, err := s.match(dirPath, profile, specPath, false); err != nil || len(found) > 0 {
			return found, err
		}
	}
	for _, specPath := range s.EncryptedPaths {
		if found, err := s.match(dirPath, profile, specPath, true); err != nil || len(found) > 0 {
			return found, err
		}
	}
	return nil, fs.ErrNotExist
}

// match returns the files on disk that specPath stands for.
func (s FileSpec) match(dirPath string, profile Profile, specPath string, encrypted bool) ([]FoundFile, error) {
	parent := profile.RelativePath
	if s.FromUserDataDir {
		parent = ""
	}
	expanded, err := expandPath(filepath.Join(dirPath, filepath.FromSlash(parent)), specPath)
	if err != nil {
		return nil, err
	}
	var found []FoundFile
	for _, candidate := range expanded {
		relativePath := path.Join(parent, candidate)
		_, err := os.Stat(filepath.Join(dirPath, filepath.FromSlash(relativePath)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		// An optional file that cannot be checked counts, so that copying it reports why and the others are still read.
		if err != nil && !s.Optional {
			return nil, err
		}
		found = append(found, FoundFile{SpecPath: specPath, RelativePath: relativePath, Encrypted: encrypted})
	}
	return found, nil
}

// expandPath lists the slash-separated paths that a * stands for: a/*/c is a/b1/c and a/b2/c when a has b1 and b2.
func expandPath(root, relativePath string) ([]string, error) {
	expanded := []string{""}
	for _, component := range strings.Split(relativePath, "/") {
		prefix, hasWildcard := strings.CutSuffix(component, "*")
		var next []string
		for _, parent := range expanded {
			if !hasWildcard {
				next = append(next, path.Join(parent, component))
				continue
			}
			names, err := ListDirs(filepath.Join(root, filepath.FromSlash(parent)))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
			for _, name := range names {
				if strings.HasPrefix(name, prefix) {
					next = append(next, path.Join(parent, name))
				}
			}
		}
		expanded = next
	}
	return expanded, nil
}

// HasData is false for a profile without a file that any category reads, such as one with only its Preferences. It
// counts a file that cannot be checked, so that the failure is reported.
func HasData(dirPath string, profile Profile, specs map[category.Category][]FileSpec) bool {
	for _, categorySpecs := range specs {
		if len(categorySpecs) == 0 {
			continue // Safari's passwords are in no file
		}
		if _, err := FindFiles(dirPath, profile, categorySpecs); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return false
}

// DropEmptyProfiles leaves out the candidates that are no profile, or one never used.
func DropEmptyProfiles(dirPath string, candidates []Profile, specs map[category.Category][]FileSpec) []Profile {
	var profiles []Profile
	for _, candidate := range candidates {
		if HasData(dirPath, candidate, specs) {
			profiles = append(profiles, candidate)
		}
	}
	return profiles
}

// ListDirs names the directories in the one at dirPath, and the links to one: a profile moved elsewhere leaves a link.
func ListDirs(dirPath string) ([]string, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		isDir := entry.IsDir()
		if !isDir && !entry.Type().IsRegular() {
			info, err := os.Stat(filepath.Join(dirPath, entry.Name()))
			isDir = err == nil && info.IsDir()
		}
		if isDir {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}
