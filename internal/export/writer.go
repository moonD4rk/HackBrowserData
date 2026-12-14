package export

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/ownership"
	"github.com/moond4rk/hackbrowserdata/internal/record"
	"github.com/moond4rk/hackbrowserdata/internal/zipfile"
)

type Writer struct {
	dir     string
	format  Format
	zip     bool
	files   map[category.Category]*categoryFile
	failed  bool
	listing Listing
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
func NewWriter(outputDir string, format Format, zip bool) (*Writer, error) {
	if err := ownership.MkdirAll(outputDir, 0o750); err != nil {
		return nil, fmt.Errorf("create output dir: %w", err)
	}
	return &Writer{dir: outputDir, format: format, zip: zip, files: make(map[category.Category]*categoryFile)}, nil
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
	if w.failed {
		return nil
	}
	if len(w.files) == 0 {
		if w.zip {
			return fmt.Errorf("zip: no files to zip in %s", w.dir)
		}
		return nil
	}
	w.listing = Listing{Dir: w.dir, Files: files}
	if w.zip {
		return w.writeZip()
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
	if err := zipfile.Write(filepath.Join(w.dir, zipName), w.dir, names); err != nil {
		return fmt.Errorf("zip: %w", err)
	}
	for _, name := range names {
		if err := os.Remove(filepath.Join(w.dir, name)); err != nil {
			return fmt.Errorf("zip: remove %s: %w", name, err)
		}
	}
	w.listing.ZipName = zipName
	return nil
}

func (w *Writer) open(dataCategory category.Category) (*categoryFile, error) {
	if existing, ok := w.files[dataCategory]; ok {
		return existing, nil
	}
	name := dataCategory.String() + "." + w.format.ext()
	path := filepath.Join(w.dir, name)
	file, created, err := openOutputFile(path)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", name, err)
	}
	if created {
		ownership.File(file, path)
	}
	buffered := bufio.NewWriter(file)
	opened := &categoryFile{name: name, file: file, buffered: buffered, encoder: newEncoder(buffered, w.format, dataCategory)}
	w.files[dataCategory] = opened
	return opened, nil
}

func openOutputFile(path string) (*os.File, bool, error) {
	for {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			return file, true, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, false, err
		}
		file, err = os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0o600)
		if err == nil {
			return file, false, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, false, err
		}
	}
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
