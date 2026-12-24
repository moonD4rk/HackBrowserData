package app

import (
	"context"
	"errors"
	"io"
	"io/fs"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/log"
	"github.com/moond4rk/hackbrowserdata/internal/snapshot"
)

func captureFiles(ctx context.Context, dir browser.UserDataDir, files []browser.FoundFile) (*snapshot.Snapshot, error) {
	relativePaths := make([]string, len(files))
	for i, file := range files {
		relativePaths[i] = file.RelativePath
	}
	return snapshot.Capture(ctx, dir.Path, relativePaths)
}

// lookupCopies pairs files with their copies, and leaves out one gone since it was planned as if it never was there.
func lookupCopies(captured *snapshot.Snapshot, files []browser.FoundFile) []browser.CopiedFile {
	var copied []browser.CopiedFile
	for _, file := range files {
		path, err := captured.Lookup(file.RelativePath)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		copied = append(copied, browser.CopiedFile{FoundFile: file, Path: path, Err: err})
	}
	return copied
}

// closeOrWarn reports temporary files that cannot be removed, because they hold browser data or keys.
func closeOrWarn(temporary io.Closer) {
	if err := temporary.Close(); err != nil {
		log.Warnf("%v", err)
	}
}
