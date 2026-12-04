// Package cli is the command-line adapter: `qti-validator validate` checks
// files, directories and standard input with the same validator as the HTTP
// service, writes what it found as text, as JSON Lines of the service's
// reports, or as GitHub Actions annotations, and says with its exit status
// whether everything passed.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"qti3-validator/internal/app"
	"qti3-validator/internal/app/report"
	"qti3-validator/internal/domain/qti"
)

// The exit statuses of `validate`. They are part of the public interface;
// see docs/cli.md.
const (
	// ExitValid: every input passed: nothing worse than a warning, or than
	// VALID with --fail-on warning.
	ExitValid = 0
	// ExitInvalid: an input has an error or a fatal finding, or a warning
	// with --fail-on warning.
	ExitInvalid = 1
	// ExitUsage: the command line is wrong, or names a path that does not
	// exist or holds nothing to validate. Nothing was validated.
	ExitUsage = 2
	// ExitIncomplete: an input could not be validated to the end: it is too
	// large, too complex, could not be read, or the validator failed; or
	// the run was interrupted. It wins over ExitInvalid, as a verdict is
	// unknown.
	ExitIncomplete = 3
)

// The output formats.
const (
	FormatText   = "text"
	FormatJSON   = "json"
	FormatGitHub = "github"
)

// Validator is the part of app.Validator the command uses.
type Validator interface {
	ValidateDocument(ctx context.Context, q app.ValidateDocument) qti.DocumentResult
	ValidatePackage(ctx context.Context, q app.ValidatePackage) qti.PackageResult
}

// Command is a parsed `validate` command line.
type Command struct {
	Paths         []string
	Format        string
	Version       string // forced QTI version; empty lets each input decide
	FailOnWarning bool
	Quiet         bool
	// ValidatorsDir is the directory with extra validators, when the
	// command line names one; the caller builds the validator with it.
	ValidatorsDir string
}

// ErrHelp is returned by Parse for -h or --help, after the usage is written.
var ErrHelp = flag.ErrHelp

// Usage is the text of `qti-validator validate -h`.
const Usage = `Usage: qti-validator validate [flags] PATH...

Validates QTI 3 documents and packages. A PATH is an XML document, a ZIP
package, a directory with an imsmanifest.xml (an unpacked package), any
other directory (every .xml and .zip in it, and every unpacked package
below it), or - for standard input.

Flags:
  --format text|json|github   output: text (default); json, one report per
                              input per line, as POST /api/validate gives;
                              github, annotations for GitHub Actions
  --qti-version 3.0.0|3.0.1   validate every document against this version
  --validator ID              the validator to use (only Qti30Inspector)
  --validators-dir DIR        a directory with extra .xsd and .sch validators
  --fail-on error|warning     the least severe outcome that fails (default
                              error)
  -q, --quiet                 leave out the inputs that are VALID

Exit status: 0 everything passed, 1 an input is invalid, 2 a usage error,
3 an input could not be validated to the end, or the run was interrupted.

Limits such as MAX_FILE_SIZE and MAX_ERRORS come from the same environment
variables as the service.
`

// Parse parses the arguments that follow `validate`. Errors are usage
// errors, already written to stderr with a hint; -h writes the usage to
// stdout and returns ErrHelp.
func Parse(args []string, stdout, stderr io.Writer) (Command, error) {
	cmd := Command{Format: FormatText}
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&cmd.Format, "format", FormatText, "")
	fs.StringVar(&cmd.Version, "qti-version", "", "")
	validatorID := fs.String("validator", "", "")
	fs.StringVar(&cmd.ValidatorsDir, "validators-dir", "", "")
	failOn := fs.String("fail-on", "error", "")
	fs.BoolVar(&cmd.Quiet, "q", false, "")
	fs.BoolVar(&cmd.Quiet, "quiet", false, "")
	usageError := func(format string, a ...any) (Command, error) {
		err := fmt.Errorf(format, a...)
		fmt.Fprintf(stderr, "qti-validator validate: %v\nRun 'qti-validator validate -h' for usage.\n", err)
		return Command{}, err
	}
	if err := fs.Parse(interleave(args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, Usage)
			return Command{}, ErrHelp
		}
		return usageError("%v", err)
	}
	switch cmd.Format {
	case FormatText, FormatJSON, FormatGitHub:
	default:
		return usageError("--format must be text, json or github, not %q", cmd.Format)
	}
	if cmd.Version != "" && !qti.IsSupportedVersion(cmd.Version) {
		return usageError("--qti-version must be one of %s, not %q", strings.Join(qti.SupportedVersions(), ", "), cmd.Version)
	}
	if *validatorID != "" && *validatorID != ValidatorID {
		return usageError("--validator must be %s, not %q", ValidatorID, *validatorID)
	}
	switch *failOn {
	case "error":
	case "warning":
		cmd.FailOnWarning = true
	default:
		return usageError("--fail-on must be error or warning, not %q", *failOn)
	}
	cmd.Paths = fs.Args()
	if len(cmd.Paths) == 0 {
		return usageError("no PATH to validate")
	}
	if n := countStdin(cmd.Paths); n > 1 {
		return usageError("- (standard input) may be given once, not %d times", n)
	}
	return cmd, nil
}

// ValidatorID is the one validatorId the service offers.
const ValidatorID = "Qti30Inspector"

// interleave moves the flags in args before the paths, so that flags may
// follow paths as in most tools: `validate dir --format json`. After "--"
// everything is a path.
func interleave(args []string) []string {
	var flags, paths []string
	takesValue := map[string]bool{
		"format": true, "qti-version": true, "validator": true, "validators-dir": true, "fail-on": true,
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			paths = append(paths, args[i+1:]...)
			break
		}
		if a == "-" || !strings.HasPrefix(a, "-") {
			paths = append(paths, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if !strings.Contains(name, "=") && takesValue[name] && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(append(flags, "--"), paths...)
}

func countStdin(paths []string) int {
	n := 0
	for _, p := range paths {
		if p == "-" {
			n++
		}
	}
	return n
}

// Options are what Run needs besides the command.
type Options struct {
	Validator       Validator
	MaxDocumentSize int64
	MaxPackageSize  int64
	PackageLimits   qti.PackageLimits
	// Concurrency is how many inputs are validated at once.
	Concurrency int
	// Generator names the program and its version in the reports.
	Generator string
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	// Now is the time in the reports; time.Now when nil.
	Now func() time.Time
}

// result is what one input gave: a report, or an error that kept it from
// one (code and message, as the service's error bodies have them).
type result struct {
	input     input
	isPackage bool // what the input turned out to be
	opened    bool // whether it was opened, and so typed
	report    *report.Report
	code      string
	message   string
}

// Run validates the inputs of cmd and writes what it found, input by input
// in their order, each as soon as it and those before it are done. It
// returns the exit status. When ctx is done, as on Ctrl-C, no further input
// is started, the inputs that were not finished are left out, and the
// status is ExitIncomplete.
func Run(ctx context.Context, cmd Command, opts Options) int {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	inputs, err := collect(cmd.Paths)
	if err != nil {
		fmt.Fprintf(opts.Stderr, "qti-validator validate: %v\n", err)
		return ExitUsage
	}
	done := make([]chan result, len(inputs))
	for i := range done {
		done[i] = make(chan result, 1)
	}
	work := make(chan int)
	var wg sync.WaitGroup
	for range max(1, opts.Concurrency) {
		wg.Go(func() {
			for i := range work {
				done[i] <- validate(ctx, inputs[i], cmd, opts)
			}
		})
	}
	go func() {
		defer close(work)
		for i := range inputs {
			select {
			case work <- i:
			case <-ctx.Done():
				return
			}
		}
	}()

	out := newWriter(cmd, opts.Stdout)
	var results []result
	for i := range inputs {
		var r result
		select {
		case r = <-done[i]:
		case <-ctx.Done():
		}
		// A validation the interruption stopped has no verdict to show.
		if ctx.Err() != nil {
			break
		}
		out.write(r)
		results = append(results, r)
	}
	wg.Wait()
	out.finish(results)
	if ctx.Err() != nil && len(results) < len(inputs) {
		fmt.Fprintf(opts.Stderr, "qti-validator validate: interrupted; %d of %d inputs not validated\n",
			len(inputs)-len(results), len(inputs))
		return ExitIncomplete
	}
	return exitStatus(results, cmd.FailOnWarning)
}

// validate validates one input.
func validate(ctx context.Context, in input, cmd Command, opts Options) result {
	meta := report.Meta{Generator: opts.Generator, InputName: in.name, Now: opts.Now()}
	src, err := open(ctx, in, opts)
	if err != nil {
		var le *limitError
		if errors.As(err, &le) {
			// Only a package is refused before validation.
			return result{input: in, isPackage: true, code: le.code, message: le.msg}
		}
		return result{input: in, code: "unreadable", message: err.Error()}
	}
	defer src.close()
	r := validateSource(ctx, in, src, cmd, opts, meta)
	r.opened = true
	return r
}

// validateSource validates an opened input.
func validateSource(ctx context.Context, in input, src source, cmd Command, opts Options, meta report.Meta) result {
	if src.isPackage {
		res := opts.Validator.ValidatePackage(ctx, app.ValidatePackage{
			Package: src.readerAt, Size: src.size, Limits: opts.PackageLimits, Version: cmd.Version,
		})
		if res.Outcome == qti.OutcomeTooLarge {
			last := res.Errors[len(res.Errors)-1]
			return result{input: in, isPackage: true, code: string(last.Code), message: last.Message}
		}
		r := report.ForPackage(res, meta)
		return result{input: in, isPackage: true, report: &r}
	}
	res := opts.Validator.ValidateDocument(ctx, app.ValidateDocument{
		Document: src.reader, Size: src.size, Version: cmd.Version,
	})
	if res.Outcome == qti.OutcomeTooLarge {
		return result{input: in, code: string(qti.CodeTooLarge), message: res.Errors[len(res.Errors)-1].Message}
	}
	r := report.ForDocument(res, meta)
	return result{input: in, report: &r}
}

// The outcomes of a report, from report's names.
const (
	outcomeValid     = report.OutcomeNameValid
	outcomeWarning   = report.OutcomeNameWarning
	outcomeError     = report.OutcomeNameError
	outcomeFatal     = report.OutcomeNameFatal
	outcomeException = report.OutcomeNameException
	outcomeNotRun    = report.OutcomeNameNotRun
)

// exitStatus is the status for all results: ExitIncomplete when one could
// not be validated to the end, else ExitInvalid when one failed, else
// ExitValid.
func exitStatus(results []result, failOnWarning bool) int {
	status := ExitValid
	for _, r := range results {
		switch {
		case r.report == nil || r.report.Summary.Outcome == outcomeException:
			return ExitIncomplete
		case failed(r.report.Summary.Outcome, failOnWarning):
			status = ExitInvalid
		}
	}
	return status
}

func failed(outcome string, failOnWarning bool) bool {
	switch outcome {
	case outcomeError, outcomeFatal, outcomeException:
		return true
	case outcomeWarning:
		return failOnWarning
	}
	return false
}

// finding is a report item with the outcome of the list it is in.
type finding struct {
	outcome string
	item    report.Item
}

// findings are the findings worth showing, the most severe first: not the
// VALID items, nor what was not run.
func findings(r *report.Report) []finding {
	var out []finding
	for _, l := range []struct {
		outcome string
		items   []report.Item
	}{
		{outcomeException, r.Exceptions},
		{outcomeFatal, r.Fatals},
		{outcomeError, r.Errors},
		{outcomeWarning, r.Warnings},
	} {
		for i := range l.items {
			out = append(out, finding{l.outcome, l.items[i]})
		}
	}
	return slices.Clip(out)
}
