package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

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

// A FIFO that never gets a writer does not hold up an interruption.
func TestFIFOWithoutWriterIsInterruptible(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "never.xml")
	if err := mkfifo(fifo); err != nil {
		t.Skip("no FIFOs here:", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd, err := cli.Parse([]string{fifo}, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	status := cli.Run(ctx, cmd, options(t, nil, &stdout, &stderr))
	if status != cli.ExitIncomplete || time.Since(start) > 5*time.Second {
		t.Fatalf("status %d after %s", status, time.Since(start))
	}
}

// Standard input is read up to the larger limit, so a document is not cut
// short when MAX_PACKAGE_SIZE is below MAX_REQUEST_SIZE; and a document
// refused as too large is still typed XML.
func TestStandardInputLimits(t *testing.T) {
	data, err := os.ReadFile(validItem)
	if err != nil {
		t.Fatal(err)
	}
	status, stdout, _ := run(t, string(data), func(o *cli.Options) { o.MaxPackageSize = 100 }, "-")
	if status != cli.ExitValid {
		t.Fatalf("status %d\n%s", status, stdout)
	}
	_, stdout, _ = run(t, string(data), smallDocuments(t), "--format", "json", "-")
	if !strings.Contains(stdout, `"type":"XML"`) || !strings.Contains(stdout, `"code":"too_large"`) {
		t.Fatalf("got %s", stdout)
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
