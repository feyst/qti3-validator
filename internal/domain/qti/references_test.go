package qti

import (
	"fmt"
	"slices"
	"testing"
)

func TestValidValue(t *testing.T) {
	for _, tc := range []struct {
		base  BaseType
		value string
		valid bool
	}{
		{Identifier, "choice_A-1.x", true},
		{Identifier, "1", false},
		{Identifier, "a b", false},
		{Boolean, "true", true},
		{Boolean, "yes", false},
		{Integer, "-12", true},
		{Integer, "1.5", false},
		{Float, "1.5e3", true},
		{Float, "INF", true},
		{Float, "0x10", false},
		{Float, "1,5", false},
		{Point, "10 20", true},
		{Point, "10", false},
		{DirectedPair, "A B", true},
		{Pair, "A", false},
		{String, "anything", true},
		{Integer, "  ", true}, // empty is NULL
	} {
		if got := ValidValue(tc.base, tc.value); got != tc.valid {
			t.Errorf("ValidValue(%s, %q) = %v", tc.base, tc.value, got)
		}
	}
}

func ref(kind RefKind, href string) Reference {
	return Reference{Kind: kind, Href: href, Element: "e", Line: 3}
}

// checkAll checks the references of a package without a limit.
func checkAll(t *testing.T, p PackageContents) []ReferenceFinding {
	t.Helper()
	return checkUpTo(t, p, 0)
}

func checkUpTo(t *testing.T, p PackageContents, maxFindings int) []ReferenceFinding {
	t.Helper()
	var findings []ReferenceFinding
	err := CheckReferences(t.Context(), p, maxFindings, func(f ReferenceFinding) { findings = append(findings, f) })
	if err != nil {
		t.Fatal(err)
	}
	return findings
}

func checks(findings []ReferenceFinding) []string {
	var out []string
	for _, f := range findings {
		s := f.File + " " + f.Rule
		if f.Warning {
			s += " warning"
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func TestCheckReferences(t *testing.T) {
	p := PackageContents{
		Files: []string{ManifestName, "test.xml", "items/a.xml", "items/img/x.png", "items/lti.xml", "stimuli/s.xml", "modules/m.js", "stray.txt"},
		Documents: map[string]PackageDocument{
			ManifestName: {Schema: "imscp-manifest", Refs: DocumentReferences{References: []Reference{
				ref(RefManifestFile, "test.xml"), ref(RefManifestFile, "items/a.xml"), ref(RefManifestFile, "items/img/x.png"),
				ref(RefManifestFile, "items/lti.xml"), ref(RefManifestFile, "stimuli/s.xml"), ref(RefManifestFile, "modules/m.js"),
				ref(RefManifestFile, "missing.xml"),
			}}},
			"test.xml": {Schema: "qti-assessment-test", Refs: DocumentReferences{
				References: []Reference{ref(RefItem, "items/a.xml"), ref(RefItem, "items/lti.xml"), ref(RefItem, "stimuli/s.xml"), ref(RefItem, "items/gone.xml")},
				ItemRefs:   []ItemRef{{Identifier: "A", Href: "items/a.xml"}},
				VariableRefs: []VariableRef{
					{Item: "A", Variable: "SCORE"}, {Item: "A", Variable: "duration"}, {Item: "A", Variable: "NOPE"}, {Item: "SECTION", Variable: "duration"},
				},
			}},
			"items/a.xml": {Schema: "qti-assessment-item", Refs: DocumentReferences{
				Declared: []string{"RESPONSE", "SCORE"},
				References: []Reference{
					ref(RefAsset, "img/x.png"), ref(RefAsset, "img/y.png"), ref(RefAsset, "https://example.org/z.png"),
					ref(RefAsset, "../../outside.png"), ref(RefStimulus, "../stimuli/s.xml"),
					{Kind: RefModule, Href: "../modules/mXX.js", Fallback: "../modules/m.js", Element: "e"},
					{Kind: RefModule, Href: "../modules/m"},
					{Kind: RefModule, Href: "../modules/p", Fallback: "../modules/q"},
					ref(RefTemplateLocation, "rp.xml"),
				},
			}},
			"items/lti.xml": {Refs: DocumentReferences{Root: "cartridge_basiclti_link"}},
			"stimuli/s.xml": {Schema: "qti-assessment-stimulus"},
		},
	}
	got := checks(checkAll(t, p))
	want := []string{
		"imsmanifest.xml manifest-file-exists",
		"items/a.xml asset-exists",                     // img/y.png
		"items/a.xml asset-exists",                     // outside the package
		"items/a.xml pci-module-exists",                // neither path
		"items/a.xml pci-module-exists warning",        // fallback used
		"items/a.xml template-location-exists warning", // rp.xml
		"stray.txt file-in-manifest warning",
		"test.xml item-ref-exists", // items/gone.xml
		"test.xml item-ref-exists", // a stimulus, not an item
		"test.xml test-item-variable-declared",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

// A variable mapping and a template default of an item ref name variables of
// its item, and the test may use the name a variable is mapped to. An
// adaptive item does not belong in a part with simultaneous submission.
func TestItemRefsAgainstItems(t *testing.T) {
	p := PackageContents{
		Files: []string{"test.xml", "a.xml"},
		Documents: map[string]PackageDocument{
			"a.xml": {Schema: "qti-assessment-item", Refs: DocumentReferences{Adaptive: true, Declared: []string{"GRADE", "T"}, Templates: []string{"T"}}},
			"test.xml": {Schema: "qti-assessment-test", Refs: DocumentReferences{
				Declared:   []string{"B.OWN"},
				References: []Reference{ref(RefItem, "a.xml")},
				ItemRefs: []ItemRef{
					{
						Identifier: "A", Href: "a.xml",
						Mappings: []VariableMapping{{Source: "GRADE", Target: "SCORE"}, {Source: "duration", Target: "TIME"}, {Source: "NONE", Target: "X", Line: 7}},
						Defaults: []TemplateDefault{{Template: "T"}, {Template: "GRADE", Line: 8}, {Template: "NONE", Line: 9}},
					},
					{Identifier: "B", Href: "a.xml", Simultaneous: true, Line: 10},
					{Identifier: "C", Href: "https://example.org/c.xml", Mappings: []VariableMapping{{Source: "NONE", Target: "X"}}},
				},
				VariableRefs: []VariableRef{
					{Item: "A", Variable: "SCORE"},
					{Item: "A", Variable: "TIME"},
					{Item: "A", Variable: "GRADE"},
					{Item: "B", Variable: "SCORE", Line: 12}, // mapped for A only
					{Item: "B", Variable: "OWN"},             // an outcome of the test itself
				},
			}},
		},
	}
	var got []string
	for _, f := range checkAll(t, p) {
		got = append(got, fmt.Sprintf("%s %d", f.Rule, f.Line))
	}
	want := []string{"item-ref-variable-declared 7", "item-ref-variable-declared 8", "item-ref-variable-declared 9", "adaptive-item-simultaneous 10", "test-item-variable-declared 12"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// Item-ref identifiers are unique only within a test: two tests that both
// call their item I1 are each checked against their own item, including
// items of the sections a test includes.
func TestCheckVariablesPerTest(t *testing.T) {
	item := func(declared ...string) PackageDocument {
		return PackageDocument{Schema: "qti-assessment-item", Refs: DocumentReferences{Declared: declared}}
	}
	test := func(href string, vars ...VariableRef) PackageDocument {
		return PackageDocument{Schema: "qti-assessment-test", Refs: DocumentReferences{
			References:   []Reference{ref(RefItem, href)},
			ItemRefs:     []ItemRef{{Identifier: "I1", Href: href}},
			VariableRefs: vars,
		}}
	}
	p := PackageContents{
		Files: []string{"a/test.xml", "a/item.xml", "b/test.xml", "b/item.xml", "c/test.xml", "c/section.xml", "c/sub.xml", "c/item.xml"},
		Documents: map[string]PackageDocument{
			"a/test.xml": test("item.xml", VariableRef{Item: "I1", Variable: "SCORE_A"}, VariableRef{Item: "I1", Variable: "SCORE_B"}),
			"a/item.xml": item("SCORE_A"),
			"b/test.xml": test("item.xml", VariableRef{Item: "I1", Variable: "SCORE_B"}, VariableRef{Item: "I1", Variable: "SCORE_A"}),
			"b/item.xml": item("SCORE_B"),
			// c/test.xml has no item refs of its own: its item is in a
			// section it includes, which includes another section.
			"c/test.xml": {Schema: "qti-assessment-test", Refs: DocumentReferences{
				References:   []Reference{ref(RefSection, "section.xml")},
				VariableRefs: []VariableRef{{Item: "C1", Variable: "SCORE_C"}, {Item: "C1", Variable: "NOPE"}},
			}},
			"c/section.xml": {Schema: "qti-assessment-section", Refs: DocumentReferences{References: []Reference{ref(RefSection, "sub.xml")}}},
			"c/sub.xml": {Schema: "qti-assessment-section", Refs: DocumentReferences{
				References: []Reference{ref(RefItem, "item.xml")},
				ItemRefs:   []ItemRef{{Identifier: "C1", Href: "item.xml"}},
			}},
			"c/item.xml": item("SCORE_C"),
		},
	}
	var got []string
	for _, f := range checkAll(t, p) {
		if f.Rule == CheckTestItemVariable {
			got = append(got, f.File+": "+f.Message)
		}
	}
	slices.Sort(got)
	want := []string{
		"a/test.xml: qti-variable refers to I1.SCORE_B, but a/item.xml declares no variable SCORE_B.",
		"b/test.xml: qti-variable refers to I1.SCORE_A, but b/item.xml declares no variable SCORE_A.",
		"c/test.xml: qti-variable refers to C1.NOPE, but c/item.xml declares no variable NOPE.",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

// An item-ref identifier used in two documents of one test, the test and a
// section it includes or two such sections, is reported on the test once;
// the rules see one document at a time and cannot. One used twice in one
// document is left to the rules, and two tests may share an identifier.
func TestItemRefIdentifierUniqueAcrossDocuments(t *testing.T) {
	item := PackageDocument{Schema: "qti-assessment-item", Refs: DocumentReferences{Declared: []string{"SCORE"}}}
	section := func(sections []string, items ...ItemRef) PackageDocument {
		d := PackageDocument{Schema: "qti-assessment-section", Refs: DocumentReferences{ItemRefs: items}}
		for _, s := range sections {
			d.Refs.References = append(d.Refs.References, ref(RefSection, s))
		}
		for _, ir := range items {
			d.Refs.References = append(d.Refs.References, ref(RefItem, ir.Href))
		}
		return d
	}
	test := func(sections []string, items ...ItemRef) PackageDocument {
		d := section(sections, items...)
		d.Schema = "qti-assessment-test"
		return d
	}
	p := PackageContents{
		Files: []string{
			"a/test.xml", "a/s1.xml", "a/i1.xml", "a/i2.xml",
			"b/test.xml", "b/s1.xml", "b/s2.xml", "b/i1.xml",
			"c/test.xml", "c/i1.xml", "c/i2.xml",
			"d/test.xml", "d/i1.xml",
		},
		Documents: map[string]PackageDocument{
			// The test and its section use I1 for different items, and the
			// section uses I2 twice (left to the rules).
			"a/test.xml": func() PackageDocument {
				d := test([]string{"s1.xml"}, ItemRef{Identifier: "I1", Href: "i1.xml"})
				d.Refs.VariableRefs = []VariableRef{{Item: "I1", Variable: "NOPE"}}
				return d
			}(),
			"a/s1.xml": section(nil, ItemRef{Identifier: "I1", Href: "i2.xml"}, ItemRef{Identifier: "I2", Href: "i1.xml"}, ItemRef{Identifier: "I2", Href: "i2.xml"}),
			"a/i1.xml": item, "a/i2.xml": item,
			// Two sections use I1 for the same item, three times in all.
			"b/test.xml": test([]string{"s1.xml", "s2.xml"}),
			"b/s1.xml":   section(nil, ItemRef{Identifier: "I1", Href: "i1.xml"}),
			"b/s2.xml":   section(nil, ItemRef{Identifier: "I1", Href: "i1.xml"}, ItemRef{Identifier: "I1", Href: "i1.xml"}),
			"b/i1.xml":   item,
			// One document: left to the rules.
			"c/test.xml": test(nil, ItemRef{Identifier: "I1", Href: "i1.xml"}, ItemRef{Identifier: "I1", Href: "i2.xml"}),
			"c/i1.xml":   item, "c/i2.xml": item,
			// Another test with I1: not a duplicate.
			"d/test.xml": test(nil, ItemRef{Identifier: "I1", Href: "i1.xml"}),
			"d/i1.xml":   item,
		},
	}
	var got []string
	for _, f := range checkAll(t, p) {
		if f.Warning {
			t.Errorf("warning: %+v", f)
		}
		got = append(got, f.File+" "+f.Rule+": "+f.Message)
	}
	slices.Sort(got)
	want := []string{
		`a/test.xml item-ref-identifier-unique: qti-assessment-item-ref identifier "I1" is used in both a/test.xml (for a/i1.xml) and a/s1.xml (for a/i2.xml) of test a/test.xml; item-ref identifiers must be unique within a test.`,
		`b/test.xml item-ref-identifier-unique: qti-assessment-item-ref identifier "I1" is used in both b/s1.xml (for b/i1.xml) and b/s2.xml (for b/i1.xml) of test b/test.xml; item-ref identifiers must be unique within a test.`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

// Duplicate item-ref identifiers are reported on tests only: a section that
// has a variable reference is not a test, and is not reported as one.
func TestItemRefIdentifierUniqueNotOnSections(t *testing.T) {
	item := PackageDocument{Schema: "qti-assessment-item", Refs: DocumentReferences{Declared: []string{"SCORE"}}}
	p := PackageContents{
		Files: []string{"test.xml", "s0.xml", "s1.xml", "i1.xml"},
		Documents: map[string]PackageDocument{
			"test.xml": {Schema: "qti-assessment-test", Refs: DocumentReferences{References: []Reference{ref(RefSection, "s0.xml")}}},
			"s0.xml": {Schema: "qti-assessment-section", Refs: DocumentReferences{
				ItemRefs:   []ItemRef{{Identifier: "I1", Href: "i1.xml"}},
				References: []Reference{ref(RefSection, "s1.xml")},
				// One that resolves, and one that does not: the variable
				// check of a section stays.
				VariableRefs: []VariableRef{{Item: "I1", Variable: "SCORE"}, {Item: "I1", Variable: "NOPE"}},
			}},
			"s1.xml": {Schema: "qti-assessment-section", Refs: DocumentReferences{ItemRefs: []ItemRef{{Identifier: "I1", Href: "i1.xml"}}}},
			"i1.xml": item,
		},
	}
	want := []string{"s0.xml " + CheckTestItemVariable, "test.xml " + CheckItemRefUnique}
	if got := checks(checkAll(t, p)); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// A section document that a test includes twice puts its item refs, and
// those of the sections it includes, in the test twice.
func TestItemRefIdentifierUniqueSectionIncludedTwice(t *testing.T) {
	item := PackageDocument{Schema: "qti-assessment-item"}
	section := func(refs []Reference, items ...ItemRef) PackageDocument {
		return PackageDocument{Schema: "qti-assessment-section", Refs: DocumentReferences{ItemRefs: items, References: refs}}
	}
	for _, tc := range []struct {
		name string
		docs map[string]PackageDocument
		want []string
	}{
		{"twice by the test", map[string]PackageDocument{
			"test.xml": {Schema: "qti-assessment-test", Refs: DocumentReferences{References: []Reference{ref(RefSection, "s1.xml"), ref(RefSection, "s1.xml")}}},
			"s1.xml":   section(nil, ItemRef{Identifier: "I1", Href: "i1.xml"}),
		}, []string{`test.xml: s1.xml is included more than once in test test.xml, which puts its qti-assessment-item-ref identifiers ("I1") in the test more than once; item-ref identifiers must be unique within a test.`}},
		{"by the test and by a section, with item refs in a nested section", map[string]PackageDocument{
			"test.xml": {Schema: "qti-assessment-test", Refs: DocumentReferences{References: []Reference{ref(RefSection, "s0.xml"), ref(RefSection, "s1.xml")}}},
			"s0.xml":   section([]Reference{ref(RefSection, "s1.xml")}),
			"s1.xml":   section([]Reference{ref(RefSection, "s2.xml")}, ItemRef{Identifier: "I1", Href: "i1.xml"}),
			"s2.xml":   section(nil, ItemRef{Identifier: "I2", Href: "i1.xml"}, ItemRef{Identifier: "I3", Href: "i1.xml"}),
		}, []string{`test.xml: s1.xml is included more than once in test test.xml, which puts its qti-assessment-item-ref identifiers ("I1" and 2 others) in the test more than once; item-ref identifiers must be unique within a test.`}},
		{"a section without item refs", map[string]PackageDocument{
			"test.xml": {Schema: "qti-assessment-test", Refs: DocumentReferences{References: []Reference{ref(RefSection, "s1.xml"), ref(RefSection, "s1.xml")}}},
			"s1.xml":   section(nil),
		}, nil},
		{"once", map[string]PackageDocument{
			"test.xml": {Schema: "qti-assessment-test", Refs: DocumentReferences{References: []Reference{ref(RefSection, "s1.xml")}}},
			"s1.xml":   section(nil, ItemRef{Identifier: "I1", Href: "i1.xml"}),
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := PackageContents{Files: []string{"i1.xml"}, Documents: tc.docs}
			tc.docs["i1.xml"] = item
			for name := range tc.docs {
				if name != "i1.xml" {
					p.Files = append(p.Files, name)
				}
			}
			var got []string
			for _, f := range checkAll(t, p) {
				if f.Rule != CheckItemRefUnique || f.Warning {
					t.Errorf("unexpected: %+v", f)
				}
				got = append(got, f.File+": "+f.Message)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

// A section that includes itself, directly or through other sections, is
// reported as that, and not as a section included more than once.
func TestSectionRefCycle(t *testing.T) {
	section := func(sections ...string) PackageDocument {
		d := PackageDocument{Schema: "qti-assessment-section", Refs: DocumentReferences{ItemRefs: []ItemRef{{Identifier: "I-" + sections[0], Href: "i1.xml"}}}}
		for _, s := range sections {
			d.Refs.References = append(d.Refs.References, ref(RefSection, s))
		}
		return d
	}
	test := func(sections ...string) PackageDocument {
		d := section(sections...)
		d.Schema, d.Refs.ItemRefs = "qti-assessment-test", nil
		return d
	}
	for _, tc := range []struct {
		name string
		docs map[string]PackageDocument
		want []string
	}{
		{"through another section", map[string]PackageDocument{
			"test.xml": test("s1.xml"), "s1.xml": section("s2.xml"), "s2.xml": section("s1.xml"),
		}, []string{`test.xml section-ref-cycle: s1.xml includes itself with qti-assessment-section-ref (s1.xml includes s2.xml includes s1.xml) in test test.xml; a section cannot be a part of itself.`}},
		{"itself", map[string]PackageDocument{
			"test.xml": test("s1.xml"), "s1.xml": section("s1.xml"),
		}, []string{`test.xml section-ref-cycle: s1.xml includes itself with qti-assessment-section-ref (s1.xml includes s1.xml) in test test.xml; a section cannot be a part of itself.`}},
		// The test includes both sections of the cycle: each is in the
		// test more than once as well.
		{"and included twice", map[string]PackageDocument{
			"test.xml": test("s1.xml", "s2.xml"), "s1.xml": section("s2.xml"), "s2.xml": section("s1.xml"),
		}, []string{
			`test.xml item-ref-identifier-unique: s2.xml is included more than once in test test.xml, which puts its qti-assessment-item-ref identifiers ("I-s1.xml" and 1 other) in the test more than once; item-ref identifiers must be unique within a test.`,
			`test.xml item-ref-identifier-unique: s1.xml is included more than once in test test.xml, which puts its qti-assessment-item-ref identifiers ("I-s2.xml" and 1 other) in the test more than once; item-ref identifiers must be unique within a test.`,
			`test.xml section-ref-cycle: s1.xml includes itself with qti-assessment-section-ref (s1.xml includes s2.xml includes s1.xml) in test test.xml; a section cannot be a part of itself.`,
		}},
		{"no cycle", map[string]PackageDocument{
			"test.xml": test("s1.xml"), "s1.xml": section("s2.xml"), "s2.xml": section("s3.xml"),
			"s3.xml": {Schema: "qti-assessment-section"},
		}, nil},
		// Without a test nothing reports it: a section is not a scope.
		{"no test", map[string]PackageDocument{"s1.xml": section("s2.xml"), "s2.xml": section("s1.xml")}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := PackageContents{Files: []string{"i1.xml"}, Documents: tc.docs}
			tc.docs["i1.xml"] = PackageDocument{Schema: "qti-assessment-item"}
			for name := range tc.docs {
				if name != "i1.xml" {
					p.Files = append(p.Files, name)
				}
			}
			var got []string
			for _, f := range checkAll(t, p) {
				if f.Warning {
					t.Errorf("warning: %+v", f)
				}
				got = append(got, f.File+" "+f.Rule+": "+f.Message)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}
