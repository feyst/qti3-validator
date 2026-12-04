package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"qti3-validator/internal/adapter/httpapi"
	"qti3-validator/internal/testutil"
)

func runMain(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	status := realMain(args, strings.NewReader(""), &stdout, &stderr)
	return status, stdout.String(), stderr.String()
}

func TestCommands(t *testing.T) {
	examples := filepath.Join(testutil.Testdata(".."), "examples")
	for _, tc := range []struct {
		name       string
		args       []string
		status     int
		stdout     string // a prefix of stdout, when set
		stderrPart string // a part of stderr, when set
	}{
		{"no command prints the usage and fails", nil, 2, "", "Usage: qti-validator COMMAND"},
		{"help", []string{"help"}, 0, "Usage: qti-validator COMMAND", ""},
		{"--help", []string{"--help"}, 0, "Usage: qti-validator COMMAND", ""},
		{"unknown command", []string{"check-all"}, 2, "", `unknown command "check-all"`},
		{"serve -h", []string{"serve", "-h"}, 0, "Usage: qti-validator serve", ""},
		{"serve with a flag", []string{"serve", "--addr", ":9090"}, 2, "", `unexpected argument "--addr"`},
		{"serve with an argument", []string{"serve", "extra"}, 2, "", `unexpected argument "extra"`},
		{"validate -h", []string{"validate", "-h"}, 0, "Usage: qti-validator validate", ""},
		{"validate a valid package", []string{"validate", filepath.Join(examples, "valid.zip")}, 0, "", ""},
		{"validate a package with errors", []string{"validate", filepath.Join(examples, "with-errors.zip")}, 1, "", ""},
		{"validate without a path", []string{"validate"}, 2, "", "no PATH to validate"},
		{"version", []string{"version"}, 0, httpapi.Name + " " + httpapi.Version + "\nQTI versions: ", ""},
		{"version with an unknown format", []string{"version", "--format", "yaml"}, 2, "", "--format must be text or json"},
		{"version with an argument", []string{"version", "extra"}, 2, "", `unexpected argument "extra"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, stdout, stderr := runMain(tc.args...)
			if status != tc.status {
				t.Fatalf("status %d, want %d\nstdout:\n%s\nstderr:\n%s", status, tc.status, stdout, stderr)
			}
			if tc.stdout != "" && !strings.HasPrefix(stdout, tc.stdout) {
				t.Fatalf("stdout %q, want it to start with %q", stdout, tc.stdout)
			}
			if tc.stderrPart != "" && !strings.Contains(stderr, tc.stderrPart) {
				t.Fatalf("stderr %q, want it to contain %q", stderr, tc.stderrPart)
			}
		})
	}
}

func TestVersionJSONIsTheServiceBody(t *testing.T) {
	status, stdout, _ := runMain("version", "--format", "json")
	if status != 0 {
		t.Fatalf("status %d", status)
	}
	var got httpapi.VersionBody
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	want := httpapi.VersionInfo()
	if got.Name != want.Name || got.Version != want.Version || strings.Join(got.QTIVersions, ",") != strings.Join(want.QTIVersions, ",") {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
