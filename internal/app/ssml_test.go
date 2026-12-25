package app_test

import (
	"strings"
	"testing"

	"qti3-validator/internal/domain/qti"
)

// The SSML core profile requires version and xml:lang on <speak> and name on
// <mark>, in an xs:redefine that the XSD library does not support;
// schemastore makes them required in another way. The verdicts are those of
// libxml2, which does support it.
func TestSSMLRequiredAttributes(t *testing.T) {
	const speak = `<ssml:speak version="1.1" xml:lang="nl">`
	for _, tc := range []struct{ name, ssml, missing string }{
		{name: "speak", ssml: speak + `x</ssml:speak>`},
		{name: "speak with its other attributes", ssml: `<ssml:speak version="1.1" xml:lang="nl" startmark="a" endmark="b" xml:base="x" onlangfailure="ignorelang"/>`},
		{name: "speak without version", ssml: `<ssml:speak xml:lang="nl"/>`, missing: "version"},
		{name: "speak without xml:lang", ssml: `<ssml:speak version="1.1"/>`, missing: "lang"},
		{name: "mark", ssml: `<ssml:mark name="m"/>`},
		{name: "mark without name", ssml: `<ssml:mark/>`, missing: "name"},
		{name: "mark without name in speak", ssml: speak + `<ssml:p>a<ssml:mark/></ssml:p></ssml:speak>`, missing: "name"},
		{name: "p without xml:lang", ssml: speak + `<ssml:p>a</ssml:p></ssml:speak>`},
	} {
		for _, version := range qti.Versions() {
			t.Run(tc.name+" "+version.Name, func(t *testing.T) {
				doc := `<qti-assessment-item xmlns="` + qti.NamespaceASI + `" xmlns:ssml="http://www.w3.org/2001/10/synthesis" ` +
					`identifier="i" title="t" adaptive="false" time-dependent="false"><qti-item-body><p>` + tc.ssml + `</p></qti-item-body></qti-assessment-item>`
				res := validateString(t, doc, version.Name)
				if tc.missing == "" {
					if !res.Valid {
						t.Fatalf("got %+v, want a valid item", res.Errors)
					}
					return
				}
				if len(res.Errors) != 1 || res.Errors[0].Code != qti.CodeValidation || !strings.Contains(res.Errors[0].Message, tc.missing) {
					t.Fatalf("got %+v, want one error about %s", res.Errors, tc.missing)
				}
			})
		}
	}
}
