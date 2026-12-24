# GoBuild

A lightweight, configuration-driven Go build and release CLI.

## Requirements

- Go 1.22+
- Git (optional; required for Git-derived version metadata)

## Install from source

```bash
go install github.com/example/gobuild/cmd/gobuild@latest
```

For local development:

```bash
go mod tidy
go run ./cmd/gobuild init
go run ./cmd/gobuild validate
go run ./cmd/gobuild build
```

## Commands

```text
gobuild init
gobuild validate
gobuild info
gobuild build [--all | --os linux --arch amd64]
gobuild test [--race] [--coverage]
gobuild package
gobuild release [--snapshot] [--version 1.2.3]
gobuild clean
```

`build` compiles the configured target(s). `package` builds and creates configured archives. `release` runs tests (when enabled), builds, packages, computes SHA256 checksums and writes `manifest.json` and `checksums.txt`.

## Configuration

See `gobuild.example.yml`. Copy it to `gobuild.yml` and adjust `project.main` and `metadata.package`/variable names to match your project.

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
- Builds currently run sequentially; `build.parallel` is reserved for the next iteration.
- `package.include` uses Go `filepath.Glob` patterns; recursive `**` semantics are not guaranteed by the standard library.

### 并发构建与报告（V1.1）

`build.parallel` 控制并发构建数量，默认值为 2：

```yaml
build:
  parallel: 2
```

执行多平台构建并生成 CI 可读取的 JSON 报告：

```bash
gobuild build --all --report dist/build-report.json
```

报告包含每个目标的状态、输出路径、耗时和失败原因。构建目录和打包目录必须位于项目根目录内；`clean` 会拒绝删除项目根目录或根目录之外的路径。
