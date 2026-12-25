// Package schemastore serves the schemas and Schematron rules embedded at
// build time. It never touches the network: a schema without a local file is
// reported as missing.
//
// The schemas are fetched by cmd/fetchschemas, pinned by schemas/schemas.lock.
// Each file lives gzip-compressed under its URL host and path plus ".gz", so
// the absolute schemaLocation URLs in the XSDs map directly to files. The
// same command compiles the Schematron rules embedded in the XSDs, and the
// validator's own rules, to schemas/schematron.json.gz, and reads the names
// of the elements the QTI schemas declare to schemas/elements.json.gz.
package schemastore

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path"

	"qti3-validator/internal/lib/schematron"
	"qti3-validator/internal/lib/xmlenc"
	"qti3-validator/internal/lib/xsdelements"
)

//go:embed schemas/purl.imsglobal.org schemas/schematron.json.gz schemas/elements.json.gz
var embedded embed.FS

// RulesFile is the compiled Schematron rules, relative to the schema tree.
const RulesFile = "schematron.json.gz"

// ElementsFile is the element names of the QTI schemas, relative to the
// schema tree.
const ElementsFile = "elements.json.gz"

// Store reads schemas from a file system laid out as URL host and path.
type Store struct {
	fsys fs.FS
}

// Embedded returns the store of the embedded schemas.
func Embedded() Store {
	sub, err := fs.Sub(embedded, "schemas")
	if err != nil {
		panic(err) // the embed pattern guarantees the directory exists
	}
	return Store{fsys: sub}
}

// New returns a store over fsys, for tests.
func New(fsys fs.FS) Store { return Store{fsys: fsys} }

// FS returns the store's file system.
func (s Store) FS() fs.FS { return s.fsys }

// Has reports whether the schema at schemaURL is stored.
func (s Store) Has(schemaURL string) error {
	name, err := localPath(schemaURL)
	if err != nil {
		return err
	}
	if _, err := fs.Stat(s.fsys, name+".gz"); err != nil {
		return fmt.Errorf("schema %s is not embedded: %w", schemaURL, err)
	}
	return nil
}

// Open returns the schema at schemaURL as UTF-8. Schemas the XSD library
// cannot compile are served from overrides instead, or with edits.
func (s Store) Open(schemaURL string) (io.ReadCloser, error) {
	if override, ok := overrides[schemaURL]; ok {
		return io.NopCloser(bytes.NewReader([]byte(override))), nil
	}
	name, err := localPath(schemaURL)
	if err != nil {
		return nil, err
	}
	data, err := readUTF8(s.fsys, name+".gz")
	if err != nil {
		return nil, err
	}
	if data, err = applyEdits(data, edits[schemaURL]); err != nil {
		return nil, fmt.Errorf("edit %s: %w", schemaURL, err)
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

// SHA256 returns the checksum of the schema at schemaURL as it is stored, in
// hexadecimal: that of the file upstream serves, which schemas.lock pins.
// It reads the whole file, 30 ms for one of the QTI schemas.
func (s Store) SHA256(schemaURL string) (string, error) {
	name, err := localPath(schemaURL)
	if err != nil {
		return "", err
	}
	f, err := s.fsys.Open(name + ".gz")
	if err != nil {
		return "", err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	sum := sha256.New()
	if _, err := io.Copy(sum, zr); err != nil { //nolint:gosec // hashed as it is read, not kept
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// Rules returns the Schematron rules compiled at build time.
func (s Store) Rules() (*schematron.Compiled, error) {
	f, err := s.fsys.Open(RulesFile)
	if err != nil {
		return nil, fmt.Errorf("schematron rules: %w", err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("schematron rules: %w", err)
	}
	var compiled schematron.Compiled
	if err := json.NewDecoder(zr).Decode(&compiled); err != nil {
		return nil, fmt.Errorf("schematron rules: %w", err)
	}
	return &compiled, nil
}

// Elements returns the element names of the QTI schemas, read from them at
// build time.
func (s Store) Elements() (*xsdelements.Compiled, error) {
	f, err := s.fsys.Open(ElementsFile)
	if err != nil {
		return nil, fmt.Errorf("schema elements: %w", err)
	}
	defer f.Close()
	compiled, err := xsdelements.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("schema elements: %w", err)
	}
	return compiled, nil
}

// localPath maps https://host/path to host/path.
func localPath(schemaURL string) (string, error) {
	u, err := url.Parse(schemaURL)
	if err != nil {
		return "", err
	}
	if u.Scheme != "https" && u.Scheme != "http" || u.Host == "" {
		return "", fmt.Errorf("schema location %q is not an absolute URL", schemaURL)
	}
	name := path.Clean(u.Host + u.Path)
	if !fs.ValidPath(name) {
		return "", fmt.Errorf("schema location %q does not map to a local file", schemaURL)
	}
	return name, nil
}

// maxSizeHint is the largest size a gzip trailer is believed to state.
const maxSizeHint = 64 << 20

// readUTF8 reads a gzip-compressed schema file, transcoding UTF-16 to UTF-8.
// The XSD library accepts only UTF-8, and the upstream XInclude.xsd is UTF-16
// with a BOM. Transcoding at load time keeps the pinned files byte-identical
// to upstream.
func readUTF8(fsys fs.FS, name string) ([]byte, error) {
	compressed, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	// A gzip file ends with its uncompressed size. Room for all of it at
	// once saves growing the buffer, megabytes at a time for the largest
	// schemas; the size is a hint, and a wrong one only costs that again.
	var buf bytes.Buffer
	if n := len(compressed); n >= 4 {
		if size := binary.LittleEndian.Uint32(compressed[n-4:]); size <= maxSizeHint {
			buf.Grow(int(size) + bytes.MinRead)
		}
	}
	if _, err := buf.ReadFrom(zr); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	data, err := xmlenc.ToUTF8(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return data, nil
}
