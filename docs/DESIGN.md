# GoBuild V1.0 Technical Design

## Scope

GoBuild standardizes local Go project validation, compilation, tests, packaging and release metadata. It delegates compilation and module resolution to the official Go toolchain and uses Git CLI for repository metadata.

## Architecture

- `cli`: command parsing and user-facing orchestration.
- `config`: YAML schema, defaults and validation.
- `project`: module/project discovery.
- `vcs`: Git tag, commit, branch and dirty-tree detection.
- `builder`: constructs and executes `go build` commands.
- `packager`: collects configured resources and creates ZIP/TAR.GZ archives.
- `release`: SHA256 and JSON manifest generation.

## Lifecycle

- `validate`: load config and verify module/entrypoint.
- `build`: validate then compile configured target(s).
- `test`: run `go test ./...` with optional race/coverage.
- `package`: build then archive binary and resources.
- `release`: validate, test, build, package, checksum and manifest.
- `clean`: remove configured output directory.

## Configuration precedence

CLI flags override environment/config values where exposed. YAML overrides built-in defaults. The initial implementation intentionally keeps the configuration surface small.

## Artifact layout

```text
dist/
  bin/<goos>_<goarch>/<binary>
  <project>_<version>_<goos>_<goarch>.tar.gz
  <project>_<version>_<goos>_<goarch>.zip
  checksums.txt
  manifest.json
```

## Security and reliability

- Archive names are derived from relative project paths.
- The release command rejects dirty Git working trees unless `--snapshot` is used.
- Child processes inherit the caller environment and can be interrupted through context cancellation in build/release flows.
- The first iteration does not execute arbitrary shell hooks or third-party plugins.

## Known MVP gaps

Parallel build configuration is reserved but sequential execution is used in the first implementation. Recursive glob semantics, artifact signing, SBOM, remote publishing, richer environment profiles and multi-module workspaces are deferred.
