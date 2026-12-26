// Package qtirefs reads what a QTI or package manifest document refers to:
// other documents, media, stylesheets, PCI modules and catalog files, and
// for tests the variables of their items. It implements app.ReferenceReader;
// the checks themselves are qti.CheckReferences.
package qtirefs

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"

	"qti3-validator/internal/app"
	"qti3-validator/internal/domain/qti"
)

const (
	namespaceXML      = "http://www.w3.org/XML/1998/namespace"
	namespaceXInclude = "http://www.w3.org/2001/XInclude"
)

// Reader implements app.ReferenceReader.
type Reader struct{}

var _ app.ReferenceReader = Reader{}

// assetAttributes are the attributes of HTML elements in QTI content that
// name a file to load.
var assetAttributes = map[string][]string{
	"img":    {"src"},
	"object": {"data"},
	"audio":  {"src"},
	"video":  {"src", "poster"},
	"source": {"src"},
	"track":  {"src"},
}

// ReadReferences implements app.ReferenceReader. data must be well-formed.
func (Reader) ReadReferences(data []byte) (qti.DocumentReferences, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	r := &reader{}
	for {
		line, col := dec.InputPos()
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return r.refs, nil
		}
		if err != nil {
			return r.refs, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			r.start(t, line, col)
		case xml.CharData:
			if r.inCard {
				r.cardText.Write(t)
			}
		case xml.EndElement:
			r.end(t)
		}
	}
}

// reader collects the references of one document.
type reader struct {
	refs  qti.DocumentReferences
	root  xml.Name
	open  []string      // the elements around the current one, as Reference.Within names them
	bases qti.BaseStack // xml:base of the enclosing manifest elements
	// simultaneous is whether the current test part has submission-mode
	// simultaneous.
	simultaneous bool
	inCard       bool // inside qti-file-href, whose text is the reference
	cardLine     int
	cardCol      int
	cardText     strings.Builder
}

func (r *reader) start(t xml.StartElement, line, col int) {
	if r.root.Local == "" {
		r.root = t.Name
		r.refs.Root = t.Name.Local
	}
	within := r.open
	if t.Name.Space == qti.NamespaceASI {
		r.open = append(r.open, t.Name.Local)
	} else {
		r.open = append(r.open, "{"+t.Name.Space+"}"+t.Name.Local)
	}
	add := func(kind qti.RefKind, href string) {
		if href != "" {
			r.refs.References = append(r.refs.References, qti.Reference{
				Kind: kind, Href: href, Element: t.Name.Local, Line: line, Column: col,
			})
		}
	}
	switch t.Name.Space {
	case qti.NamespaceManifest:
		base := r.bases.Push(attr(t, namespaceXML, "base"))
		if t.Name.Local == "resource" || t.Name.Local == "file" {
			add(qti.RefManifestFile, qti.JoinBase(base, attr(t, "", "href")))
		}
	case namespaceXInclude:
		if t.Name.Local == "include" {
			add(qti.RefAsset, attr(t, "", "href"))
			// parse="text" includes a file as text, whatever it holds.
			if n := len(r.refs.References); attr(t, "", "href") != "" && attr(t, "", "parse") != "text" {
				r.refs.References[n-1].Include = true
				r.refs.References[n-1].Within = "/" + strings.Join(within, "/")
			}
		}
	case qti.NamespaceASI:
		r.readASI(t, line, col, add)
		if t.Name.Local == "qti-file-href" {
			r.inCard, r.cardLine, r.cardCol = true, line, col
			r.cardText.Reset()
		}
	}
}

func (r *reader) end(t xml.EndElement) {
	r.open = r.open[:len(r.open)-1]
	if t.Name.Space == qti.NamespaceManifest {
		r.bases.Pop()
	}
	if r.inCard && t.Name.Local == "qti-file-href" {
		r.inCard = false
		if href := strings.TrimSpace(r.cardText.String()); href != "" {
			r.refs.References = append(r.refs.References, qti.Reference{
				Kind: qti.RefCatalogFile, Href: href, Element: "qti-file-href", Line: r.cardLine, Column: r.cardCol,
			})
		}
	}
}

// readASI reads the references of an element in the QTI namespace.
func (r *reader) readASI(t xml.StartElement, line, col int, add func(qti.RefKind, string)) {
	refs, root := &r.refs, r.root
	switch name := t.Name.Local; name {
	case "qti-assessment-item-ref":
		add(qti.RefItem, attr(t, "", "href"))
		refs.ItemRefs = append(refs.ItemRefs, qti.ItemRef{
			Identifier: identifier(t, "identifier"), Href: attr(t, "", "href"), Simultaneous: r.simultaneous, Line: line, Column: col,
		})
	case "qti-assessment-item":
		adaptive := strings.TrimSpace(attr(t, "", "adaptive"))
		refs.Adaptive = adaptive == "true" || adaptive == "1"
	case "qti-test-part":
		r.simultaneous = identifier(t, "submission-mode") == "simultaneous"
	case "qti-variable-mapping":
		if n := len(refs.ItemRefs); n > 0 { // a child of the last item ref
			refs.ItemRefs[n-1].Mappings = append(refs.ItemRefs[n-1].Mappings, qti.VariableMapping{
				Source: identifier(t, "source-identifier"), Target: identifier(t, "target-identifier"), Line: line, Column: col,
			})
		}
	case "qti-template-default":
		if n := len(refs.ItemRefs); n > 0 {
			refs.ItemRefs[n-1].Defaults = append(refs.ItemRefs[n-1].Defaults, qti.TemplateDefault{
				Template: identifier(t, "template-identifier"), Line: line, Column: col,
			})
		}
	case "qti-assessment-section-ref":
		add(qti.RefSection, attr(t, "", "href"))
	case "qti-assessment-stimulus-ref":
		add(qti.RefStimulus, attr(t, "", "href"))
	case "qti-stylesheet":
		add(qti.RefAsset, attr(t, "", "href"))
	case "qti-response-processing":
		add(qti.RefTemplateLocation, attr(t, "", "template-location"))
	case "qti-interaction-modules":
		add(qti.RefModuleConfig, attr(t, "", "primary-configuration"))
		add(qti.RefModuleConfig, attr(t, "", "secondary-configuration"))
	case "qti-interaction-module":
		primary, fallback := attr(t, "", "primary-path"), attr(t, "", "fallback-path")
		if primary == "" {
			primary, fallback = fallback, ""
		}
		if primary != "" {
			refs.References = append(refs.References, qti.Reference{
				Kind: qti.RefModule, Href: primary, Fallback: fallback, Element: t.Name.Local, Line: line, Column: col,
			})
		}
	case "qti-response-declaration", "qti-outcome-declaration", "qti-template-declaration", "qti-context-declaration":
		if root.Local == "qti-assessment-item" || root.Local == "qti-assessment-test" {
			refs.Declared = append(refs.Declared, identifier(t, "identifier"))
			if name == "qti-template-declaration" {
				refs.Templates = append(refs.Templates, identifier(t, "identifier"))
			}
		}
	case "qti-variable":
		if root.Local == "qti-assessment-test" {
			if item, variable, ok := strings.Cut(identifier(t, "identifier"), "."); ok {
				variable = withoutInstance(variable)
				refs.VariableRefs = append(refs.VariableRefs, qti.VariableRef{Item: item, Variable: variable, Line: line, Column: col})
			}
		}
	default:
		for _, a := range assetAttributes[name] {
			add(qti.RefAsset, attr(t, "", a))
		}
	}
}

// identifier returns the value of an attribute whose type ignores the
// white space around it.
func identifier(t xml.StartElement, name string) string {
	return strings.TrimSpace(attr(t, "", name))
}

// withoutInstance returns the variable of "Q01.2.SCORE", the name in a test
// of a variable of the second instance of item Q01, without the "2.": an
// item may be selected more than once.
func withoutInstance(variable string) string {
	n, rest, ok := strings.Cut(variable, ".")
	if ok && n != "" && strings.Trim(n, "0123456789") == "" {
		return rest
	}
	return variable
}

func attr(t xml.StartElement, space, local string) string {
	for _, a := range t.Attr {
		if a.Name.Space == space && a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}
