# Compatibility

Versions follow [Semantic Versioning](https://semver.org): what is public
stays as it is within a major version, so a client or a CI job that works
with `2.0.0` keeps working with every `2.x.y`.

## What is public

- **HTTP API:** the endpoints, their methods and query parameters, the
  status codes and the error bodies with their `code`s.
- **The report:** its fields, the outcomes and the finding `code`s, as
  [the validation report](report.md) describes them. Finding messages are
  for people and may change in any release.
- **Configuration:** the environment variables, their meaning and defaults.
- **Command line:** the commands `serve`, `validate` and `version`, their
  flags, the output formats `json` and `github`, and the exit statuses; see
  [the command line](cli.md). The text output is for people and may change.
- **Image:** `/qti-validator` as the entrypoint, `serve` as the default
  command, port 8080, the user 65534, `/validators` for custom validators,
  `/tmp` for uploads, and the tags `X.Y.Z`, `X.Y`, `X` and `latest`.

## What a version means

| Release | May contain |
| --- | --- |
| **Major** (`3.0.0`) | Anything public that is removed, renamed or changes meaning |
| **Minor** (`2.1.0`) | New endpoints, fields, finding codes, flags, environment variables or checks. Also checks that are stricter than before, so that content that was valid gets errors: a new QTI version or new 1EdTech rules, or an additional check. The release notes say so |
| **Patch** (`2.0.1`) | Bug fixes, and updates of Go and of the dependencies, which CI releases by itself |

A client that reads the report must accept fields and codes it does not
know. A finding that used to be missed, found by a bug fix, comes in a
patch.

## Versions that are supported

Only the latest release gets fixes; see [Security](../SECURITY.md). An
exact version is never pushed again once released (Docker Hub enforces it);
`X.Y`, `X` and `latest` move to the newest release they cover.

## From 1.x to 2.0

2.0 adds the command line. The one change that breaks: the binary needs a
command. Without one it prints its usage and exits with status 2, where 1.x
started the service.

- **`docker run` and Docker Compose without a `command`:** nothing changes;
  the image's default command is `serve`.
- **Kubernetes with `command: ["/qti-validator"]`:** add `serve`:
  `command: ["/qti-validator", "serve"]`, or drop `command` and keep the
  image's default.
- **Docker Compose with a `command`:** there `command` replaces only the
  image's default command, so it must be `command: ["serve"]`.
- **The binary run by hand:** run `qti-validator serve`.

`-check` and `-healthcheck`, which the image's build and `HEALTHCHECK` use,
work as before. `GET /version` answers the same fields; their order in the
JSON may differ.
