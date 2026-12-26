package qti

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"sort"
	"strings"
)

// RefKind is what a reference in a package document points at.
type RefKind int

// The kinds of references.
const (
	RefManifestFile     RefKind = iota // a resource or file in the manifest
	RefItem                            // qti-assessment-item-ref: an item document
	RefSection                         // qti-assessment-section-ref: a section document
	RefStimulus                        // qti-assessment-stimulus-ref: a stimulus document
	RefAsset                           // media, a stylesheet or an included file
	RefTemplateLocation                // where a response processing template can be fetched
	RefModule                          // a PCI module; ".js" may be left out
	RefModuleConfig                    // a PCI module configuration
	RefCatalogFile                     // a file of a catalog card
)

// Reference is a reference from a document to another file in its package.
type Reference struct {
	Kind     RefKind
	Href     string // as written, relative to the document; for RefManifestFile with xml:base applied
	Fallback string // RefModule: the fallback-path, used when Href does not resolve
	Element  string // the element that holds it, for messages
	Include  bool   // an XInclude of XML: the file it names is a fragment of this document
	// Within is, for an Include, the path of the element the XInclude stands
	// in, from the root of the document: "/qti-assessment-item/qti-item-body".
	// An element outside the QTI namespace is in it as "{namespace}name".
	Within       string
	Line, Column int
}

// ItemRef is a qti-assessment-item-ref of a test or section.
type ItemRef struct {
	Identifier string
	Href       string
	// Simultaneous is whether the item ref is in a test part with
	// submission-mode simultaneous, in the document of the test itself.
	Simultaneous bool
	Line, Column int
	Mappings     []VariableMapping
	Defaults     []TemplateDefault
}

// VariableMapping is a qti-variable-mapping of an item ref: the test knows
// the variable Source of the item as Target.
type VariableMapping struct {
	Source, Target string
	Line, Column   int
}

// TemplateDefault is a qti-template-default of an item ref: the test sets
// the default of the item's template variable Template.
type TemplateDefault struct {
	Template     string
	Line, Column int
}

// VariableRef is a reference in a test to a variable of one of its items,
// written "ITEM.VARIABLE".
type VariableRef struct {
	Item, Variable string
	Line, Column   int
}

// DocumentReferences is what a package document refers to and declares.
type DocumentReferences struct {
	Root         string // the root element's local name
	References   []Reference
	ItemRefs     []ItemRef     // tests and sections
	VariableRefs []VariableRef // tests
	Adaptive     bool          // items: whether the item is adaptive
	Declared     []string      // items and tests: the identifiers of declared variables
	Templates    []string      // items: those of them that are template variables
	// Omitted is the number of references that do not resolve and that were
	// left out of References, beyond those that are reported.
	Omitted int
	// Listed are files of the package that a manifest lists in references
	// that were left out.
	Listed []string
	// Bytes is what all this counts for against ReferenceSink.Room.
	Bytes int64
}

// PackageDocument is a validated XML document of a package.
type PackageDocument struct {
	Schema string // its document type; empty when it is not a QTI document
	Refs   DocumentReferences
}

// PackageContents is what the reference checks need of a package: the names
// of all its files, and the references of its XML documents.
type PackageContents struct {
	Files     []string
	Documents map[string]PackageDocument // by file name
	// Unreadable are XML files that could not be read, because they are too
	// large or their entry is corrupt. A reference to one is not checked for
	// its document type: the file's own error already says what is wrong.
	Unreadable map[string]bool
}

// ReferenceFinding is a finding of the reference checks. File is the
// document the reference is in, or for an unlisted file that file.
type ReferenceFinding struct {
	Finding
	Warning bool
}

// The ids of the reference checks, as docs/additional-checks.md lists them.
const (
	CheckManifestFileExists     = "manifest-file-exists"
	CheckFileInManifest         = "file-in-manifest"
	CheckItemRefExists          = "item-ref-exists"
	CheckStimulusRefExists      = "stimulus-ref-exists"
	CheckAssetExists            = "asset-exists"
	CheckTemplateLocationExists = "template-location-exists"
	CheckPCIModuleExists        = "pci-module-exists"
	CheckCatalogFileExists      = "catalog-file-exists"
	CheckTestItemVariable       = "test-item-variable-declared"
	CheckItemRefVariable        = "item-ref-variable-declared"
	CheckAdaptiveSimultaneous   = "adaptive-item-simultaneous"
	CheckItemRefUnique          = "item-ref-identifier-unique"
	CheckSectionRefCycle        = "section-ref-cycle"
)

// builtinVariables are declared implicitly in every item.
var builtinVariables = map[string]bool{"numAttempts": true, "duration": true, "completionStatus": true}

// CheckReferences checks that every reference in a package resolves to a
// file of the package, of the right document type where that matters, that
// every file is listed in the manifest, that the item refs of a test and of
// the sections it includes have distinct identifiers, that no section of a
// test includes itself, and that a test and its item refs refer only to
// variables the items declare. References to other hosts (URLs with a
// scheme) are not checked.
//
// It gives each finding to report as it finds it: those of a package may
// take more memory together than the caller has for them. At most
// maxFindings errors and as many warnings are given for one file, and one
// more warning that says how many findings were left out; zero sets no
// limit. When ctx is done it stops with its error.
func CheckReferences(ctx context.Context, p PackageContents, maxFindings int, report func(ReferenceFinding)) error {
	c := refChecker{
		ctx: ctx, files: map[string]bool{}, p: p, maxFindings: maxFindings, report: report,
		declared: map[string]map[string]bool{}, templates: map[string]map[string]bool{},
	}
	for _, f := range p.Files {
		c.files[f] = true
	}
	names := make([]string, 0, len(p.Documents))
	for name := range p.Documents {
		names = append(names, name)
	}
	sort.Strings(names)
	listed := map[string]bool{}
	// Without a QTI 3 manifest, which the manifest's own validation reports,
	// nothing is listed, so the files are not reported one by one.
	hasManifest := p.Documents[ManifestName].Schema == SchemaManifest
	for _, name := range names {
		c.checkDocument(name, listed)
		c.checkItemRefs(name)
	}
	c.checkTests(names)
	if c.stopped() || ctx.Err() != nil {
		return ctx.Err()
	}
	if hasManifest {
		for _, f := range p.Documents[ManifestName].Refs.Listed {
			listed[f] = true
		}
		for _, f := range p.Files {
			if f != ManifestName && !listed[f] {
				c.add(f, 0, 0, CheckFileInManifest, true, "%s is in the package but not listed in %s.", f, ManifestName)
			}
		}
	}
	c.noteOmitted()
	return nil
}

type refChecker struct {
	ctx         context.Context //nolint:containedctx // of the one call of CheckReferences
	p           PackageContents
	files       map[string]bool
	maxFindings int // per file and severity; zero sets no limit
	report      func(ReferenceFinding)
	// counts are the findings of each file, those left out included.
	counts map[string]*findingCount
	steps  int
	done   bool // ctx is done

	// What the checks of tests work out for a document, kept as many tests
	// may include the same sections and items.
	sites       map[string][]itemSite
	sectionRefs map[string][]string
	declared    map[string]map[string]bool
	templates   map[string]map[string]bool
	inSection   map[string]sectionIdentifiers
}

// findingCount counts the findings of one file.
type findingCount struct{ errors, warnings, omitted int }

// stopped reports whether ctx is done. It is called for every step of the
// loops whose length a package decides, and looks once in many.
func (c *refChecker) stopped() bool {
	c.steps++
	if !c.done && c.steps%1024 == 1 && c.ctx != nil {
		c.done = c.ctx.Err() != nil
	}
	return c.done
}

// full reports whether no more errors are kept for a file.
func (c *refChecker) full(file string) bool {
	n := c.counts[file]
	return c.maxFindings > 0 && n != nil && n.errors >= c.maxFindings
}

// noteOmitted adds a warning to every file of which findings were left out,
// in documents that kept only the first of them (DocumentReferences.Omitted)
// or here.
func (c *refChecker) noteOmitted() {
	for name := range c.p.Documents {
		if omitted := c.p.Documents[name].Refs.Omitted; omitted > 0 {
			c.count(name).omitted += omitted
		}
	}
	names := make([]string, 0, len(c.counts))
	for name, n := range c.counts {
		if n.omitted > 0 {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		n := c.counts[name].omitted
		what := fmt.Sprintf("%d further findings of the reference checks were", n)
		if n == 1 {
			what = "1 further finding of the reference checks was"
		}
		c.report(ReferenceFinding{Warning: true, Finding: Finding{
			Code: CodeFindingsOmitted, File: name,
			Message: fmt.Sprintf("%s left out: only the first %d errors and the first %d warnings of a file are reported (MAX_ERRORS).", what, c.maxFindings, c.maxFindings),
		}})
	}
}

func (c *refChecker) count(file string) *findingCount {
	n := c.counts[file]
	if n == nil {
		if c.counts == nil {
			c.counts = map[string]*findingCount{}
		}
		n = &findingCount{}
		c.counts[file] = n
	}
	return n
}

// checkDocument checks the references of one document, and adds the files
// the manifest lists to listed.
func (c *refChecker) checkDocument(name string, listed map[string]bool) {
	checked := map[string]bool{} // manifest files, which a resource and its file both name
	for _, ref := range c.p.Documents[name].Refs.References {
		if c.stopped() {
			return
		}
		if ref.Kind == RefManifestFile {
			target, local, inside, _ := locate(name, ref.Href)
			if checked[target] {
				continue
			}
			checked[target] = true
			if local && inside {
				listed[target] = true
			}
		}
		c.checkOne(name, ref)
	}
}

// checkOne checks one reference of the document name, and returns the path
// of the file it refers to.
func (c *refChecker) checkOne(name string, ref Reference) string {
	target, local, inside, err := locate(name, ref.Href)
	if err != nil {
		r := rules[ref.Kind]
		c.add(name, ref.Line, ref.Column, r.check, r.warning,
			"%s refers to %q, which is not a valid URI reference: %v.", ref.Element, ref.Href, err)
		return target
	}
	c.check(name, ref, target, local, inside)
	return target
}

// locate is resolve, for an href that may be no valid URI reference: err
// then says why, and the target is the href as a path. The file is listed
// in the manifest, if not correctly: one finding is enough.
func locate(name, href string) (target string, local, inside bool, err error) {
	if err := invalidHref(href); err != nil {
		return path.Join(path.Dir(name), strings.TrimSpace(href)), true, true, err
	}
	target, local, inside = resolve(name, href)
	return target, local, inside, nil
}

// checkItemRefs checks the item refs in a document against their items: that
// their variable mappings and template defaults name variables of the item,
// and that an adaptive item is not in a test part where all responses are
// submitted at the end. An item ref that does not resolve to an item is
// reported by checkDocument.
func (c *refChecker) checkItemRefs(name string) {
	for _, ir := range c.p.Documents[name].Refs.ItemRefs {
		if c.stopped() {
			return
		}
		target, local, inside := resolve(name, ir.Href)
		doc := c.p.Documents[target]
		if !local || !inside || doc.Schema != "qti-assessment-item" {
			continue
		}
		if ir.Simultaneous && doc.Refs.Adaptive {
			c.add(name, ir.Line, ir.Column, CheckAdaptiveSimultaneous, true,
				"qti-assessment-item-ref %s refers to %s, which is adaptive, but its test part has submission-mode simultaneous, which allows one attempt.", ir.Identifier, target)
		}
		for _, m := range ir.Mappings {
			if c.stopped() {
				return
			}
			if !builtinVariables[m.Source] && !c.declares(target, m.Source) {
				c.add(name, m.Line, m.Column, CheckItemRefVariable, false,
					"qti-variable-mapping of %s maps variable %s, but %s declares no variable %s.", ir.Identifier, m.Source, target, m.Source)
			}
		}
		c.checkDefaults(name, ir, target)

	}
}

// checkDefaults checks that the template defaults of an item ref name
// template variables of its item, target.
func (c *refChecker) checkDefaults(name string, ir ItemRef, target string) {
	for _, d := range ir.Defaults {
		if c.stopped() {
			return
		}
		if !c.declaresTemplate(target, d.Template) {
			c.add(name, d.Line, d.Column, CheckItemRefVariable, false,
				"qti-template-default of %s sets template variable %s, but %s declares no template variable %s.", ir.Identifier, d.Template, target, d.Template)
		}
	}
}

func (c *refChecker) add(file string, line, col int, check string, warning bool, format string, args ...any) {
	n := c.count(file)
	kept := &n.errors
	if warning {
		kept = &n.warnings
	}
	if c.maxFindings > 0 && *kept >= c.maxFindings {
		n.omitted++
		return
	}
	*kept++
	c.report(ReferenceFinding{Warning: warning, Finding: Finding{
		Code: CodeReference, Rule: check, File: file, Line: line, Column: col, Message: CutMessage(fmt.Sprintf(format, args...)),
	}})
}

// rule is how one kind of reference is checked.
type rule struct {
	check   string
	warning bool
	schema  string // the document type the target must be; empty for any file
}

var rules = map[RefKind]rule{
	RefManifestFile:     {check: CheckManifestFileExists},
	RefItem:             {check: CheckItemRefExists, schema: "qti-assessment-item"},
	RefSection:          {check: CheckItemRefExists, schema: "qti-assessment-section"},
	RefStimulus:         {check: CheckStimulusRefExists, schema: "qti-assessment-stimulus"},
	RefAsset:            {check: CheckAssetExists},
	RefTemplateLocation: {check: CheckTemplateLocationExists, warning: true},
	RefModule:           {check: CheckPCIModuleExists},
	RefModuleConfig:     {check: CheckPCIModuleExists},
	RefCatalogFile:      {check: CheckCatalogFileExists},
}

func (c *refChecker) check(from string, ref Reference, target string, local, inside bool) {
	if !local {
		return
	}
	r := rules[ref.Kind]
	if !inside {
		c.add(from, ref.Line, ref.Column, r.check, r.warning, "%s refers to %q, which is outside the package.", ref.Element, ref.Href)
		return
	}
	if r.schema != "" && c.p.Unreadable[target] {
		return // the file could not be read; its own error says so
	}
	if !c.exists(ref.Kind, target) {
		if ref.Kind == RefModule && ref.Fallback != "" {
			if fb, local, inside := resolve(from, ref.Fallback); invalidHref(ref.Fallback) == nil && (!local || inside && c.exists(ref.Kind, fb)) {
				c.add(from, ref.Line, ref.Column, r.check, true,
					"%s: primary-path %q is not in the package; the fallback-path %q is used.", ref.Element, ref.Href, ref.Fallback)
				return
			}
			c.add(from, ref.Line, ref.Column, r.check, false,
				"%s: neither primary-path %q nor fallback-path %q is in the package.", ref.Element, ref.Href, ref.Fallback)
			return
		}
		c.add(from, ref.Line, ref.Column, r.check, r.warning, "%s refers to %q, which is not in the package.", ref.Element, ref.Href)
		return
	}
	if r.schema != "" && c.p.Documents != nil {
		doc := c.p.Documents[target]
		// An item may also be an LTI link, as the QTI 3 Implementation Guide
		// describes in "Package with a Test and Items with LTI resources".
		if ref.Kind == RefItem && doc.Refs.Root == "cartridge_basiclti_link" {
			return
		}
		if got := doc.Schema; got != r.schema {
			what := "not a QTI document"
			if got != "" {
				what = "a " + got
			}
			c.add(from, ref.Line, ref.Column, r.check, false, "%s refers to %q, which is %s, not a %s.", ref.Element, ref.Href, what, r.schema)
		}
	}
}

// exists reports whether a file is in the package; a PCI module may be
// named without its ".js".
func (c *refChecker) exists(kind RefKind, target string) bool {
	return c.files[target] || kind == RefModule && c.files[target+".js"]
}

// checkTests checks the item refs of each test and its "ITEM.VARIABLE"
// references. Item-ref identifiers are unique only within one test, so each
// test is checked against its own item refs: those in the test itself and in
// the sections it includes with qti-assessment-section-ref, however deeply
// nested. A section that includes itself, directly or through other
// sections, is reported as that (CheckSectionRefCycle), on the test too. The rules see one document at a time, so an identifier used in two
// of these documents is reported here; one used twice in one document is
// left to the rules (test-identifier-unique). Duplicates are reported on the
// test only: a section document is not a scope of its own, and the tests
// that include it report it. Its "ITEM.VARIABLE" references are checked
// against the item refs it can see itself.
func (c *refChecker) checkTests(names []string) {
	for _, name := range names {
		if c.stopped() {
			return
		}
		doc := c.p.Documents[name]
		vrs := doc.Refs.VariableRefs
		isTest := doc.Schema == "qti-assessment-test"
		if !isTest && len(vrs) == 0 {
			continue
		}
		found := c.testItems(name)
		if isTest {
			for _, d := range found.dups {
				c.add(name, 0, 0, CheckItemRefUnique, false,
					"qti-assessment-item-ref identifier %q is used in both %s (for %s) and %s (for %s) of test %s; item-ref identifiers must be unique within a test.",
					d.identifier, d.first.doc, d.first.target, d.second.doc, d.second.target, name)
			}
			for _, section := range found.repeated {
				c.checkRepeatedSection(name, section)
			}
			for _, cycle := range found.cycles {
				if c.full(name) {
					c.count(name).omitted++
					continue
				}
				c.add(name, 0, 0, CheckSectionRefCycle, false,
					"%s includes itself with qti-assessment-section-ref (%s) in test %s; a section cannot be a part of itself.",
					cycle[0], strings.Join(cycle, " includes "), name)
			}
		}
		c.checkVariables(name, vrs, found)
	}
}

// checkRepeatedSection reports a section document that a test includes more
// than once: each of its item refs, and of the sections it includes, is
// then in the test more than once.
func (c *refChecker) checkRepeatedSection(test, section string) {
	if c.full(test) {
		c.count(test).omitted++
		return
	}
	in, ok := c.inSection[section]
	if !ok {
		if identifiers := c.testItems(section).identifiers; len(identifiers) > 0 {
			in = sectionIdentifiers{first: identifiers[0], n: len(identifiers)}
		}
		if c.inSection == nil {
			c.inSection = map[string]sectionIdentifiers{}
		}
		c.inSection[section] = in
	}
	if in.n == 0 {
		return
	}
	more := ""
	if n := in.n - 1; n == 1 {
		more = " and 1 other"
	} else if n > 1 {
		more = fmt.Sprintf(" and %d others", n)
	}
	c.add(test, 0, 0, CheckItemRefUnique, false,
		"%s is included more than once in test %s, which puts its qti-assessment-item-ref identifiers (%q%s) in the test more than once; item-ref identifiers must be unique within a test.",
		section, test, in.first, more)
}

// sectionIdentifiers are the item-ref identifiers of a section and the
// sections it includes: the first, and how many there are.
type sectionIdentifiers struct {
	first string
	n     int
}

// declares reports whether an item or a test declares a variable.
func (c *refChecker) declares(file, variable string) bool {
	return inSet(c.declared, file, c.p.Documents[file].Refs.Declared, variable)
}

// declaresTemplate reports whether an item declares a template variable.
func (c *refChecker) declaresTemplate(file, variable string) bool {
	return inSet(c.templates, file, c.p.Documents[file].Refs.Templates, variable)
}

// inSet reports whether variable is among those a file declares, of which it
// keeps a set in sets.
func inSet(sets map[string]map[string]bool, file string, declared []string, variable string) bool {
	set, ok := sets[file]
	if !ok {
		set = make(map[string]bool, len(declared))
		for _, name := range declared {
			set[name] = true
		}
		sets[file] = set
	}
	return set[variable]
}

// checkVariables checks the "ITEM.VARIABLE" references of a test against the
// variables its items declare, and the names their item refs map these to.
func (c *refChecker) checkVariables(test string, vrs []VariableRef, found testItemRefs) {
	for _, vr := range vrs {
		if c.stopped() {
			return
		}
		if c.declares(test, vr.Item+"."+vr.Variable) {
			continue // an outcome of the test itself, with a dot in its name
		}
		file := found.items[vr.Item]
		doc, ok := c.p.Documents[file]
		if file == "" || !ok || doc.Schema != "qti-assessment-item" || builtinVariables[vr.Variable] {
			// Not an item, an item reference that does not resolve
			// (reported above), or an identifier that names different
			// items in the test and its sections (not unique, so which
			// item is meant is unknown).
			continue
		}
		if !c.declares(file, vr.Variable) && !found.mapped[mappedVariable{vr.Item, vr.Variable}] {
			c.add(test, vr.Line, vr.Column, CheckTestItemVariable, false,
				"qti-variable refers to %s.%s, but %s declares no variable %s.", vr.Item, vr.Variable, file, vr.Variable)
		}
	}
}

// itemRefSite is where an item ref is, and the item file it refers to.
type itemRefSite struct{ doc, target string }

// duplicateItemRef is an item-ref identifier used in two documents of a test.
type duplicateItemRef struct {
	identifier    string
	first, second itemRefSite
}

// mappedVariable is a name a qti-variable-mapping gives a variable of an
// item: the identifier of the item ref and that name.
type mappedVariable struct{ item, variable string }

// testItemRefs collects the item refs of a test and its sections.
type testItemRefs struct {
	// items maps an identifier to the item file it refers to, or to "" when
	// it refers to different files.
	items map[string]string
	// mapped are the names the item refs map variables of their items to.
	mapped map[mappedVariable]bool
	// identifiers are the identifiers, once each, in the order they were
	// found.
	identifiers []string
	first       map[string]itemRefSite
	// dups are the identifiers used in more than one document, once each,
	// in the order they were found.
	dups     []duplicateItemRef
	reported map[string]bool
	// repeated are the section documents that are included more than once,
	// once each, in the order they were found. A section that includes
	// itself is not among them for that.
	repeated []string
	// cycles are the section documents that include themselves, directly or
	// through other sections, once each: the documents from the section to
	// itself, in the order they include each other. Those beyond the ones
	// that are reported are nil.
	cycles [][]string
}

func (r *testItemRefs) add(identifier string, site itemRefSite) {
	if prev, ok := r.first[identifier]; !ok {
		r.first[identifier] = site
		r.identifiers = append(r.identifiers, identifier)
	} else if prev.doc != site.doc && !r.reported[identifier] {
		r.reported[identifier] = true
		r.dups = append(r.dups, duplicateItemRef{identifier: identifier, first: prev, second: site})
	}
	target := site.target
	if prev, ok := r.items[identifier]; ok && prev != target {
		target = ""
	}
	r.items[identifier] = target
}

// testItems collects the item refs of a test, or of a section: those of the
// document itself and of the section documents it includes. It maps their
// identifiers to the item files they refer to, an identifier that refers to
// different files to "", and finds the identifiers used in more than one of
// these documents, the sections included more than once, and the sections
// that include themselves.
func (c *refChecker) testItems(test string) testItemRefs {
	found := testItemRefs{items: map[string]string{}, mapped: map[mappedVariable]bool{}, first: map[string]itemRefSite{}, reported: map[string]bool{}}
	// A document in the queue comes with the documents that include it,
	// from test down. One that is among them includes itself, which is not
	// being included more than once: sectionCycles finds those.
	type inclusion struct {
		doc string
		by  *inclusion
	}
	includesItself := func(in *inclusion) bool {
		for by := in.by; by != nil; by = by.by {
			if by.doc == in.doc {
				return true
			}
		}
		return false
	}
	visits := map[string]int{}
	queue := []*inclusion{{doc: test}}
	for len(queue) > 0 {
		in := queue[0]
		queue = queue[1:]
		doc := in.doc
		if c.stopped() {
			return found
		}
		if includesItself(in) {
			continue
		}
		visits[doc]++
		if visits[doc] == 2 {
			found.repeated = append(found.repeated, doc)
		}
		if visits[doc] > 1 {
			continue
		}
		for _, site := range c.itemSites(doc) {
			if c.stopped() {
				return found
			}
			found.add(site.identifier, itemRefSite{doc: doc, target: site.target})
			for _, m := range site.mappings {
				found.mapped[mappedVariable{site.identifier, m.Target}] = true
			}
		}
		for _, target := range c.sections(doc) {
			queue = append(queue, &inclusion{doc: target, by: in})
		}
	}
	found.cycles = c.sectionCycles(test)
	return found
}

// itemSite is an item ref of a document, and the item file it refers to.
type itemSite struct {
	identifier, target string
	mappings           []VariableMapping
}

// itemSites returns the item refs of a document that refer to a path in the
// package.
func (c *refChecker) itemSites(doc string) []itemSite {
	if out, ok := c.sites[doc]; ok {
		return out
	}
	var out []itemSite
	for _, ir := range c.p.Documents[doc].Refs.ItemRefs {
		if target, local, inside := resolve(doc, ir.Href); local && inside {
			out = append(out, itemSite{ir.Identifier, target, ir.Mappings})
		}
	}
	if c.sites == nil {
		c.sites = map[string][]itemSite{}
	}
	c.sites[doc] = out
	return out
}

// sections returns the section documents that a test or section includes
// with qti-assessment-section-ref, in the order of its references.
func (c *refChecker) sections(doc string) []string {
	if out, ok := c.sectionRefs[doc]; ok {
		return out
	}
	var out []string
	for _, ref := range c.p.Documents[doc].Refs.References {
		if ref.Kind != RefSection {
			continue
		}
		if target, local, inside := resolve(doc, ref.Href); local && inside && c.p.Documents[target].Schema == "qti-assessment-section" {
			out = append(out, target)
		}
	}
	if c.sectionRefs == nil {
		c.sectionRefs = map[string][]string{}
	}
	c.sectionRefs[doc] = out
	return out
}

// sectionCycles finds the section documents, among those a test or section
// includes, that include themselves. Each comes once, as the documents from
// the section back to itself.
func (c *refChecker) sectionCycles(start string) [][]string {
	const open, done = 1, 2
	var (
		cycles [][]string
		within []string // the documents being visited, each including the next
		state  = map[string]int{}
		closed = map[string]bool{}
		visit  func(doc string)
	)
	visit = func(doc string) {
		state[doc] = open
		within = append(within, doc)
		for _, target := range c.sections(doc) {
			switch state[target] {
			case open:
				if !closed[target] {
					closed[target] = true
					var cycle []string
					if c.maxFindings == 0 || len(cycles) < c.maxFindings {
						cycle = append(slices.Clone(within[slices.Index(within, target):]), target)
					}
					cycles = append(cycles, cycle)
				}
			case done:
			default:
				visit(target)
			}
		}
		within = within[:len(within)-1]
		state[doc] = done
	}
	visit(start)
	return cycles
}

// resolve resolves href against the document it is in. local is false for a
// reference to another host, a fragment or a data URI, and for an href that
// is not a valid URI reference, which CheckReferences reports as such;
// inside is false when the path leaves the package.
func resolve(doc, href string) (target string, local, inside bool) {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") {
		return "", false, false
	}
	u, err := url.Parse(href)
	if err != nil {
		return "", false, false
	}
	if u.Scheme != "" || u.Host != "" {
		return "", false, false
	}
	p := path.Join(path.Dir(doc), u.Path)
	if p == ".." || strings.HasPrefix(p, "../") || strings.HasPrefix(u.Path, "/") {
		return p, true, false
	}
	return p, true, true
}

// invalidHref returns why an href is not a valid URI reference, such as a
// "%" that does not start an escape, or nil when it is one.
func invalidHref(href string) error {
	_, err := url.Parse(strings.TrimSpace(href))
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err
	}
	return err
}
