# gomvn

一个轻量级、配置驱动的 Go 构建与发布 CLI。

## 环境要求

- Go 1.22+
- Git（可选；基于 Git 的版本元数据需要用到）

## 安装

### 使用 `go install` 安装

`gomvn` 是一个入口位于 `cmd/gomvn` 的 CLI，因此必须包含 `/cmd/gomvn` 子包路径：

```bash
go install github.com/nor236/gomvn/cmd/gomvn@latest
```

安装指定版本或提交：

```bash
go install github.com/nor236/gomvn/cmd/gomvn@v1.0.0
go install github.com/nor236/gomvn/cmd/gomvn@<commit-hash>
```

如果设置了 `GOBIN`，可执行文件会安装到该目录，否则安装到 `$(go env GOPATH)/bin`：

```bash
go env GOPATH GOBIN
```

确保该目录已加入 `PATH`，然后验证安装：

```bash
gomvn --help
```

在 Windows 上，默认可执行文件路径为 `C:\Users\<user>\go\bin\gomvn.exe`。

### 从本地源码安装

在项目根目录执行：

```bash
go install ./cmd/gomvn
```

或显式构建可执行文件：

```bash
go build -o gomvn.exe ./cmd/gomvn
```

本地开发：

```bash
go mod tidy
go run ./cmd/gomvn init
go run ./cmd/gomvn validate
go run ./cmd/gomvn build
```

### 作为 Go 库使用

`go install` 仅适用于 `main` 包。若要将 `gomvn` 作为模块依赖引入，请使用 `go get github.com/nor236/gomvn`；注意大部分实现包位于 `internal/` 下，无法被外部模块导入。

## 命令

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

`build` 编译配置的目标。`package` 构建并创建配置的归档包，依次执行完整的 build 生命周期和 package 生命周期：`preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage`。`release` 运行测试（启用时），再执行 build 与 package 生命周期、计算 SHA256 校验和并写入 `manifest.json` 与 `checksums.txt`。

### 多命令组合

`clean`、`build`、`test`、`package`、`release`、`verify` 可以在同一条命令中按出现顺序组合执行：

```bash
gomvn clean package
gomvn clean build package
gomvn clean package build
gomvn --profile prod clean package build
```

- 多个子命令按出现顺序依次执行，任一命令失败时立即中止，后续命令不会执行。
- 全局选项（`--config`、`--profile`、`--log-level`、`--log-format`、`--no-color`、`--verbose`）可以放在命令前、命令之间或之后，并对组合中的所有命令生效；子命令自己的选项只作用于所属命令。
- `package` 已经包含完整的 build 生命周期，因此只要序列中存在 `package`，单独的 `build` 就会被跳过（无论写在 `package` 前面还是后面）。例如 `gomvn clean build package` 与 `gomvn clean package build` 都只执行 `clean` 然后执行 `package`。
- 非生命周期命令（`init`、`validate`、`info`、`modules`、`deps`）和 `--help` 不参与组合，保持原有单命令行为。

## 配置

参见 `gomvn.example.yml`。将其复制为 `gomvn.yml`，并根据项目调整 `project.main` 与 `metadata.package`/变量名。完整配置说明见 [docs/CONFIGURATION.md](docs/CONFIGURATION.md)，构建期变量说明见 [docs/VARIABLES.md](docs/VARIABLES.md)，`name_template` 的变量与规则见 [docs/NAME_TEMPLATE.md](docs/NAME_TEMPLATE.md)，生命周期钩子说明见 [docs/HOOKS.md](docs/HOOKS.md)。

`package.name_template` 支持 Go 模板字段（`{{ .ProjectName }}`、`.Profile`）、通过 `.Vars` 访问完整构建期变量表（`{{ index .Vars "project.name" }}`），以及所有内置与已配置变量的 `${variable}` 占位符（`${project.name}_${project.version}_${build.goos}_${build.goarch}_${profile.name}`）。`${profile.name}` 是当前 `--profile` 名称，未指定时为 `dev`。

构建期 `${variable}` 展开还适用于配置路径、构建参数、资源路径/模式和钩子（例如 `project.main`、`build.output`、`package.resources[].includes` 和钩子 `args`）；未定义变量会导致命令失败，展开后的路径会重新校验是否越界。具体范围和每个字段可用的变量见 [docs/VARIABLES.md](docs/VARIABLES.md)。

## 版本注入

默认的 metadata 映射会将 `Version`、`Commit`、`Branch` 和 `BuildTime` 注入到 `metadata.package` 指定的 Go 包。例如：

```go
package version
var (
    Version = "dev"
    Commit = "unknown"
    Branch = "unknown"
    BuildTime = "unknown"
)
```

配置 `metadata.package: your/module/internal/version`，即可将这些变量注入该包。

## MVP 限制

- 每个项目一个 Go module。
- 不支持 Docker、远程制品仓库、代码签名、SBOM 或插件运行时。
- CGO 交叉编译需要用户提供兼容的 C 工具链。
- `package.include` 使用 Go 的 `filepath.Glob` 模式；标准库不保证递归 `**` 语义。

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


### 生命周期钩子与制品校验（V1.2）

钩子是可选的，在配置的生命周期节点按顺序执行。每个钩子由一个可执行程序及其参数数组组成；gomvn 不调用 shell，因此有意不支持 shell 展开和管道。钩子的工作目录必须位于项目根目录内。可配置超时，例如 `2m`。生命周期顺序：`build` 为 `preBuild` → 编译 → `postBuild`；`package` 为 `preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage`；`release` 为 `preRelease` → 测试（启用时）→ `preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage` → `postRelease`。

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

生成发布清单后，运行 `gomvn verify` 会重新计算清单中每个制品的 SHA256，并在制品缺失、被修改或路径不安全时失败。


### 生命周期钩子与制品校验（V1.2）

钩子是可选的，在配置的生命周期节点按顺序执行。每个钩子由一个可执行程序及其参数数组组成；gomvn 不调用 shell，因此有意不支持 shell 展开和管道。钩子的工作目录必须位于项目根目录内。可配置超时，例如 `2m`。生命周期顺序：`build` 为 `preBuild` → 编译 → `postBuild`；`package` 为 `preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage`；`release` 为 `preRelease` → 测试（启用时）→ `preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage` → `postRelease`。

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

生成发布清单后，运行 `gomvn verify` 会重新计算清单中每个制品的 SHA256，并在制品缺失、被修改或路径不安全时失败。

## V1.3 Workspace 与依赖命令

```bash
# 列出当前 go.work（或当前 go.mod）中的主模块
gomvn modules

# 构建/测试 Workspace 中的所有主模块
gomvn build --all-modules
gomvn test --all-modules

# 导出解析后的模块依赖图与版本
gomvn deps --output dist/dependencies.json
```

`--all-modules` 作用于 `go list -m -json all` 报告的主模块；依赖模块不会被视为构建目标。每个模块均从其所在目录构建。依赖报告记录 Go 工具链选定的版本，不会自动升级依赖。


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

## V1.5：profiles 与增量构建缓存

全局选择 profile：

```bash
gomvn --profile dev build
gomvn --profile test test
gomvn --profile prod release --all-modules
```

在 `gomvn.yml` 中启用任务缓存：

```yaml
cache:
  enabled: true
```

gomvn 将任务指纹保存在 `.gomvn/cache` 中。仅当指纹和输出文件都匹配时才会复用缓存的可执行文件。指纹覆盖相关 Go 源文件、模块/Workspace 清单、Go 工具链版本、构建参数和目标环境。Go 自身的编译缓存/模块缓存仍由 Go 工具链管理。

Workspace 模块按入口包名分类。`package main` 模块生成可执行制品；库模块会被可执行构建/打包步骤跳过，但仍包含在测试中。

当前 profile 会整体覆盖 `build` 和 `test` 段。请在各个 profile 中定义所需的全部值，不要期望按字段深度合并。

还可以通过 `profiles.<name>.package.name_template` 为 profile 覆盖归档命名模板（空字符串表示恢复内置默认命名）：

```yaml
profiles:
  prod:
    package:
      name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}"
```

Profile 还可以定义构建期变量。`profiles.variables` 对每次运行都生效（在所有环境间共享），而 `profiles.<name>.variables` 仅在选择该 profile 时合并。优先级：`package.variables` < `profiles.variables` < `profiles.<name>.variables`。变量值可以使用 `${name}` 引用其他变量（例如 `"@BUILD_PROFILE@": "${profile.name}"`）；构造变量表时会递归解析嵌套引用，并带循环检测和最大深度保护，未定义引用和循环引用会保持原样：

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


## V1.6 资源映射与过滤

`package.resources` 将文件/目录映射到归档包中，且不会修改源文件。文件源映射为精确的 `target` 文件名；目录源映射为目标目录并保留其相对目录树。`includes` 和 `excludes` 按相对于源目录的路径进行匹配。旧的 `package.include` 仍然支持。`source`、`target`、`includes`、`excludes` 以及旧的 include/exclude 模式支持 `${variable}` 展开（例如 `app-${profile.name}.ini`），不受 `filtering.enabled` 影响；未定义变量会导致打包失败。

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

默认情况下，`package.resources` 规则的 `source` 不存在时会导致构建/打包失败。设置 `package.missingResource: warn` 可改为记录一条警告并跳过该缺失规则：

```yaml
package:
  missingResource: error   # error（默认）| warn
```

`package.formats` 可以是对所有 OS 生效的列表，也可以是以 GOOS 为键的映射。可选的 `default` 键适用于未列出的 OS，默认为 `[tar.gz]`；支持的格式为 `tar.gz`、`zip` 和 `run`（类 Unix 目标的自解压可执行包）：

```yaml
package:
  formats:
    default: [tar.gz]
    windows: [zip]
    linux: [tar.gz, zip, run]
```

`run` 格式会生成自解压可执行程序：脚本头与 `tar.gz` 归档拼接为 `.run` 文件，执行时解压到临时目录、运行归档内的主二进制并透传参数，退出后清理。仅类 Unix 目标（`linux`、`darwin`、`freebsd` 等）支持 `run`，`windows` 目标会被拒绝；详细说明见 [docs/CONFIGURATION.md](docs/CONFIGURATION.md)。

打包时默认会在资源/配置文件内容中展开所有当前生效的构建期变量，即使未启用 `filtering`，使用 `filtering.beginToken`/`endToken` 分隔符（默认 `@{{` / `}}`，例如 `@{{project.name}}`）：内置变量（`project.name`、`project.version`、`module.name`、`git.commit`、`git.branch`、`build.goos`、`build.goarch`、`build.time`、`go.version`、`profile.name`）以及由 `package.variables`、`profiles.variables` 和所选 `profiles.<name>.variables` 合并而来的自定义变量（自定义值覆盖内置变量）。这同时适用于 `package.resources` 和旧版 `package.include` 收集的文件。二进制文件会被跳过，`@{{DB_HOST}}` 等未知占位符会原样保留且不报错。启用 `filtering`（全局或按资源）还会应用 `filtering.failOnMissing`；若 `failOnMissing` 为 true，未解析的占位符会导致打包失败。过滤在临时暂存目录中进行，源文件永远不会被修改。除非通过 `filtering: true` 显式选择，否则不会过滤二进制资源。

## V1.7：构建期变量展开与资源默认行为

- `project.main`、`package.output`、`build.output`、`build.tags`、`build.ldflags`、`package.include`/`package.exclude`、`package.resources` 的路径与模式，以及钩子的 `command`/`args`/`dir`/`env` 支持 `${variable}` 展开。`build.output`、`build.tags` 和 `build.ldflags` 会按目标展开，可使用 `build.goos`/`build.goarch`；钩子和 `project.main`/`package.output` 等路径字段使用不含目标专属值的基础变量。未定义变量会导致命令失败，展开后的路径会重新校验是否越界。
- 资源/配置文件内容现在默认展开所有生效变量，使用 `filtering.beginToken`/`endToken`（默认 `@{{` / `}}`），即使未启用 `filtering`；未知占位符、二进制文件及显式过滤的详细信息见 [V1.6 资源映射与过滤](#v16-资源映射与过滤)。
- 变量值可以使用 `${name}` 引用其他变量（例如 `"@BUILD_PROFILE@": "${profile.name}"`）；解析是递归的，带循环检测和深度限制，未定义引用和循环引用会保留。
- 未指定 `--profile` 时，`${profile.name}` 和 `.Profile` 默认为 `dev`。默认 `beginToken`/`endToken` 从 `${` / `}` 改为 `@{{` / `}}`。

## 结构化构建日志

gomvn 会为 build、test、package 和 release 输出面向生命周期的日志。Pretty 日志针对终端阅读优化；JSON 模式每行输出一个结构化事件（NDJSON），便于 CI 日志摄取和 AI 代理使用。

```bash
# 人类可读日志（默认）
gomvn release --all-modules

# 详细诊断，包含 debug 事件
gomvn --log-level debug build --all

# 机器可读 NDJSON 日志
gomvn --log-format json --log-level info package

# 禁用终端颜色
gomvn --no-color build
```

全局选项：

- `--log-level`：`debug`、`info`、`warn`、`error`（默认 `info`）。
- `--log-format`：`pretty` 或 `json`（默认 `pretty`）。
- `--no-color`：禁用 ANSI 颜色。同时遵循 `NO_COLOR`。

Pretty 模式下，警告行整行显示为橙色（`\x1b[38;5;208m`），错误行整行显示为红色（`\x1b[31m`），包括最后一行 `gomvn failed`。其他级别仅图标着色。颜色仅在终端输出时启用，在 `--no-color`、`NO_COLOR`、非 TTY 输出或 JSON 格式下禁用。

每个事件包含时间戳、级别、事件类型、消息以及可选的键值字段，如 module、target、output、duration 和缓存状态。编译器输出会原样透传，因此 Go 诊断信息保持原有格式。
