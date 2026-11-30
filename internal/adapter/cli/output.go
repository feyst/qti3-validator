package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"qti3-validator/internal/app/report"
)

// outcomeIncomplete labels, in the text output, an input that has no report.
const outcomeIncomplete = "INCOMPLETE"

// writer writes the results of the inputs as they come, in the format of
// the command, and the totals at the end.
type writer struct {
	w             io.Writer
	format        string
	quiet         bool
	failOnWarning bool
	enc           *json.Encoder
}

func newWriter(cmd Command, w io.Writer) *writer {
	// The default encoder, as the service's: the same bytes as its reports.
	return &writer{w: w, format: cmd.Format, quiet: cmd.Quiet, failOnWarning: cmd.FailOnWarning, enc: json.NewEncoder(w)}
}

func (o *writer) write(r result) {
	switch o.format {
	case FormatJSON:
		o.writeJSON(r)
	case FormatGitHub:
		o.writeGitHub(r)
	default:
		o.writeText(r)
	}
}

// finish writes the totals, except in JSON, where every line is a report.
func (o *writer) finish(results []result) {
	if o.format != FormatJSON {
		writeTotals(o.w, results, o.failOnWarning)
	}
}

// writeText writes a line for the input, with its findings under it, the
// most severe first. With quiet, a VALID input is left out.
func (o *writer) writeText(r result) {
	name := printable(r.input.name)
	if r.report == nil {
		fmt.Fprintf(o.w, "%s  %s  %s: %s\n", name, outcomeIncomplete, r.code, printable(r.message))
		return
	}
	outcome := r.report.Summary.Outcome
	if o.quiet && outcome == outcomeValid {
		return
	}
	fmt.Fprintf(o.w, "%s  %s  %s\n", name, outcome, detail(r))
	fs := findings(r.report)
	for i := range fs {
		f := &fs[i]
		fmt.Fprintf(o.w, "  %s  %s  %s", printable(location(&f.item)), f.outcome, f.item.Code)
		if f.item.Location.Path != "" {
			fmt.Fprintf(o.w, "  %s", printable(f.item.Location.Path))
		}
		fmt.Fprintf(o.w, "\n    %s\n", printable(f.item.Message))
	}
}

// detail is what follows the outcome of an input: the QTI version for a
// valid one, else the number of findings of each kind.
func detail(r result) string {
	s := r.report.Summary
	var parts []string
	for _, c := range []struct {
		n    int
		what string
	}{
		{s.Exceptions, "exception"}, {s.Fatals, "fatal"}, {s.Errors, "error"}, {s.Warnings, "warning"},
	} {
		switch c.n {
		case 0:
		case 1:
			parts = append(parts, "1 "+c.what)
		default:
			parts = append(parts, strconv.Itoa(c.n)+" "+c.what+"s")
		}
	}
	if len(parts) == 0 {
		if v := r.report.Specification.Version; v != "" {
			return "QTI " + v
		}
		return ""
	}
	return strings.Join(parts, ", ")
}

// location is where a finding is: its resource, with line and column when
// known.
func location(it *report.Item) string {
	loc := it.Location.Resource
	if it.Location.Line > 0 {
		loc += ":" + strconv.Itoa(it.Location.Line)
		if it.Location.Column > 0 {
			loc += ":" + strconv.Itoa(it.Location.Column)
		}
	}
	return loc
}

// printable is s on one line, without control characters: names and
// messages come from the files, and must neither break the output into
// lines nor reach the terminal as escape sequences.
func printable(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	// A line that starts with :: is a command to GitHub Actions; a name
	// from the files must not give one.
	if strings.HasPrefix(s, "::") {
		s = "./" + s
	}
	return s
}

// writeTotals writes the line that counts the inputs by verdict.
func writeTotals(w io.Writer, results []result, failOnWarning bool) {
	valid, invalid, incomplete := 0, 0, 0
	for _, r := range results {
		switch {
		case r.report == nil || r.report.Summary.Outcome == outcomeException:
			incomplete++
		case failed(r.report.Summary.Outcome, failOnWarning):
			invalid++
		default:
			valid++
		}
	}
	noun := "inputs"
	if len(results) == 1 {
		noun = "input"
	}
	line := fmt.Sprintf("%d %s: %d valid, %d invalid", len(results), noun, valid, invalid)
	if incomplete > 0 {
		line += fmt.Sprintf(", %d not validated to the end", incomplete)
	}
	fmt.Fprintln(w, line)
}

// writeJSON writes the input's line: its report, as POST /api/validate
// answers it, or for an input without a report the error the service
// would answer, with the input's name.
func (o *writer) writeJSON(r result) {
	if r.report != nil {
		_ = o.enc.Encode(r.report)
		return
	}
	_ = o.enc.Encode(struct {
		Input   inputJSON `json:"input"`
		Code    string    `json:"code"`
		Message string    `json:"message"`
	}{inputJSON{r.input.name, r.typeName()}, r.code, r.message})
}

type inputJSON struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

// typeName is the report's input type: ZIP for a package, XML for a
// document, unknown for an input that could not be opened.
func (r result) typeName() string {
	switch {
	case r.isPackage || r.input.kind == kindFolder:
		return "ZIP"
	case r.code == "unreadable" || r.input.kind == kindStdin || r.input.kind == kindStream || r.input.kind == kindUnreadable:
		return ""
	}
	return "XML"
}

// writeGitHub writes a workflow command per finding, which GitHub Actions
// shows as an annotation on the file and line:
// https://docs.github.com/actions/reference/workflow-commands-for-github-actions
func (o *writer) writeGitHub(r result) {
	if r.report == nil {
		annotate(o.w, "error", r.input.filePath(""), 0, 0, r.code, r.message)
		return
	}
	fs := findings(r.report)
	for i := range fs {
		f := &fs[i]
		level := "error"
		if f.outcome == outcomeWarning {
			level = "warning"
		}
		resource := f.item.Location.Resource
		if r.isPackage && r.input.kind != kindFolder {
			// A file inside a ZIP has no path in the repository: the
			// annotation goes on the ZIP, and its message says where.
			msg := f.item.Message
			if resource != "" {
				msg = location(&f.item) + ": " + msg
			}
			annotate(o.w, level, r.input.filePath(""), 0, 0, f.item.Code, msg)
			continue
		}
		annotate(o.w, level, r.input.filePath(resource), f.item.Location.Line, f.item.Location.Column, f.item.Code, f.item.Message)
	}
}

// filePath is the path of a finding's file as given on the command line:
// the document, the file in an unpacked package, or the ZIP. Empty for
// standard input.
func (in input) filePath(resource string) string {
	switch in.kind {
	case kindFolder:
		// A resource in a package is written from its root: /items/a.xml.
		if r := strings.TrimPrefix(resource, "/"); r != "" {
			return path.Join(in.name, r)
		}
		return in.name
	case kindFile, kindUnreadable:
		return in.name
	case kindStdin, kindStream:
	}
	return ""
}

func annotate(w io.Writer, level, file string, line, col int, title, msg string) {
	if file == "" && line > 0 {
		pos := strconv.Itoa(line)
		if col > 0 {
			pos += ":" + strconv.Itoa(col)
		}
		msg = pos + ": " + msg
	}
	var props []string
	if file != "" {
		props = append(props, "file="+escapeProperty(file))
		if line > 0 {
			props = append(props, "line="+strconv.Itoa(line))
			if col > 0 {
				props = append(props, "col="+strconv.Itoa(col))
			}
		}
	}
	if title != "" {
		props = append(props, "title="+escapeProperty(title))
	}
	cmd := "::" + level
	if len(props) > 0 {
		cmd += " " + strings.Join(props, ",")
	}
	fmt.Fprintf(w, "%s::%s\n", cmd, escapeData(msg))
}

func escapeData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

func escapeProperty(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").Replace(s)
}
