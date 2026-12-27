// Package zipfile writes the zip archives HBD produces, export's --zip and the archive command's, and extracts them.
package zipfile

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/atomicfile"
)

// ErrTooLarge means that an archive needs more disk space than its caller allows.
var ErrTooLarge = errors.New("archive too large")

// blockSize is what most file systems take for a directory or a small file.
const blockSize = 4096

// Writer writes an archive under a temporary name; Commit moves it to its path.
type Writer struct {
	file      *atomicfile.File
	zipWriter *zip.Writer
	count     int
}

// Create leaves an archive that is already at archivePath as it is until Commit.
func Create(archivePath string) (*Writer, error) {
	file, err := atomicfile.Create(archivePath)
	if err != nil {
		return nil, err
	}
	return &Writer{file: file, zipWriter: zip.NewWriter(file)}, nil
}

// Commit finishes the archive, unless the run was stopped.
func (w *Writer) Commit(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := w.zipWriter.Close(); err != nil {
		return fmt.Errorf("finish archive: %w", err)
	}
	return w.file.Commit()
}

// Close removes an archive that was not committed; after Commit it does nothing.
func (w *Writer) Close() error { return w.file.Close() }

// Count is how many files the archive holds so far.
func (w *Writer) Count() int { return w.count }

// AddFile adds the file at filePath under name, which is slash-separated.
func (w *Writer) AddFile(ctx context.Context, name, filePath string) error {
	if err := w.addFile(ctx, name, filePath); err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}
	w.count++
	return nil
}

func (w *Writer) addFile(ctx context.Context, name, filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()
	entryWriter, err := w.zipWriter.Create(name)
	if err != nil {
		return err
	}
	return copyUntilStopped(ctx, entryWriter, file)
}

// AddDir adds every file below the directory at dirPath, each under name and its path in that directory.
func (w *Writer) AddDir(ctx context.Context, name, dirPath string) error {
	return filepath.WalkDir(dirPath, func(walkedPath string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relativePath, err := filepath.Rel(dirPath, walkedPath)
		if err != nil {
			return err
		}
		return w.AddFile(ctx, path.Join(name, filepath.ToSlash(relativePath)), walkedPath)
	})
}

// Extract unpacks archivePath into targetDir, refusing any entry that would land outside it. It refuses an archive that
// needs more than maxBytes of disk space before writing anything; archive/zip fails on a file larger than declared.
func Extract(ctx context.Context, archivePath, targetDir string, maxBytes uint64) error {
	zipReader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open zip %s: %w", archivePath, err)
	}
	defer zipReader.Close()

	if isTooLarge(zipReader.File, maxBytes) {
		return ErrTooLarge
	}

	for _, zipFile := range zipReader.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := filepath.FromSlash(zipFile.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("zip entry %q escapes destination", zipFile.Name)
		}
		target := filepath.Join(targetDir, name)
		if zipFile.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := extractFile(ctx, zipFile, target); err != nil {
			return err
		}
	}
	return nil
}

// isTooLarge counts a block for every part of a path, because directories take disk space but declare no size.
func isTooLarge(files []*zip.File, maxBytes uint64) bool {
	remaining := maxBytes
	for _, zipFile := range files {
		parts := strings.Count(filepath.FromSlash(zipFile.Name), string(filepath.Separator)) + 1
		overhead := uint64(parts) * blockSize
		if overhead > remaining || zipFile.UncompressedSize64 > remaining-overhead {
			return true
		}
		remaining -= overhead + zipFile.UncompressedSize64
	}
	return false
}

func extractFile(ctx context.Context, zipFile *zip.File, target string) (err error) {
	entryReader, err := zipFile.Open()
	if err != nil {
		return err
	}
	defer entryReader.Close()

	out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()

	return copyUntilStopped(ctx, out, entryReader)
}

// copyUntilStopped checks after each megabyte, so that a stopped run does not wait for the rest of a large file.
func copyUntilStopped(ctx context.Context, out io.Writer, input io.Reader) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, err := io.CopyN(out, input, 1<<20)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
