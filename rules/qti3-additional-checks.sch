<?xml version="1.0" encoding="UTF-8"?>
<!--
  Additional checks for QTI 3 items and tests.

  These rules run on every QTI 3.0.0 and 3.0.1 document, after the XSD and
  the Schematron rules 1EdTech embeds in the XSDs. Each rule checks either a
  requirement of the QTI 3 specification, in its normative sections or in
  the informative ones, or something that makes an item impossible to run as
  written. Style and quality are out of scope. docs/additional-checks.md
  describes every check, quotes its basis and says which of these it is:
  https://www.imsglobal.org/spec/qti/v3p0/info

  The pattern id is what a report shows as the generator of a finding
  ("schematron|<pattern id>"), so it stays stable once released. A failed
  assert is an error; one with role="warning" is a warning.

  Only XPath 1.0 within the document is used. Checks that need other files
  in a package are not Schematron and live in the validator itself.

  The build compiles this file (go run ./cmd/fetchschemas); run that again
  after a change.
-->
<sch:schema xmlns:sch="http://purl.oclc.org/dsdl/schematron" queryBinding="xslt">
  <sch:title>QTI 3 additional checks</sch:title>
  <sch:ns prefix="qti" uri="http://www.imsglobal.org/xsd/imsqtiasi_v3p0"/>
  <sch:ns prefix="xi" uri="http://www.w3.org/2001/XInclude"/>

  <!-- The variables a document declares. -->
  <sch:let name="responses" value="//qti:qti-response-declaration/@identifier"/>
  <sch:let name="outcomes" value="//qti:qti-outcome-declaration/@identifier"/>
  <sch:let name="templates" value="//qti:qti-template-declaration/@identifier"/>
  <sch:let name="contexts" value="//qti:qti-context-declaration/@identifier"/>

  <!-- The sections of a test, and the weights of its items. -->
  <sch:let name="sections" value="//qti:qti-assessment-section/@identifier"/>
  <sch:let name="weights" value="//qti:qti-weight/@identifier"/>

  <!--
    Interactions must be bound to a declared response variable.
    "All variables must be declared"; response-identifier is "The response
    variable associated with the interaction".
  -->
  <sch:pattern id="response-declaration-exists">
    <sch:rule context="qti:qti-assessment-item//qti:*[@response-identifier]">
      <sch:assert test="@response-identifier = $responses">
        <sch:name/> is bound to '<sch:value-of select="@response-identifier"/>', which is not a declared response variable.
      </sch:assert>
      <sch:assert test="not(@string-identifier) or @string-identifier = $responses">
        <sch:name/> has string-identifier '<sch:value-of select="@string-identifier"/>', which is not a declared response variable.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    Expressions and displayed variables must refer to declared or built-in
    variables. "All variables must be declared except for the built-in
    session variables"; built in are numAttempts, duration (response),
    completionStatus (outcome) and QTI_CONTEXT (context).
  -->
  <sch:pattern id="variable-declared">
    <sch:rule context="qti:qti-assessment-item//qti:qti-correct | qti:qti-assessment-item//qti:qti-map-response | qti:qti-assessment-item//qti:qti-map-response-point">
      <sch:assert test="@identifier = $responses">
        <sch:name/> refers to '<sch:value-of select="@identifier"/>', which is not a declared response variable.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-assessment-item//qti:qti-variable | qti:qti-assessment-item//qti:qti-default">
      <sch:assert test="@identifier = $responses or @identifier = $outcomes or @identifier = $templates or @identifier = $contexts
                        or @identifier = 'numAttempts' or @identifier = 'duration' or @identifier = 'completionStatus' or @identifier = 'QTI_CONTEXT'">
        <sch:name/> refers to '<sch:value-of select="@identifier"/>', which is not a declared variable.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-assessment-item//qti:qti-printed-variable">
      <sch:assert test="@identifier = $outcomes or @identifier = $templates or @identifier = 'completionStatus'">
        <sch:name/> refers to '<sch:value-of select="@identifier"/>', which is not a declared outcome or template variable.
      </sch:assert>
    </sch:rule>
    <!--
      In a test, a name with a dot refers to a variable of an item, section
      or test part (checked by test-item-variable); any other name to a
      variable of the test.
    -->
    <sch:rule context="qti:qti-assessment-test//qti:qti-variable[not(contains(@identifier, '.'))] | qti:qti-assessment-test//qti:qti-default">
      <sch:assert test="@identifier = $outcomes or @identifier = $contexts or @identifier = 'duration' or @identifier = 'QTI_CONTEXT'">
        <sch:name/> refers to '<sch:value-of select="@identifier"/>', which is not a variable declared in the test.
      </sch:assert>
    </sch:rule>
    <!--
      Some operators take a number or the name of a variable that holds it.
      A number starts with a digit, a sign or a point, or is INF; a name
      never does.
    -->
    <sch:rule context="qti:qti-assessment-item//qti:qti-index | qti:qti-assessment-item//qti:qti-repeat | qti:qti-assessment-item//qti:qti-any-n
                       | qti:qti-assessment-item//qti:qti-random-integer | qti:qti-assessment-item//qti:qti-random-float
                       | qti:qti-assessment-item//qti:qti-round-to | qti:qti-assessment-item//qti:qti-equal-rounded">
      <sch:let name="name" value="normalize-space(concat(@n, @number-repeats, @figures))"/>
      <sch:let name="min" value="normalize-space(@min)"/>
      <sch:let name="max" value="normalize-space(@max)"/>
      <sch:assert test="translate(substring($name, 1, 1), '0123456789+-.', '') = ''
                        or $name = $responses or $name = $outcomes or $name = $templates or $name = $contexts or $name = 'numAttempts'">
        <sch:name/> takes its number from '<sch:value-of select="$name"/>', which is not a declared variable.
      </sch:assert>
      <sch:assert test="translate(substring($min, 1, 1), '0123456789+-.', '') = '' or $min = 'INF' or $min = 'NaN'
                        or $min = $responses or $min = $outcomes or $min = $templates or $min = $contexts or $min = 'numAttempts' or $min = 'duration'">
        <sch:name/> takes its min from '<sch:value-of select="@min"/>', which is not a declared variable.
      </sch:assert>
      <sch:assert test="translate(substring($max, 1, 1), '0123456789+-.', '') = '' or $max = 'INF' or $max = 'NaN'
                        or $max = $responses or $max = $outcomes or $max = $templates or $max = $contexts or $max = 'numAttempts' or $max = 'duration'">
        <sch:name/> takes its max from '<sch:value-of select="@max"/>', which is not a declared variable.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    Rules that set a variable must name one of the right kind: "All variables
    must be declared except for the built-in session variables" (2.2.2). In a
    test only the outcome rules occur. Only in items and tests: a standalone
    response processing template has no declarations of its own.
  -->
  <sch:pattern id="set-target-declared">
    <sch:rule context="qti:qti-assessment-item//qti:qti-set-outcome-value | qti:qti-assessment-item//qti:qti-lookup-outcome-value
                       | qti:qti-assessment-test//qti:qti-set-outcome-value | qti:qti-assessment-test//qti:qti-lookup-outcome-value">
      <sch:assert test="@identifier = $outcomes or @identifier = 'completionStatus'">
        <sch:name/> sets '<sch:value-of select="@identifier"/>', which is not a declared outcome variable.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-assessment-item//qti:qti-set-template-value">
      <sch:assert test="@identifier = $templates">
        <sch:name/> sets '<sch:value-of select="@identifier"/>', which is not a declared template variable.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-assessment-item//qti:qti-set-correct-response">
      <sch:assert test="@identifier = $responses">
        <sch:name/> sets '<sch:value-of select="@identifier"/>', which is not a declared response variable.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-assessment-item//qti:qti-set-default-value">
      <sch:assert test="@identifier = $responses or @identifier = $outcomes">
        <sch:name/> sets '<sch:value-of select="@identifier"/>', which is not a declared response or outcome variable.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    Feedback and conditional content are shown or hidden by an identifier
    variable: "The identifier of an outcome variable that must have a
    base-type of identifier and be of either single or multiple
    cardinality", and the same for template variables.
  -->
  <sch:pattern id="show-hide-variable">
    <sch:rule context="qti:qti-assessment-item//qti:*[@outcome-identifier] | qti:qti-assessment-test//qti:qti-test-feedback">
      <sch:let name="decl" value="//qti:qti-outcome-declaration[@identifier = current()/@outcome-identifier]"/>
      <sch:assert test="$decl or @outcome-identifier = 'completionStatus'">
        <sch:name/> refers to '<sch:value-of select="@outcome-identifier"/>', which is not a declared outcome variable.
      </sch:assert>
      <sch:assert test="not($decl) or ($decl/@base-type = 'identifier' and ($decl/@cardinality = 'single' or $decl/@cardinality = 'multiple'))">
        <sch:name/> refers to outcome variable '<sch:value-of select="@outcome-identifier"/>', which must have base-type identifier and single or multiple cardinality.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-assessment-item//qti:*[@template-identifier][not(self::qti:qti-template-variable)]">
      <sch:let name="decl" value="//qti:qti-template-declaration[@identifier = current()/@template-identifier]"/>
      <sch:assert test="$decl">
        <sch:name/> refers to '<sch:value-of select="@template-identifier"/>', which is not a declared template variable.
      </sch:assert>
      <sch:assert test="not($decl) or ($decl/@base-type = 'identifier' and ($decl/@cardinality = 'single' or $decl/@cardinality = 'multiple'))">
        <sch:name/> refers to template variable '<sch:value-of select="@template-identifier"/>', which must have base-type identifier and single or multiple cardinality.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    "There are two built-in response variables: 'numAttempts' and
    'duration'. These are declared implicitly and must not appear in a
    'response declaration'." The same holds for the outcome variable
    'completionStatus'.
  -->
  <sch:pattern id="builtin-not-declared">
    <sch:rule context="qti:qti-response-declaration[@identifier = 'numAttempts' or @identifier = 'duration']">
      <sch:assert test="false()">
        The built-in response variable '<sch:value-of select="@identifier"/>' must not be declared.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-outcome-declaration[@identifier = 'completionStatus']">
      <sch:assert test="false()">
        The built-in outcome variable 'completionStatus' must not be declared.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    Identifiers must be unique. "All item variables declared in an item share
    the same namespace" (4.5.1). A choice's identifier "must not be used by
    any other choice or item variable" (5.67.1); 1EdTech's own
    examples reuse choice identifiers in different interactions of one item,
    so this checks less: within the interaction, where a duplicate makes a
    response ambiguous.
  -->
  <sch:pattern id="identifier-unique">
    <sch:rule context="qti:qti-assessment-item/qti:qti-response-declaration | qti:qti-assessment-item/qti:qti-outcome-declaration
                       | qti:qti-assessment-item/qti:qti-template-declaration | qti:qti-assessment-item/qti:qti-context-declaration
                       | qti:qti-assessment-test/qti:qti-outcome-declaration | qti:qti-assessment-test/qti:qti-context-declaration">
      <sch:assert test="count(../*[self::qti:qti-response-declaration or self::qti:qti-outcome-declaration or self::qti:qti-template-declaration or self::qti:qti-context-declaration][@identifier = current()/@identifier]) = 1">
        Variable '<sch:value-of select="@identifier"/>' is declared more than once.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-assessment-item//qti:*[self::qti:qti-simple-choice or self::qti:qti-inline-choice or self::qti:qti-hottext
                       or self::qti:qti-hotspot-choice or self::qti:qti-simple-associable-choice or self::qti:qti-associable-hotspot
                       or self::qti:qti-gap-text or self::qti:qti-gap-img or self::qti:qti-gap]">
      <sch:let name="interaction" value="ancestor::qti:*[substring(local-name(), string-length(local-name()) - 11) = '-interaction'][1]"/>
      <sch:assert test="count($interaction//qti:*[self::qti:qti-simple-choice or self::qti:qti-inline-choice or self::qti:qti-hottext
                        or self::qti:qti-hotspot-choice or self::qti:qti-simple-associable-choice or self::qti:qti-associable-hotspot
                        or self::qti:qti-gap-text or self::qti:qti-gap-img or self::qti:qti-gap][@identifier = current()/@identifier]) &lt;= 1">
        Choice identifier '<sch:value-of select="@identifier"/>' is used by more than one choice in the same interaction.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    "The identifier of the section or item reference must be unique within
    the test and must not be the identifier of any testPart."
  -->
  <sch:pattern id="test-identifier-unique">
    <sch:rule context="qti:qti-assessment-test//qti:*[self::qti:qti-test-part or self::qti:qti-assessment-section
                       or self::qti:qti-assessment-section-ref or self::qti:qti-assessment-item-ref]">
      <sch:assert test="count(//qti:*[self::qti:qti-test-part or self::qti:qti-assessment-section or self::qti:qti-assessment-section-ref
                        or self::qti:qti-assessment-item-ref][@identifier = current()/@identifier]) = 1">
        Identifier '<sch:value-of select="@identifier"/>' is used by more than one test part, section or item reference in the test.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    "In the case of an item or section, the target must refer to an item or
    section in the same test-part that has not yet been presented. For
    test-parts, the target must refer to another test-part." The EXIT_
    values are the special targets. A test part that includes sections from
    other files is not checked.

    "Not yet presented" is the following axis of the item or section the
    rule belongs to. The test looks the target up by its identifier and
    then checks that it follows: it comes after that item or section in
    document order, (.. | target)[1] being the first of the two, and is not
    inside it. Walking the following axis for every rule would take the
    square of the number of items.
  -->
  <sch:pattern id="branch-target-exists">
    <sch:rule context="qti:qti-test-part/qti:qti-branch-rule">
      <sch:assert test="@target = 'EXIT_TEST' or @target = 'EXIT_TESTPART' or @target = 'EXIT_SECTION'
                        or //qti:qti-test-part[@identifier = current()/@target][generate-id() != generate-id(current()/..)]">
        Branch rule target '<sch:value-of select="@target"/>' is not another test part of the test, nor EXIT_TEST.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-assessment-section/qti:qti-branch-rule | qti:qti-assessment-item-ref/qti:qti-branch-rule">
      <sch:assert test="@target = 'EXIT_SECTION' or @target = 'EXIT_TESTPART' or @target = 'EXIT_TEST'
                        or ancestor::qti:qti-test-part[1]//qti:qti-assessment-section-ref
                        or (//qti:*[self::qti:qti-assessment-section or self::qti:qti-assessment-item-ref][@identifier = current()/@target])
                           [generate-id(ancestor::qti:qti-test-part[1]) = generate-id(current()/ancestor::qti:qti-test-part[1])]
                           [generate-id((current()/.. | .)[1]) = generate-id(current()/..)]
                           [not(ancestor-or-self::qti:*[generate-id() = generate-id(current()/..)])]">
        Branch rule target '<sch:value-of select="@target"/>' is not an item or section later in the same test part, nor EXIT_SECTION, EXIT_TESTPART or EXIT_TEST.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    In a test, a variable named "X.VAR" refers to variable VAR of item
    reference, section or test part X. Whether the item declares VAR needs
    the item's file and is not checked here. A test that includes sections
    from other files is not checked.
  -->
  <sch:pattern id="test-item-variable">
    <sch:rule context="qti:qti-assessment-test//qti:qti-variable[contains(@identifier, '.') and not(@identifier = //qti:qti-outcome-declaration/@identifier)]">
      <sch:assert test="//qti:qti-assessment-section-ref
                        or substring-before(@identifier, '.') = //qti:*[self::qti:qti-assessment-item-ref or self::qti:qti-assessment-section or self::qti:qti-test-part]/@identifier">
        <sch:name/> refers to '<sch:value-of select="@identifier"/>', but the test has no item reference, section or test part '<sch:value-of select="substring-before(@identifier, '.')"/>'.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    Practical: outcome processing that selects items by section, such as
    qti-test-variables with a section-identifier, selects none when the test
    has no such section, so the score it computes misses them. Not checked
    in a test with section references or XIncludes: the section may be in
    another file.
  -->
  <sch:pattern id="section-identifier-exists">
    <sch:rule context="qti:qti-assessment-test//qti:*[@section-identifier]">
      <sch:assert role="warning" test="@section-identifier = $sections or //qti:qti-assessment-section-ref or //xi:include">
        <sch:name/> selects the items of section '<sch:value-of select="@section-identifier"/>', but the test has no section with that identifier, so it selects none.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    Practical: a weight-identifier names a qti-weight of the item reference.
    Without that weight the value counts unweighted, and nothing says so. An
    item that the test does not reference is for test-item-variable to
    report, or is in another file. For an element that selects several
    items, one of them must have the weight. A name with a dot that the test
    itself declares is a variable of the test, not of an item. The weights
    of one item reference are compared one by one: it has a few, and the
    step budget stops a document with thousands.
  -->
  <sch:pattern id="weight-declared">
    <sch:rule context="qti:qti-assessment-test//qti:qti-variable[@weight-identifier]">
      <sch:let name="item" value="//qti:qti-assessment-item-ref[@identifier = substring-before(current()/@identifier, '.')]"/>
      <sch:assert role="warning" test="@identifier = $outcomes or not($item) or $item/qti:qti-weight/@identifier = @weight-identifier or $item//xi:include">
        <sch:name/> weights '<sch:value-of select="@identifier"/>' by '<sch:value-of select="@weight-identifier"/>', but the item reference has no qti-weight with that identifier.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-assessment-test//qti:*[@weight-identifier]">
      <sch:assert role="warning" test="@weight-identifier = $weights or //qti:qti-assessment-section-ref or //xi:include">
        <sch:name/> weights its items by '<sch:value-of select="@weight-identifier"/>', but no item reference of the test has a qti-weight with that identifier.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    Practical: a candidate cannot make more choices than the interaction
    offers, so no response satisfies a higher min-choices. Choices may also
    come from an XInclude, which is not resolved here.
  -->
  <sch:pattern id="min-choices-possible">
    <sch:rule context="qti:qti-choice-interaction[@min-choices] | qti:qti-order-interaction[@min-choices]">
      <sch:assert role="warning" test="not(@min-choices &gt; count(.//qti:qti-simple-choice)) or .//xi:include">
        <sch:name/> requires at least <sch:value-of select="@min-choices"/> choices, but offers only <sch:value-of select="count(.//qti:qti-simple-choice)"/>.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-inline-choice-interaction[@min-choices]">
      <sch:assert role="warning" test="not(@min-choices &gt; count(.//qti:qti-inline-choice)) or .//xi:include">
        <sch:name/> requires at least <sch:value-of select="@min-choices"/> choices, but offers only <sch:value-of select="count(.//qti:qti-inline-choice)"/>.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-hottext-interaction[@min-choices]">
      <sch:assert role="warning" test="not(@min-choices &gt; count(.//qti:qti-hottext)) or .//xi:include">
        <sch:name/> requires at least <sch:value-of select="@min-choices"/> choices, but offers only <sch:value-of select="count(.//qti:qti-hottext)"/>.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-hotspot-interaction[@min-choices] | qti:qti-graphic-order-interaction[@min-choices]">
      <sch:assert role="warning" test="not(@min-choices &gt; count(.//qti:qti-hotspot-choice)) or .//xi:include">
        <sch:name/> requires at least <sch:value-of select="@min-choices"/> choices, but offers only <sch:value-of select="count(.//qti:qti-hotspot-choice)"/>.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    The standard response processing templates need specific variables:
    "A response variable with [sic] called RESPONSE must have been declared and have an
    associated correct value. Similarly, the outcome variable SCORE must
    also have been declared." (match_correct); "Both variables must have
    been declared and RESPONSE must have an associated mapping"
    (map_response); "Both variables must been declared and RESPONSE must
    have base-type point" (map_response_point, which uses the area
    mapping). The Common Cartridge variants are the same templates. A
    template is known by its name after "/rptemplates/", so both the
    https://purl.imsglobal.org/spec/qti/v3p0/rptemplates/ URLs of the
    specification and the www.imsglobal.org/question/qti_v3p0/rptemplates/
    URLs in 1EdTech's examples count. A correct response set by template
    processing counts as a correct response.

    A template the specification does not define, without a
    template-location to fetch it from, cannot be run by a delivery engine
    that does not know it: a warning.
  -->
  <sch:pattern id="response-processing-template">
    <sch:rule context="qti:qti-assessment-item/qti:qti-response-processing[normalize-space(@template)]">
      <sch:let name="name" value="substring-before(concat(substring-after(@template, '/rptemplates/'), '.xml'), '.xml')"/>
      <sch:let name="match" value="$name = 'match_correct' or $name = 'CC2_match' or $name = 'CC2_match_basic'"/>
      <sch:let name="map" value="$name = 'map_response' or $name = 'CC2_map_response'"/>
      <sch:let name="point" value="$name = 'map_response_point'"/>
      <sch:let name="response" value="//qti:qti-response-declaration[@identifier = 'RESPONSE']"/>
      <sch:assert test="not($match or $map or $point) or $response">
        Response processing template '<sch:value-of select="$name"/>' needs a response variable RESPONSE, which is not declared.
      </sch:assert>
      <sch:assert test="not($match or $map or $point) or //qti:qti-outcome-declaration[@identifier = 'SCORE']">
        Response processing template '<sch:value-of select="$name"/>' needs an outcome variable SCORE, which is not declared.
      </sch:assert>
      <sch:assert test="not($match and $response) or $response/qti:qti-correct-response
                        or //qti:qti-template-processing//qti:qti-set-correct-response[@identifier = 'RESPONSE']">
        Response processing template '<sch:value-of select="$name"/>' needs a correct response for RESPONSE.
      </sch:assert>
      <sch:assert test="not($map and $response) or $response/qti:qti-mapping">
        Response processing template '<sch:value-of select="$name"/>' needs a qti-mapping for RESPONSE.
      </sch:assert>
      <sch:assert test="not($point and $response) or ($response/@base-type = 'point' and $response/qti:qti-area-mapping)">
        Response processing template 'map_response_point' needs RESPONSE with base-type point and a qti-area-mapping.
      </sch:assert>
      <sch:assert role="warning" test="$match or $map or $point or @template-location">
        Response processing template '<sch:value-of select="@template"/>' is not defined by QTI 3 and has no template-location.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    qti-map-response "looks up the value of a response variable and then
    transforms it using the associated mapping, which must have been
    declared"; qti-map-response-point needs "a response variable that must
    be of base-type point" and its area mapping.
  -->
  <sch:pattern id="mapping-declared">
    <sch:rule context="qti:qti-map-response">
      <sch:let name="decl" value="//qti:qti-response-declaration[@identifier = current()/@identifier]"/>
      <sch:assert test="not($decl) or $decl/qti:qti-mapping">
        qti-map-response uses response variable '<sch:value-of select="@identifier"/>', which has no qti-mapping.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-map-response-point">
      <sch:let name="decl" value="//qti:qti-response-declaration[@identifier = current()/@identifier]"/>
      <sch:assert test="not($decl) or ($decl/@base-type = 'point' and $decl/qti:qti-area-mapping)">
        qti-map-response-point uses response variable '<sch:value-of select="@identifier"/>', which must have base-type point and a qti-area-mapping.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    qti-correct "looks up the declaration of a response variable and returns
    the associated qti-correct-response or NULL if no correct value was
    declared". A comparison with NULL is never true, so response processing
    that compares with a correct response the variable does not have can
    never award the score. A correct response set by template processing
    counts. A warning: the specification allows the NULL. A qti-correct
    inside qti-is-null asks exactly whether there is one, so it is not
    reported, nor any qti-correct of a response the item tests that way: it
    handles the NULL on purpose.
  -->
  <sch:pattern id="correct-response-declared">
    <sch:rule context="qti:qti-assessment-item//qti:qti-correct[not(parent::qti:qti-is-null)]">
      <sch:let name="decl" value="//qti:qti-response-declaration[@identifier = current()/@identifier]"/>
      <sch:assert role="warning" test="not($decl) or $decl/qti:qti-correct-response
                                       or //qti:qti-is-null/qti:qti-correct[@identifier = current()/@identifier]
                                       or //qti:qti-template-processing//qti:qti-set-correct-response[@identifier = current()/@identifier]">
        qti-correct uses the correct response of '<sch:value-of select="@identifier"/>', which has none, so it is always NULL.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    "An expression used in a qti-template-rule must not refer to the value
    of a response variable or outcome variable."
  -->
  <sch:pattern id="template-processing-scope">
    <sch:rule context="qti:qti-template-processing//qti:*[self::qti:qti-variable or self::qti:qti-map-response or self::qti:qti-map-response-point]">
      <sch:assert test="not(@identifier = $responses or @identifier = $outcomes
                        or @identifier = 'numAttempts' or @identifier = 'duration' or @identifier = 'completionStatus')">
        Template processing must not use the value of response or outcome variable '<sch:value-of select="@identifier"/>'.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    Each interaction "must be bound to a response variable with" a given
    base-type and cardinality, as the specification states per interaction.
    Each rule names them in $base-types and $cardinalities; an empty
    $base-types leaves the base-type free. A record response has no
    base-type.
  -->
  <sch:pattern id="interaction-response-type">
    <sch:rule abstract="true" id="binding">
      <sch:let name="decl" value="//qti:qti-response-declaration[@identifier = current()/@response-identifier]"/>
      <sch:assert test="not($decl) or contains($cardinalities, concat(' ', $decl/@cardinality, ' '))">
        <sch:name/> must be bound to a response variable with cardinality<sch:value-of select="$cardinalities"/>but '<sch:value-of select="@response-identifier"/>' has cardinality <sch:value-of select="$decl/@cardinality"/>.
      </sch:assert>
      <sch:assert test="not($decl) or $base-types = '' or $decl/@cardinality = 'record' or contains($base-types, concat(' ', $decl/@base-type, ' '))">
        <sch:name/> must be bound to a response variable with base-type<sch:value-of select="$base-types"/>but '<sch:value-of select="@response-identifier"/>' has base-type <sch:value-of select="$decl/@base-type"/>.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-choice-interaction | qti:qti-hottext-interaction | qti:qti-hotspot-interaction">
      <sch:let name="base-types" value="' identifier '"/>
      <sch:let name="cardinalities" value="' single multiple '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
    <sch:rule context="qti:qti-order-interaction | qti:qti-graphic-order-interaction">
      <sch:let name="base-types" value="' identifier '"/>
      <sch:let name="cardinalities" value="' ordered '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
    <sch:rule context="qti:qti-inline-choice-interaction">
      <sch:let name="base-types" value="' identifier '"/>
      <sch:let name="cardinalities" value="' single '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
    <sch:rule context="qti:qti-associate-interaction | qti:qti-graphic-associate-interaction">
      <sch:let name="base-types" value="' pair '"/>
      <sch:let name="cardinalities" value="' single multiple '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
    <sch:rule context="qti:qti-match-interaction | qti:qti-gap-match-interaction">
      <sch:let name="base-types" value="' directedPair '"/>
      <sch:let name="cardinalities" value="' single multiple '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
    <sch:rule context="qti:qti-graphic-gap-match-interaction">
      <sch:let name="base-types" value="' directedPair '"/>
      <sch:let name="cardinalities" value="' multiple '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
    <sch:rule context="qti:qti-select-point-interaction | qti:qti-position-object-interaction">
      <sch:let name="base-types" value="' point '"/>
      <sch:let name="cardinalities" value="' single multiple '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
    <sch:rule context="qti:qti-text-entry-interaction">
      <sch:let name="base-types" value="''"/>
      <sch:let name="cardinalities" value="' single record '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
    <sch:rule context="qti:qti-extended-text-interaction">
      <sch:let name="base-types" value="''"/>
      <sch:let name="cardinalities" value="' single multiple ordered record '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
    <sch:rule context="qti:qti-slider-interaction">
      <sch:let name="base-types" value="' integer float '"/>
      <sch:let name="cardinalities" value="' single '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
    <sch:rule context="qti:qti-media-interaction">
      <sch:let name="base-types" value="' integer '"/>
      <sch:let name="cardinalities" value="' single '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
    <sch:rule context="qti:qti-upload-interaction | qti:qti-drawing-interaction">
      <sch:let name="base-types" value="' file '"/>
      <sch:let name="cardinalities" value="' single '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
    <sch:rule context="qti:qti-end-attempt-interaction">
      <sch:let name="base-types" value="' boolean '"/>
      <sch:let name="cardinalities" value="' single '"/>
      <sch:extends rule="binding"/>
    </sch:rule>
  </sch:pattern>

  <!--
    A correct response or map key that names no choice of the interaction
    can never be given by the candidate. Checked only for responses whose
    interactions all offer fixed choices. A warning, and a heuristic: the
    specification does not forbid it.
  -->
  <sch:pattern id="choice-value-exists">
    <sch:rule context="qti:qti-assessment-item/qti:qti-response-declaration[@base-type = 'identifier' or @base-type = 'pair' or @base-type = 'directedPair']">
      <sch:let name="bound" value="//qti:*[@response-identifier = current()/@identifier]"/>
      <sch:let name="fixed" value="count($bound) > 0 and count($bound[self::qti:qti-choice-interaction or self::qti:qti-order-interaction
                                   or self::qti:qti-inline-choice-interaction or self::qti:qti-hottext-interaction
                                   or self::qti:qti-hotspot-interaction or self::qti:qti-graphic-order-interaction
                                   or self::qti:qti-associate-interaction or self::qti:qti-graphic-associate-interaction
                                   or self::qti:qti-match-interaction or self::qti:qti-gap-match-interaction
                                   or self::qti:qti-graphic-gap-match-interaction]) = count($bound)"/>
      <sch:let name="choices" value="$bound//qti:*[self::qti:qti-simple-choice or self::qti:qti-inline-choice or self::qti:qti-hottext
                                     or self::qti:qti-hotspot-choice or self::qti:qti-simple-associable-choice or self::qti:qti-associable-hotspot
                                     or self::qti:qti-gap-text or self::qti:qti-gap-img or self::qti:qti-gap]/@identifier"/>
      <sch:let name="single" value="@base-type = 'identifier'"/>
      <!-- Values that name no choice: a whole identifier, or either half of a pair. -->
      <sch:let name="bad-values" value="qti:qti-correct-response/qti:qti-value[($single and not(normalize-space(.) = $choices))
                                        or (not($single) and not(substring-before(normalize-space(.), ' ') = $choices and substring-after(normalize-space(.), ' ') = $choices))]"/>
      <sch:let name="bad-keys" value="qti:qti-mapping/qti:qti-map-entry[($single and not(normalize-space(@map-key) = $choices))
                                      or (not($single) and not(substring-before(normalize-space(@map-key), ' ') = $choices and substring-after(normalize-space(@map-key), ' ') = $choices))]"/>
      <sch:assert role="warning" test="not($fixed) or not($bad-values)">
        The correct response of '<sch:value-of select="@identifier"/>' names '<sch:value-of select="normalize-space($bad-values[1])"/>', which is not a choice of its interaction.
      </sch:assert>
      <sch:assert role="warning" test="not($fixed) or not($bad-keys)">
        The mapping of '<sch:value-of select="@identifier"/>' has key '<sch:value-of select="normalize-space($bad-keys[1]/@map-key)"/>', which is not a choice of its interaction.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    "Outcome variables are only relevant within the parent Item and so every
    declared variable must be referenced in the corresponding outcomes
    processing", and the same for template variables and template
    processing. The item works without, so this is a warning. A standard
    response processing template references SCORE. An item without response
    processing, such as one that is scored by hand, is not checked: having
    no scoring is allowed. Not checked either: an outcome with
    external-scored, which is set outside response processing by
    definition, and an outcome other than SCORE with a default value: when
    nothing sets it, it holds a constant for reporting, such as MAXSCORE in
    many items. SCORE is the score; a default does not excuse response
    processing that never sets it. The processing is that of the item, the
    only one of the document, written from the root so that the validator
    looks the identifier up instead of walking the processing for every
    declaration.
  -->
  <sch:pattern id="variable-used">
    <sch:rule context="qti:qti-assessment-item[qti:qti-response-processing/@template or qti:qti-response-processing/*]/qti:qti-outcome-declaration[not(@external-scored) and (not(qti:qti-default-value) or @identifier = 'SCORE')]">
      <sch:assert role="warning" test="//qti:qti-response-processing//qti:*[@identifier = current()/@identifier]
                                       or (@identifier = 'SCORE' and ../qti:qti-response-processing/@template)">
        Outcome variable '<sch:value-of select="@identifier"/>' is declared but not used in response processing.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-assessment-item[qti:qti-template-processing/*]/qti:qti-template-declaration">
      <sch:assert role="warning" test="//qti:qti-template-processing//qti:*[@identifier = current()/@identifier]">
        Template variable '<sch:value-of select="@identifier"/>' is declared but not used in template processing.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    "Each response variable declared may be bound to one and only one
    interaction" (5.115). With two, the answer to the one replaces the answer to
    the other.
  -->
  <sch:pattern id="response-bound-once">
    <sch:rule context="qti:qti-assessment-item/qti:qti-item-body//qti:*[@response-identifier]">
      <sch:assert test="count(//qti:*[self::qti:qti-associate-interaction or self::qti:qti-choice-interaction or self::qti:qti-custom-interaction
                        or self::qti:qti-drawing-interaction or self::qti:qti-end-attempt-interaction or self::qti:qti-extended-text-interaction
                        or self::qti:qti-gap-match-interaction or self::qti:qti-graphic-associate-interaction or self::qti:qti-graphic-gap-match-interaction
                        or self::qti:qti-graphic-order-interaction or self::qti:qti-hotspot-interaction or self::qti:qti-hottext-interaction
                        or self::qti:qti-inline-choice-interaction or self::qti:qti-match-interaction or self::qti:qti-media-interaction
                        or self::qti:qti-order-interaction or self::qti:qti-portable-custom-interaction or self::qti:qti-position-object-interaction
                        or self::qti:qti-select-point-interaction or self::qti:qti-slider-interaction or self::qti:qti-text-entry-interaction
                        or self::qti:qti-upload-interaction][@response-identifier = current()/@response-identifier]) &lt;= 1">
        <sch:name/> is bound to response variable '<sch:value-of select="@response-identifier"/>', to which another interaction is bound too.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    Where an interaction may not be: "A feedback element that forms part of
    a Non-adaptive Item must not contain an interaction object, either
    directly or indirectly"; "The content of the modalFeedback must not
    contain any interactions"; a template block "must not contain any
    interactions, either directly or indirectly"; rubric blocks "must not
    contain interactions"; test feedback "must not contain an interaction
    object, either directly or indirectly" (5.49, 5.93, 5.145, 5.120, 5.157).
    The XSD forbids most of them as a direct child, but not deeper, such as
    in a div.
  -->
  <sch:pattern id="interaction-placement">
    <sch:rule context="qti:qti-modal-feedback//qti:*[@response-identifier] | qti:qti-test-feedback//qti:*[@response-identifier] | qti:qti-rubric-block//qti:*[@response-identifier]
                       | qti:qti-template-block//qti:*[@response-identifier] | qti:qti-template-inline//qti:*[@response-identifier]">
      <sch:assert test="false()">
        <sch:name/> is inside <sch:value-of select="name(ancestor::qti:*[self::qti:qti-modal-feedback or self::qti:qti-test-feedback or self::qti:qti-rubric-block or self::qti:qti-template-block or self::qti:qti-template-inline][1])"/>, which must not contain interactions.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-assessment-item[not(normalize-space(@adaptive) = 'true' or normalize-space(@adaptive) = '1')]//qti:qti-feedback-block//qti:*[@response-identifier]
                       | qti:qti-assessment-item[not(normalize-space(@adaptive) = 'true' or normalize-space(@adaptive) = '1')]//qti:qti-feedback-inline//qti:*[@response-identifier]">
      <sch:assert test="false()">
        <sch:name/> is inside <sch:value-of select="name(ancestor::qti:*[self::qti:qti-feedback-block or self::qti:qti-feedback-inline][1])"/>, which must not contain interactions in an item that is not adaptive.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    qti-lookup-outcome-value "sets the value of an outcome variable to the
    value obtained by looking up the value of the associated expression in
    the lookupTable associated with the outcome's declaration" (5.87).
  -->
  <sch:pattern id="lookup-table-declared">
    <sch:rule context="qti:qti-lookup-outcome-value">
      <sch:let name="decl" value="//qti:qti-outcome-declaration[@identifier = current()/@identifier]"/>
      <sch:assert test="not($decl) or $decl/qti:qti-match-table or $decl/qti:qti-interpolation-table">
        qti-lookup-outcome-value sets outcome variable '<sch:value-of select="@identifier"/>', which has no qti-match-table or qti-interpolation-table.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    A variable of single cardinality has one value, so a second qti-value
    is lost or makes the response impossible to give.
  -->
  <sch:pattern id="single-value">
    <sch:rule context="qti:qti-correct-response[../@cardinality = 'single'] | qti:qti-default-value[../@cardinality = 'single']">
      <sch:assert role="warning" test="count(qti:qti-value[normalize-space(.)]) &lt;= 1">
        <sch:name/> of '<sch:value-of select="../@identifier"/>' has <sch:value-of select="count(qti:qti-value[normalize-space(.)])"/> values, but the variable has cardinality single.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    "If max-choices is greater than 1 (or 0) then the interaction must be
    bound to a response with multiple cardinality" (5.30.2 and the other
    interactions), and the same for max-associations. A warning, as the
    interaction works for one choice. Only a maximum that is written is
    checked, not the default.
  -->
  <sch:pattern id="max-choices-cardinality">
    <sch:rule context="qti:qti-choice-interaction[@max-choices] | qti:qti-hottext-interaction[@max-choices] | qti:qti-hotspot-interaction[@max-choices]
                       | qti:qti-select-point-interaction[@max-choices] | qti:qti-position-object-interaction[@max-choices]">
      <sch:let name="decl" value="//qti:qti-response-declaration[@identifier = current()/@response-identifier]"/>
      <sch:assert role="warning" test="not($decl/@cardinality = 'single') or @max-choices = 1 or number(@max-choices) != number(@max-choices)">
        <sch:name/> has max-choices <sch:value-of select="@max-choices"/>, but its response variable '<sch:value-of select="@response-identifier"/>' has cardinality single and holds one choice.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-associate-interaction[@max-associations] | qti:qti-graphic-associate-interaction[@max-associations]
                       | qti:qti-match-interaction[@max-associations] | qti:qti-gap-match-interaction[@max-associations]">
      <sch:let name="decl" value="//qti:qti-response-declaration[@identifier = current()/@response-identifier]"/>
      <sch:assert role="warning" test="not($decl/@cardinality = 'single') or @max-associations = 1 or number(@max-associations) != number(@max-associations)">
        <sch:name/> has max-associations <sch:value-of select="@max-associations"/>, but its response variable '<sch:value-of select="@response-identifier"/>' has cardinality single and holds one pair.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    Practical: a correct response with more values than the interaction lets
    the candidate give, or fewer than it asks for, can never be given. Zero
    means no maximum. Only limits that are written are checked: 1EdTech's
    own examples leave out max-associations where the default of 1 would
    make their correct response impossible.
  -->
  <sch:pattern id="correct-response-possible">
    <sch:rule abstract="true" id="possible">
      <sch:let name="decl" value="//qti:qti-response-declaration[@identifier = current()/@response-identifier]"/>
      <sch:let name="replaced" value="//qti:qti-set-correct-response[@identifier = current()/@response-identifier]"/>
      <sch:let name="values" value="count($decl/qti:qti-correct-response/qti:qti-value[normalize-space(.)])"/>
      <sch:assert role="warning" test="$replaced or not($max > 0) or not($values > $max)">
        The correct response of '<sch:value-of select="@response-identifier"/>' has <sch:value-of select="$values"/> values, but <sch:name/> allows at most <sch:value-of select="$max"/>.
      </sch:assert>
      <sch:assert role="warning" test="$replaced or $values = 0 or not($values &lt; $min)">
        The correct response of '<sch:value-of select="@response-identifier"/>' has <sch:value-of select="$values"/> values, but <sch:name/> requires at least <sch:value-of select="$min"/>.
      </sch:assert>
    </sch:rule>
    <!--
      An order interaction without min-choices: "all of the choices must be
      ordered and max-choices is ignored" (5.97.2, 5.61.1). With a
      max-choices alone the author asks for a subset all the same, so that
      is not checked. Nor are choices that a template variable may hide.
    -->
    <sch:rule context="qti:qti-order-interaction[not(@min-choices)] | qti:qti-graphic-order-interaction[not(@min-choices)]">
      <sch:let name="decl" value="//qti:qti-response-declaration[@identifier = current()/@response-identifier]"/>
      <sch:let name="replaced" value="//qti:qti-set-correct-response[@identifier = current()/@response-identifier]"/>
      <sch:let name="values" value="count($decl/qti:qti-correct-response/qti:qti-value[normalize-space(.)])"/>
      <sch:let name="choices" value="qti:qti-simple-choice | qti:qti-hotspot-choice"/>
      <sch:assert role="warning" test="$replaced or @max-choices or $values = 0 or $values = count($choices) or $choices/@template-identifier or .//xi:include">
        The correct response of '<sch:value-of select="@response-identifier"/>' has <sch:value-of select="$values"/> values, but <sch:name/> has <sch:value-of select="count($choices)"/> choices, which must all be ordered.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-choice-interaction | qti:qti-order-interaction | qti:qti-hottext-interaction | qti:qti-hotspot-interaction
                       | qti:qti-graphic-order-interaction | qti:qti-select-point-interaction | qti:qti-position-object-interaction">
      <sch:let name="max" value="number(@max-choices)"/>
      <sch:let name="min" value="number(@min-choices)"/>
      <sch:extends rule="possible"/>
    </sch:rule>
    <sch:rule context="qti:qti-associate-interaction | qti:qti-graphic-associate-interaction | qti:qti-match-interaction
                       | qti:qti-gap-match-interaction | qti:qti-graphic-gap-match-interaction">
      <sch:let name="max" value="number(@max-associations)"/>
      <sch:let name="min" value="number(@min-associations)"/>
      <sch:extends rule="possible"/>
    </sch:rule>
    <sch:rule context="qti:qti-slider-interaction">
      <sch:let name="decl" value="//qti:qti-response-declaration[@identifier = current()/@response-identifier]"/>
      <sch:let name="replaced" value="//qti:qti-set-correct-response[@identifier = current()/@response-identifier]"/>
      <sch:let name="correct" value="$decl/qti:qti-correct-response/qti:qti-value"/>
      <!-- For an integer the bounds are rounded outwards (5.134.1, 5.134.2). -->
      <sch:assert role="warning" test="$replaced or not($correct &lt; floor(@lower-bound)) and not($correct > ceiling(@upper-bound))
                                       and ($decl/@base-type = 'integer' or not($correct &lt; @lower-bound or $correct > @upper-bound))">
        The correct response of '<sch:value-of select="@response-identifier"/>' is <sch:value-of select="normalize-space($correct[1])"/>, which is outside the bounds of the slider, <sch:value-of select="@lower-bound"/> to <sch:value-of select="@upper-bound"/>.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    The two identifiers of a directedPair "correspond to the source and
    destination objects" (8.13): in a match
    interaction from a choice of the first set to one of the second, in a
    gap match interaction from the gap choice to the gap. The other way
    around the pair is never the candidate's. choice-value-exists reports
    values that are no choices at all.
  -->
  <sch:pattern id="pair-direction">
    <sch:rule abstract="true" id="direction">
      <sch:let name="decl" value="//qti:qti-response-declaration[@identifier = current()/@response-identifier]"/>
      <sch:let name="replaced" value="//qti:qti-set-correct-response[@identifier = current()/@response-identifier]"/>
      <sch:let name="reversed-value" value="$decl/qti:qti-correct-response/qti:qti-value[substring-before(normalize-space(.), ' ') = $targets
                                            and substring-after(normalize-space(.), ' ') = $sources]"/>
      <sch:let name="reversed-key" value="$decl/qti:qti-mapping/qti:qti-map-entry[substring-before(normalize-space(@map-key), ' ') = $targets
                                          and substring-after(normalize-space(@map-key), ' ') = $sources]"/>
      <sch:assert role="warning" test="$replaced or not($reversed-value)">
        The correct response of '<sch:value-of select="@response-identifier"/>' has the pair '<sch:value-of select="normalize-space($reversed-value[1])"/>' the wrong way around: in <sch:name/> a pair goes from <sch:value-of select="$order"/>.
      </sch:assert>
      <sch:assert role="warning" test="not($reversed-key)">
        The mapping of '<sch:value-of select="@response-identifier"/>' has the pair '<sch:value-of select="normalize-space($reversed-key[1]/@map-key)"/>' the wrong way around: in <sch:name/> a pair goes from <sch:value-of select="$order"/>.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-match-interaction">
      <sch:let name="sources" value="qti:qti-simple-match-set[1]/qti:qti-simple-associable-choice/@identifier"/>
      <sch:let name="targets" value="qti:qti-simple-match-set[2]/qti:qti-simple-associable-choice/@identifier"/>
      <sch:let name="order" value="'the first set to the second'"/>
      <sch:extends rule="direction"/>
    </sch:rule>
    <sch:rule context="qti:qti-gap-match-interaction | qti:qti-graphic-gap-match-interaction">
      <sch:let name="sources" value="qti:qti-gap-text/@identifier | qti:qti-gap-img/@identifier"/>
      <sch:let name="targets" value=".//qti:qti-gap/@identifier | .//qti:qti-associable-hotspot/@identifier"/>
      <sch:let name="order" value="'the choice to the gap'"/>
      <sch:extends rule="direction"/>
    </sch:rule>
  </sch:pattern>

  <!--
    Practical: two entries for one key, of which only one can count.
  -->
  <sch:pattern id="map-key-unique">
    <sch:rule context="qti:qti-mapping/qti:qti-map-entry">
      <sch:assert role="warning" test="count(../qti:*[self::qti:qti-map-entry][@map-key = current()/@map-key]) = 1
                                       or count(../qti:*[self::qti:qti-map-entry][@map-key = current()/@map-key]) = 2
                                          and ../qti:qti-map-entry[@map-key = current()/@map-key]
                                                [(normalize-space(@case-sensitive) = 'true' or normalize-space(@case-sensitive) = '1')
                                                 != (normalize-space(current()/@case-sensitive) = 'true' or normalize-space(current()/@case-sensitive) = '1')]">
        The mapping of '<sch:value-of select="../../@identifier"/>' has more than one qti-map-entry with key '<sch:value-of select="@map-key"/>'.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    Practical: a minimum above its maximum leaves nothing between them.
    1EdTech's rules check this for the choices, associations and plays of
    interactions and the bounds of a slider. A bound may be the name of a
    variable; that is no number, and a comparison with it is false.
  -->
  <sch:pattern id="bounds-ordered">
    <sch:rule context="qti:qti-time-limits">
      <sch:assert role="warning" test="not(@min-time > @max-time)">
        qti-time-limits has min-time <sch:value-of select="@min-time"/>, which is more than its max-time <sch:value-of select="@max-time"/>.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-extended-text-interaction">
      <sch:assert role="warning" test="not(@max-strings > 0) or not(@min-strings > @max-strings)">
        qti-extended-text-interaction has min-strings <sch:value-of select="@min-strings"/>, which is more than its max-strings <sch:value-of select="@max-strings"/>.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-mapping | qti:qti-area-mapping">
      <sch:assert role="warning" test="not(@lower-bound > @upper-bound)">
        <sch:name/> of '<sch:value-of select="../@identifier"/>' has lower-bound <sch:value-of select="@lower-bound"/>, which is more than its upper-bound <sch:value-of select="@upper-bound"/>.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-outcome-declaration">
      <sch:assert role="warning" test="not(@normal-minimum > @normal-maximum)">
        Outcome variable '<sch:value-of select="@identifier"/>' has normal-minimum <sch:value-of select="@normal-minimum"/>, which is more than its normal-maximum <sch:value-of select="@normal-maximum"/>.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-any-n | qti:qti-random-integer | qti:qti-random-float">
      <sch:assert role="warning" test="not(@min > @max)">
        <sch:name/> has min <sch:value-of select="@min"/>, which is more than its max <sch:value-of select="@max"/>.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    "The number of children to select may exceed the number of child
    elements defined only if with-replacement is true" (5.129.1); "It is an
    error if a section contains a selection rule that selects fewer child
    elements than the number of required elements it contains" (4.2.2).
    "Sub-sections always count as 1". XInclude may bring in more children,
    and so may an extension in the selection (5.129.4).
  -->
  <sch:pattern id="selection-possible">
    <sch:rule context="qti:qti-assessment-section/qti:qti-selection">
      <sch:let name="children" value="../qti:qti-assessment-item-ref | ../qti:qti-assessment-section | ../qti:qti-assessment-section-ref"/>
      <sch:let name="required" value="count($children[normalize-space(@required) = 'true' or normalize-space(@required) = '1'])"/>
      <sch:assert test="not(@select > count($children)) or normalize-space(@with-replacement) = 'true' or normalize-space(@with-replacement) = '1'
                       or * or ../xi:include">
        qti-selection selects <sch:value-of select="@select"/> of the children of section '<sch:value-of select="../@identifier"/>', which has only <sch:value-of select="count($children)"/>.
      </sch:assert>
      <sch:assert test="not(@select &lt; $required)">
        qti-selection selects <sch:value-of select="@select"/> of the children of section '<sch:value-of select="../@identifier"/>', but <sch:value-of select="$required"/> of them are required.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    The names the specification reserves a meaning for: "SCORE needs to be a
    float", "MAXSCORE needs to be a float", "PASSED needs to be a boolean"
    (4.5). A warning, as an item works with an integer score too.
  -->
  <sch:pattern id="outcome-type">
    <sch:rule context="qti:qti-assessment-item/qti:qti-outcome-declaration[@identifier = 'SCORE' or @identifier = 'MAXSCORE']">
      <sch:assert role="warning" test="not(@base-type) or @base-type = 'float'">
        Outcome variable '<sch:value-of select="@identifier"/>' has base-type <sch:value-of select="@base-type"/>, but should be a float.
      </sch:assert>
    </sch:rule>
    <sch:rule context="qti:qti-outcome-declaration[@identifier = 'PASSED']">
      <sch:assert role="warning" test="not(@base-type) or @base-type = 'boolean'">
        Outcome variable 'PASSED' has base-type <sch:value-of select="@base-type"/>, but should be a boolean.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    "The interpretation of each length value is dependent on the value of
    the associated shape" (7.9): a circle has three numbers, a rectangle or
    an ellipse four, a polygon an even number, of three points or more. The XSD allows any of these for every shape. The
    coordinates of the default shape, the whole image, mean nothing.
  -->
  <sch:pattern id="shape-coords">
    <sch:rule context="qti:qti-hotspot-choice | qti:qti-associable-hotspot | qti:qti-area-map-entry | qti:qti-inside">
      <sch:let name="numbers" value="string-length(@coords) - string-length(translate(@coords, ',', '')) + 1"/>
      <sch:assert role="warning" test="not(@shape = 'circle') or $numbers = 3">
        <sch:name/> has shape circle, which takes 3 coordinates, but has <sch:value-of select="$numbers"/>: '<sch:value-of select="@coords"/>'.
      </sch:assert>
      <sch:assert role="warning" test="not(@shape = 'rect' or @shape = 'ellipse') or $numbers = 4">
        <sch:name/> has shape <sch:value-of select="@shape"/>, which takes 4 coordinates, but has <sch:value-of select="$numbers"/>: '<sch:value-of select="@coords"/>'.
      </sch:assert>
      <sch:assert role="warning" test="not(@shape = 'poly') or ($numbers >= 6 and $numbers mod 2 = 0)">
        <sch:name/> has shape poly, which takes the two coordinates of three points or more, but has <sch:value-of select="$numbers"/>: '<sch:value-of select="@coords"/>'.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    "Adaptive Items must maintain a suitable value and should set
    completionStatus to "completed" to indicate when the cycle of
    interaction, response processing and feedback must stop" (2.2.2.3). Not checked with a template or an
    XInclude, where the rule may be in another file.
  -->
  <sch:pattern id="completion-status-set">
    <sch:rule context="qti:qti-assessment-item[normalize-space(@adaptive) = 'true' or normalize-space(@adaptive) = '1']">
      <sch:assert role="warning" test="qti:qti-response-processing//qti:*[self::qti:qti-set-outcome-value or self::qti:qti-lookup-outcome-value][@identifier = 'completionStatus']
                                       or qti:qti-response-processing/@template or qti:qti-response-processing/@template-location or .//xi:include">
        The item is adaptive, but its response processing never sets completionStatus, so it never tells that the item is completed.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    The expressions over the items of a test "can only be used in outcomes
    processing" (6.9.41, 6.9.58 to 6.9.64). 1EdTech's rules report
    qti-test-variables, qti-outcome-minimum and qti-outcome-maximum in
    response processing, so those are checked in template processing only.
  -->
  <sch:pattern id="test-expression-scope">
    <sch:rule context="qti:qti-assessment-item//qti:qti-number-correct | qti:qti-assessment-item//qti:qti-number-incorrect
                       | qti:qti-assessment-item//qti:qti-number-presented | qti:qti-assessment-item//qti:qti-number-responded
                       | qti:qti-assessment-item//qti:qti-number-selected | qti:qti-template-processing//qti:qti-test-variables
                       | qti:qti-template-processing//qti:qti-outcome-minimum | qti:qti-template-processing//qti:qti-outcome-maximum">
      <sch:assert test="false()">
        <sch:name/> is about the items of a test, so it must not be used in an item.
      </sch:assert>
    </sch:rule>
  </sch:pattern>

  <!--
    "in nonlinear mode, pre-conditions are ignored" (4.2.9, 5.6.8), "in
    nonlinear mode, branch rules are ignored" (4.2.10, 5.6.9). Those of a
    test part itself do count.
  -->
  <sch:pattern id="navigation-rule-ignored">
    <sch:rule context="qti:qti-test-part[@navigation-mode = 'nonlinear']//qti:qti-pre-condition[not(parent::qti:qti-test-part)]
                       | qti:qti-test-part[@navigation-mode = 'nonlinear']//qti:qti-branch-rule[not(parent::qti:qti-test-part)]">
      <sch:assert role="warning" test="false()">
        <sch:name/> of '<sch:value-of select="../@identifier"/>' is ignored, as its test part has navigation-mode nonlinear.
      </sch:assert>
    </sch:rule>
  </sch:pattern>
</sch:schema>
