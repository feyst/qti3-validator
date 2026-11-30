package cli

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The kinds of input.
type kind int

const (
	kindDocument kind = iota // an XML file
	kindArchive              // a ZIP file
	kindFolder               // a directory with imsmanifest.xml: an unpacked package
	kindStdin                // standard input, a document or a package
)

// manifestName is the file that makes a directory a package.
const manifestName = "imsmanifest.xml"

// input is one thing to validate.
type input struct {
	name string // as the report and the output name it
	path string // on disk; empty for standard input
	kind kind
}

// collect turns the paths of the command line into inputs, in their order,
// with the inputs found in a directory in lexical order. A path that does
// not exist, or a directory with nothing to validate, is an error.
func collect(paths []string) ([]input, error) {
	var inputs []input
	for _, p := range paths {
		if p == "-" {
			inputs = append(inputs, input{name: "stdin", kind: kindStdin})
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			inputs = append(inputs, fileInput(p))
			continue
		}
		found, err := walk(p)
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			return nil, fmt.Errorf("%s holds no .xml or .zip file to validate", p)
		}
		inputs = append(inputs, found...)
	}
	return inputs, nil
}

// fileInput is a file named on the command line: a package when its name
// ends in .zip, else a document. Content is not sniffed: a file named on
// the command line is what its name says.
func fileInput(p string) input {
	k := kindDocument
	if strings.EqualFold(filepath.Ext(p), ".zip") {
		k = kindArchive
	}
	return input{name: filepath.ToSlash(p), path: p, kind: k}
}

// walk finds the inputs in a directory: the directory itself when it holds
// an imsmanifest.xml, else every .xml and .zip below it, where a directory
// with an imsmanifest.xml is one input. Hidden directories, such as .git,
// are skipped, and symbolic links are not followed.
func walk(root string) ([]input, error) {
	if isPackageDir(root) {
		return []input{{name: filepath.ToSlash(root), path: root, kind: kindFolder}}, nil
	}
	var inputs []input
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if p != root && isPackageDir(p) {
				inputs = append(inputs, input{name: filepath.ToSlash(p), path: p, kind: kindFolder})
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".xml", ".zip":
			inputs = append(inputs, fileInput(p))
		}
		return nil
	})
	return inputs, err
}

func isPackageDir(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, manifestName))
	return err == nil && info.Mode().IsRegular()
}

// source is an opened input.
type source struct {
	isPackage bool
	reader    io.Reader   // a document; an io.Seeker too
	readerAt  io.ReaderAt // a package
	size      int64
	closer    io.Closer
}

func (s source) close() {
	if s.closer != nil {
		_ = s.closer.Close()
	}
}

// tooLargeError is an input over a limit before validation starts.
type tooLargeError struct{ msg string }

func (e *tooLargeError) Error() string { return e.msg }

// open opens an input for validation.
func open(in input, opts Options) (source, error) {
	switch in.kind {
	case kindStdin:
		return openStdin(opts)
	case kindFolder:
		data, err := zipFolder(in.path, opts)
		if err != nil {
			return source{}, err
		}
		return source{isPackage: true, readerAt: bytes.NewReader(data), size: int64(len(data))}, nil
	}
	f, err := os.Open(in.path)
	if err != nil {
		return source{}, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return source{}, err
	}
	size := info.Size()
	if in.kind == kindArchive {
		if size > opts.MaxPackageSize {
			_ = f.Close()
			return source{}, &tooLargeError{fmt.Sprintf("package is %d bytes, larger than the configured MAX_PACKAGE_SIZE of %d", size, opts.MaxPackageSize)}
		}
		return source{isPackage: true, readerAt: f, size: size, closer: f}, nil
	}
	// As the service does: the validator reports a document over its
	// limit, and one byte more is enough for it to tell.
	n := min(size, opts.MaxDocumentSize+1)
	return source{reader: io.NewSectionReader(f, 0, n), size: n, closer: f}, nil
}

// openStdin reads standard input, up to one byte past MAX_PACKAGE_SIZE, and
// takes it for a package when it starts as a ZIP does.
func openStdin(opts Options) (source, error) {
	data, err := io.ReadAll(io.LimitReader(opts.Stdin, opts.MaxPackageSize+1))
	if err != nil {
		return source{}, err
	}
	if isZIP(data) {
		if int64(len(data)) > opts.MaxPackageSize {
			return source{}, &tooLargeError{fmt.Sprintf("standard input is larger than the configured MAX_PACKAGE_SIZE of %d", opts.MaxPackageSize)}
		}
		return source{isPackage: true, readerAt: bytes.NewReader(data), size: int64(len(data))}, nil
	}
	n := min(int64(len(data)), opts.MaxDocumentSize+1)
	return source{reader: bytes.NewReader(data[:n]), size: n}, nil
}

// isZIP reports whether data starts with a ZIP signature, as the service
// tells a package from a document.
func isZIP(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	switch string(data[:4]) {
	case "PK\x03\x04", "PK\x05\x06", "PK\x07\x08":
		return true
	}
	return false
}

// zipFolder packs an unpacked package into a ZIP in memory, so that it gets
// the very checks a ZIP gets. Its files are stored, not compressed; a
// folder with more files than MAX_FILES, or more bytes than
// MAX_PACKAGE_SIZE, is too large, as the ZIP of it would be.
func zipFolder(dir string, opts Options) ([]byte, error) {
	// Within the directory only: a symbolic link out of it is not followed.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files, total := 0, int64(0)
	maxFiles := opts.PackageLimits.MaxFiles
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != "." && strings.HasPrefix(d.Name(), ".") {
			return fs.SkipDir
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		files++
		if maxFiles > 0 && files > maxFiles {
			return &tooLargeError{fmt.Sprintf("%s has more than the configured MAX_FILES of %d files", dir, maxFiles)}
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		if total > opts.MaxPackageSize {
			return &tooLargeError{fmt.Sprintf("%s holds more than the configured MAX_PACKAGE_SIZE of %d bytes", dir, opts.MaxPackageSize)}
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: p, Method: zip.Store})
		if err != nil {
			return err
		}
		f, err := root.Open(p)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, f)
		return errors.Join(err, f.Close())
	})
	if err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
