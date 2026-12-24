// Package export writes records to one file per category, as JSON, CSV, or CookieEditor's JSON, and zips them if asked.
package export

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/zipfile"
)

type Writer struct {
	dir         string
	format      Format
	createdDirs []string
	files       map[category.Category]*categoryFile
	zipName     string // "" until the files are packed
}

// Listing is what a run exported: each category's file in category order, and the zip they were packed in, if any.
type Listing struct {
	Dir     string
	Files   []File
	ZipName string
}

type File struct {
	Name  string
	Count int // records written
}

type categoryFile struct {
	name       string
	file       *os.File
	buffered   *bufio.Writer
	encoder    encoder
	count      int
	incomplete bool // a write failed, so it lacks records it was given
	packed     bool // the zip replaced it
}

// NewWriter leaves creating outputDir to the first record, so a run without one leaves nothing behind.
func NewWriter(outputDir string, format Format) *Writer {
	return &Writer{dir: outputDir, format: format, files: make(map[category.Category]*categoryFile)}
}

// Write reorders records in place.
func (w *Writer) Write(dataCategory category.Category, records []record.Record) error {
	if len(records) == 0 {
		return nil
	}
	file, err := w.open(dataCategory)
	if err != nil {
		return err
	}
	sortRecords(records)
	return file.write(records)
}

// Close completes the files even after a failed Write, so that they keep what was written.
func (w *Writer) Close() error {
	var errs []error
	for _, dataCategory := range category.All() {
		if file, ok := w.files[dataCategory]; ok {
			errs = append(errs, file.close())
		}
	}
	return errors.Join(errs...)
}

// Zip packs the closed files into <outputDir>/<base of outputDir>.zip. It removes them only after the zip is in place,
// so a failure leaves every one of them where it was.
func (w *Writer) Zip(ctx context.Context) error {
	if len(w.files) == 0 {
		return fmt.Errorf("zip: no files to zip in %s", w.dir)
	}
	files := make([]*categoryFile, 0, len(w.files))
	for _, file := range w.files {
		files = append(files, file)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	zipName := filepath.Base(w.dir) + ".zip"
	if err := w.packFiles(ctx, zipName, files); err != nil {
		return fmt.Errorf("zip: %w", err)
	}
	w.zipName = zipName
	for _, file := range files {
		if err := os.Remove(filepath.Join(w.dir, file.name)); err != nil {
			return fmt.Errorf("zip: remove %s: %w", file.name, err)
		}
		file.packed = true
	}
	return nil
}

func (w *Writer) packFiles(ctx context.Context, zipName string, files []*categoryFile) (err error) {
	archive, err := zipfile.Create(filepath.Join(w.dir, zipName))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, archive.Close()) }()
	for _, file := range files {
		if err := archive.AddFile(ctx, file.name, filepath.Join(w.dir, file.name)); err != nil {
			return err
		}
	}
	return archive.Commit(ctx)
}

// Listing leaves out a file that a failed write left incomplete.
func (w *Writer) Listing() Listing {
	var files []File
	for _, dataCategory := range category.All() {
		if file, ok := w.files[dataCategory]; ok && !file.incomplete {
			files = append(files, File{Name: file.name, Count: file.count})
		}
	}
	if len(files) == 0 {
		return Listing{}
	}
	return Listing{Dir: w.dir, Files: files, ZipName: w.zipName}
}

// Created lists what the writer made and left behind: its directories, and its files or the zip that replaced them.
func (w *Writer) Created() []string {
	created := append([]string(nil), w.createdDirs...)
	for _, dataCategory := range category.All() {
		if file, ok := w.files[dataCategory]; ok && !file.packed {
			created = append(created, filepath.Join(w.dir, file.name))
		}
	}
	if w.zipName != "" {
		created = append(created, filepath.Join(w.dir, w.zipName))
	}
	return created
}

func (w *Writer) open(dataCategory category.Category) (*categoryFile, error) {
	if existing, ok := w.files[dataCategory]; ok {
		return existing, nil
	}
	missing := missingDirs(w.dir)
	if err := os.MkdirAll(w.dir, 0o750); err != nil {
		return nil, fmt.Errorf("create output dir: %w", err)
	}
	w.createdDirs = append(w.createdDirs, missing...)
	name := dataCategory.String() + "." + w.format.ext()
	path := filepath.Join(w.dir, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", name, err)
	}
	buffered := bufio.NewWriter(file)
	opened := &categoryFile{name: name, file: file, buffered: buffered, encoder: newEncoder(buffered, w.format, dataCategory)}
	w.files[dataCategory] = opened
	return opened, nil
}

// missingDirs lists outputDir and its ancestors that do not exist yet.
func missingDirs(outputDir string) []string {
	var missing []string
	for dir := filepath.Clean(outputDir); ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
			return missing
		}
		missing = append(missing, dir)
		if filepath.Dir(dir) == dir {
			return missing
		}
	}
}

func (cf *categoryFile) write(records []record.Record) error {
	for _, row := range records {
		if err := cf.encoder.encode(row); err != nil {
			cf.incomplete = true
			return fmt.Errorf("write %s: %w", cf.name, err)
		}
		cf.count++
	}
	return nil
}

func (cf *categoryFile) close() error {
	err := cf.encoder.end()
	if err == nil {
		err = cf.buffered.Flush()
	}
	if err = errors.Join(err, cf.file.Close()); err != nil {
		cf.incomplete = true
		return fmt.Errorf("write %s: %w", cf.name, err)
	}
	return nil
}
