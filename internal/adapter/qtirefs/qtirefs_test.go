package qtirefs

import (
	"slices"
	"testing"

	"qti3-validator/internal/domain/qti"
)

func TestReadReferences(t *testing.T) {
	item := `<qti-assessment-item xmlns="` + qti.NamespaceASI + `" xmlns:xi="http://www.w3.org/2001/XInclude" identifier="i">
  <qti-response-declaration identifier="RESPONSE" cardinality="single" base-type="identifier"/>
  <qti-outcome-declaration identifier="SCORE" cardinality="single" base-type="float"/>
  <qti-stylesheet href="style.css" type="text/css"/>
  <qti-assessment-stimulus-ref identifier="s" href="s.xml"/>
  <qti-item-body>
    <img src="a.png" alt=""/>
    <video src="v.mp4" poster="p.png"><track src="t.vtt"/></video>
    <xi:include href="inc.xml"/>
    <xi:include href="notes.txt" parse="text"/>
    <qti-portable-custom-interaction response-identifier="RESPONSE" custom-interaction-type-identifier="x" module="m">
      <qti-interaction-modules primary-configuration="conf.json">
        <qti-interaction-module id="m" primary-path="m1" fallback-path="m2.js"/>
      </qti-interaction-modules>
    </qti-portable-custom-interaction>
    <qti-catalog-info><qti-catalog id="c"><qti-card><qti-file-href mime-type="audio/mpeg"> c.mp3 </qti-file-href></qti-card></qti-catalog></qti-catalog-info>
  </qti-item-body>
  <qti-response-processing template-location="rp.xml"/>
</qti-assessment-item>`
	refs, err := read(t, item)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range refs.References {
		got = append(got, r.Element+"="+r.Href+"|"+r.Fallback)
	}
	want := []string{
		"qti-stylesheet=style.css|", "qti-assessment-stimulus-ref=s.xml|", "img=a.png|", "video=v.mp4|", "video=p.png|",
		"track=t.vtt|", "include=inc.xml|", "include=notes.txt|", "qti-interaction-modules=conf.json|", "qti-interaction-module=m1|m2.js",
		"qti-file-href=c.mp3|", "qti-response-processing=rp.xml|",
	}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("reference %d: got %s, want %s", i, got[i], want[i])
		}
	}
	for _, r := range refs.References {
		// Only an XInclude of XML makes the file it names a fragment.
		if r.Include != (r.Href == "inc.xml") {
			t.Errorf("%s: Include is %v", r.Href, r.Include)
		}
		// And it says where in the document the file is included.
		if want := map[bool]string{true: "/qti-assessment-item/qti-item-body"}[r.Include]; r.Within != want {
			t.Errorf("%s: Within is %q, want %q", r.Href, r.Within, want)
		}
	}
	if refs.Root != "qti-assessment-item" || len(refs.Declared) != 2 || refs.References[2].Line != 7 {
		t.Fatalf("got %+v", refs)
	}
}

// An XInclude says in which element it stands, by the path from the root:
// the names of the QTI elements, and those of other elements with their
// namespace.
func TestReadIncludeWithin(t *testing.T) {
	const xi = `<xi:include xmlns:xi="http://www.w3.org/2001/XInclude" `
	section := `<qti-assessment-section xmlns="` + qti.NamespaceASI + `" identifier="s" title="s" visible="true">
  ` + xi + `href="rubric.xml"/>
  <qti-rubric-block view="candidate"><qti-content-body>` + xi + `href="text.xml"/><p>x</p>
    <div><m:math xmlns:m="http://www.w3.org/1998/Math/MathML">` + xi + `href="formula.xml"/></m:math>` + xi + `href="after.xml"/></div>
  </qti-content-body></qti-rubric-block>
  ` + xi + `href="last.xml"/>
</qti-assessment-section>`
	refs, err := read(t, section)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range refs.References {
		got = append(got, r.Href+" "+r.Within)
	}
	want := []string{
		"rubric.xml /qti-assessment-section",
		"text.xml /qti-assessment-section/qti-rubric-block/qti-content-body",
		"formula.xml /qti-assessment-section/qti-rubric-block/qti-content-body/div/{http://www.w3.org/1998/Math/MathML}math",
		"after.xml /qti-assessment-section/qti-rubric-block/qti-content-body/div",
		"last.xml /qti-assessment-section",
	}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("include %d: got %s, want %s", i, got[i], want[i])
		}
	}
}

func TestReadManifestAndTest(t *testing.T) {
	manifest := `<manifest xmlns="` + qti.NamespaceManifest + `"><resources xml:base="pkg/">
  <resource identifier="r" type="imsqti_item_xmlv3p0" href="a.xml" xml:base="items/"><file href="a.xml"/></resource>
  <resource identifier="w" type="webcontent" href="https://example.org/x"/>
</resources></manifest>`
	refs, err := read(t, manifest)
	if err != nil || len(refs.References) != 3 || refs.References[0].Href != "pkg/items/a.xml" ||
		refs.References[1].Href != "pkg/items/a.xml" || refs.References[2].Href != "https://example.org/x" {
		t.Fatalf("manifest: %+v, %v", refs.References, err)
	}

	test := `<qti-assessment-test xmlns="` + qti.NamespaceASI + `" identifier="t" title="t">
  <qti-test-part identifier="p" navigation-mode="linear" submission-mode="simultaneous">
    <qti-assessment-section identifier="s" title="s" visible="true">
      <qti-assessment-item-ref identifier="A" href="a.xml">
        <qti-variable-mapping source-identifier="GRADE" target-identifier="SCORE"/>
        <qti-template-default template-identifier="T"><qti-base-value base-type="integer">1</qti-base-value></qti-template-default>
      </qti-assessment-item-ref>
      <qti-assessment-section-ref identifier="S2" href="s2.xml"/>
    </qti-assessment-section>
  </qti-test-part>
  <qti-outcome-processing><qti-set-outcome-value identifier="T"><qti-variable identifier="A.SCORE"/><qti-variable identifier="A.2.SCORE"/><qti-variable identifier=" A.b.c "/></qti-set-outcome-value></qti-outcome-processing>
</qti-assessment-test>`
	refs, err = read(t, test)
	if err != nil || len(refs.ItemRefs) != 1 || refs.ItemRefs[0].Identifier != "A" || len(refs.References) != 2 ||
		len(refs.VariableRefs) != 3 || refs.VariableRefs[0].Item != "A" || refs.VariableRefs[0].Variable != "SCORE" || refs.VariableRefs[0].Line != 11 {
		t.Fatalf("test: %+v, %v", refs, err)
	}
	if v := refs.VariableRefs; v[1].Variable != "SCORE" || v[2].Variable != "b.c" {
		t.Fatalf("variables: %+v", v)
	}
	a := refs.ItemRefs[0]
	if !a.Simultaneous || a.Line != 4 || !slices.Equal(a.Mappings, []qti.VariableMapping{{Source: "GRADE", Target: "SCORE", Line: 5, Column: 9}}) ||
		!slices.Equal(a.Defaults, []qti.TemplateDefault{{Template: "T", Line: 6, Column: 9}}) {
		t.Fatalf("item ref: %+v", a)
	}

	item := `<qti-assessment-item xmlns="` + qti.NamespaceASI + `" adaptive="true"><qti-outcome-declaration identifier="O"/><qti-template-declaration identifier="T"/></qti-assessment-item>`
	refs, err = read(t, item)
	if err != nil || !refs.Adaptive || !slices.Equal(refs.Declared, []string{"O", "T"}) || !slices.Equal(refs.Templates, []string{"T"}) {
		t.Fatalf("item: %+v, %v", refs, err)
	}
}

// read returns every reference of a document.
func read(t *testing.T, doc string) (qti.DocumentReferences, error) {
	t.Helper()
	var sink qti.ReferenceSink
	err := Reader{}.ReadReferences(t.Context(), []byte(doc), &sink)
	return sink.Refs, err
}
