package qti

import "strings"

// Code identifies the kind of a finding. Codes are part of the API; they are
// the validator's own and do not expose library codes.
type Code string

// The codes of findings.
const (
	CodeInvalidXML          Code = "invalid_xml"
	CodeUnsupportedEncoding Code = "unsupported_encoding"
	CodeUnsupportedXML      Code = "unsupported_xml"
	CodeUnsupportedDocument Code = "unsupported_document"
	CodeValidation          Code = "validation"
	CodeSchematron          Code = "schematron"
	CodeUnsupportedVersion  Code = "unsupported_version"
	CodeVersionOverridden   Code = "version_overridden"
	CodeLimitExceeded       Code = "limit_exceeded"   // nested too deep, or another parser limit
	CodeWarningsOmitted     Code = "warnings_omitted" // the note that warnings were left out; a warning
	CodeFindingsOmitted     Code = "findings_omitted" // the note that findings of a package were left out; a warning
	CodeTooLarge            Code = "too_large"
	CodeTooComplex          Code = "too_complex" // validation stopped before it finished
	CodeInternal            Code = "internal"
	CodeInvalidZIP          Code = "invalid_zip"
	CodeUnsafePath          Code = "unsafe_path"
	CodeMissingManifest     Code = "missing_manifest"
	CodeTooManyFiles        Code = "too_many_files"
	CodeReference           Code = "reference"   // a reference that does not resolve in the package
	CodeValueType           Code = "value_type"  // a value or expression of the wrong type
	CodeNotChecked          Code = "not_checked" // content the validator could not check; a warning
)

// maxMessageBytes is about the longest message of a finding.
const maxMessageBytes = 4 << 10

// CutMessage cuts a message that quotes a very long value of a document, so
// that findings stay small whatever the document holds. The result does not
// keep the memory of the whole message.
func CutMessage(s string) string { return CutText(s, maxMessageBytes) }

// CutText cuts a text to about n bytes, not in the middle of a character.
func CutText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "…"
}

// Finding is one problem in a document or package.
type Finding struct {
	Code    Code
	File    string // entry in the package; empty for a single document
	Line    int
	Column  int
	Path    string // XPath of the element
	Rule    string // Schematron rule that fired: pattern id, and assertion id if any
	Source  string // file in the validators directory the finding came from
	Message string
}
