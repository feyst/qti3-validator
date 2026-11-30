package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"qti3-validator/internal/adapter/cli"
	"qti3-validator/internal/adapter/httpapi"
	"qti3-validator/internal/config"
	"qti3-validator/internal/domain/qti"
	"qti3-validator/internal/testutil"
)

// The lines of --format json are the bytes POST /api/validate answers,
// apart from the report's id and time.
func TestJSONIsByteIdenticalToTheService(t *testing.T) {
	cfg := config.Default()
	srv := httptest.NewServer(httpapi.New(httpapi.Options{
		MaxPackageSize: cfg.MaxPackageSize, MaxDocumentSize: cfg.MaxRequestSize,
		MaxConcurrent: cfg.MaxConcurrent, RequestTimeout: cfg.RequestTimeout,
	}, realValidator(t), slog.New(slog.DiscardHandler)).Handler())
	t.Cleanup(srv.Close)
	volatile := regexp.MustCompile(`"(id|generated|generator)":"[^"]*"`)
	for _, file := range []string{malformed, invalidItem, warningPkg} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.ToSlash(file)
		resp, err := http.Post(srv.URL+"/api/validate?name="+name, "", bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		want, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		_, got, _ := run(t, "", nil, "--format", "json", file)
		if a, b := volatile.ReplaceAll([]byte(got), nil), volatile.ReplaceAll(want, nil); !bytes.Equal(a, b) {
			t.Fatalf("%s: CLI and service differ\nCLI     %s\nservice %s", file, a, b)
		}
	}
}

func TestPathsAreCleanedAndLinksOnTheCommandLineFollowed(t *testing.T) {
	pkg := unzip(t, validPkg)
	status, stdout, _ := run(t, "", nil, "--format", "github", "--fail-on", "warning", pkg+"/")
	if status != cli.ExitValid || strings.Contains(stdout, "//") {
		t.Fatalf("a trailing slash: status %d\n%s", status, stdout)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(pkg, link); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	status, stdout, _ = run(t, "", nil, link)
	if status != cli.ExitValid || !strings.HasPrefix(stdout, filepath.ToSlash(link)+"  VALID") {
		t.Fatalf("a link to a package directory: status %d\n%s", status, stdout)
	}
	// In an unpacked package, a file's annotation is on that file.
	withErrors := unzip(t, filepath.Join(testutil.Testdata(".."), "examples", "with-errors.zip"))
	_, stdout, _ = run(t, "", nil, "--format", "github", withErrors+"/")
	if !strings.Contains(stdout, "file="+escapePath(filepath.ToSlash(withErrors))+"/items/") {
		t.Fatalf("no annotation on a file of the package:\n%s", stdout)
	}
}

func escapePath(s string) string {
	return strings.NewReplacer(":", "%3A", ",", "%2C").Replace(s)
}

func TestUnreadableDirectoryIsIncompleteAndTheRestIsValidated(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every directory")
	}
	root := t.TempDir()
	data, err := os.ReadFile(validItem)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.xml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(root, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	status, stdout, _ := run(t, "", nil, root)
	if status != cli.ExitIncomplete || !strings.Contains(stdout, "a.xml  VALID") || !strings.Contains(stdout, "locked  INCOMPLETE  unreadable:") {
		t.Fatalf("status %d\n%s", status, stdout)
	}
}

// The limits of a package apply to an unpacked one as to its ZIP: the size
// to the ZIP, compressed, and the number of files with the same code.
func TestUnpackedPackageLimitsAreThoseOfItsZIP(t *testing.T) {
	withErrorsZIP := filepath.Join(testutil.Testdata(".."), "examples", "with-errors.zip")
	dir := unzip(t, withErrorsZIP)
	info, err := os.Stat(withErrorsZIP)
	if err != nil {
		t.Fatal(err)
	}
	roomy := func(o *cli.Options) { o.MaxPackageSize = info.Size() * 2 }
	if status, stdout, _ := run(t, "", roomy, dir); status != cli.ExitInvalid {
		t.Fatalf("an unpacked package whose files add up to more than MAX_PACKAGE_SIZE, but whose ZIP does not: status %d\n%s", status, stdout)
	}
	fewFiles := func(o *cli.Options) { o.PackageLimits = qti.PackageLimits{MaxFiles: 3} }
	for _, in := range []string{withErrorsZIP, dir} {
		_, stdout, _ := run(t, "", fewFiles, "--format", "json", in)
		var body struct{ Code string }
		if err := json.Unmarshal([]byte(stdout), &body); err != nil || body.Code != "too_many_files" {
			t.Fatalf("%s over MAX_FILES: %s", in, stdout)
		}
	}
}

func TestInterruption(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	cmd, err := cli.Parse([]string{validItem, invalidItem, warningPkg}, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	status := cli.Run(ctx, cmd, options(t, nil, &stdout, &stderr))
	if status != cli.ExitIncomplete || !strings.Contains(stderr.String(), "interrupted") {
		t.Fatalf("status %d, stderr %q", status, stderr.String())
	}
	if strings.Contains(stdout.String(), "too_complex") || strings.Contains(stdout.String(), "EXCEPTION") {
		t.Fatalf("an interrupted input is shown with a verdict:\n%s", stdout.String())
	}

	// Standard input that never ends does not hold up an interruption.
	pr, pw := io.Pipe()
	t.Cleanup(func() { _ = pw.Close() })
	ctx, cancel = context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	cmd, err = cli.Parse([]string{"-"}, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	status = cli.Run(ctx, cmd, options(t, pr, &stdout, &stderr))
	if status != cli.ExitIncomplete || time.Since(start) > 5*time.Second {
		t.Fatalf("status %d after %s", status, time.Since(start))
	}
}

func options(t *testing.T, stdin io.Reader, stdout, stderr io.Writer) cli.Options {
	t.Helper()
	if stdin == nil {
		stdin = strings.NewReader("")
	}
	return cli.Options{
		Validator: realValidator(t), MaxDocumentSize: 10 << 20, MaxPackageSize: 100 << 20,
		PackageLimits: qti.DefaultPackageLimits, Concurrency: 2, Generator: "qti-validator test",
		Stdin: stdin, Stdout: stdout, Stderr: stderr,
	}
}

// A file named on the command line is what its content is, as the service
// tells them apart: a ZIP named .xml is a package.
func TestFilesAreTypedByContent(t *testing.T) {
	data, err := os.ReadFile(warningPkg)
	if err != nil {
		t.Fatal(err)
	}
	misnamed := filepath.Join(t.TempDir(), "package.xml")
	if err := os.WriteFile(misnamed, data, 0o644); err != nil {
		t.Fatal(err)
	}
	status, stdout, _ := run(t, "", nil, "--format", "json", misnamed)
	if status != cli.ExitValid || !strings.Contains(stdout, `"type":"ZIP"`) {
		t.Fatalf("status %d\n%s", status, stdout)
	}
}
