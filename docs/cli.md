# The command line

The binary has three commands:

| Command | What it does |
| --- | --- |
| `qti-validator serve` | Runs the HTTP service. The image runs this by default. |
| `qti-validator validate PATH...` | Validates files, directories or standard input, prints what it found and exits with a status that says whether everything passed. |
| `qti-validator version` | Prints the version of the validator and the QTI versions it knows. |

`qti-validator help`, or the binary without a command, prints the list;
`qti-validator COMMAND -h` the flags of a command. Without a command the
binary exits with status 2.

## `validate`

```text
qti-validator validate [flags] PATH...
```

It runs the same checks as `POST /api/validate`, with the same limits, and
writes the same reports.

### What a PATH is

| PATH | Validated as |
| --- | --- |
| A file, such as `item.xml` or `toets.zip` | A package when it starts as a ZIP does, whatever its name; else a document. The service tells them apart the same way |
| A directory with an `imsmanifest.xml` | An unpacked package. It is zipped, and gets exactly the checks and limits its ZIP gets: `MAX_PACKAGE_SIZE` applies to that ZIP, `MAX_FILES` and the others to its files. Hidden files and directories are left out |
| Any other directory | Every `.xml` and `.zip` in it and below it, one by one, and every directory below it with an `imsmanifest.xml` as one package. Hidden files and directories, such as `.git`, are skipped. A directory below it that cannot be read is an input that could not be validated |
| `-` | Standard input: a package when it starts as a ZIP does, else a document. A FIFO or a device named as PATH, such as `<(...)`, is read the same way |

A path on the command line may be a symbolic link; links below it are not
followed. The inputs are validated `MAX_CONCURRENT` at a time, and written
in the order of the command line, a directory's in lexical order, each as
soon as it and those before it are done. A path that does not exist, or a
directory with nothing to validate, is a usage error and nothing is
validated.

### Flags

Flags may come before or after the paths.

| Flag | Meaning |
| --- | --- |
| `--format text\|json\|github` | The output; see below. Default `text` |
| `--qti-version 3.0.0\|3.0.1` | Validate every document against this QTI version, as `?version=` does |
| `--validator ID` | The validator, as `validatorId`: only `Qti30Inspector` |
| `--validators-dir DIR` | A directory with extra validators, as `VALIDATORS_DIR`; see [custom validators](custom-validators.md) |
| `--fail-on error\|warning` | The least severe outcome that fails. Default `error`: a `WARNING` passes |
| `-q`, `--quiet` | Leave out the inputs that are `VALID` (text output) |

The limits come from the same environment variables as the service:
`MAX_REQUEST_SIZE` for a document, `MAX_PACKAGE_SIZE`, `MAX_FILES`,
`MAX_FILE_SIZE`, `MAX_UNCOMPRESSED_SIZE`, `MAX_ERRORS`, `MAX_DEPTH` and
`MAX_CONCURRENT`. See [Configuration](../README.md#configuration). What only
the service needs does not apply: `MAX_QUEUE`, `MAX_SPOOL_SIZE`,
`MAX_VALIDATION_MEMORY` and `REQUEST_TIMEOUT`. Standard input and unpacked
packages go through temporary files in `TMPDIR`, as uploads do in the
service.

### Exit status

| Status | When |
| --- | --- |
| `0` | Every input passed: `VALID` or `WARNING` (`VALID` only, with `--fail-on warning`) |
| `1` | An input is invalid: `ERROR` or `FATAL`, or `WARNING` with `--fail-on warning` |
| `2` | A usage error: an unknown flag or value, no PATH, a PATH that does not exist, a directory named as PATH that cannot be read or holds nothing to validate, an environment variable with an invalid value, or validators in `--validators-dir` that do not compile. Nothing was validated |
| `3` | An input could not be validated to the end: larger than a limit (`too_large`, `too_many_files`), too complex (`EXCEPTION`, `too_complex`), unreadable, or the validator failed; or the run was interrupted (Ctrl-C, `SIGTERM`), when the inputs not finished are left out and stderr says how many. This wins over `1`, as a verdict is unknown. A second Ctrl-C ends the process at once, and may leave a temporary file behind |

### Output

**Text**, the default: a line per input with its outcome, its findings
under it with the most severe first, and a line with the totals.

```text
$ qti-validator validate items/ toets.zip
items/keuze.xml    VALID  QTI 3.0.1
items/volgorde.xml  WARNING  1 warning
  items/volgorde.xml:22:5  WARNING  schematron  /qti-assessment-item/qti-outcome-declaration[2]
    ...
toets.zip          ERROR  2 errors
  /items/vraag1.xml:14:7  ERROR  validation  /qti-assessment-item/qti-item-body/foo
    ...
3 inputs: 2 valid, 1 invalid
```

An input that could not be validated to the end shows `INCOMPLETE` with the
code and message the service would answer, such as
`INCOMPLETE  too_large: ...`.

**JSON** (`--format json`): one line per input, JSON Lines. A line is the
[validation report](report.md) `POST /api/validate` answers for that input,
with `input.name` the path as given; for one input it is exactly that
report. An input without a report gets the error body the service would
answer, with the input's name:

```json
{"input":{"name":"big.xml","type":"XML"},"code":"too_large","message":"..."}
```

```sh
qti-validator validate --format json content/ | jq -c '{name: .input.name, outcome: .summary.outcome}'
```

**GitHub** (`--format github`): a
[workflow command](https://docs.github.com/actions/reference/workflow-commands-for-github-actions)
per finding, which GitHub Actions shows as an annotation on the file and
line: `::error` for `ERROR`, `FATAL` and `EXCEPTION`, `::warning` for
`WARNING`, then the totals. A finding in a file of an unpacked package is
annotated on that file; one inside a ZIP on the ZIP, with the file, line and
column in the message. Annotations take the paths as given, so run it from
the root of the repository with relative paths. GitHub shows at most ten
annotations of each kind per step; the log has them all.

## In Docker

The image runs `serve` unless you name another command:

```sh
# files or directories, mounted read-only
docker run --rm -v "$PWD:/data:ro" -w /data ghcr.io/feyst/qti3-validator validate content/

# standard input, without a mount
docker run --rm -i ghcr.io/feyst/qti3-validator validate --format json - < item.xml
```

The image runs as user 65534, so mounted files must be readable by others.
Standard input needs `-i`: without it, it is empty, a document with no root
element. With `--read-only`, give standard input and unpacked packages a
`/tmp`: `--tmpfs /tmp`.

`validate` runs `MAX_CONCURRENT` validations at once, by default one per CPU,
without the memory budget of the service. On a small CI runner with large
packages, lower it: `-e MAX_CONCURRENT=1`.

## In CI

GitHub Actions:

```yaml
- name: Validate QTI
  run: |
    docker run --rm -v "$PWD:/data:ro" -w /data \
      ghcr.io/feyst/qti3-validator:2 validate --format github content/
```

The image has no shell, so it cannot be the image of a CI job that runs a
script, as GitLab's `image:` does; run it with Docker from the job instead.
GitLab CI, with Docker in Docker:

```yaml
validate-qti:
  image: docker:27
  services: [docker:27-dind]
  script:
    - docker run --rm -v "$PWD:/data:ro" -w /data ghcr.io/feyst/qti3-validator:2 validate content/
```

Pin the major version (`:2`) or an exact one (`:2.0.0`); see
[Compatibility](compatibility.md).
