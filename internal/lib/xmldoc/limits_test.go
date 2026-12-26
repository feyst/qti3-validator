package xmldoc

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestCheckLimits(t *testing.T) {
	attributes := func(n int) string { return "<r>\n<a" + strings.Repeat(` b=">"`, n) + "/></r>" }
	for _, tc := range []struct {
		name, doc string
		maxDepth  int
		deep      int // the line of the element that is too deep
		many      int // the line of the element with too many attributes
	}{
		{name: "within the depth", doc: strings.Repeat("<a>", 5) + strings.Repeat("</a>", 5), maxDepth: 5},
		{name: "too deep", doc: "<a>\n<a>\n<a/></a></a>", maxDepth: 2, deep: 3},
		{name: "too deep and never closed", doc: strings.Repeat("<a>", 1000), maxDepth: 256, deep: 1},
		{name: "no limit on the depth", doc: strings.Repeat("<a>", 1000)},
		{name: "siblings", doc: "<a>" + strings.Repeat("<b/><b></b>", 1000) + "</a>", maxDepth: 2},
		{name: "tags that are none", doc: `<a><!-- <b><b> --><![CDATA[<b><b>]]><?p <b><b>?><b c="<b>"/></a>`, maxDepth: 2},
		{name: "the most attributes", doc: attributes(MaxAttributes), maxDepth: 2},
		{name: "too many attributes", doc: attributes(MaxAttributes + 1), maxDepth: 2, many: 2},
		{name: "too many in a tag that does not end", doc: strings.TrimSuffix(attributes(MaxAttributes+1), "/></r>"), many: 2},
		{name: "not XML", doc: "< <a <!-- "},
		{name: "end tags only", doc: "</a></a><a/>", maxDepth: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckLimits([]byte(tc.doc), tc.maxDepth)
			deep, many := 0, 0
			if e, ok := errors.AsType[*DepthError](err); ok {
				deep = e.Line
			}
			if e, ok := errors.AsType[*AttributesError](err); ok {
				many = e.Line
			}
			if deep != tc.deep || many != tc.many || (err != nil) != (tc.deep+tc.many > 0) {
				t.Errorf("got %v", err)
			}
		})
	}
}

func TestLongestPath(t *testing.T) {
	for doc, want := range map[string]int64{
		`<abc/>`:                                  4,
		`<a><bb c="d"><ccc/></bb><bb/></a>`:       int64(len("/a/bb/ccc")),
		`<a><!--<bbbbbbbbbbbb>--><p:b></p:b></a>`: int64(len("/a/p:b")),
		``: 0,
	} {
		if got, _ := LongestPath([]byte(doc), 0); got != want {
			t.Errorf("%s: got %d, want %d", doc, got, want)
		}
	}
	if got, places := LongestPath([]byte("<a><b x='1 2&#32;3'><c/></b></a>"), 2); got != 4 || places != 5 {
		t.Errorf("two levels: got %d and %d places, want 4 and 5", got, places)
	}
}

// What comes after a markup declaration is not looked at, so none passes: a
// decoder could read on where the scan thinks a comment starts.
func TestCheckLimitsStopsAtDeclarations(t *testing.T) {
	for _, declaration := range []string{`<!DOCTYPE a>`, `<!X ">" "<!--">`, `<!`, `<![X[`} {
		doc := "<a>" + declaration + strings.Repeat("<a>", 10)
		if err := CheckLimits([]byte(doc), 5); !errors.Is(err, ErrDeclaration) {
			t.Errorf("%s: got %v", declaration, err)
		}
	}
	// The one of a DOCTYPE is skipped, and the limits hold after it.
	doctype := `<?xml version="1.0"?><!DOCTYPE a [<!ENTITY b "]>"><!-- " -->]>`
	if err := CheckLimits([]byte(doctype+"<a><a/></a>"), 5); err != nil {
		t.Errorf("a DOCTYPE: got %v", err)
	}
	if _, ok := errors.AsType[*DepthError](CheckLimits([]byte(doctype+strings.Repeat("<a>", 10)), 5)); !ok {
		t.Error("nesting after a DOCTYPE passes")
	}
	if err := CheckLimits([]byte(doctype+doctype), 5); !errors.Is(err, ErrDeclaration) {
		t.Errorf("two: got %v", err)
	}
	if err := CheckLimits([]byte("<a><a><!X>"), 1); errors.Is(err, ErrDeclaration) || err == nil {
		t.Errorf("a limit before the declaration: got %v", err)
	}
}

// For any document that encoding/xml reads, the scan finds the elements,
// attributes and names it finds; for any other input it ends.
func FuzzCheckLimits(f *testing.F) {
	for _, s := range []string{
		`<a><b c="1" d='>'/></a>`, "<a>\n<b></b\n></a>", `<a><![CDATA[<x>]]><!--<x>--><?x <x>?></a>`, `<a b = "=" c="/"/>`, "<a", "<!DOCTYPE a><a/>", "<a/",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var tags []scannedTag
		scan(data, func(s scannedTag) bool { tags = append(tags, s); return true })
		_ = CheckLimits(data, 3)
		_, _ = LongestPath(data, 0)
		dec := xml.NewDecoder(bytes.NewReader(data))
		var want []scannedTag
		declared := false
		for {
			tok, err := dec.RawToken()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return
			}
			switch e := tok.(type) {
			case xml.Directive:
				if len(want) > 0 || declared {
					return // the scan ends here
				}
				declared = true
			case xml.StartElement:
				want = append(want, scannedTag{name: len(qualified(e.Name)), attributes: len(e.Attr)})
			case xml.EndElement:
				want = append(want, scannedTag{end: true})
			}
		}
		// The decoder gives an empty element an end tag of its own.
		var got []scannedTag
		for _, s := range tags {
			got = append(got, scannedTag{name: s.name, attributes: s.attributes, end: s.end})
			if s.empty {
				got = append(got, scannedTag{end: true})
			}
		}
		if len(got) != len(want) {
			t.Fatalf("%q: got %+v, want %+v", data, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%q: tag %d: got %+v, want %+v", data, i, got[i], want[i])
			}
		}
	})
}
