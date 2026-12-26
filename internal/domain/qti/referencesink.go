package qti

import (
	"hash/fnv"
	"io"
)

// ReferenceSink collects what one document of a package refers to, as far as
// CheckReferences needs it. A document can hold hundreds of thousands of
// references, each of which takes ten times its bytes in memory, and those of
// all documents are kept until the last one was read. So a reference that
// resolves, and that no later check needs, is dropped at once, and of those
// that do not resolve only as many are kept as are reported. Of a file that a
// manifest lists in a reference that is dropped, its name is kept.
//
// What must be kept counts against Room, which the documents of a package
// share. When it runs out the sink is Full, and takes no more.
//
// The zero value keeps everything.
type ReferenceSink struct {
	// Document is the name of the document in the package.
	Document string
	// Files are the names of all files of the package; nil keeps every
	// reference, resolved or not.
	Files map[string]bool
	// MaxFindings is how many errors, and how many warnings, are reported
	// for the document.
	MaxFindings int
	// Room is how many bytes the references of the package may still take;
	// nil sets no limit.
	Room *int64

	// Refs is what was collected.
	Refs DocumentReferences

	full             bool
	errors, warnings int
	listed           map[string]bool // files a manifest reference was kept for, or that are in Refs.Listed
	dropped          map[uint64]bool // hashes of the files manifest references were dropped for
}

// maxDropped is for how many files dropped manifest references are counted
// once each. A resource and its file name the same one, and with more files
// than this that are missing the count includes both.
const maxDropped = 10_000

// dropManifestFile records that the reference to a file is dropped, and
// reports whether it is the first one to that file.
func (s *ReferenceSink) dropManifestFile(target string) bool {
	h := fnv.New64a()
	_, _ = io.WriteString(h, target)
	sum := h.Sum64()
	if s.dropped[sum] {
		return false
	}
	if s.dropped == nil {
		s.dropped = map[uint64]bool{}
	}
	if len(s.dropped) < maxDropped {
		s.dropped[sum] = true
	}
	// An href that is no valid URI reference may still name a file, which
	// is then listed (locate).
	if s.Files[target] && s.take(declaredBytes, target) {
		s.Refs.Listed = append(s.Refs.Listed, target)
		s.list(target)
	}
	return true
}

// What an entry of DocumentReferences takes, beside its strings: the entry,
// in a slice that grows by doubling, and what the checks make of it.
const (
	referenceBytes   = 256
	itemRefBytes     = 256
	variableRefBytes = 128
	declaredBytes    = 96
)

// Full reports that the references of the package take more than Room.
func (s *ReferenceSink) Full() bool { return s.full }

// take counts what an entry with the given strings takes against Room, and
// reports whether it fits.
func (s *ReferenceSink) take(n int, texts ...string) bool {
	if s.full {
		return false
	}
	if s.Room == nil {
		return true
	}
	for _, t := range texts {
		n += len(t)
	}
	if int64(n) > *s.Room {
		s.full = true
		return false
	}
	*s.Room -= int64(n)
	s.Refs.Bytes += int64(n)
	return true
}

// AddReference adds a reference, unless it needs no further look.
func (s *ReferenceSink) AddReference(ref Reference) {
	if s.full || s.Files != nil && !s.needed(ref) {
		return
	}
	if s.take(referenceBytes, ref.Href, ref.Fallback, ref.Within, ref.Element) {
		s.Refs.References = append(s.Refs.References, ref)
	}
}

func (s *ReferenceSink) list(target string) {
	if s.listed == nil {
		s.listed = map[string]bool{}
	}
	s.listed[target] = true
}

// needed reports whether CheckReferences needs a reference: it gives a
// finding that is reported, or what it refers to matters later on.
func (s *ReferenceSink) needed(ref Reference) bool {
	fails, warning := false, false
	probe := refChecker{files: s.Files, report: func(f ReferenceFinding) { fails, warning = true, f.Warning }}
	target := probe.checkOne(s.Document, ref)
	if ref.Kind == RefManifestFile {
		if s.listed[target] {
			return false // a resource and its file name the same one: once is enough
		}
	}
	if fails {
		count := &s.errors
		if warning {
			count = &s.warnings
		}
		if *count >= s.MaxFindings {
			if ref.Kind != RefManifestFile || s.dropManifestFile(target) {
				s.Refs.Omitted++
			}
			return false
		}
		*count++
	} else if ref.Kind == RefManifestFile && !s.Files[target] {
		return false // on another host
	}
	if ref.Kind == RefManifestFile {
		s.list(target)
		return true
	}
	// The target of an XInclude is a fragment, and the type of the target is
	// checked for a kind of reference that has one.
	return fails || ref.Include || rules[ref.Kind].schema != ""
}

// AddItemRef adds an item reference.
func (s *ReferenceSink) AddItemRef(r ItemRef) {
	if s.take(itemRefBytes, r.Identifier, r.Href) {
		s.Refs.ItemRefs = append(s.Refs.ItemRefs, r)
	}
}

// AddMapping adds a variable mapping of the last item reference.
func (s *ReferenceSink) AddMapping(m VariableMapping) {
	if n := len(s.Refs.ItemRefs); n > 0 && s.take(variableRefBytes, m.Source, m.Target) {
		last := &s.Refs.ItemRefs[n-1]
		last.Mappings = append(last.Mappings, m)
	}
}

// AddDefault adds a template default of the last item reference.
func (s *ReferenceSink) AddDefault(d TemplateDefault) {
	if n := len(s.Refs.ItemRefs); n > 0 && s.take(variableRefBytes, d.Template) {
		last := &s.Refs.ItemRefs[n-1]
		last.Defaults = append(last.Defaults, d)
	}
}

// AddVariableRef adds a reference to a variable of an item.
func (s *ReferenceSink) AddVariableRef(r VariableRef) {
	if s.take(variableRefBytes, r.Item, r.Variable) {
		s.Refs.VariableRefs = append(s.Refs.VariableRefs, r)
	}
}

// AddDeclared adds the identifier of a declared variable.
func (s *ReferenceSink) AddDeclared(identifier string) {
	if s.take(declaredBytes, identifier) {
		s.Refs.Declared = append(s.Refs.Declared, identifier)
	}
}

// AddTemplate adds the identifier of a declared template variable.
func (s *ReferenceSink) AddTemplate(identifier string) {
	if s.take(declaredBytes, identifier) {
		s.Refs.Templates = append(s.Refs.Templates, identifier)
	}
}
