package cli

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
)

// The kinds of input.
type kind int

const (
	kindFile       kind = iota // a file: a package when it is a ZIP, else a document
	kindFolder                 // a directory with imsmanifest.xml: an unpacked package
	kindStdin                  // standard input, a document or a package
	kindStream                 // a FIFO or device named as PATH: read once, as standard input
	kindUnreadable             // a directory below a PATH that could not be read
)

// manifestName is the file that makes a directory a package.
const manifestName = "imsmanifest.xml"

// input is one thing to validate.
type input struct {
	name string // as the report and the output name it: the path as given, cleaned
	path string // on disk, symbolic links of the command line resolved; empty for standard input
	kind kind
	err  error // why a kindUnreadable input could not be read
}

// collect turns the paths of the command line into inputs, in their order,
// with the inputs found in a directory in lexical order. A path that does
// not exist, or a directory with nothing to validate, is an error; a
// directory below a PATH that cannot be read is an input that could not be
// validated.
func collect(paths []string) ([]input, error) {
	var inputs []input
	for _, p := range paths {
		if p == "-" {
			inputs = append(inputs, input{name: "stdin", kind: kindStdin})
			continue
		}
		name := filepath.ToSlash(filepath.Clean(p))
		// A path named on the command line may be a symbolic link, to a
		// package directory for example; links below it are not followed.
		target, err := filepath.EvalSymlinks(p)
		if err != nil {
			// /dev/stdin and <(...) are links to a pipe that has no
			// path; open them as named.
			target = p
		}
		info, err := os.Stat(target)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			k := kindFile
			if !info.Mode().IsRegular() {
				k = kindStream
			}
			inputs = append(inputs, input{name: name, path: target, kind: k})
			continue
		}
		found, err := walk(name, target)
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

// walk finds the inputs in the directory dir, named name: the directory
// itself when it holds an imsmanifest.xml, else every .xml and .zip below
// it, where a directory with an imsmanifest.xml is one input. Hidden files
// and directories, such as .git, are skipped, and symbolic links are not
// followed.
func walk(name, dir string) ([]input, error) {
	if isPackageDir(dir) {
		return []input{{name: name, path: dir, kind: kindFolder}}, nil
	}
	w := walker{name: name, dir: dir}
	err := filepath.WalkDir(dir, w.visit)
	return w.inputs, err
}

// walker collects the inputs below a directory.
type walker struct {
	name, dir string
	inputs    []input
}

func (w *walker) visit(p string, d fs.DirEntry, err error) error {
	rel, relErr := filepath.Rel(w.dir, p)
	if relErr != nil {
		return relErr
	}
	inName := path.Join(w.name, filepath.ToSlash(rel))
	switch {
	case err != nil && p == w.dir:
		return err
	case err != nil:
		w.inputs = append(w.inputs, input{name: inName, path: p, kind: kindUnreadable, err: err})
		return skipIfDir(d)
	case p != w.dir && strings.HasPrefix(d.Name(), "."):
		return skipIfDir(d)
	case d.IsDir():
		if p != w.dir && isPackageDir(p) {
			w.inputs = append(w.inputs, input{name: inName, path: p, kind: kindFolder})
			return filepath.SkipDir
		}
		return nil
	case !d.Type().IsRegular():
		return nil
	}
	switch strings.ToLower(filepath.Ext(p)) {
	case ".xml", ".zip":
		w.inputs = append(w.inputs, input{name: inName, path: p, kind: kindFile})
	}
	return nil
}

// skipIfDir skips a directory entry, and with it what is below it.
func skipIfDir(d fs.DirEntry) error {
	if d != nil && d.IsDir() {
		return filepath.SkipDir
	}
	return nil
}

func isPackageDir(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, manifestName))
	return err == nil && info.Mode().IsRegular()
}

// source is an opened input.
type source struct {
	isPackage bool
	reader    io.Reader   // a document; an io.Seeker too
	readerAt  io.ReaderAt // a package
	size      int64
	closers   []func() error
}

func (s source) close() {
	for _, c := range s.closers {
		_ = c()
	}
}

// limitError is an input over a limit before validation starts, with the
// code the service answers for it.
type limitError struct {
	code string
	msg  string
}

func (e *limitError) Error() string { return e.msg }

// open opens an input for validation.
func open(ctx context.Context, in input, opts Options) (source, error) {
	switch in.kind {
	case kindUnreadable:
		return source{}, in.err
	case kindStdin:
		f, err := spool(ctx, func() (io.ReadCloser, error) { return io.NopCloser(opts.Stdin), nil }, opts)
		if err != nil {
			return source{}, err
		}
		return fromFile(f, opts, removeOnClose(f))
	case kindStream:
		// Opening a FIFO waits for its writer, so it is done where an
		// interruption is watched.
		f, err := spool(ctx, func() (io.ReadCloser, error) { return os.Open(in.path) }, opts)
		if err != nil {
			return source{}, err
		}
		return fromFile(f, opts, removeOnClose(f))
	case kindFolder:
		f, err := zipFolder(ctx, in.path, opts)
		if err != nil {
			return source{}, err
		}
		return fromFile(f, opts, removeOnClose(f))
	case kindFile:
	}
	f, err := os.Open(in.path)
	if err != nil {
		return source{}, err
	}
	return fromFile(f, opts, f.Close)
}

func removeOnClose(f *os.File) func() error {
	return func() error { return errors.Join(f.Close(), os.Remove(f.Name())) }
}

// fromFile is the source of an opened file: a package when it starts as a
// ZIP does, whatever its name, else a document, as the service tells them
// apart.
func fromFile(f *os.File, opts Options, closer func() error) (source, error) {
	info, err := f.Stat()
	if err != nil {
		_ = closer()
		return source{}, err
	}
	size := info.Size()
	if isZIP(f) {
		if size > opts.MaxPackageSize {
			_ = closer()
			return source{}, &limitError{codeTooLarge, "package is larger than the configured MAX_PACKAGE_SIZE"}
		}
		return source{isPackage: true, readerAt: f, size: size, closers: []func() error{closer}}, nil
	}
	// As the service does: the validator reports a document over its
	// limit, and one byte more is enough for it to tell.
	n := min(size, opts.MaxDocumentSize+1)
	return source{reader: io.NewSectionReader(f, 0, n), size: n, closers: []func() error{closer}}, nil
}

// codeTooLarge is the service's code for an input over a size limit.
const codeTooLarge = "too_large"

// isZIP reports whether f starts with a ZIP signature: a local file header,
// the end of central directory record of an empty archive, or the marker of
// a spanned archive.
func isZIP(f io.ReaderAt) bool {
	var magic [4]byte
	n, _ := f.ReadAt(magic[:], 0)
	switch string(magic[:n]) {
	case "PK\x03\x04", "PK\x05\x06", "PK\x07\x08":
		return true
	}
	return false
}

// spool copies what openInput opens, standard input or a pipe, to a
// temporary file, and gives up when ctx is done: neither opening a FIFO nor
// reading a terminal or a pipe looks at the context itself.
func spool(ctx context.Context, openInput func() (io.ReadCloser, error), opts Options) (*os.File, error) {
	f, err := os.CreateTemp("", "qti-validator-stdin-*")
	if err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() {
		r, err := openInput()
		if err != nil {
			done <- err
			return
		}
		// Enough for the larger of a package and a document, and the one
		// byte more that tells either is too large.
		_, err = io.Copy(f, io.LimitReader(r, max(opts.MaxPackageSize, opts.MaxDocumentSize)+1))
		done <- errors.Join(err, r.Close())
	}()
	select {
	case err = <-done:
	case <-ctx.Done():
		err = ctx.Err()
	}
	if err != nil {
		_ = removeOnClose(f)()
		return nil, err
	}
	return f, nil
}

// zipFolder packs an unpacked package into a temporary ZIP, compressed, so
// that it gets the very checks and limits its ZIP gets: MAX_PACKAGE_SIZE
// applies to the ZIP, and the validator counts the entries against
// MAX_FILES and their sizes against MAX_FILE_SIZE and
// MAX_UNCOMPRESSED_SIZE. Hidden files and directories are left out, and
// symbolic links are not followed.
func zipFolder(ctx context.Context, dir string, opts Options) (*os.File, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	out, err := os.CreateTemp("", "qti-validator-package-*.zip")
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*os.File, error) {
		_ = removeOnClose(out)()
		return nil, err
	}
	written := &countingWriter{ctx: ctx, w: out, limit: opts.MaxPackageSize}
	zw := zip.NewWriter(written)
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != "." && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: p, Method: zip.Deflate})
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
	if err == nil {
		err = zw.Close()
	}
	if errors.Is(err, errPackageTooLarge) {
		return fail(&limitError{codeTooLarge, "package is larger than the configured MAX_PACKAGE_SIZE"})
	}
	if err != nil {
		return fail(err)
	}
	return out, nil
}

var errPackageTooLarge = errors.New("package is larger than MAX_PACKAGE_SIZE")

// countingWriter fails once more than limit bytes are written, or once ctx
// is done.
type countingWriter struct {
	ctx   context.Context //nolint:containedctx // the writer is the zipping's one place to stop
	w     io.Writer
	n     int64
	limit int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	c.n += int64(len(p))
	if c.n > c.limit {
		return 0, errPackageTooLarge
	}
	return c.w.Write(p)
}
