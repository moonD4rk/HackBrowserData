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
	"github.com/moond4rk/hackbrowserdata/internal/sudo"
	"github.com/moond4rk/hackbrowserdata/internal/zipfile"
)

type Writer struct {
	dir         string
	createdDirs []string
	format      Format
	zip         bool
	owner       *sudo.User
	ownerErr    error
	files       map[category.Category]*categoryFile
	failed      bool
	listing     Listing
}

// Listing is what a clean Close left in the output dir: each category file in category order, and the zip with --zip.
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
	name     string
	file     *os.File
	buffered *bufio.Writer
	encoder  encoder
	count    int
}

// NewWriter creates outputDir. With zip, Close packs the files it wrote into <outputDir>/<base of outputDir>.zip.
// What it creates goes to owner, the user who ran sudo; a nil owner leaves it as created.
func NewWriter(outputDir string, format Format, zip bool, owner *sudo.User) (*Writer, error) {
	createdDirs := missingDirs(outputDir)
	if err := os.MkdirAll(outputDir, 0o750); err != nil {
		return nil, fmt.Errorf("create output dir: %w", err)
	}
	writer := &Writer{
		dir: outputDir, createdDirs: createdDirs, format: format, zip: zip, owner: owner,
		files: make(map[category.Category]*categoryFile),
	}
	writer.chown(createdDirs...)
	return writer, nil
}

// missingDirs lists outputDir and its ancestors that do not exist yet: only what NewWriter creates is its to give away.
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

// chown keeps the first failure for OwnerErr: output left to root is worth a warning, never the export.
func (w *Writer) chown(paths ...string) {
	if err := w.owner.Chown(paths...); err != nil && w.ownerErr == nil {
		w.ownerErr = err
	}
}

// OwnerErr is why something the writer created under sudo stayed root's; nil when all of it reached its owner.
func (w *Writer) OwnerErr() error {
	return w.ownerErr
}

// Write reorders records in place.
func (w *Writer) Write(dataCategory category.Category, records []record.Record) error {
	if err := w.write(dataCategory, records); err != nil {
		w.failed = true
		return err
	}
	return nil
}

func (w *Writer) write(dataCategory category.Category, records []record.Record) error {
	if len(records) == 0 {
		return nil
	}
	file, err := w.open(dataCategory)
	if err != nil {
		return err
	}
	sortRecords(records)
	for _, row := range records {
		if err := file.encoder.encode(row); err != nil {
			return fmt.Errorf("write %s: %w", file.name, err)
		}
		file.count++
	}
	return nil
}

// Close completes the files even after a failed Write, so they keep what was written; only a clean run fills Listing.
func (w *Writer) Close() error {
	var (
		errs  []error
		files []File
	)
	for _, dataCategory := range category.All() {
		if file, ok := w.files[dataCategory]; ok {
			errs = append(errs, file.close())
			files = append(files, File{Name: file.name, Count: file.count})
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	if len(w.files) == 0 {
		err := w.removeCreatedDirs()
		if w.zip && !w.failed {
			err = errors.Join(fmt.Errorf("zip: no files to zip in %s", w.dir), err)
		}
		return err
	}
	if w.failed {
		return nil
	}
	w.listing = Listing{Dir: w.dir, Files: files}
	if w.zip {
		return w.writeZip()
	}
	return nil
}

// removeCreatedDirs goes deepest first and stops at a dir that is not empty: what something else filled is not ours.
func (w *Writer) removeCreatedDirs() error {
	for _, dir := range w.createdDirs {
		err := os.Remove(dir)
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("remove empty output dir: %w", err)
		}
	}
	return nil
}

func (w *Writer) Listing() Listing {
	return w.listing
}

// writeZip removes the loose files only after the zip is in place, so a failure leaves every one of them where it was.
func (w *Writer) writeZip() error {
	names := make([]string, 0, len(w.files))
	for _, file := range w.files {
		names = append(names, file.name)
	}
	sort.Strings(names)
	zipName := filepath.Base(w.dir) + ".zip"
	if err := w.packFiles(zipName, names); err != nil {
		return fmt.Errorf("zip: %w", err)
	}
	w.chown(filepath.Join(w.dir, zipName))
	for _, name := range names {
		if err := os.Remove(filepath.Join(w.dir, name)); err != nil {
			return fmt.Errorf("zip: remove %s: %w", name, err)
		}
	}
	w.listing.ZipName = zipName
	return nil
}

// packFiles runs to its end even in a stopped run, whose files are packed as well.
func (w *Writer) packFiles(zipName string, names []string) (err error) {
	ctx := context.Background()
	archive, err := zipfile.Create(filepath.Join(w.dir, zipName))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, archive.Close()) }()
	for _, name := range names {
		if err := archive.AddFile(ctx, name, filepath.Join(w.dir, name)); err != nil {
			return err
		}
	}
	return archive.Commit(ctx)
}

func (w *Writer) open(dataCategory category.Category) (*categoryFile, error) {
	if existing, ok := w.files[dataCategory]; ok {
		return existing, nil
	}
	name := dataCategory.String() + "." + w.format.ext()
	path := filepath.Join(w.dir, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", name, err)
	}
	w.chown(path)
	buffered := bufio.NewWriter(file)
	opened := &categoryFile{name: name, file: file, buffered: buffered, encoder: newEncoder(buffered, w.format, dataCategory)}
	w.files[dataCategory] = opened
	return opened, nil
}

func (cf *categoryFile) close() error {
	err := cf.encoder.end()
	if err == nil {
		err = cf.buffered.Flush()
	}
	if err = errors.Join(err, cf.file.Close()); err != nil {
		return fmt.Errorf("write %s: %w", cf.name, err)
	}
	return nil
}
