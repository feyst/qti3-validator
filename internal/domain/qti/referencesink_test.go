package qti

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

// The checks find the same with the references a sink keeps as with all of
// them, for packages of random references and any limit on the findings.
func TestReferenceSinkKeepsWhatTheChecksNeed(t *testing.T) {
	files := []string{ManifestName, "100%.png", "t.xml", "s.xml", "s2.xml", "i.xml", "d/i2.xml", "d/a.png", "m.js", "x.xml"}
	hrefs := []string{"t.xml", "s.xml", "s2.xml", "i.xml", "d/i2.xml", "a.png", "d/a.png", "m", "m.js", "x.xml", "none.xml", "none2.xml", "../out.xml", "https://example.org/a", "100%.png", "#id", "d/../i.xml"}
	schemas := map[string]string{ManifestName: SchemaManifest, "t.xml": "qti-assessment-test", "s.xml": "qti-assessment-section", "s2.xml": "qti-assessment-section", "i.xml": "qti-assessment-item", "d/i2.xml": "qti-assessment-item", "x.xml": ""}
	names := map[string]bool{}
	for _, f := range files {
		names[f] = true
	}
	found := 0
	for seed := range 2000 {
		r := rand.New(rand.NewSource(int64(seed)))
		pick := func() string { return hrefs[r.Intn(len(hrefs))] }
		maxFindings := []int{1, 2, 3, 1000}[r.Intn(4)]
		all, kept := PackageContents{Files: files, Documents: map[string]PackageDocument{}}, PackageContents{Files: files, Documents: map[string]PackageDocument{}}
		for name, schema := range schemas {
			every, sink := ReferenceSink{}, ReferenceSink{Document: name, Files: names, MaxFindings: maxFindings}
			for range r.Intn(12) {
				ref := Reference{Kind: RefKind(1 + r.Intn(int(RefCatalogFile))), Href: pick(), Element: "e", Line: r.Intn(9)}
				switch {
				case name == ManifestName:
					ref.Kind = RefManifestFile
				case ref.Kind == RefModule && r.Intn(2) == 0:
					ref.Fallback = pick()
				case ref.Kind == RefAsset && r.Intn(2) == 0:
					ref.Include, ref.Within = true, "/a"
				}
				item, variable := ItemRef{Identifier: fmt.Sprint("I", r.Intn(4)), Href: pick()}, VariableRef{Item: fmt.Sprint("I", r.Intn(4)), Variable: fmt.Sprint("V", r.Intn(4))}
				for _, s := range []*ReferenceSink{&every, &sink} {
					s.AddReference(ref)
					if strings.HasPrefix(schema, "qti-assessment-") {
						s.AddItemRef(item)
						s.AddVariableRef(variable)
						s.AddDeclared(variable.Variable)
					}
				}
			}
			all.Documents[name] = PackageDocument{Schema: schema, Refs: every.Refs}
			kept.Documents[name] = PackageDocument{Schema: schema, Refs: sink.Refs}
		}
		want := checkUpTo(t, all, maxFindings)
		found += len(want)
		if got := checkUpTo(t, kept, maxFindings); !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d:\ngot  %+v\nwant %+v", seed, got, want)
		}
		if got, want := Inclusions(kept), Inclusions(all); !reflect.DeepEqual(got[ManifestName], want[ManifestName]) || !reflect.DeepEqual(got["x.xml"], want["x.xml"]) {
			t.Fatalf("seed %d: inclusions %v, want %v", seed, got, want)
		}
	}
	if found < 10000 {
		t.Errorf("only %d findings in all", found)
	}
}

// More references than are reported: what is left out is counted once for
// each file, and a file whose href is no valid URI reference is still listed.
func TestReferenceSinkOfManifest(t *testing.T) {
	const n = 150
	files, names := []string{ManifestName}, map[string]bool{ManifestName: true}
	sink := ReferenceSink{Document: ManifestName, Files: names, MaxFindings: 2}
	for i := range n {
		name := fmt.Sprintf("img/100%%_%d.png", i)
		files, names[name] = append(files, name), true
		for _, href := range []string{name, fmt.Sprintf("none%d", i), name} { // a resource and its files
			sink.AddReference(ref(RefManifestFile, href))
		}
	}
	p := PackageContents{Files: files, Documents: map[string]PackageDocument{ManifestName: {Schema: SchemaManifest, Refs: sink.Refs}}}
	got := checkUpTo(t, p, 2)
	if len(got) != 3 || !strings.HasPrefix(got[2].Message, "298 further findings") {
		t.Errorf("got %d findings: %+v", len(got), got)
	}
}

func TestReferenceSinkLimits(t *testing.T) {
	room := int64(100_000)
	s := ReferenceSink{Document: "i.xml", Files: map[string]bool{"a.png": true, "s.xml": true}, MaxFindings: 3, Room: &room}
	for range 10_000 {
		s.AddReference(ref(RefAsset, "a.png"))
	}
	if len(s.Refs.References) != 0 || room != 100_000 {
		t.Fatalf("references that resolve: %d kept, room %d", len(s.Refs.References), room)
	}
	for range 10 {
		s.AddReference(ref(RefAsset, "none.png"))
		s.AddReference(ref(RefTemplateLocation, "none.xml")) // a warning
	}
	if len(s.Refs.References) != 6 || s.Refs.Omitted != 14 || s.Full() {
		t.Fatalf("got %d kept, %d omitted, full %v", len(s.Refs.References), s.Refs.Omitted, s.Full())
	}
	for range 10_000 {
		s.AddReference(ref(RefStimulus, "s.xml"))
	}
	if !s.Full() || len(s.Refs.References) > 500 || room < 0 {
		t.Fatalf("got %d kept, full %v, room %d", len(s.Refs.References), s.Full(), room)
	}
	other := ReferenceSink{Room: &room}
	other.AddItemRef(ItemRef{Identifier: strings.Repeat("x", 1000)})
	if !other.Full() || len(other.Refs.ItemRefs) != 0 {
		t.Fatal("the documents of a package do not share the room")
	}
}

func TestCheckReferencesLimit(t *testing.T) {
	var refs, dropped DocumentReferences
	for i := range 10 {
		refs.References = append(refs.References, ref(RefAsset, fmt.Sprintf("n%d.png", i)))
	}
	dropped.Omitted = 1
	p := PackageContents{Files: []string{"a.xml", "b.xml"}, Documents: map[string]PackageDocument{"a.xml": {Refs: refs}, "b.xml": {Refs: dropped}}}
	var got []ReferenceFinding
	err := CheckReferences(t.Context(), p, 4, func(f ReferenceFinding) { got = append(got, f) })
	if err != nil || len(got) != 6 {
		t.Fatalf("got %d findings, %v", len(got), err)
	}
	for i, want := range []string{"6 further findings of the reference checks were left out", "1 further finding of the reference checks was left out"} {
		if f := got[4+i]; !f.Warning || f.Code != CodeFindingsOmitted || !strings.HasPrefix(f.Message, want) {
			t.Errorf("got %+v", f)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := CheckReferences(ctx, p, 4, func(ReferenceFinding) {}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: got %v", err)
	}
}
