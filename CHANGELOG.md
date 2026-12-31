# Changelog

## V1.8 - Self-extracting run packages

- Added the `run` package format: creates a self-extracting executable (`.run`) by prepending a POSIX shell header to a `tar.gz` archive, following the approach of `scripts/install.sh` and `scripts/build.sh`.
- Running a `.run` file extracts the archive to a temporary directory, executes the embedded main binary with all arguments forwarded, and removes the temporary directory on exit.
- `run` is supported on Unix-like targets (`linux`, `darwin`, `freebsd`, `openbsd`, `netbsd`, `dragonfly`, `solaris`, `aix`); Windows targets are rejected during validation/packaging.
- `.run` files are marked executable and work with `release`, `package --all-modules`, manifests and checksum verification.

## V1.8 - Combined lifecycle commands

- Added sequential lifecycle command chaining (`clean`, `build`, `test`, `package`, `release`, `verify`), e.g. `gomvn clean package` or `gomvn --profile prod clean package build`.
- Global options are applied to every command in the chain; subcommand flags stay with their own command.
- Standalone `build` commands are skipped when `package` is present in the chain because `package` already includes the full build lifecycle.
- A failing command stops the chain; later commands are not executed.
- Kept single-command and non-lifecycle command behavior unchanged.

## V1.1.0 - Engineering hardening

- Added bounded concurrent target execution with deterministic result ordering.
- Added per-target status, duration and error reporting.
- Added `gomvn build --report <path>` JSON build report.
- Merged GOOS/GOARCH/CGO_ENABLED into the child process environment without duplicate keys.
- Added output-path validation and guarded `clean` against deleting project root/outside paths.
- Hardened archive creation against traversal and duplicate entries.
- Archive files are written to a temporary file and finalized before replacing the destination.
- Propagated directory-walk and archive-close errors.
- Added lifecycle and packager unit tests.


## V1.2

- Added declarative pre/post lifecycle hooks for build, package and release.
- Hooks support argument arrays, project-relative working directories, environment overrides and timeouts; no shell is invoked.
- Added `gomvn verify` to validate release artifacts against manifest SHA256 values.
- Added integrity verification tests, including tampering and path traversal cases.
- Propagated CLI cancellation context to package and release subprocesses.

## V1.3
- Added Go workspace/main-module discovery via `gomvn modules`.
- Added `build --all-modules` and `test --all-modules` for workspace builds.
- Added `gomvn deps` to export the resolved Go module dependency/version graph as JSON.
- Hardened lifecycle hook working-directory validation against symlink escapes.


## V1.4

- Added Workspace-wide package and release via `--all-modules`.
- Added module identity to release artifact manifest entries.
- Unified sequential test/build/package orchestration across main modules.
- Kept single-module commands backward-compatible.

## V1.5.0
- Added dev/test/prod profile overlays selectable with `--profile`.
- Added opt-in task fingerprint cache under `.gomvn/cache`; fingerprints include source inputs, Go version, build arguments and target environment.
- Added module entry-package classification; Workspace lifecycle skips library modules as executable artifacts.
- Added cache fingerprint and record tests.


## V1.6.0

- Added explicit package resource rules for file and directory mapping, include/exclude patterns, and destination renaming.
- Added build-time text filtering with built-in and custom variables.
- Added temporary staging, duplicate destination detection, and traversal/symlink protections.
- Preserved legacy `package.include` and `package.exclude` configuration.

## V1.6 - Missing resource policy and colored logs

- Added `package.missingResource` (`error` by default, or `warn` to log a warning and skip missing resource rules without failing packaging).
- Pretty warning lines are now colored orange and error lines red across the whole line, including the final command failure log; colors remain disabled for JSON, non-TTY output, `--no-color` and `NO_COLOR`.

## V1.6 - Build-time variables in name_template

- Added built-in `${profile.name}` variable (and `.Profile` field / `.Vars["profile.name"]`) for the active `--profile` name, `default` when none is selected (changed to `dev` in V1.7).
- Added `profiles.<name>.package.name_template` to override the archive naming template per profile; empty string resets to default naming.
- Added `docs/NAME_TEMPLATE.md` documenting all `name_template` fields, variables, functions and validation rules.
- `package.name_template` now supports `${variable}` placeholders for all build-time variables, including `package.variables` and profile variables.
- Added `.Vars` to the template data for `{{ index .Vars "key" }}` lookups; unresolved variables fail packaging.
- `.BuildTime` now shares the same value as `${build.time}`.

## V1.6 - Per-OS package formats

- `package.formats` now accepts either a format list for all OSes or a per-GOOS mapping with an optional `default` entry.
- Release manifest entries now record module/target/format from each packaged artifact instead of assuming a fixed format count.

## V1.6 - Profile variables

- Added `profiles.variables` for variables shared by all environments.
- Added `profiles.<name>.variables` for profile-specific variable key/value pairs.
- Variable precedence: `package.variables` < `profiles.variables` < `profiles.<name>.variables`.
- Shared profile variables still apply when no `--profile` is selected.

## V1.6 - Structured lifecycle logs

- Added readable, timestamped lifecycle logs for build, test, package and release.
- Added `--log-level` (`debug/info/warn/error`) and `--log-format` (`pretty/json`) global options.
- Added NDJSON output for CI ingestion and AI-agent workflows.
- Added target/module/output/duration/cache metadata to build events and artifact metadata to package/release events.
- Added `--no-color` and `NO_COLOR` support.
- Kept raw Go compiler/test output intact for actionable diagnostics.

## V1.7 - Build-time variable expansion and resource defaults

- Added `${variable}` expansion for `project.main`, `package.output`, `build.output`, `build.tags`, `build.ldflags`, `package.include`/`package.exclude`, `package.resources` paths and patterns, and hook `command`/`args`/`dir`/`env`; unresolved variables fail the command, and expanded paths are re-validated for traversal and symlink escapes.
- Resource/config file contents now expand all active build-time variables (built-ins plus `package.variables`, `profiles.variables` and the selected `profiles.<name>.variables`) by default during packaging, even when `filtering` is disabled; unknown placeholders stay verbatim, binary files are skipped, and explicit filtering still controls `failOnMissing` and custom delimiters.
- Added recursive `${name}` resolution inside variable values (for example `"@BUILD_PROFILE@": "${profile.name}"`) with cycle detection and a maximum nesting depth; undefined and cyclic references are preserved.
- Changed default `package.filtering.beginToken` / `endToken` from `${` / `}` to `@{{` / `}}`, and the default profile name used by `${profile.name}` / `.Profile` from `default` to `dev`.
- Added `internal/vars` and expanded documentation in `README.md`, `gomvn.example.yml`, `docs/VARIABLES.md`, `docs/CONFIGURATION.md`, `docs/NAME_TEMPLATE.md` and `docs/DESIGN.md`.
