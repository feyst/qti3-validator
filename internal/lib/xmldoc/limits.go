package xmldoc

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
)

// MaxAttributes is the most attributes an element may have for this package
// and for the readers that call CheckLimits. It is the limit of the schema
// check, which reports a document over it by itself.
const MaxAttributes = 4096

// AttributesError reports an element with more attributes than
// MaxAttributes.
type AttributesError struct {
	Line int // of the start tag that exceeds the limit
}

func (e *AttributesError) Error() string {
	return fmt.Sprintf("line %d: an element has more than %d attributes", e.Line, MaxAttributes)
}

// ErrDeclaration reports a markup declaration, such as a DOCTYPE. The
// readers of this service refuse one, and where it ends depends on quotes and
// comments inside it.
var ErrDeclaration = errors.New("a markup declaration")

// CheckLimits looks for what makes encoding/xml take far more memory than
// the size of a document, before a decoder reads it: elements nested deeper
// than maxDepth, each of which Decoder.Token keeps until it is closed, and an
// element with more than MaxAttributes attributes, which the decoder returns
// as one token. A megabyte of "<a>" takes over 30 MiB otherwise, and one of
// ` a=""` over 20.
//
// It fails with a *DepthError, an *AttributesError, or ErrDeclaration at a
// markup declaration, as it does not look for its limits after one. Only one
// before the root element, where a DOCTYPE stands, is skipped.
// Zero or less for maxDepth sets no limit on the depth. It is one pass over
// the markup that allocates nothing, and expects no well-formed document:
// input that is none passes up to where the decoder fails.
func CheckLimits(data []byte, maxDepth int) error {
	depth := 0
	var failure error
	declared := scan(data, func(t scannedTag) bool {
		switch {
		case t.end:
			depth--
			return true
		case t.attributes > MaxAttributes:
			failure = &AttributesError{Line: lineAt(data, t.offset)}
			return false
		case maxDepth > 0 && depth >= maxDepth:
			failure = &DepthError{Max: maxDepth, Line: lineAt(data, t.offset)}
			return false
		}
		if !t.empty {
			depth++
		}
		return true
	})
	if failure == nil && declared {
		return ErrDeclaration
	}
	return failure
}

// LongestPath returns the length in bytes of the longest path of an element
// in data, written as "/root/child/grandchild" with the names as they are in
// the document, down to maxDepth levels; zero or less sets no limit. A finding holds the path of its
// element, so this and the number of findings bound what they take together.
//
// places is the number of elements, of attributes and of the further values
// in an attribute that is a list, each of which can have a finding.
func LongestPath(data []byte, maxDepth int) (longest, places int64) {
	var length int64
	var open []int
	scan(data, func(t scannedTag) bool {
		if t.end {
			if last := len(open) - 1; last >= 0 {
				length -= int64(open[last]) + 1
				open = open[:last]
			}
			return true
		}
		if maxDepth > 0 && len(open) >= maxDepth {
			return false // the schema check stops here
		}
		longest = max(longest, length+int64(t.name)+1)
		places += 1 + int64(t.attributes+t.values)
		if !t.empty {
			open = append(open, t.name)
			length += int64(t.name) + 1
		}
		return true
	})
	return longest, places
}

func lineAt(data []byte, offset int) int { return 1 + bytes.Count(data[:offset], []byte("\n")) }

// scannedTag is a start or end tag as scan finds it.
type scannedTag struct {
	offset     int // of its "<"
	name       int // the length of its name, of a start tag
	attributes int
	values     int // the most values after the first in its attributes, if they are lists
	end, empty bool
}

// scan calls tag for every start and end tag of data, until it returns
// false. Comments, CDATA sections and processing instructions are skipped,
// and markup that does not end ends the scan. So does a markup declaration,
// for which it returns true, but for one before the first tag.
func scan(data []byte, tag func(scannedTag) bool) (declaration bool) {
	at := 0
	prolog := true // no tag and no declaration came yet
	// skip moves past the next occurrence of mark, from skipped bytes on.
	skip := func(skipped int, mark string) bool {
		if at+skipped > len(data) {
			return false
		}
		n := bytes.Index(data[at+skipped:], []byte(mark))
		if n < 0 {
			return false
		}
		at += skipped + n + len(mark)
		return true
	}
	for {
		lt := bytes.IndexByte(data[at:], '<')
		if lt < 0 {
			return false
		}
		at += lt
		rest := data[at:]
		var ok bool
		switch {
		case bytes.HasPrefix(rest, []byte("<!--")):
			ok = skip(len("<!--"), "-->")
		case bytes.HasPrefix(rest, []byte("<![CDATA[")):
			ok = skip(len("<![CDATA["), "]]>")
		case bytes.HasPrefix(rest, []byte("<?")):
			ok = skip(len("<?"), "?>")
		case bytes.HasPrefix(rest, []byte("<!")):
			if !prolog {
				return true
			}
			// Where it ends is what the decoder says, which reads it once.
			dec := xml.NewDecoder(bytes.NewReader(rest))
			if _, err := dec.RawToken(); err != nil {
				return true
			}
			at += int(dec.InputOffset())
			prolog, ok = false, true
		case bytes.HasPrefix(rest, []byte("</")):
			prolog = false
			if ok = tag(scannedTag{offset: at, end: true}); ok {
				ok = skip(len("</"), ">")
			}
		default:
			prolog = false
			t, length := scanStart(rest)
			t.offset = at
			ok = tag(t) && length > 0
			at += length
		}
		if !ok {
			return false
		}
	}
}

// scanStart reads the start tag at the start of data. length is 0 when the
// tag does not end; what was counted of it until then is returned as well.
func scanStart(data []byte) (t scannedTag, length int) {
	i := 1
	for i < len(data) && !bytes.ContainsRune([]byte(" \t\r\n/>"), rune(data[i])) {
		i++
	}
	t.name = i - 1
	for i < len(data) {
		switch c := data[i]; c {
		case '>':
			t.empty = data[i-1] == '/'
			return t, i + 1
		case '"', '\'':
			end := bytes.IndexByte(data[i+1:], c)
			if end < 0 {
				return t, 0
			}
			for _, space := range []byte(" \t\r\n&") { // "&" may be a reference to one
				t.values += bytes.Count(data[i+1:i+1+end], []byte{space})
			}
			i += end + 1
		case '=':
			t.attributes++
		}
		i++
	}
	return t, 0
}
