package browser

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/snapshot"
)

// Source is one file or directory an extraction reads.
type Source struct {
	RelativePath    string   // slash-separated, relative to the profile, or to the user data dir when FromUserDataDir
	Fallbacks       []Source // tried in order when RelativePath is absent; each sets its own IsDir, FromUserDataDir and Sealed
	IsDir           bool
	IncludeGlob     string // when IsDir, keep only files whose slash path under the dir matches this path.Match glob
	FromUserDataDir bool   // lives outside the profile, such as Local State, or Safari's files elsewhere under ~/Library
	Optional        bool   // the extraction still runs without it
	Sealed          bool   // holds values sealed with the user data dir's master keys
}

// Candidates lists the source and then its Fallbacks, the order they are tried in.
func (s Source) Candidates() []Source {
	return append([]Source{s}, s.Fallbacks...)
}

// RelativePaths lists the RelativePath of each of the Candidates.
func (s Source) RelativePaths() []string {
	paths := make([]string, 0, 1+len(s.Fallbacks))
	for _, candidate := range s.Candidates() {
		paths = append(paths, candidate.RelativePath)
	}
	return paths
}

// DirRelativePath is RelativePath for a profile, relative to the user data dir.
func (s Source) DirRelativePath(profile Profile) string {
	if s.FromUserDataDir {
		return s.RelativePath
	}
	return path.Join(profile.RelativePath, s.RelativePath)
}

// Collector sets every record's Browser and Profile; Fail reports a bad record and the extraction goes on.
type Collector interface {
	Add(row record.Record)
	Fail(err error)
}

// ProfileSnapshot is one profile's share of a captured user data dir; an extraction reads nothing else.
type ProfileSnapshot struct {
	UserDataDir UserDataDir
	Profile     Profile
	dirSnapshot snapshot.Snapshot
}

func NewProfileSnapshot(dir UserDataDir, profile Profile, dirSnapshot snapshot.Snapshot) ProfileSnapshot {
	return ProfileSnapshot{UserDataDir: dir, Profile: profile, dirSnapshot: dirSnapshot}
}

// Path skips a candidate that was never captured but returns the error of one whose copy failed.
func (s ProfileSnapshot) Path(source Source) (string, error) {
	for _, candidate := range source.Candidates() {
		capturedPath, err := s.dirSnapshot.Path(candidate.DirRelativePath(s.Profile))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		return capturedPath, err
	}
	return "", fmt.Errorf("%s: %w", strings.Join(source.RelativePaths(), " or "), fs.ErrNotExist)
}

// CheckJSON reports a damaged file once its records are out: gjson reads up to the damage and returns no error.
func CheckJSON(capturedPath string, data []byte) error {
	if !json.Valid(data) {
		return fmt.Errorf("%s: not valid JSON", filepath.Base(capturedPath))
	}
	return nil
}
