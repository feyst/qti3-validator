package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"qti3-validator/internal/domain/qti"
)

// A report is written as json.Encoder writes it, to the byte, a field added
// to Report later included.
func TestWriteJSONIsWhatTheEncoderWrites(t *testing.T) {
	meta := Meta{Generator: "g <1>", InputName: "a&b\u2028.zip", Now: time.Now()}
	all := qti.PackageResult{Version: "3.0.1", Files: []qti.FileResult{
		{File: "ok.xml", Valid: true, Schema: "qti-assessment-item", Version: "3.0.1", Ran: qti.Checks{Schema: true}},
		{File: "skipped.xml", Valid: true, Skipped: true},
		{File: "bad.xml", Errors: []qti.Finding{
			{Code: qti.CodeInvalidXML, Message: "a \"quoted\" <tag> \xff"},
			{Code: qti.CodeValidation, Line: 2, Column: 3, Path: "/a/b[1]"},
			{Code: qti.CodeInternal},
			{Code: qti.CodeSchematron, Source: "own.sch"},
		}, Warnings: []qti.Finding{{Code: qti.CodeSchematron}, {Code: qti.CodeSchematron, Message: "é"}}},
	}}
	full, empty := ForPackage(all, meta), ForDocument(qti.DocumentResult{}, meta)
	for _, r := range []*Report{&full, &empty, {}} {
		var want, got bytes.Buffer
		if err := json.NewEncoder(&want).Encode(r); err != nil {
			t.Fatal(err)
		}
		if err := r.WriteJSON(&got); err != nil {
			t.Fatal(err)
		}
		if got.String() != want.String() {
			t.Errorf("got  %s\nwant %s", &got, &want)
		}
	}
	if err := full.WriteJSON(failingWriter{}); err == nil {
		t.Error("no error from a writer that fails")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }
