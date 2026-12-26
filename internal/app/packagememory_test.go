package app

import (
	"slices"
	"strings"
	"testing"

	"qti3-validator/internal/domain/qti"
)

// What is left out of a report does not change what the report says of a
// file: an exception stays one, and content that was not checked is said to
// be.
func TestPackageMemoryLeavesOutFindings(t *testing.T) {
	long := strings.Repeat("m", 4000)
	invalid := qti.Finding{Code: qti.CodeValidation, Message: long, Path: "/" + long}
	schematron := qti.Finding{Code: qti.CodeSchematron, Message: long}
	for _, tc := range []struct {
		name             string
		errors, warnings []qti.Finding
		want             []qti.Code
		omitted          int
	}{
		{"errors", []qti.Finding{invalid, invalid}, []qti.Finding{schematron}, []qti.Code{qti.CodeValidation}, 2},
		{"stopped", []qti.Finding{invalid, {Code: qti.CodeTooComplex}}, nil, []qti.Code{qti.CodeTooComplex}, 1},
		{"failed inside", []qti.Finding{invalid, {Code: qti.CodeInternal}}, nil, []qti.Code{qti.CodeInternal}, 1},
		{"not checked", nil, []qti.Finding{schematron, {Code: qti.CodeNotChecked}}, []qti.Code{qti.CodeNotChecked}, 1},
		{"one error", []qti.Finding{invalid}, nil, []qti.Code{qti.CodeValidation}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k := &packageMemory{findings: 100}
			fr := qti.FileResult{File: "a.xml", Errors: tc.errors, Warnings: tc.warnings}
			k.add(&fr)
			var got []qti.Code
			for _, f := range slices.Concat(fr.Errors, fr.Warnings) {
				got = append(got, f.Code)
				if len(f.Message)+len(f.Path) > 2*omittedTextBytes {
					t.Errorf("a finding of %d bytes stays", len(f.Message)+len(f.Path))
				}
			}
			if !slices.Equal(got, tc.want) || k.errors+k.warnings != tc.omitted {
				t.Errorf("got %v and %d left out, want %v and %d", got, k.errors+k.warnings, tc.want, tc.omitted)
			}
		})
	}
}

func TestPackageMemoryOfReferenceFindings(t *testing.T) {
	res := qti.PackageResult{Files: []qti.FileResult{
		{File: "a.xml", Valid: true},
		{File: "b.xml", Errors: []qti.Finding{{Code: qti.CodeValidation, Message: "m"}, {Code: qti.CodeValidation, Message: "n"}}},
	}}
	k := &packageMemory{findings: 100}
	k.add(&res.Files[1])
	to := newReferenceFindings(&res)
	for _, file := range []string{"a.xml", "a.xml", "b.xml"} {
		k.addReferenceFinding(to, qti.ReferenceFinding{Finding: qti.Finding{Code: qti.CodeReference, File: file, Message: "r"}})
	}
	if len(res.Files[0].Errors) != 1 || res.Files[0].Valid || len(res.Files[1].Errors) != 1 || res.Outcome != qti.OutcomeInvalid {
		t.Errorf("got %+v", res)
	}
	// b.xml has findings of both kinds left out, and counts once.
	if k.errors != 3 || len(k.files) != 2 {
		t.Errorf("got %d errors in %d files, want 3 in 2", k.errors, len(k.files))
	}
}

// An error about a file that was not validated, such as other XML that
// includes a missing file, is not lost when warnings took all the room.
func TestPackageMemoryKeepsAnErrorOfThePackage(t *testing.T) {
	res := qti.PackageResult{Files: []qti.FileResult{{File: "a.xml", Valid: true, Skipped: true}}}
	k := &packageMemory{}
	to := newReferenceFindings(&res)
	for range 3 {
		k.addReferenceFinding(to, qti.ReferenceFinding{Finding: qti.Finding{Code: qti.CodeReference, File: "a.xml", Message: "r"}})
	}
	if len(res.Errors) != 1 || res.Outcome != qti.OutcomeInvalid || k.errors != 2 {
		t.Errorf("got %+v and %d left out", res, k.errors)
	}
}

// A MAX_ERRORS of a million is no reason to refuse a small document.
func TestMemoryForPathsOfSmallDocument(t *testing.T) {
	doc := []byte(`<a><b c="1"/></a>`)
	if got := memoryForPaths(doc, qti.Limits{MaxErrors: 1_000_000}); got > 1000 {
		t.Errorf("got %d bytes", got)
	}
	list := []byte(`<a b="` + strings.Repeat("c ", 1000) + `"/>`)
	if got := memoryForPaths(list, qti.Limits{MaxErrors: 1_000_000}); got < 4*2*1000 {
		t.Errorf("a list of 1000 values: got %d bytes", got)
	}
	if got, want := memoryForPaths(doc, qti.Limits{MaxErrors: 10}), int64(4*len("/a/b")*10); got != want {
		t.Errorf("got %d bytes, want %d", got, want)
	}
}
