# Changelog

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

## V1.6 - Structured lifecycle logs

- Added readable, timestamped lifecycle logs for build, test, package and release.
- Added `--log-level` (`debug/info/warn/error`) and `--log-format` (`pretty/json`) global options.
- Added NDJSON output for CI ingestion and AI-agent workflows.
- Added target/module/output/duration/cache metadata to build events and artifact metadata to package/release events.
- Added `--no-color` and `NO_COLOR` support.
- Kept raw Go compiler/test output intact for actionable diagnostics.
