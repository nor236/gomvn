# gomvn V1.0 Technical Design

## Scope

gomvn standardizes local Go project validation, compilation, tests, packaging and release metadata. It delegates compilation and module resolution to the official Go toolchain and uses Git CLI for repository metadata.

## Architecture

- `cli`: command parsing and user-facing orchestration.
- `config`: YAML schema, defaults and validation.
- `project`: module/project discovery.
- `vcs`: Git tag, commit, branch and dirty-tree detection.
- `vars`: build-time `${...}` expansion, recursive variable value resolution with cycle protection, and resource placeholder replacement.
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

Parallel build configuration is reserved but sequential execution is used in the first implementation. Recursive glob semantics (`**` has limited matching), artifact signing, SBOM and remote publishing remain deferred. Profiles and multi-module workspaces are implemented in V1.4/V1.5/V1.6.

## V1.1 工程化增强

### 并发执行模型

`internal/lifecycle.RunTargets` 是多目标任务的统一执行入口。它采用有界 Worker Pool，最大并发数由 `build.parallel` 控制；每个目标独立执行并写入固定索引，最终结果顺序与配置目标顺序一致。任何目标失败都会使整体命令返回失败，但会收集已执行目标的结果，便于 CI 定位问题。

### 构建报告

`gomvn build --report dist/build-report.json` 可输出机器可读 JSON，包含目标平台、状态、产物路径、耗时和错误。报告适合作为 CI Job Artifact 或后续 Agent 工具调用结果。

### 安全与可靠性

- 子进程通过 `exec.CommandContext` 支持取消。
- GOOS、GOARCH、CGO_ENABLED 采用环境变量覆盖合并，避免重复键。
- `clean` 拒绝删除项目根目录或根目录之外的路径。
- build.output、package.output 必须是项目内相对路径。
- 归档成员名拒绝绝对路径和 `..` 路径穿越。
- 归档写入临时文件，成功关闭并 Sync 后再原子替换目标文件。
- 目录遍历错误和归档关闭错误不再静默忽略。

### V1.1 验收

- 多目标构建遵守最大并发数。
- 任一目标失败时整体返回非零错误，并输出每个目标的状态。
- `--report` 生成有效 JSON。
- 打包结果可被标准 ZIP/TAR 工具读取。
- 路径穿越输入被拒绝。


## V1.2 Hooks and verification

Lifecycle hooks are declarative command invocations (command + args), executed without a shell. This avoids shell interpolation surprises and keeps behavior consistent across supported operating systems. Hook execution is sequential and stops on the first failure. Optional timeout and project-relative working directory are supported. Hooks are intentionally not a general plugin runtime: they cannot mutate gomvn's in-memory pipeline or register new lifecycle phases.

`gomvn verify` reads `manifest.json`, rejects artifact paths escaping the configured output directory, recomputes SHA256 and compares each digest. This is integrity verification, not authenticity verification; signed manifests and artifact provenance attestations remain future work.


## V1.2 Hooks and verification

Lifecycle hooks are declarative command invocations (command + args), executed without a shell. Hook execution is sequential and stops on the first failure. Optional timeout and project-relative working directory are supported. Hooks are intentionally not a general plugin runtime.

`gomvn verify` reads `manifest.json`, rejects artifact paths escaping the configured output directory, recomputes SHA256 and compares each digest. This is integrity verification, not authenticity verification; signed manifests and artifact provenance attestations remain future work.

## V1.3 workspace behavior

gomvn delegates workspace/module resolution to the installed Go toolchain (`go list -m -json all`). Only entries marked `Main` are workspace build targets. `build --all-modules` and `test --all-modules` execute each main module independently from its module directory; ordinary commands retain the single-project behavior. `deps` exports the resolved module graph without changing `go.mod` or `go.sum`. Dependency upgrades and cache invalidation policy remain delegated to Go in this release; gomvn does not maintain a competing dependency or compiler cache.


## V1.4 Workspace lifecycle

V1.4 extends the explicit `--all-modules` mode to package and release. Main modules discovered from `go list -m -json all` are processed sequentially. Each module is built from its own directory, then packaged into the workspace-level package output with a module-qualified archive name. The release manifest records the originating module for every artifact. Sequential execution is intentional for predictable failure semantics and to avoid output collisions; module-level parallelism can be introduced later with isolated output directories.


## V1.6 Resource pipeline

Package assembly uses a staging pipeline: resolve resource rules -> include/exclude -> source/target mapping -> optional text filtering -> permission-preserving copy -> archive. Directory mappings preserve relative paths; file mappings support rename by setting a different target filename. Staging files are temporary and cleaned after archive creation. Symlink resources are skipped/rejected to prevent packaging content outside the project root. Duplicate archive destinations and traversal paths fail fast.

Resource placeholder expansion uses configurable delimiters (default `@{{` and `}}`), built-in project/Git/Go/target/profile variables, and user-defined `package.variables` / `profiles.variables` / `profiles.<name>.variables`. Known variables are expanded automatically in text resources during packaging; explicit filtering (per resource or globally) additionally enables `failOnMissing` behavior. Source files are never edited.

## V1.6 Profiles, formats and logging

- Profiles support shared `profiles.variables`, per-profile `variables`, complete `build` / `test` overlays, and `package.name_template` overrides. Variable precedence is `package.variables` < `profiles.variables` < `profiles.<name>.variables`. The active profile name is exposed as the built-in `${profile.name}` variable (`.Profile`, `.Vars["profile.name"]`), defaulting to `dev`.
- `package.name_template` supports Go template fields, the full build-time variable map at `.Vars`, and `${variable}` placeholders for all built-in and configured variables. Template rendering is validated for file-name safety and uniqueness across modules/targets/formats.
- `package.formats` accepts either a list for all OSes or a per-GOOS mapping with an optional `default` key; unlisted OSes fall back to `[tar.gz]`. Release manifests record each packaged artifact's module, OS, arch and format directly.
- Missing `package.resources` sources are controlled by `package.missingResource`: `error` by default, or `warn` to emit a warning and skip the rule without blocking packaging.
- Pretty logs color whole warning lines orange and whole error lines red, including the final command failure line. Color is terminal-only and disabled by `--no-color`, `NO_COLOR`, JSON output or non-TTY targets.

## V1.7 Build-time variable expansion

- `internal/vars` centralizes fixed `${name}` expansion for configuration/command fields, recursive variable value resolution, and resource placeholder replacement with configurable delimiters. `project.main`, `package.output`, `build.output`, `build.tags`, `build.ldflags`, resource paths/patterns, and hook `command`/`args`/`dir`/`env` are expanded; unresolved variables fail fast and expanded paths are re-validated against traversal and symlink escapes.
- Per-target fields (`build.output`, `build.tags`, `build.ldflags`) receive target variables including `build.goos`/`build.goarch`; base fields (`project.main`, `package.output`, hooks) omit target-specific values. Workspace-level fields are expanded with top-level project variables, while module resource paths/patterns and `name_template` use each module's slug.
- Resource staging expands all known build-time variables (built-ins plus `package.variables` / profile variables) in text resource contents even without explicit filtering; unknown placeholders are preserved, binary resources are skipped, and explicit filtering adds `failOnMissing` strictness. Resource file contents use `beginToken`/`endToken` (default `@{{` / `}}`), while paths, patterns, `name_template` and nested variable references use `${name}`.
- Variable values may reference other variables with `${name}`; resolution detects direct/multi-step cycles and caps recursion depth so expansion always terminates, preserves undefined/cyclic references, and stays idempotent across repeated resolution.
- The default profile name used by `${profile.name}` / `.Profile` is `dev`.
