// Command qti-validator runs the QTI 3 validation service, and validates
// files from the command line.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"qti3-validator/internal/adapter/cli"
	"qti3-validator/internal/adapter/httpapi"
	"qti3-validator/internal/bootstrap"
	"qti3-validator/internal/config"
	"qti3-validator/internal/domain/qti"
)

// usage is the text of `qti-validator help`, and what the binary writes to
// stderr when it is run without a command.
const usage = `Usage: qti-validator COMMAND [ARGS]

Validates QTI 3 items, tests and packages against the 1EdTech schemas and
rules.

Commands:
  serve      run the HTTP service (the image runs this by default)
  validate   validate files, directories or standard input, and exit with
             0 when everything passed
  version    print the version of the validator and the QTI versions
  help       print this text

Run 'qti-validator COMMAND -h' for the flags of a command.
`

func main() {
	os.Exit(realMain(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// realMain runs the command line args and returns the exit status.
func realMain(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return cli.ExitUsage
	}
	switch args[0] {
	case "serve":
		return serveCommand(args[1:], stdout, stderr)
	case "validate":
		return validateCommand(args[1:], stdin, stdout, stderr)
	case "version":
		return versionCommand(args[1:], stdout, stderr)
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	// The image's build and HEALTHCHECK use these two flags; they stay as
	// they were.
	case "-check", "--check":
		log := slog.New(slog.NewJSONHandler(stdout, nil))
		if err := runCheck(log); err != nil {
			log.Error("schema check failed", "error", err)
			return 1
		}
		return 0
	case "-healthcheck", "--healthcheck":
		if err := runHealthcheck(); err != nil {
			fmt.Fprintln(stderr, "unhealthy:", err)
			return 1
		}
		return 0
	}
	fmt.Fprintf(stderr, "qti-validator: unknown command %q\n\n%s", args[0], usage)
	return cli.ExitUsage
}

// serveCommand runs the HTTP service until a signal stops it.
func serveCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "-h", "-help", "--help":
			fmt.Fprint(stdout, "Usage: qti-validator serve\n\nRuns the HTTP service. Its settings are environment variables, ADDR\nfor the address and port among them; see the README.\n")
			return 0
		}
		fmt.Fprintf(stderr, "qti-validator serve: unexpected argument %q; the service is configured by environment variables\n", args[0])
		return cli.ExitUsage
	}
	log := slog.New(slog.NewJSONHandler(stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "error", err)
		return 1
	}
	return 0
}

// validateCommand validates the inputs on the command line; see the
// package cli.
func validateCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	cmd, err := cli.Parse(args, stdout, stderr)
	if errors.Is(err, cli.ErrHelp) {
		return 0
	}
	if err != nil {
		return cli.ExitUsage
	}
	cfg, err := config.FromEnv()
	if err != nil {
		fmt.Fprintf(stderr, "qti-validator validate: %v\n", err)
		return cli.ExitUsage
	}
	if cmd.ValidatorsDir != "" {
		cfg.ValidatorsDir, cfg.ValidatorsDirSet = cmd.ValidatorsDir, true
	}
	// Only what goes wrong: the output is the findings. A file in the
	// validators directory that is skipped is one of those things here.
	log := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	opts := validatorOptions(log, cfg)
	opts.OnValidatorIgnored = func(file, reason string) {
		log.Warn("ignored validators directory entry", "dir", cfg.ValidatorsDir, "file", file, "reason", reason)
	}
	v, err := bootstrap.NewValidator(opts)
	if err != nil {
		fmt.Fprintf(stderr, "qti-validator validate: %v\n", err)
		return cli.ExitUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The first signal stops the validation; a second one, the default
	// handling again, ends the process at once.
	go func() {
		<-ctx.Done()
		stop()
	}()
	return cli.Run(ctx, cmd, cli.Options{
		Validator:       v,
		MaxDocumentSize: cfg.MaxRequestSize,
		MaxPackageSize:  cfg.MaxPackageSize,
		PackageLimits: qti.PackageLimits{
			MaxFiles:            cfg.MaxFiles,
			MaxFileSize:         cfg.MaxFileSize,
			MaxUncompressedSize: cfg.MaxUncompressedSize,
		},
		Concurrency: cfg.MaxConcurrent,
		Generator:   httpapi.Name + " " + httpapi.Version,
		Stdin:       stdin,
		Stdout:      stdout,
		Stderr:      stderr,
	})
}

// versionCommand prints what GET /version answers: as text, or as the same
// JSON with --format json.
func versionCommand(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("version", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	format := flags.String("format", "text", "text, or json as GET /version answers")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, "Usage: qti-validator version [--format text|json]\n\nPrints the version of the validator and the QTI versions it knows;\nwith --format json, what GET /version answers.\n")
			return 0
		}
		fmt.Fprintf(stderr, "qti-validator version: %v\n", err)
		return cli.ExitUsage
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "qti-validator version: unexpected argument %q\n", flags.Arg(0))
		return cli.ExitUsage
	}
	info := httpapi.VersionInfo()
	switch *format {
	case "json":
		_ = json.NewEncoder(stdout).Encode(info)
	case "text":
		fmt.Fprintf(stdout, "%s %s\nQTI versions: %s (default %s)\n%s\n", info.Name, info.Version,
			strings.Join(info.QTIVersions, ", "), info.DefaultQTIVersion, info.GoVersion)
	default:
		fmt.Fprintf(stderr, "qti-validator version: --format must be text or json, not %q\n", *format)
		return cli.ExitUsage
	}
	return 0
}

// runCheck compiles the schemas, rules and validators directory and exits.
// It also verifies the element names, which the service takes from the
// file the build made of them: it fails when that file does not carry the
// SHA-256 of the embedded QTI schemas, or when reading the names from those
// schemas again gives other ones. A start of the service does neither.
func runCheck(log *slog.Logger) error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	// As the service starts, so that the check also shows what a start takes.
	limitStartupMemory(log, probeSpoolEnv(), os.Getenv("GOMEMLIMIT"), debug.SetMemoryLimit)
	opts := validatorOptions(log, cfg)
	opts.VerifyElements = true
	if _, err := bootstrap.NewValidator(opts); err != nil {
		return err
	}
	log.Info("schemas compile", "qti_versions", qti.SupportedVersions())
	return nil
}

// validatorOptions selects the limits and the validators directory, and logs
// what is loaded. The default directory may be missing, for example when the
// binary runs outside the image; then there are no extra validators.
func validatorOptions(log *slog.Logger, cfg config.Config) bootstrap.Options {
	dir := cfg.ValidatorsDir
	if _, err := os.Stat(dir); !cfg.ValidatorsDirSet && errors.Is(err, fs.ErrNotExist) {
		dir = ""
	}
	return bootstrap.Options{
		Limits: qti.Limits{
			MaxDocumentSize: cfg.MaxRequestSize,
			MaxErrors:       cfg.MaxErrors,
			MaxDepth:        cfg.MaxDepth,
		},
		ValidatorsDir: dir,
		OnValidatorLoaded: func(file string, roots []string) {
			attrs := []any{"dir", cfg.ValidatorsDir, "file", file}
			if len(roots) > 0 {
				attrs = append(attrs, "roots", roots)
			}
			log.Info("loaded validator", attrs...)
		},
		OnValidatorIgnored: func(file, reason string) {
			log.Info("ignored validators directory entry", "dir", cfg.ValidatorsDir, "file", file, "reason", reason)
		},
	}
}

func httpOptions(cfg config.Config) httpapi.Options {
	return httpapi.Options{
		Addr:            cfg.Addr,
		MaxPackageSize:  cfg.MaxPackageSize,
		MaxDocumentSize: cfg.MaxRequestSize,
		PackageLimits: qti.PackageLimits{
			MaxFiles:            cfg.MaxFiles,
			MaxFileSize:         cfg.MaxFileSize,
			MaxUncompressedSize: cfg.MaxUncompressedSize,
		},
		MaxConcurrent:  cfg.MaxConcurrent,
		MaxQueue:       cfg.MaxQueue,
		MaxSpoolSize:   cfg.MaxSpoolSize,
		RequestTimeout: cfg.RequestTimeout,
	}
}

// sizeToContainer sizes the memory settings to the container, from the same
// cgroup and tmpfs probes as the Go soft memory limit: the upload spool
// budget and the validation-memory budget. It logs what it chose, and the
// room for the request bodies kept in memory, which comes on top of the
// budget of the validations.
func sizeToContainer(log *slog.Logger, cfg config.Config, env spoolEnv, hopts *httpapi.Options) {
	hopts.MaxSpoolSize = spoolBudget(log, cfg, env)
	hopts.MaxValidationMemory = validationMemoryBudget(log, cfg, env, hopts.MaxSpoolSize)
	small := httpapi.SmallMemoryShare(hopts.MaxValidationMemory, hopts.MaxConcurrent)
	kept := httpapi.KeptMemoryShare(hopts.MaxValidationMemory)
	log.Info("memory of the validations", "max_validation_memory", hopts.MaxValidationMemory,
		"for_small_documents", small, "kept_by_packages", kept, "most_for_one_document", hopts.MaxValidationMemory-small-kept,
		"bodies_in_memory", httpapi.BodyMemory(hopts.MaxValidationMemory))
}

func run(log *slog.Logger) error {
	// What follows from the number of CPUs follows from cpus, not from the
	// GOMAXPROCS of the runtime, which is one more from here on.
	cpus := addThread(log, os.Getenv("GOMAXPROCS"), runtime.GOMAXPROCS)
	cfg, err := config.FromEnvFor(cpus)
	if err != nil {
		return err
	}

	start := time.Now()
	env := probeSpoolEnv()
	ready := limitStartupMemory(log, env, os.Getenv("GOMEMLIMIT"), debug.SetMemoryLimit)
	opts := validatorOptions(log, cfg)
	opts.CPUs = cpus
	opts.OnSchemaLoaded = func(url string) { log.Info("loaded schema", "url", url) }
	v, err := bootstrap.NewValidator(opts)
	if err != nil {
		return err
	}
	// The schema sources are garbage once compiled; return them to the OS
	// so the idle footprint reflects only the compiled engine.
	debug.FreeOSMemory()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	log.Info("validator ready", "qti_versions", qti.SupportedVersions(),
		"compile_ms", time.Since(start).Milliseconds(), "heap_mib", mem.HeapAlloc>>20)

	ready()
	hopts := httpOptions(cfg)
	sizeToContainer(log, cfg, env, &hopts)
	srv := httpapi.New(hopts, v, log).HTTPServer()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	return serve(log, srv, signals, cfg.RequestTimeout)
}

// serve runs srv until a signal arrives, and then lets the requests in
// progress finish, for at most grace. It logs how the service ends: the
// signal and whether the requests finished in time, or the error that made
// the server stop by itself, which it returns.
func serve(log *slog.Logger, srv *http.Server, signals <-chan os.Signal, grace time.Duration) error {
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return fmt.Errorf("the HTTP server stopped unexpectedly: %w", err)
	case sig := <-signals:
		log.Info("shutting down", "signal", sig.String(), "grace_ms", grace.Milliseconds())
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shutdown did not complete within %s, requests were still in progress: %w", grace, err)
	}
	log.Info("shutdown complete", "duration_ms", time.Since(start).Milliseconds())
	return nil
}
