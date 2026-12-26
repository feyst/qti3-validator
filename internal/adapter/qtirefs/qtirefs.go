// Package qtirefs reads what a QTI or package manifest document refers to:
// other documents, media, stylesheets, PCI modules and catalog files, and
// for tests the variables of their items. It implements app.ReferenceReader;
// the checks themselves are qti.CheckReferences.
package qtirefs

import (
	"bytes"
	"context"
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

// ctxCheckInterval is the number of tokens between checks of the context.
const ctxCheckInterval = 1 << 10

// ReadReferences implements app.ReferenceReader. data must be well-formed,
// and within the limits of xmldoc.CheckLimits.
func (Reader) ReadReferences(ctx context.Context, data []byte, sink *qti.ReferenceSink) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	r := &reader{sink: sink}
	for tokens := 0; !sink.Full(); tokens++ {
		if tokens%ctxCheckInterval == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		line, col := dec.InputPos()
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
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
	return nil
}

// reader collects the references of one document.
type reader struct {
	sink  *qti.ReferenceSink
	root  xml.Name
	open  []xml.Name    // the elements around the current one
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
		r.sink.Refs.Root = t.Name.Local
	}
	within := r.open
	r.open = append(r.open, t.Name)
	add := func(kind qti.RefKind, href string) {
		if href != "" {
			r.sink.AddReference(qti.Reference{Kind: kind, Href: href, Element: t.Name.Local, Line: line, Column: col})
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
			// parse="text" includes a file as text, whatever it holds.
			if href := attr(t, "", "href"); href != "" && attr(t, "", "parse") != "text" {
				r.sink.AddReference(qti.Reference{
					Kind: qti.RefAsset, Href: href, Element: t.Name.Local, Line: line, Column: col,
					Include: true, Within: elementPath(within),
				})
			} else {
				add(qti.RefAsset, href)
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

// maxNamespaceBytes is how much of a namespace a path has: every element
// around an XInclude repeats it. The namespaces that matter are far shorter.
const maxNamespaceBytes = 256

// elementPath is the path to the innermost of the open elements, as
// Reference.Within names them.
func elementPath(open []xml.Name) string {
	var b strings.Builder
	for _, name := range open {
		b.WriteByte('/')
		if name.Space != qti.NamespaceASI {
			b.WriteString("{" + qti.CutText(name.Space, maxNamespaceBytes) + "}")
		}
		b.WriteString(name.Local)
	}
	if b.Len() == 0 {
		return "/"
	}
	return b.String()
}

func (r *reader) end(t xml.EndElement) {
	r.open = r.open[:len(r.open)-1]
	if t.Name.Space == qti.NamespaceManifest {
		r.bases.Pop()
	}
	if r.inCard && t.Name.Local == "qti-file-href" {
		r.inCard = false
		if href := strings.TrimSpace(r.cardText.String()); href != "" {
			r.sink.AddReference(qti.Reference{
				Kind: qti.RefCatalogFile, Href: href, Element: "qti-file-href", Line: r.cardLine, Column: r.cardCol,
			})
		}
	}
}

// readASI reads the references of an element in the QTI namespace.
func (r *reader) readASI(t xml.StartElement, line, col int, add func(qti.RefKind, string)) {
	sink, root := r.sink, r.root
	switch name := t.Name.Local; name {
	case "qti-assessment-item-ref":
		add(qti.RefItem, attr(t, "", "href"))
		sink.AddItemRef(qti.ItemRef{
			Identifier: identifier(t, "identifier"), Href: attr(t, "", "href"), Simultaneous: r.simultaneous, Line: line, Column: col,
		})
	case "qti-assessment-item":
		adaptive := strings.TrimSpace(attr(t, "", "adaptive"))
		sink.Refs.Adaptive = adaptive == "true" || adaptive == "1"
	case "qti-test-part":
		r.simultaneous = identifier(t, "submission-mode") == "simultaneous"
	case "qti-variable-mapping":
		sink.AddMapping(qti.VariableMapping{
			Source: identifier(t, "source-identifier"), Target: identifier(t, "target-identifier"), Line: line, Column: col,
		})
	case "qti-template-default":
		sink.AddDefault(qti.TemplateDefault{Template: identifier(t, "template-identifier"), Line: line, Column: col})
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
			sink.AddReference(qti.Reference{
				Kind: qti.RefModule, Href: primary, Fallback: fallback, Element: t.Name.Local, Line: line, Column: col,
			})
		}
	case "qti-response-declaration", "qti-outcome-declaration", "qti-template-declaration", "qti-context-declaration":
		if root.Local == "qti-assessment-item" || root.Local == "qti-assessment-test" {
			sink.AddDeclared(identifier(t, "identifier"))
			if name == "qti-template-declaration" {
				sink.AddTemplate(identifier(t, "identifier"))
			}
		}
	case "qti-variable":
		if root.Local == "qti-assessment-test" {
			if item, variable, ok := strings.Cut(identifier(t, "identifier"), "."); ok {
				sink.AddVariableRef(qti.VariableRef{Item: item, Variable: withoutInstance(variable), Line: line, Column: col})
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
