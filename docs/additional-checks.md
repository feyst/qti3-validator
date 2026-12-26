# Additional checks

The official XSDs and the Schematron rules 1EdTech embeds in them check the
structure of a QTI document. They do not check whether the parts of a
document fit together: whether an interaction is bound to a response
variable that exists, or whether response processing has the variables its
template needs. The validator adds those checks.

The checks are not about style or quality. Each has a basis, and the tables
below say which of three kinds it is:

- **Normative:** a requirement in a normative section of the
  [QTI 3.0 Information Model](https://www.imsglobal.org/spec/qti/v3p0/info),
  sections 3 to 9, quoted with its section number.
- **Informative:** text that states the requirement, but in a part 1EdTech marks as
  not normative: section 2 of the Information Model ("Key Data Model
  Features"), the [Implementation Guide](https://www.imsglobal.org/spec/qti/v3p0/impl)
  or the [Beginner's Guide](https://www.imsglobal.org/spec/qti/v3p0/guide).
  The validator follows it because the normative sections assume it, or say
  nothing else.
- **Practical:** no text requires it, but without it the item cannot run as
  written: a file it cannot load, a score it can never award. The Level
  column says which are errors and which warnings.

Where a check is less strict than the text it quotes, the table says so and
why.

Most checks live in one ISO Schematron file,
[`rules/qti3-additional-checks.sch`](../rules/qti3-additional-checks.sch), and
run on every QTI 3.0 and 3.0.1 item and test, after the XSD and 1EdTech's
rules. Checks that Schematron cannot express are written in Go:
[references within a package](#references-within-a-package), which need the
other files of the package, and [value types](#value-types), which follow
types through nested expressions.

## In the report

A finding is a normal Schematron finding: `code` is `schematron`, and
`generator` names the file and the check, for example:

```json
{
  "title": "Schematron validation",
  "message": "qti-choice-interaction is bound to 'RESPONSE', which is not a declared response variable.",
  "location": {
    "resource": "/items/item-1.xml",
    "line": 18,
    "column": 5,
    "path": "/qti-assessment-item[1]/qti-item-body[1]/qti-choice-interaction[1]"
  },
  "generator": "schematron|qti3-additional-checks.sch#response-declaration-exists",
  "code": "schematron",
  "detailsMessage": null
}
```

The part after `#` is the check's id from the tables below. The checks in Go
have their own codes and generators: `reference|<id>` with code `reference`,
and `value-type|<id>` with code `value_type`. Ids do not change once
released, so you can filter on them.

An **error** makes the document invalid. A **warning** does not.

## References

| Check | What it checks | Basis | Level |
| --- | --- | --- | --- |
| `response-declaration-exists` | An interaction's `response-identifier`, and the `string-identifier` of a text entry or an extended text interaction, name a declared response variable | Normative: `response-identifier` is "The response variable associated with the interaction" (5.15.7 and the other interactions). Informative: "All variables must be declared except for the built-in session variables" (2.2.2) | error |
| `variable-declared` | `qti-variable`, `qti-default`, `qti-correct`, `qti-map-response`, `qti-map-response-point` and `qti-printed-variable` name a declared variable of the right kind, or a built-in one (`numAttempts`, `duration`, `completionStatus`, `QTI_CONTEXT`). In a test: a variable of the test, or `duration`. In an item also the variable an operator takes its number from: `n`, `number-repeats`, `figures`, `min` and `max`, of which only the last two may be `duration` | Informative: "All variables must be declared except for the built-in session variables" (2.2.2) | error |
| `set-target-declared` | `qti-set-outcome-value` and `qti-lookup-outcome-value` set a declared outcome variable or `completionStatus`, in items and tests. In items also: `qti-set-template-value` a template variable, `qti-set-correct-response` a response variable, `qti-set-default-value` a response or outcome variable | Informative: "All variables must be declared except for the built-in session variables" (2.2.2) | error |
| `show-hide-variable` | `outcome-identifier` on feedback and `template-identifier` on conditional content name a declared variable with base-type identifier and single or multiple cardinality | Normative: "The identifier of an outcome variable that must have a base-type of identifier and be of either single or multiple cardinality" (5.49.1, 5.52.1 and the like; for templates 5.7.2) | error |
| `builtin-not-declared` | `numAttempts` and `duration` are not declared as response variables, `completionStatus` not as an outcome variable | Normative: "The identifiers of the built-in session variables are reserved. They are completionStatus, numAttempts and duration." (4.5.1, 5.115.1). Informative: "declared implicitly and must not appear in a 'response declaration'" (2.2.2.2), and in an outcome declaration (2.2.2.3) | error |
| `identifier-unique` | Variables are declared once, and choices within one interaction have distinct identifiers | Normative: "All item variables declared in an item share the same namespace" (4.5.1, 5.34.1, 5.115.1, 5.151.1); response and context identifiers are UniqueIdentifiers, "unique within the scope of the instance" (7.43); a choice identifier "must not be used by any other choice or item variable" (5.67.1 and the other choices). Less strict than the last: it asks for choices unique in the whole item and distinct from variables, but 1EdTech's own examples reuse choice identifiers in different interactions of one item, so the check stays within the interaction, where a duplicate makes the response ambiguous | error |
| `test-identifier-unique` | Test parts, sections, section references and item references have distinct identifiers | Normative: "The identifier of the section or item reference must be unique within the test and must not be the identifier of any testPart" (4.2.1); for test parts 5.159.1 | error |
| `branch-target-exists` | A branch rule's `target` is an item or section later in the same test part, another test part, or `EXIT_SECTION`, `EXIT_TESTPART` or `EXIT_TEST` | Normative: "the target must refer to an item or section in the same test-part that has not yet been presented" (5.23, and 2.8.3.2) | error |
| `test-item-variable` | In a test, a variable named `X.VAR` names an item reference, section or test part `X` of the test | Informative: "All variables must be declared" (2.2.2) | error |
| `section-identifier-exists` | In a test, the `section-identifier` of `qti-test-variables`, `qti-number-correct`, `qti-outcome-maximum` and the like names a section of the test; identifiers are case-sensitive. Not checked in a test with section references or XIncludes, as the section may be in another file | Practical: the expression selects no items, so the score it computes misses them | warning |
| `response-bound-once` | No two interactions of an item are bound to the same response variable | Normative: "Each response variable declared may be bound to one and only one interaction" (5.115, and 2.2.2.2) | error |
| `lookup-table-declared` | `qti-lookup-outcome-value` sets an outcome variable that has a `qti-match-table` or a `qti-interpolation-table` | Normative: the value is obtained "by looking up the value of the associated expression in the lookupTable associated with the outcome's declaration" (5.87) | error |
| `weight-declared` | In a test, the `weight-identifier` of a `qti-variable` names a `qti-weight` of the item reference it refers to; that of `qti-test-variables` and the like, which select several items, a `qti-weight` of at least one item reference (not checked with section references or XIncludes) | Practical: the value counts without the weight, and nothing says so | warning |

## Content and structure

| Check | What it checks | Basis | Level |
| --- | --- | --- | --- |
| `interaction-placement` | No interaction is inside modal or test feedback, a rubric block or template content, however deep, nor inside a feedback block or inline feedback of an item that is not adaptive. The XSD forbids most of these only as a direct child: in a `div` they pass | Normative: "A feedback element that forms part of a Non-adaptive Item must not contain an interaction object, either directly or indirectly" (5.49), and the like for inline feedback (5.52), modal feedback (5.93), rubric blocks (5.120), template blocks (5.145) and test feedback (5.157). Inline template content takes only static inline content (5.155.4) | error |
| `selection-possible` | `qti-selection` does not select more children than the section has, unless `with-replacement` is set (not checked with XInclude, or an extension in the `qti-selection`), nor fewer than the children with `required` | Normative: "The number of children to select may exceed the number of child elements defined only if with-replacement is true" (5.129.1); "It is an error if a section contains a selection rule that selects fewer child elements than the number of required elements it contains" (4.2.2, 5.6.2) | error |
| `navigation-rule-ignored` | In a test part with `navigation-mode` nonlinear, no section, section reference or item reference has a `qti-pre-condition` or `qti-branch-rule`. Those of the test part itself do count | Normative: "in nonlinear mode, pre-conditions are ignored" (4.2.9, 5.6.8) and "in nonlinear mode, branch rules are ignored" (4.2.10, 5.6.9). A warning, as the test works without them, though not as its author meant | warning |
| `bounds-ordered` | A minimum is not above its maximum: `min-time` of time limits, `min-strings` of an extended text interaction, `lower-bound` of a mapping, `normal-minimum` of an outcome, `min` of `qti-any-n` and the random numbers. 1EdTech's rules check this for the choices, associations and plays of interactions and for sliders | Practical: nothing lies between them | warning |
| `shape-coords` | A hot spot, an area map entry or `qti-inside` has the number of `coords` its `shape` takes: three for a circle, four for a rectangle or an ellipse, an even number of six or more for a polygon. The XSD allows each of these for every shape | Normative: "The interpretation of each length value is dependent on the value of the associated shape as follows" (7.9), with the lengths of each shape. A warning, as a delivery engine may still draw something | warning |

## Response processing

| Check | What it checks | Basis | Level |
| --- | --- | --- | --- |
| `response-processing-template` | The standard templates have what they need: `match_correct` a `RESPONSE` with a correct response; `map_response` a `RESPONSE` with a `qti-mapping`; `map_response_point` a `RESPONSE` of base-type point with a `qti-area-mapping`; all of them an outcome `SCORE`. A template is known by its name after `/rptemplates/`, so the Common Cartridge variants and the `www.imsglobal.org/question/qti_v3p0/rptemplates/` URLs count too. A correct response set in template processing counts | Informative, the description of the templates (2.5.1): "A response variable with [sic] called RESPONSE must have been declared and have an associated correct value. Similarly, the outcome variable SCORE must also have been declared." | error |
| `response-processing-template` | A template QTI 3 does not define has a `template-location` | Practical: a delivery engine that does not know the template cannot run it | warning |
| `mapping-declared` | `qti-map-response` uses a response variable with a `qti-mapping`; `qti-map-response-point` one of base-type point with a `qti-area-mapping` | Normative: "transforms it using the associated mapping, which must have been declared" (6.9.47, and 2.11.1.5) | error |
| `correct-response-declared` | `qti-correct` refers to a response that has a correct response, declared or set by template processing. Not reported for a response whose correct response the item tests with `qti-is-null`: it handles the NULL on purpose | Practical: `qti-correct` returns "NULL if no correct value was declared" (6.9.27, and 2.11.1.4), which the specification allows; but a comparison with NULL is never true, so the score can never be awarded | warning |
| `template-processing-scope` | Template processing does not use the value of a response or outcome variable | Normative: "An expression used in a qti-template-rule must not refer to the value of a response variable or outcome variable" (6.50, the template rules; there is no element `qti-template-rule`) | error |
| `interaction-response-type` | Each interaction is bound to a response variable of the base-type and cardinality the specification sets for it, for example identifier and single or multiple for `qti-choice-interaction` | Normative: "must be bound to a response variable with a base-type of identifier and single or multiple cardinality" (5.30 and the other interaction classes; also 2.4), and likewise for each interaction | error |
| `choice-value-exists` | A correct response or map key names only choices of its interaction; a pair names a choice on both sides. Checked when every interaction bound to the response offers fixed choices | Practical: the candidate can never give that answer | warning |
| `min-choices-possible` | A choice, inline choice, order, hot text, hotspot or graphic order interaction offers at least as many choices as its `min-choices` asks for. Not checked when choices are included with XInclude | Practical: the candidate can never give a response that satisfies the interaction | warning |
| `correct-response-possible` | A correct response does not have more values than the `max-choices` or `max-associations` of its interaction, nor fewer than the minimum, and lies within the bounds of its slider, which are rounded outwards for an integer (5.134.1, 5.134.2). In an order interaction with neither `min-choices` nor `max-choices` it orders all choices. Not checked when template processing sets the correct response. Only limits that are written count, not the default of 1: 1EdTech's own examples leave out `max-associations` in gap match interactions with several pairs | Practical: the candidate can never give the correct response. For an order interaction normative: "If unspecified, all of the choices must be ordered and max-choices is ignored" (5.97.2, 5.61.1). Less strict: with a `max-choices` alone nothing is reported, as the author asks for a subset | warning |
| `single-value` | A correct response or default value of a variable with cardinality single has one value | Practical: the variable holds one value, so the others are lost | warning |
| `max-choices-cardinality` | An interaction with a `max-choices` or `max-associations` other than 1 is not bound to a response variable of cardinality single. Only a maximum that is written is checked | Normative: "If max-choices is greater than 1 (or 0) then the interaction must be bound to a response with multiple cardinality" (5.30.2 and the other interactions; for `max-associations` 5.8.2 and the like). A warning, as the interaction still works for one choice | warning |
| `pair-direction` | The pairs in the correct response and the mapping of a match interaction go from the first set to the second, those of a gap match interaction from the choice to the gap. The correct response is not checked when template processing sets it | Normative: the identifiers of a directed pair "correspond to the source and destination objects" (8.13); "the first set defines the source choices and the second set the targets" (5.89.7). A warning, as it is the score that is wrong, not the document | warning |
| `map-key-unique` | A `qti-mapping` has one entry for each key, or two of which one is case-sensitive and the other is not | Practical: only one of the entries can count | warning |
| `outcome-type` | An item's `SCORE` and `MAXSCORE` have base-type float, and `PASSED` of an item or a test boolean | Normative: "SCORE needs to be a float", "MAXSCORE needs to be a float", "PASSED needs to be a boolean" (4.5). A warning, as an item works with an integer score too | warning |
| `completion-status-set` | The response processing of an adaptive item sets `completionStatus`. Not checked when it is a template, named or by its location, or the item has an XInclude | Informative: "Adaptive Items must maintain a suitable value and should set completionStatus to "completed" to indicate when the cycle of interaction, response processing and feedback must stop" (2.2.2.3) | warning |
| `test-expression-scope` | The expressions over the items of a test are not used in an item: `qti-number-correct`, `qti-number-incorrect`, `qti-number-presented`, `qti-number-responded`, `qti-number-selected`, and in template processing `qti-test-variables`, `qti-outcome-minimum` and `qti-outcome-maximum`, which 1EdTech's rules report in response processing | Normative: each of these expressions "can only be used in outcomes processing" (6.9.41, 6.9.58 to 6.9.64) | error |
| `variable-used` | In an item, every declared outcome variable is used in response processing, and every template variable in template processing. Not checked: items without response or template processing (scoring by hand is allowed), outcomes with `external-scored` (set outside response processing), and outcomes other than `SCORE` with a default value (a constant for reporting, such as `MAXSCORE`) | Normative: "Outcome variables are only relevant within the parent Item and so every declared variable must be referenced in the corresponding outcomes processing" (4.1.12), and for template variables "…in the corresponding template processing" (4.1.13). A warning, as the item works without. Less strict for the outcomes it leaves out; in the 1EdTech examples ten items declare `MAXSCORE` with a default and never use it | warning |

## References within a package

These run when a package is validated, after every file in it was read: they
compare what the documents refer to with the files the package holds.
References to other hosts (`https://…`) are not checked; whether they can be
reached depends on the moment, not on the package. A reference that leaves
the package (`../…`) counts as missing. An `href` that is not a valid URI
reference, such as `100%.png` for a file of that name (write `100%25.png`),
is reported under the check of the reference as not valid, not as missing;
a file the manifest names that way does not also get `file-in-manifest`. A
reference to an XML file that could not be read (too large, a corrupt entry)
is not checked for its document type: that file's own finding says what is
wrong.

| Check | What it checks | Basis | Level |
| --- | --- | --- | --- |
| `manifest-file-exists` | Every `href` of a resource and its files in `imsmanifest.xml` is a file in the package (with `xml:base` applied) | Practical: the package cannot deliver a resource it does not hold | error |
| `file-in-manifest` | Every file in the package is listed in the manifest. Not checked when `imsmanifest.xml` is not a QTI 3 manifest, which is reported on the manifest itself | Informative, the [Beginner's Guide](https://www.imsglobal.org/spec/qti/v3p0/guide) (5.1): a manifest "lists all the assets contained within the package" | warning |
| `item-ref-exists` | A `qti-assessment-item-ref` refers to an item in the package, a `qti-assessment-section-ref` to a section. An LTI link counts as an item, as the [Implementation Guide](https://www.imsglobal.org/spec/qti/v3p0/impl) describes in "Package with a Test and Items with LTI resources" | Practical: the test cannot load the item | error |
| `stimulus-ref-exists` | A `qti-assessment-stimulus-ref` refers to a stimulus in the package | Practical: the item cannot show the stimulus | error |
| `asset-exists` | `img`, `object`, `audio`, `video` (and its poster), `source`, `track`, `qti-stylesheet` and XInclude references are files in the package | Practical: the item cannot load them | error |
| `pci-module-exists` | The `primary-path` or `fallback-path` of a PCI module, and its module configurations, are files in the package; `.js` may be left out. A missing `primary-path` with a `fallback-path` that exists is a warning | Practical: the interaction cannot load | error, or warning |
| `catalog-file-exists` | The `qti-file-href` of a catalog card is a file in the package | Normative: a card's content is "either the HTML5 content itself or as a set of file references (these files MUST be contained in the corresponding QTI content package)" (5.26.3) | error |
| `template-location-exists` | A local `template-location` of response processing is a file in the package | Practical: a delivery engine that does not know the template cannot fetch it | warning |
| `item-ref-identifier-unique` | The item refs of a test and of the sections it includes with `qti-assessment-section-ref`, however deeply nested, have distinct identifiers across these documents; reported on the test, not on the sections, once per identifier. A section document that the test includes more than once, directly or through another section, is reported once: its item refs are then in the test more than once (a section that includes itself is `section-ref-cycle` instead). Within one document `test-identifier-unique` checks this; two tests may use the same item-ref identifier | Normative: "must be unique within the test" (4.2.1) | error |
| `section-ref-cycle` | No section document of a test includes itself with `qti-assessment-section-ref`, directly or through other sections; reported on the test, once per section that closes a cycle, with the documents of the cycle in the message. A cycle that no test reaches is not reported | Practical: a section cannot be a part of itself, the test has no end | error |
| `item-ref-variable-declared` | The `source-identifier` of a `qti-variable-mapping` is a variable the item declares, or a built-in one, and the `template-identifier` of a `qti-template-default` a template variable of the item | Informative: "All variables must be declared" (2.2.2) | error |
| `test-item-variable-declared` | A test's `ITEM.VARIABLE` refers to a variable the item declares, a built-in one, or a name that a `qti-variable-mapping` of the item ref gives one. The number of an instance, as in `ITEM.2.SCORE`, is left out (7.47). `ITEM` is an item ref of that test, or of a section it includes with `qti-assessment-section-ref`; two tests may use the same item-ref identifier for different items. Not checked when `ITEM` names different items in the test (see `item-ref-identifier-unique`) | Informative: "All variables must be declared" (2.2.2) | error |
| `adaptive-item-simultaneous` | An item reference in a test part with `submission-mode` simultaneous does not refer to an adaptive item. Checked for the item references in the test itself, not for those in a section it refers to | Normative: "adaptive items are not compatible with the simultaneous mode" (5.159.5). A warning, as the item is still shown, for one attempt, and 1EdTech's own example packages do it | warning |

## Value types

These follow the types of the declarations through every expression. An
operand whose type is not known, such as the result of a
`qti-custom-operator` or a variable of another item, is never reported.

| Check | What it checks | Basis | Level |
| --- | --- | --- | --- |
| `value-type` | Default and correct values, map keys and `qti-base-value`s are valid for their base type: an identifier is a name, an integer a whole number, a pair two identifiers, a point two whole numbers. An empty value is NULL and always valid | Normative: the value space of each base type, such as "A point value represents an integer tuple" (8.13). Informative: "Empty containers and empty strings are always treated as NULL values" (2.2.2) | error |
| `expression-type` | Every operator gets the base type and cardinality it takes, for example numbers for `qti-sum`, two values of the same base type and the same cardinality for `qti-match`, a single value then a container for `qti-member`, and a single boolean for a condition | Normative: the description of each expression in section 6.9, repeated in 2.11; for example "The match operator takes two sub-expressions which must both have the same base-type and cardinality" (6.9.21) | error |
| `assignment-type` | `qti-set-outcome-value`, `qti-set-template-value`, `qti-set-correct-response` and `qti-set-default-value` assign a value of the variable's base type and cardinality; an integer may be assigned to a float | Normative: "The expression which must have an effective base-type and cardinality that matches the base-type and cardinality of the outcome variable being set" (5.130.2). Less strict in one point, on purpose: an integer may be assigned to a float, although "floating point values can not be assigned to integer variables and vice-versa" (5.130, 6.32.3); `qti-integer-to-float` is what the specification asks for. The check does not report it, as the float's value space holds every integer and the value is not changed by the assignment | error |

## Limits

- **One package at a time.** A test that includes sections from files outside
  the package, or items on another host, is checked only as far as the
  package goes.
- **Known types only.** The type checks report only what is certain; a
  record field or a custom operator ends what they can follow.

## Changing a check

The checks in Go are in `internal/domain/qti/references.go` (references) and
`internal/adapter/rules/types.go` (value types), with their tests next to
them. The Schematron file is plain ISO Schematron with XPath 1.0, so it can be read and edited
like any other. Each pattern starts with a comment that quotes its basis.
After a change:

1. Run `go run ./cmd/fetchschemas` to compile the rules into the build. A
   test fails as long as you have not.
2. Add or adjust a document in `testdata/additional-checks/docs/` that makes
   the check fire, and one case that must pass.
3. Regenerate `testdata/additional-checks/expected.json` with the ISO
   Schematron reference implementation, as `reference.py` there describes.
   The tests compare the validator with it, and fail for any check that no
   document triggers.

To add checks for your own installation without changing this file, mount a
`.sch` file instead; see [Custom validators](custom-validators.md).
