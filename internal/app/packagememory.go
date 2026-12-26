package app

import (
	"fmt"

	"qti3-validator/internal/domain/qti"
)

// packageKeepLimit is the most a package keeps in memory until its last
// document was read, half for its findings and half for its references. It is
// less where the service allows less (Memory.KeepLimit).
const packageKeepLimit = 16 << 20

// What a finding takes until the report is written, beside its message and
// path: the finding, its item in the report, and the slices they are in.
const findingBytes = 640

// Of a file whose findings are left out, the first error stays, with a
// message and a path of at most this length.
const omittedTextBytes = 512

// packageMemory counts what a package keeps in memory while its documents
// are validated one after the other: their findings and their references.
// The memory a document itself takes is given back before the next one, and
// this is not, so a package of many documents, each within its limits, could
// otherwise take any amount. The limits depend on the size of the service
// and never on what else it is doing, so a package always gets the same
// report.
type packageMemory struct {
	memory   Memory // nil when none is reserved
	names    map[string]bool
	half     int64 // the limit of the findings, and that of the references
	findings int64 // what the findings may still take
	refs     int64 // what the references may still take
	sinks    bool  // a sink ran full
	last     *qti.ReferenceSink
	// What was left out for lack of room.
	files, errors, warnings int
}

// newPackageMemory returns the count for a package with the files names.
func newPackageMemory(m Memory, names map[string]bool) *packageMemory {
	limit := int64(packageKeepLimit)
	if m != nil {
		limit = min(limit, m.KeepLimit())
	}
	return &packageMemory{memory: m, names: names, half: limit / 2, findings: limit / 2, refs: limit / 2}
}

// sink returns the sink for the references of a document.
func (k *packageMemory) sink(name string, maxFindings int) *qti.ReferenceSink {
	k.settle()
	k.last = &qti.ReferenceSink{Document: name, Files: k.names, MaxFindings: maxFindings, Room: &k.refs}
	return k.last
}

func (k *packageMemory) settle() {
	if k.last != nil {
		k.sinks = k.sinks || k.last.Full()
		k.last = nil
	}
}

// referencesFull reports whether the references of the package take more
// than it may keep.
func (k *packageMemory) referencesFull() bool {
	k.settle()
	return k.sinks
}

// add counts the findings of a file. When they do not fit any more, only the
// first error stays: the verdict on the file is the same without the others.
// It reports false when the service has no room for what the package keeps.
func (k *packageMemory) add(fr *qti.FileResult) bool {
	if size := findingsSize(fr.Errors) + findingsSize(fr.Warnings); size <= k.findings {
		k.findings -= size
	} else {
		k.omit(fr)
	}
	return k.reserve()
}

func (k *packageMemory) reserve() bool {
	return k.memory == nil || k.memory.Keep(2*k.half-k.findings-k.refs)
}

// omit leaves out the findings of a file but its first error. That one is
// not counted: there is one for a file at most, and it is small.
func (k *packageMemory) omit(fr *qti.FileResult) {
	k.files++
	k.warnings += len(fr.Warnings)
	fr.Warnings = nil
	if len(fr.Errors) == 0 {
		return
	}
	k.errors += len(fr.Errors) - 1
	first := fr.Errors[0]
	first.Message = qti.CutText(first.Message, omittedTextBytes)
	if len(first.Path) > omittedTextBytes {
		first.Path = "" // a part of a path is not a path
	}
	fr.Errors = []qti.Finding{first}
}

func findingsSize(findings []qti.Finding) int64 {
	size := int64(len(findings)) * findingBytes
	for i := range findings {
		size += int64(len(findings[i].Message) + len(findings[i].Path))
	}
	return size
}

// addReferenceFindings adds the findings of the reference checks to a
// package, as long as there is room. An error that is left out still counts
// for the verdict on its file.
func (k *packageMemory) addReferenceFindings(res *qti.PackageResult, findings []qti.ReferenceFinding) {
	hasError := map[string]bool{}
	for i := range res.Files {
		hasError[res.Files[i].File] = len(res.Files[i].Errors) > 0
	}
	omitted := map[string]bool{}
	fits := findings[:0:0]
	for _, f := range findings {
		size := int64(findingBytes + len(f.Message))
		switch {
		case size <= k.findings:
			k.findings -= size
		case !f.Warning && !hasError[f.File]:
			f.Message = qti.CutText(f.Message, omittedTextBytes) // its first error stays
		default:
			if f.Warning {
				k.warnings++
			} else {
				k.errors++
			}
			omitted[f.File] = true
			continue
		}
		hasError[f.File] = hasError[f.File] || !f.Warning
		fits = append(fits, f)
	}
	k.files += len(omitted)
	applyReferenceFindings(res, fits)
}

// note adds a warning to the package when findings were left out.
func (k *packageMemory) note(res *qti.PackageResult) {
	if k.errors+k.warnings == 0 {
		return
	}
	res.Warnings = append(res.Warnings, qti.Finding{Code: qti.CodeFindingsOmitted, Message: fmt.Sprintf(
		"%d errors and %d warnings in %d files were left out: the findings of the package take more than the %s that its report may take in memory. A file with errors still has at least one of them in the report.",
		k.errors, k.warnings, k.files, mebibytes(k.half))})
}
