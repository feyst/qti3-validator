package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"qti3-validator/internal/app/report"
)

// outcomeIncomplete labels, in the text output, an input that has no report.
const outcomeIncomplete = "INCOMPLETE"

// writeText writes a line per input, with its findings under it, the most
// severe first. With quiet, the VALID inputs are left out.
func writeText(w io.Writer, results []result, quiet bool) {
	width := 0
	for _, r := range results {
		width = max(width, min(len(r.input.name), 60))
	}
	for _, r := range results {
		if r.report == nil {
			fmt.Fprintf(w, "%-*s  %s  %s: %s\n", width, r.input.name, outcomeIncomplete, r.code, r.message)
			continue
		}
		outcome := r.report.Summary.Outcome
		if quiet && outcome == outcomeValid {
			continue
		}
		fmt.Fprintf(w, "%-*s  %s  %s\n", width, r.input.name, outcome, detail(r))
		fs := findings(r.report)
		for i := range fs {
			f := &fs[i]
			fmt.Fprintf(w, "  %s  %s  %s", location(f.item), f.outcome, f.item.Code)
			if f.item.Location.Path != "" {
				fmt.Fprintf(w, "  %s", f.item.Location.Path)
			}
			fmt.Fprintf(w, "\n    %s\n", oneLine(f.item.Message))
		}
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
func location(it report.Item) string {
	loc := it.Location.Resource
	if it.Location.Line > 0 {
		loc += ":" + strconv.Itoa(it.Location.Line)
		if it.Location.Column > 0 {
			loc += ":" + strconv.Itoa(it.Location.Column)
		}
	}
	return loc
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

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

// writeJSONLines writes one line per input: its report, as POST
// /api/validate answers it, or for an input without a report the error the
// service would answer, with the input's name.
func writeJSONLines(w io.Writer, results []result) {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, r := range results {
		if r.report != nil {
			_ = enc.Encode(r.report)
			continue
		}
		_ = enc.Encode(struct {
			Input   inputJSON `json:"input"`
			Code    string    `json:"code"`
			Message string    `json:"message"`
		}{inputJSON{r.input.name, r.input.typeName()}, r.code, r.message})
	}
}

type inputJSON struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

// typeName is the report's input type: XML or ZIP, unknown for standard
// input that could not be read.
func (in input) typeName() string {
	switch in.kind {
	case kindDocument:
		return "XML"
	case kindArchive, kindFolder:
		return "ZIP"
	case kindStdin:
	}
	return ""
}

// writeGitHub writes a workflow command per finding, which GitHub Actions
// shows as an annotation on the file and line:
// https://docs.github.com/actions/reference/workflow-commands-for-github-actions
func writeGitHub(w io.Writer, results []result) {
	for _, r := range results {
		if r.report == nil {
			annotate(w, "error", r.input.filePath(""), 0, 0, r.code, r.message)
			continue
		}
		fs := findings(r.report)
		for i := range fs {
			f := &fs[i]
			level := "error"
			if f.outcome == outcomeWarning {
				level = "warning"
			}
			msg := f.item.Message
			file := r.input.filePath(f.item.Location.Resource)
			if r.input.kind == kindArchive && f.item.Location.Resource != "" {
				// A file inside a ZIP has no path in the repository; the
				// annotation goes on the ZIP and names the file.
				msg = f.item.Location.Resource + ": " + msg
			}
			annotate(w, level, file, f.item.Location.Line, f.item.Location.Column, f.item.Code, msg)
		}
	}
}

// filePath is the path in the repository of a finding's resource: the
// document, the file in an unpacked package, or the ZIP.
func (in input) filePath(resource string) string {
	switch in.kind {
	case kindFolder:
		// A resource in a package is written from its root: /items/a.xml.
		if r := strings.TrimPrefix(resource, "/"); r != "" {
			return in.name + "/" + r
		}
		return in.name
	case kindDocument, kindArchive:
		return in.name
	case kindStdin:
	}
	return ""
}

func annotate(w io.Writer, level, file string, line, col int, title, msg string) {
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
