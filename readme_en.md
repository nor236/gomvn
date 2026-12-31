# gomvn

A lightweight, configuration-driven Go build and release CLI.

## Requirements

- Go 1.22+
- Git (optional; required for Git-derived version metadata)

## Installation

### Install with `go install`

`gomvn` is a CLI whose entry point is `cmd/gomvn`, so the `/cmd/gomvn` subpackage path must be included:

```bash
go install github.com/nor236/gomvn/cmd/gomvn@latest
```

Install a specific version or commit:

```bash
go install github.com/nor236/gomvn/cmd/gomvn@v1.0.0
go install github.com/nor236/gomvn/cmd/gomvn@<commit-hash>
```

The binary is installed to `GOBIN` if set, otherwise to `$(go env GOPATH)/bin`:

```bash
go env GOPATH GOBIN
```

Make sure that directory is on your `PATH`, then verify the installation:

```bash
gomvn --help
```

On Windows the default binary path is `C:\Users\<user>\go\bin\gomvn.exe`.

### Install from local source

From the project root:

```bash
go install ./cmd/gomvn
```

Or build a binary explicitly:

```bash
go build -o gomvn.exe ./cmd/gomvn
```

For local development:

```bash
go mod tidy
go run ./cmd/gomvn init
go run ./cmd/gomvn validate
go run ./cmd/gomvn build
```

### Use as a Go library

`go install` only works for `main` packages. To add `gomvn` as a module dependency, use `go get github.com/nor236/gomvn`; note that most implementation packages live under `internal/` and cannot be imported by external modules.

## Commands

```text
gomvn init
gomvn validate
gomvn info
gomvn build [--all | --os linux --arch amd64]
gomvn test [--race] [--coverage]
gomvn package
gomvn release [--snapshot] [--version 1.2.3]
gomvn verify
gomvn clean
```

`build` compiles the configured target(s). `package` builds and creates configured archives, running the full build lifecycle and package lifecycle in order: `preBuild` → compile → `postBuild` → `prePackage` → package → `postPackage`. `release` runs tests (when enabled), then the build and package lifecycles, computes SHA256 checksums and writes `manifest.json` and `checksums.txt`.

## Configuration

See `gomvn.example.yml`. Copy it to `gomvn.yml` and adjust `project.main` and `metadata.package`/variable names to match your project. See [docs/CONFIGURATION.md](docs/CONFIGURATION.md) for the complete configuration reference, [docs/VARIABLES.md](docs/VARIABLES.md) for build-time variables, [docs/NAME_TEMPLATE.md](docs/NAME_TEMPLATE.md) for `name_template` variables and rules, and [docs/HOOKS.md](docs/HOOKS.md) for lifecycle hook configuration.

`package.name_template` supports Go template fields (`{{ .ProjectName }}`, `.Profile`), the full build-time variable table via `.Vars` (`{{ index .Vars "project.name" }}`), and `${variable}` placeholders for all built-in and configured variables (`${project.name}_${project.version}_${build.goos}_${build.goarch}_${profile.name}`). `${profile.name}` is the active `--profile` name, or `dev` when none is selected.

Build-time `${variable}` expansion also applies to configuration paths, build parameters, resource paths/patterns and hooks (for example `project.main`, `build.output`, `package.resources[].includes` and hook `args`); unresolved variables fail the command and expanded paths are re-checked for path escapes. See [docs/VARIABLES.md](docs/VARIABLES.md) for the exact scope and per-field variable set.

## Version injection

The default metadata mapping injects `Version`, `Commit`, `Branch`, and `BuildTime` into the Go package specified by `metadata.package`. For example:

```go
package version
var (
    Version = "dev"
    Commit = "unknown"
    Branch = "unknown"
    BuildTime = "unknown"
)
```

Configure `metadata.package: your/module/internal/version` to inject these variables into that package.

## MVP limitations

- One Go module per project.
- No Docker, remote artifact registry, code signing, SBOM, or plugin runtime.
- CGO cross-compilation requires the user to provide a compatible C toolchain.
- `package.include` uses Go `filepath.Glob` patterns; recursive `**` semantics are not guaranteed by the standard library.

### 并发构建与报告（V1.1）

`build.parallel` 控制并发构建数量，默认值为 2：

```yaml
build:
  parallel: 2
```

执行多平台构建并生成 CI 可读取的 JSON 报告：

```bash
gomvn build --all --report dist/build-report.json
```

报告包含每个目标的状态、输出路径、耗时和失败原因。构建目录和打包目录必须位于项目根目录内；`clean` 会拒绝删除项目根目录或根目录之外的路径。


### Lifecycle hooks and artifact verification (V1.2)

Hooks are optional and run sequentially at the configured lifecycle boundary. A hook is an executable plus an argument array; gomvn does not invoke a shell, so shell expansion and pipelines are intentionally not supported. Hook working directories must remain inside the project root. A timeout such as `2m` can be configured. Lifecycle order: `build` runs `preBuild` → compile → `postBuild`; `package` runs `preBuild` → compile → `postBuild` → `prePackage` → package → `postPackage`; `release` runs `preRelease` → tests (when enabled) → `preBuild` → compile → `postBuild` → `prePackage` → package → `postPackage` → `postRelease`.

```yaml
hooks:
  preBuild:
    - name: generate
      command: go
      args: [generate, ./...]
      timeout: 2m
  postBuild: []
  prePackage: []
  postPackage: []
  preRelease: []
  postRelease: []
```

After a release manifest has been generated, run `gomvn verify` to recalculate SHA256 for every listed artifact and fail if an artifact is missing, modified, or has an unsafe path.


### Lifecycle hooks and artifact verification (V1.2)

Hooks are optional and run sequentially at the configured lifecycle boundary. A hook is an executable plus an argument array; gomvn does not invoke a shell, so shell expansion and pipelines are intentionally not supported. Hook working directories must remain inside the project root. A timeout such as `2m` can be configured. Lifecycle order: `build` runs `preBuild` → compile → `postBuild`; `package` runs `preBuild` → compile → `postBuild` → `prePackage` → package → `postPackage`; `release` runs `preRelease` → tests (when enabled) → `preBuild` → compile → `postBuild` → `prePackage` → package → `postPackage` → `postRelease`.

```yaml
hooks:
  preBuild:
    - name: generate
      command: go
      args: [generate, ./...]
      timeout: 2m
  postBuild: []
  prePackage: []
  postPackage: []
  preRelease: []
  postRelease: []
```

After a release manifest has been generated, run `gomvn verify` to recalculate SHA256 for every listed artifact and fail if an artifact is missing, modified, or has an unsafe path.

## V1.3 workspace and dependency commands

```bash
# List main modules in the current go.work (or the current go.mod)
gomvn modules

# Build/test all main modules in the workspace
gomvn build --all-modules
gomvn test --all-modules

# Export the resolved module graph and versions
gomvn deps --output dist/dependencies.json
```

`--all-modules` operates on main modules reported by `go list -m -json all`; dependencies are not treated as build targets. Each module is built from its own directory. The dependency report records the versions selected by the Go toolchain and does not automatically upgrade dependencies.


## Workspace / 多 Module（V1.4）

在包含 `go.work` 的 Workspace 根目录执行：

```bash
# 构建 Workspace 中所有主 Module
gomvn build --all-modules

# 测试所有主 Module
gomvn test --all-modules

# 构建并打包所有主 Module
gomvn package --all-modules

# 测试、构建、打包并生成统一发布清单
gomvn release --all-modules
```

多 Module 发布时，每个 Module 独立构建；归档文件统一写入 `package.output`，文件名带 Module 目录标识，`manifest.json` 中通过 `module` 字段标识来源。任一 Module 的测试或构建失败，Release 即终止，不生成成功发布清单。V1.4 使用顺序编排，避免多个 Module 同时写入相同输出目录。

## V1.5: profiles and incremental build cache

Select a profile globally:

```bash
gomvn --profile dev build
gomvn --profile test test
gomvn --profile prod release --all-modules
```

Enable the task cache in `gomvn.yml`:

```yaml
cache:
  enabled: true
```

gomvn stores task fingerprints in `.gomvn/cache`. A cached executable is reused only when the fingerprint and output both match. The fingerprint covers relevant Go source files, module/workspace manifests, the Go toolchain version, build arguments and target environment. Go's own compiler/module caches remain managed by the Go toolchain.

Workspace modules are classified by the entry package name. `package main` modules produce executable artifacts; library modules are skipped by executable build/package steps and remain included in tests.

Profiles currently overlay the complete `build` and `test` sections. Define all desired values within each profile rather than expecting field-by-field deep merge.

A profile can also override the archive naming template via `profiles.<name>.package.name_template` (an empty string resets to the built-in default naming):

```yaml
profiles:
  prod:
    package:
      name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}"
```

Profiles can also define build-time variables. `profiles.variables` applies to every run (shared across all environments), while `profiles.<name>.variables` is merged only when that profile is selected. Precedence: `package.variables` < `profiles.variables` < `profiles.<name>.variables`. Variable values may reference other variables with `${name}` (for example `"@BUILD_PROFILE@": "${profile.name}"`); nested references are resolved recursively when the variable table is built with cycle detection and a maximum depth, while undefined or cyclic references are left verbatim:

```yaml
profiles:
  variables:
    app.title: my-service
  dev:
    variables:
      deploy.profile: dev
      service.port: "8080"
    build:
      output: dist/bin-dev
      goos: [windows]
      goarch: [amd64]
      cgo: 0
      parallel: 2
  prod:
    variables:
      deploy.profile: prod
      service.port: "8080"
    build:
      output: dist/bin
      goos: [linux, windows]
      goarch: [amd64, arm64]
      cgo: 0
      ldflags: ["-s -w"]
      parallel: 2
```


## V1.6 Resource Mapping and Filtering

`package.resources` maps files/directories into the archive without modifying source files. A file source maps to the exact `target` filename; a directory source maps to a target directory and preserves its relative tree. `includes` and `excludes` are evaluated relative to the source directory. Legacy `package.include` remains supported. `source`, `target`, `includes`, `excludes` and the legacy include/exclude patterns support `${variable}` expansion (for example `app-${profile.name}.ini`), independent of `filtering.enabled`; unresolved variables fail packaging.

```yaml
package:
  resources:
    - source: configs
      target: etc/my-service
      includes: ["**/*.yaml", "**/*.yml"]
      excludes: ["local.*"]
      filtering: true
    - source: scripts/start.sh
      target: bin/start-my-service
    - source: LICENSE
      target: LEGAL.txt
  filtering:
    enabled: true
    failOnMissing: true
    beginToken: "@{{"
    endToken: "}}"
  variables:
    deploy.profile: prod
    service.port: "8080"
```

By default, a `package.resources` rule whose `source` does not exist fails the build/package. Set `package.missingResource: warn` to log a warning and skip the missing rule instead:

```yaml
package:
  missingResource: error   # error (default) | warn
```

`package.formats` accepts either a list for all OSes or a mapping keyed by GOOS. The optional `default` key applies to OSes not listed and defaults to `[tar.gz]`. Supported formats are `tar.gz`, `zip` and `run` (a self-extracting executable for Unix-like targets):

```yaml
package:
  formats:
    default: [tar.gz]
    windows: [zip]
    linux: [tar.gz, zip, run]
```

The `run` format produces a self-extracting executable: a POSIX shell header followed by a `tar.gz` archive. Running the `.run` file extracts the archive to a temporary directory, executes the main binary with all arguments forwarded, and cleans up on exit. Only Unix-like targets (`linux`, `darwin`, `freebsd`, ...) support `run`; Windows targets are rejected. See [docs/CONFIGURATION.md](docs/CONFIGURATION.md) for details.

All active build-time variables are expanded in resource/config file contents by default during packaging, even when `filtering` is disabled, using the `filtering.beginToken`/`endToken` delimiters (default `@{{` / `}}`, e.g. `@{{project.name}}`): built-ins (`project.name`, `project.version`, `module.name`, `git.commit`, `git.branch`, `build.goos`, `build.goarch`, `build.time`, `go.version`, `profile.name`) plus custom variables merged from `package.variables`, `profiles.variables` and the selected `profiles.<name>.variables` (custom values override built-ins). This applies to files collected by both `package.resources` and legacy `package.include`. Binary files are skipped, and unknown placeholders such as `@{{DB_HOST}}` are left verbatim without error. Enabling `filtering` (globally or per resource) additionally applies `filtering.failOnMissing`; if `failOnMissing` is true, an unresolved placeholder fails packaging. Filtering happens in a temporary staging directory; source files are never modified. Binary resources are not filtered unless explicitly selected with `filtering: true`.

## V1.7: build-time variable expansion and resource defaults

- `project.main`, `package.output`, `build.output`, `build.tags`, `build.ldflags`, `package.include`/`package.exclude`, `package.resources` paths and patterns, and hook `command`/`args`/`dir`/`env` support `${variable}` expansion. `build.output`, `build.tags` and `build.ldflags` are expanded per target with `build.goos`/`build.goarch`; hooks and path fields such as `project.main`/`package.output` use the base variables without target-specific values. Unresolved variables fail the command and expanded paths are re-validated for escapes.
- Resource/config file contents now expand all active variables by default using `filtering.beginToken`/`endToken` (default `@{{` / `}}`), even without enabling `filtering`; see [V1.6 Resource Mapping and Filtering](#v16-resource-mapping-and-filtering) for details on unknown placeholders, binary files and explicit filtering.
- Variable values may reference other variables with `${name}` (e.g. `"@BUILD_PROFILE@": "${profile.name}"`); resolution is recursive with cycle detection and a depth limit, preserving undefined and cyclic references.
- `${profile.name}` and `.Profile` default to `dev` when no `--profile` is selected. Default `beginToken`/`endToken` changed from `${` / `}` to `@{{` / `}}`.

## Structured build logs

gomvn prints lifecycle-oriented logs for build, test, package and release. Pretty logs are optimized for terminal reading; JSON mode emits one structured event per line (NDJSON) for CI log ingestion and AI agents.

```bash
# Human-readable logs (default)
gomvn release --all-modules

# Detailed diagnostics, including debug events
gomvn --log-level debug build --all

# Machine-readable NDJSON logs
gomvn --log-format json --log-level info package

# Disable terminal colors
gomvn --no-color build
```

Global options:

- `--log-level`: `debug`, `info`, `warn`, `error` (default `info`).
- `--log-format`: `pretty` or `json` (default `pretty`).
- `--no-color`: disable ANSI colors. `NO_COLOR` is also respected.

In pretty mode, warning lines are colored orange (`\x1b[38;5;208m`) and error lines red (`\x1b[31m`) across the entire line, including the final `gomvn failed` line. Other levels color only the icon. Colors are only emitted for terminal output and are disabled by `--no-color`, `NO_COLOR`, non-TTY output or JSON format.

Each event includes a timestamp, level, event type, message and optional key/value fields such as module, target, output, duration and cache status. Compiler output is passed through unchanged so Go diagnostics retain their original formatting.
