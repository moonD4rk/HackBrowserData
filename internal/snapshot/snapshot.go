// Package snapshot copies the files a run needs out of a user data dir, so that no parser reads a live profile.
package snapshot

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/moond4rk/hackbrowserdata/internal/log"
)

// Snapshot is a private temporary directory that holds the copies of one user data dir's files.
type Snapshot struct {
	Path     string
	copyErrs map[string]error // by cleaned path, so any spelling of a file finds it; nil for one that was copied
}

// Capture copies files out of the user data dir at dirPath, each once however often it is listed; relativePaths are
// slash-separated, and the same in the copy. A file that cannot be copied keeps its error for Lookup; only a run that is
// stopped, or a missing temporary directory, fails the capture.
func Capture(ctx context.Context, dirPath string, relativePaths []string) (*Snapshot, error) {
	path, err := os.MkdirTemp("", "hbd-snapshot-*")
	if err != nil {
		return nil, fmt.Errorf("create snapshot dir: %w", err)
	}
	captured := &Snapshot{Path: path, copyErrs: make(map[string]error)}
	for _, relativePath := range relativePaths {
		if err := ctx.Err(); err != nil {
			captured.Close()
			return nil, fmt.Errorf("capture: %w", err)
		}
		captured.add(dirPath, relativePath)
	}
	return captured, nil
}

func (s *Snapshot) add(dirPath, relativePath string) {
	local, err := localPath(relativePath)
	if err != nil {
		return // Lookup reports the same error
	}
	if _, added := s.copyErrs[local]; added {
		return
	}
	target := filepath.Join(s.Path, local)
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		s.copyErrs[local] = err
		return
	}
	s.copyErrs[local] = copyPath(filepath.Join(dirPath, local), target)
}

// Lookup returns where a file's copy is, or why there is none: fs.ErrNotExist for one never listed, or gone when
// Capture reached it.
func (s *Snapshot) Lookup(relativePath string) (string, error) {
	local, err := localPath(relativePath)
	if err != nil {
		return "", err
	}
	if err := s.copyErrs[local]; err != nil {
		return "", err
	}
	copied := filepath.Join(s.Path, local)
	if _, err := os.Lstat(copied); err != nil {
		return "", err
	}
	return copied, nil
}

// Close removes the copies. One that stays is only worth a warning, as the run already has what it needs from it.
func (s *Snapshot) Close() {
	if err := os.RemoveAll(s.Path); err != nil {
		log.Warnf("remove snapshot dir %s: %v", s.Path, err)
	}
}

// localPath refuses a path that would lead outside the user data dir, or outside its copy.
func localPath(relativePath string) (string, error) {
	local := filepath.Clean(filepath.FromSlash(relativePath))
	if !filepath.IsLocal(local) {
		return "", fmt.Errorf("%q is outside the user data dir", relativePath)
	}
	return local, nil
}
