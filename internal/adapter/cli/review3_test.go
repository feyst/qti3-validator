package cli_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"qti3-validator/internal/adapter/cli"
)

func TestTooLargeZIPIsAPackageInJSON(t *testing.T) {
	_, stdout, _ := run(t, "", func(o *cli.Options) { o.MaxPackageSize = 100 }, "--format", "json", validPkg)
	if !strings.Contains(stdout, `"type":"ZIP"`) || !strings.Contains(stdout, `"code":"too_large"`) {
		t.Fatalf("got %s", stdout)
	}
}

// A FIFO named as PATH is read once, as standard input is.
func TestFIFO(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "in.xml")
	if err := mkfifo(fifo); err != nil {
		t.Skip("no FIFOs here:", err)
	}
	data, err := os.ReadFile(warningPkg)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		f, err := os.OpenFile(fifo, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		_, _ = f.Write(data)
		_ = f.Close()
	}()
	status, stdout, _ := run(t, "", nil, "--format", "json", fifo)
	if status != cli.ExitValid || !strings.Contains(stdout, `"type":"ZIP"`) {
		t.Fatalf("status %d\n%s", status, stdout)
	}
}

// No line of the text output starts as a GitHub workflow command, and an
// annotation for standard input keeps the position in its message.
func TestOutputCannotIssueWorkflowCommands(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile(invalidItem)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "::warning::x.xml"), data, 0o644); err != nil {
		t.Skip("no such file name here:", err)
	}
	_, stdout, _ := run(t, "", nil, dir)
	for line := range strings.Lines(stdout) {
		if strings.HasPrefix(strings.TrimSpace(line), "::") {
			t.Fatalf("a line starts a workflow command: %q", line)
		}
	}
	_, stdout, _ = run(t, string(data), nil, "--format", "github", "-")
	if !regexp.MustCompile(`(?m)^::error title=[^:]*::\d+(:\d+)?: `).MatchString(stdout) {
		t.Fatalf("no position in the annotation of standard input:\n%s", stdout)
	}
}
