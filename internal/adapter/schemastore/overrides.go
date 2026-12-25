package schemastore

import (
	"bytes"
	"fmt"
)

// The SSML 1.1 core profile wraps synthesis-nonamespace.xsd in an
// xs:redefine, which the XSD library does not support. The redefine only
// tightens two types: <speak> requires version and xml:lang, and <mark>
// requires name. So the wrapper below includes the upstream definitions
// without the redefine, and edits make the same attributes required in the
// definitions themselves. Nothing else includes that file, so together the
// two files accept what upstream's accept.
const (
	ssmlCore        = "https://purl.imsglobal.org/spec/ssml/v1p1/schema/xsd/ssmlv1p1-core.xsd"
	ssmlDefinitions = "https://purl.imsglobal.org/spec/ssml/v1p1/schema/xsd/synthesis-nonamespace.xsd"
)

// overrides replace upstream schema files the XSD library cannot compile.
// They are served instead of the pinned file at the same URL; the pinned
// file itself stays byte-identical to upstream.
var overrides = map[string]string{
	ssmlCore: `<?xml version="1.0" encoding="UTF-8"?>
<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns="http://www.w3.org/2001/10/synthesis" targetNamespace="http://www.w3.org/2001/10/synthesis" elementFormDefault="qualified">
	<xsd:import namespace="http://www.w3.org/XML/1998/namespace" schemaLocation="https://purl.imsglobal.org/spec/w3/2001/schema/xsd/xml.xsd"/>
	<xsd:include schemaLocation="synthesis-nonamespace.xsd"/>
</xsd:schema>`,
}

// An edit replaces a piece of text that occurs once in a schema.
type edit struct{ old, new string }

// edits change upstream schema files as they are served, again without
// touching the pinned file.
var edits = map[string][]edit{
	ssmlDefinitions: {
		{ // in the attributes of <speak>
			old: `<xsd:attribute name="version" type="version.datatype" />` + "\r\n                " + `<xsd:attribute ref="xml:lang" />`,
			new: `<xsd:attribute name="version" type="version.datatype" use="required" />` + "\r\n                " + `<xsd:attribute ref="xml:lang" use="required" />`,
		},
		{ // in <mark>
			old: `<xsd:attribute name="name" type="xsd:token" />`,
			new: `<xsd:attribute name="name" type="xsd:token" use="required" />`,
		},
	},
}

// applyEdits returns data with every edit made. An edit whose text does not
// occur exactly once is an error: the file is not the one it was written
// for, and serving it unedited would silently drop what the edit enforces.
func applyEdits(data []byte, edits []edit) ([]byte, error) {
	for _, e := range edits {
		if n := bytes.Count(data, []byte(e.old)); n != 1 {
			return nil, fmt.Errorf("the text to edit occurs %d times, not once: %s", n, e.old)
		}
		data = bytes.Replace(data, []byte(e.old), []byte(e.new), 1)
	}
	return data, nil
}
