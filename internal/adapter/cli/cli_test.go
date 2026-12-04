package cli_test

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"qti3-validator/internal/adapter/cli"
	"qti3-validator/internal/app"
	"qti3-validator/internal/app/report"
	"qti3-validator/internal/bootstrap"
	"qti3-validator/internal/domain/qti"
	"qti3-validator/internal/testutil"
)

var (
	validatorOnce sync.Once
	validator     *app.Validator
	validatorErr  error
)

// realValidator is the service's validator, compiled once for the package.
func realValidator(t *testing.T) *app.Validator {
	t.Helper()
	validatorOnce.Do(func() { validator, validatorErr = bootstrap.NewValidator(bootstrap.Options{}) })
	if validatorErr != nil {
		t.Fatal(validatorErr)
	}
	return validator
}

// run parses args and runs them as `validate` does, with stdin; it returns
// the status, stdout and stderr.
func run(t *testing.T, stdin string, opts func(*cli.Options), args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd, err := cli.Parse(args, &stdout, &stderr)
	if errors.Is(err, cli.ErrHelp) {
		return 0, stdout.String(), stderr.String()
	}
	if err != nil {
		return cli.ExitUsage, stdout.String(), stderr.String()
	}
	o := cli.Options{
		Validator:       realValidator(t),
		MaxDocumentSize: 10 << 20,
		MaxPackageSize:  100 << 20,
		PackageLimits:   qti.DefaultPackageLimits,
		Concurrency:     4,
		Generator:       "qti-validator test",
		Stdin:           strings.NewReader(stdin),
		Stdout:          &stdout,
		Stderr:          &stderr,
		Now:             func() time.Time { return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC) },
	}
	if opts != nil {
		opts(&o)
	}
	status := cli.Run(context.Background(), cmd, o)
	return status, stdout.String(), stderr.String()
}

var (
	validItem   = testutil.Testdata("valid/assessment-item.xml")
	invalidItem = testutil.Testdata("invalid/invalid-attribute.xml")
	malformed   = testutil.Testdata("invalid/malformed.xml")
	warningPkg  = testutil.Testdata("features/php-qti3/no-max-score-all-items.zip")
	validPkg    = filepath.Join(testutil.Testdata(".."), "examples", "valid.zip")
)

// unzip unpacks a ZIP into a new directory and returns it.
func unzip(t *testing.T, from string) string {
	t.Helper()
	zr, err := zip.OpenReader(from)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	dir := t.TempDir()
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		p := filepath.Join(dir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestExitStatus(t *testing.T) {
	packageDir := unzip(t, validPkg)
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"valid document", []string{validItem}, cli.ExitValid},
		{"invalid document", []string{invalidItem}, cli.ExitInvalid},
		{"malformed document", []string{malformed}, cli.ExitInvalid},
		{"warning passes", []string{warningPkg}, cli.ExitValid},
		{"warning fails with --fail-on warning", []string{"--fail-on", "warning", warningPkg}, cli.ExitInvalid},
		{"one invalid among valid ones", []string{validItem, invalidItem, validPkg}, cli.ExitInvalid},
		{"unpacked package", []string{packageDir}, cli.ExitValid},
		{"a path that does not exist", []string{"no/such/file.xml"}, cli.ExitUsage},
		{"no path", nil, cli.ExitUsage},
		{"unknown format", []string{"--format", "xml", validItem}, cli.ExitUsage},
		{"unknown QTI version", []string{"--qti-version", "2.2", validItem}, cli.ExitUsage},
		{"unknown validator", []string{"--validator", "Other", validItem}, cli.ExitUsage},
		{"unknown fail-on", []string{"--fail-on", "fatal", validItem}, cli.ExitUsage},
		{"standard input twice", []string{"-", "-"}, cli.ExitUsage},
		{"flags after paths", []string{validItem, "--format", "json"}, cli.ExitValid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, stdout, stderr := run(t, "", nil, tc.args...)
			if status != tc.want {
				t.Fatalf("status %d, want %d\nstdout:\n%s\nstderr:\n%s", status, tc.want, stdout, stderr)
			}
			if tc.want == cli.ExitUsage && !strings.Contains(stderr, "qti-validator validate:") {
				t.Fatalf("a usage error says what is wrong on stderr; got %q", stderr)
			}
		})
	}
}

// smallDocuments makes the validator's limit on a document, and the
// command's with it, 100 bytes.
func smallDocuments(t *testing.T) func(*cli.Options) {
	return func(o *cli.Options) {
		l := realValidator(t).Limits()
		l.MaxDocumentSize = 100
		o.Validator = realValidator(t).WithLimits(l)
		o.MaxDocumentSize = 100
	}
}

func TestTooLargeIsIncomplete(t *testing.T) {
	small := smallDocuments(t)
	status, stdout, _ := run(t, "", small, validItem, invalidItem)
	if status != cli.ExitIncomplete {
		t.Fatalf("status %d, want %d (incomplete wins over invalid)\n%s", status, cli.ExitIncomplete, stdout)
	}
	if !strings.Contains(stdout, "INCOMPLETE  too_large:") {
		t.Fatalf("missing the INCOMPLETE line:\n%s", stdout)
	}
	if !strings.Contains(stdout, "2 inputs: 0 valid, 0 invalid, 2 not validated to the end") {
		t.Fatalf("missing totals:\n%s", stdout)
	}
	status, _, _ = run(t, "", func(o *cli.Options) { o.MaxPackageSize = 100 }, warningPkg)
	if status != cli.ExitIncomplete {
		t.Fatalf("package over MAX_PACKAGE_SIZE: status %d", status)
	}
}

func TestTextOutput(t *testing.T) {
	status, stdout, _ := run(t, "", nil, validItem, invalidItem)
	if status != cli.ExitInvalid {
		t.Fatalf("status %d", status)
	}
	lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
	if !strings.HasPrefix(lines[0], filepath.ToSlash(validItem)) || !strings.Contains(lines[0], "  VALID  QTI 3.0.1") {
		t.Fatalf("first line %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], filepath.ToSlash(invalidItem)) || !strings.Contains(lines[1], "  ERROR  ") {
		t.Fatalf("second line %q", lines[1])
	}
	// A finding: location with line, outcome, code; its message indented below.
	if !strings.HasPrefix(lines[2], "  ") || !strings.Contains(lines[2], "  ERROR  ") || !strings.HasPrefix(lines[3], "    ") {
		t.Fatalf("finding lines %q, %q", lines[2], lines[3])
	}
	if last := lines[len(lines)-1]; last != "2 inputs: 1 valid, 1 invalid" {
		t.Fatalf("totals %q", last)
	}

	_, quiet, _ := run(t, "", nil, "-q", validItem, invalidItem)
	if strings.Contains(quiet, "VALID  QTI") {
		t.Fatalf("--quiet shows a VALID input:\n%s", quiet)
	}
}

func TestJSONLinesAreTheServiceReports(t *testing.T) {
	status, stdout, _ := run(t, "", nil, "--format", "json", validItem, warningPkg)
	if status != cli.ExitValid {
		t.Fatalf("status %d", status)
	}
	var reports []report.Report
	sc := bufio.NewScanner(strings.NewReader(stdout))
	sc.Buffer(nil, 16<<20)
	for sc.Scan() {
		var r report.Report
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("line is not a report: %v\n%s", err, sc.Text())
		}
		reports = append(reports, r)
	}
	if len(reports) != 2 {
		t.Fatalf("%d lines, want 2", len(reports))
	}
	if reports[0].Input != (report.Input{Name: filepath.ToSlash(validItem), Type: "XML"}) || reports[0].Summary.Outcome != "VALID" {
		t.Fatalf("first report %+v", reports[0])
	}
	if reports[1].Input.Type != "ZIP" || reports[1].Summary.Outcome != "WARNING" {
		t.Fatalf("second report %+v %+v", reports[1].Input, reports[1].Summary)
	}

	// The report of a document is the one the service makes of it.
	data, err := os.ReadFile(validItem)
	if err != nil {
		t.Fatal(err)
	}
	res := realValidator(t).ValidateDocument(context.Background(), app.ValidateDocument{Document: bytes.NewReader(data), Size: int64(len(data))})
	want := report.ForDocument(res, report.Meta{Generator: "qti-validator test", InputName: filepath.ToSlash(validItem), Now: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)})
	want.ID, reports[0].ID = "", ""
	got, _ := json.Marshal(reports[0])
	wantJSON, _ := json.Marshal(want)
	if !bytes.Equal(got, wantJSON) {
		t.Fatalf("report differs from the service's\n got %s\nwant %s", got, wantJSON)
	}
}

func TestJSONLineOfAnIncompleteInput(t *testing.T) {
	_, stdout, _ := run(t, "", smallDocuments(t), "--format", "json", validItem)
	var body struct {
		Input   struct{ Name, Type string }
		Code    string
		Message string
	}
	if err := json.Unmarshal([]byte(stdout), &body); err != nil {
		t.Fatal(err)
	}
	if body.Input.Name != filepath.ToSlash(validItem) || body.Code != "too_large" || body.Message == "" {
		t.Fatalf("got %+v", body)
	}
}

func TestGitHubAnnotations(t *testing.T) {
	status, stdout, _ := run(t, "", nil, "--format", "github", invalidItem, warningPkg)
	if status != cli.ExitInvalid {
		t.Fatalf("status %d", status)
	}
	var annotations []string
	for line := range strings.Lines(stdout) {
		if strings.HasPrefix(line, "::") {
			annotations = append(annotations, strings.TrimRight(line, "\n"))
		}
	}
	if !slices.ContainsFunc(annotations, func(a string) bool {
		return strings.HasPrefix(a, "::error file="+filepath.ToSlash(invalidItem)+",line=")
	}) {
		t.Fatalf("no error annotation on the document's line:\n%s", stdout)
	}
	if !slices.ContainsFunc(annotations, func(a string) bool {
		return strings.HasPrefix(a, "::warning file="+filepath.ToSlash(warningPkg))
	}) {
		t.Fatalf("no warning annotation on the package:\n%s", stdout)
	}
	for _, a := range annotations {
		if strings.Count(a, "::") != 2 {
			t.Fatalf("annotation not escaped: %q", a)
		}
	}
}

func TestStandardInput(t *testing.T) {
	data, err := os.ReadFile(validItem)
	if err != nil {
		t.Fatal(err)
	}
	status, stdout, _ := run(t, string(data), nil, "-")
	if status != cli.ExitValid || !strings.HasPrefix(stdout, "stdin  VALID") {
		t.Fatalf("status %d\n%s", status, stdout)
	}
	pkg, err := os.ReadFile(warningPkg)
	if err != nil {
		t.Fatal(err)
	}
	status, stdout, _ = run(t, string(pkg), nil, "--format", "json", "-")
	if status != cli.ExitValid || !strings.Contains(stdout, `"type":"ZIP"`) {
		t.Fatalf("a ZIP on standard input is a package: status %d\n%s", status, stdout)
	}
}

func TestDirectories(t *testing.T) {
	root := t.TempDir()
	write := func(rel, from string) {
		t.Helper()
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("b/item.xml", validItem)
	write("a/broken.xml", invalidItem)
	write("a/notes.txt", validItem)
	write(".git/ignored.xml", invalidItem)
	unpacked := unzip(t, validPkg)
	if err := filepath.WalkDir(unpacked, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(unpacked, p)
		write(filepath.Join("pkg", rel), p)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	write("pkg.zip", warningPkg)

	status, stdout, _ := run(t, "", nil, "--format", "json", root)
	if status != cli.ExitInvalid {
		t.Fatalf("status %d\n%s", status, stdout)
	}
	var names []string
	for line := range strings.Lines(stdout) {
		var r report.Report
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		names = append(names, strings.TrimPrefix(r.Input.Name, filepath.ToSlash(root)+"/")+" "+r.Input.Type)
	}
	want := []string{"a/broken.xml XML", "b/item.xml XML", "pkg ZIP", "pkg.zip ZIP"}
	if !slices.Equal(names, want) {
		t.Fatalf("inputs %q, want %q (lexical, a package directory as one, .git and .txt left out)", names, want)
	}

	empty := t.TempDir()
	if status, _, stderr := run(t, "", nil, empty); status != cli.ExitUsage || !strings.Contains(stderr, "holds no .xml or .zip") {
		t.Fatalf("an empty directory: status %d, %q", status, stderr)
	}
}

// An unpacked package gets the findings its ZIP gets.
func TestUnpackedPackageIsCheckedAsItsZIP(t *testing.T) {
	for _, from := range []string{validPkg, filepath.Join(testutil.Testdata(".."), "examples", "with-errors.zip")} {
		_, fromZIP, _ := run(t, "", nil, "--format", "json", from)
		_, fromDir, _ := run(t, "", nil, "--format", "json", unzip(t, from))
		var a, b report.Report
		if err := json.Unmarshal([]byte(fromZIP), &a); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(fromDir), &b); err != nil {
			t.Fatal(err)
		}
		if b.Input.Type != "ZIP" || a.Summary != b.Summary {
			t.Fatalf("%s: unpacked %+v, ZIP %+v", from, b.Summary, a.Summary)
		}
		key := func(items []report.Item) []string {
			var out []string
			for _, it := range items {
				out = append(out, it.Location.Resource+" "+it.Code+" "+it.Message)
			}
			slices.Sort(out)
			return out
		}
		for _, pair := range [][2][]report.Item{{a.Errors, b.Errors}, {a.Fatals, b.Fatals}, {a.Warnings, b.Warnings}} {
			if !slices.Equal(key(pair[0]), key(pair[1])) {
				t.Fatalf("%s: findings differ\nZIP      %q\nunpacked %q", from, key(pair[0]), key(pair[1]))
			}
		}
	}
}

func TestHelp(t *testing.T) {
	status, stdout, _ := run(t, "", nil, "-h")
	if status != 0 || !strings.HasPrefix(stdout, "Usage: qti-validator validate") {
		t.Fatalf("status %d\n%s", status, stdout)
	}
}
