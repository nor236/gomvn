# gomvn 配置说明

本文档基于仓库中的 `gomvn.example.yml` 和当前实现编写，说明 `gomvn.yml` 各配置项的含义、默认值、校验规则、实际行为，并为常见场景提供可直接参考的配置示例。各配置章节均附带参考示例与说明，文末还提供综合参考示例和常见配置片段速查。

相关文档：

- [gomvn.example.yml](../gomvn.example.yml)：仓库自带的全量配置示例
- [VARIABLES.md](VARIABLES.md)：构建期变量、资源占位符与 `metadata` 注入详解
- [NAME_TEMPLATE.md](NAME_TEMPLATE.md)：归档命名模板 `package.name_template` 详解
- [HOOKS.md](HOOKS.md)：生命周期钩子详解

## 基本规则

- 默认读取当前目录下的 `gomvn.yml`，可通过 `-c` / `--config` 指定其他文件。
- 项目根目录是命令执行时的工作目录；配置中的所有相对路径（除 `metadata.package` 为 Go 导入路径外）都相对于项目根目录，而不是配置文件所在目录。
- 配置文件不存在时使用默认配置；配置文件存在时先基于默认值反序列化 YAML，再执行校验。
- YAML 顶层版本号当前为 `1`；省略或写 `0` 时按 `1` 处理，当前实现不校验其他版本号。
- 优先级：命令行参数 > profile 覆盖 > YAML 显式配置 > 内置默认值。部分段（如 `release.enabled`、`release.version`、`release.checksum`）仅为保留字段，当前版本不会据此改变行为，详见对应章节。
- 字段值中的变量分为两类语法：

| 语法 | 使用位置 | 说明 |
| --- | --- | --- |
| `${变量名}` | 配置路径和字段、资源路径/模式、`name_template`、钩子字段、变量值内部嵌套引用 | 固定语法，不受 `filtering.beginToken` / `endToken` 影响；字段中出现未定义变量会直接报错（变量值内部的未定义引用保留原样） |
| `@{{变量名}}`（可自定义） | 资源文件内容、`package.include` 收集的文本文件内容 | 默认分隔符为 `@{{` 和 `}}`，由 `package.filtering.beginToken` / `endToken` 控制；即使未开启 `filtering`，默认也会自动替换所有已知构建变量 |

- 打包格式、路径安全、资源映射、归档命名等配置会在加载、命令执行或打包时校验，不合法会直接报错退出。
- 日志统一输出到 stderr；`deps` 的 JSON 等数据输出仍在 stdout。
- Pretty 日志中 Warning 整行显示为橙色、Error 整行显示为红色（包括命令失败退出前的最后一行 `gomvn failed` 日志）；其他级别的图标单独着色。仅在输出为终端且未指定 `--no-color`、未设置 `NO_COLOR` 时启用；JSON 格式不带颜色。

## 快速开始：最小配置示例

```yaml
version: 1
project:
  name: demo
  main: ./cmd/server
```

在项目根目录（存在 `go.mod` 且 `./cmd/server` 入口存在）执行：

```bash
gomvn validate          # 校验配置、go.mod、入口路径和 go 工具链
gomvn build             # 编译当前平台，输出 dist/bin/<os>_<arch>/demo
gomvn package           # 编译并生成 dist/demo_<version>_<os>_<arch>.tar.gz
gomvn release --snapshot  # 测试、构建、打包并生成 checksums.txt 与 manifest.json
```

该配置依赖的默认值包括：`project.type: binary`、`build.output: dist/bin`、`build.cgo: 0`、`build.trimpath: true`、`build.parallel: 2`、`test.enabled: true`、`package.output: dist`、`package.formats: [tar.gz]`、`package.missingResource: error`、`release.manifest: true`、`metadata.package: main`。未指定 `--profile` 时，`${profile.name}` 与 `.Profile` 的默认值为 `dev`。

### 示例约定

后文的示例默认遵循以下约定，复制使用时按自己的项目替换项目名、入口路径和资源目录即可：

- 所有命令都在**项目根目录**执行（该目录存在 `go.mod`，`gomvn.yml` 也位于此处）；配置中的相对路径除 `metadata.package` 是 Go 导入路径外都相对项目根目录。
- 示例统一使用 `my-service` 作为 `project.name`、`./cmd/server` 作为 `project.main`；实际项目中替换为自己的 module 路径和入口目录。
- 未写 `--profile` 时 `${profile.name}` / `.Profile` 为 `dev`；需要特定配置档时示例会显式写出 `--profile prod` 等参数。
- 归档文件名在未配置 `name_template` 时按默认命名规则生成（普通 `package` 为 `<project>_<version>_<goos>_<goarch>.<format>`，`release` / `--all-modules` 为 `<moduleSlug>_<version>_<goos>_<goarch>.<format>`）；配置了 `name_template` 或 profile 覆盖时以示例说明为准。
- 示例中出现的 `configs/`、`web/`、`scripts/`、`LICENSE` 等文件和目录需要按项目实际结构创建；gomvn 打包时只在临时目录中复制和替换资源副本，不会修改源文件。

## 完整示例

以下配置覆盖仓库 `gomvn.example.yml` 中的全部常用配置段（注释为中文说明，便于理解各字段关系）：

```yaml
version: 1
project:
  name: my-service
  type: binary
  # 支持 ${variable} 展开，例如 ./cmd/${profile.name}
  main: ./cmd/server
build:
  # build.output / build.tags / build.ldflags 按目标展开，可使用 build.goos / build.goarch
  output: dist/bin
  goos: [linux, windows, darwin]
  goarch: [amd64, arm64]
  cgo: 0
  tags: []
  ldflags: ["-s -w"]
  parallel: 2
test:
  enabled: true
  race: false
  coverage: false
package:
  # 支持 ${variable} 展开，例如 dist/${profile.name}
  output: dist
  # formats 可以是列表（对所有 OS 生效），也可以是按 GOOS 配置的映射；
  # 映射中的 default 用于未列出的 OS，缺省为 [tar.gz]。
  # 支持 tar.gz、zip 和 run（类 Unix 目标的自解压可执行包）。
  formats: [tar.gz, zip]
  # 按 OS 配置格式的示例：
  # formats:
  #   default: [tar.gz]
  #   windows: [zip]
  #   linux: [tar.gz, zip, run]
  # package.resources 的 source 不存在时的行为：
  # error（默认）：终止构建/打包
  # warn：输出警告并跳过该规则，继续打包
  missingResource: error
  # 可选的归档文件名模板（Go text/template 语法），格式扩展名会自动追加。
  # 默认命名：<project>_<version>_<goos>_<goarch>
  # （release 与 package --all-modules 使用 moduleSlug 前缀）。
  # name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
  # 所有构建期变量（内置变量 + package.variables / profiles）也可用：
  # ${profile.name} 为当前 --profile 名称，未指定时为 dev：
  # name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}_${profile.name}"
  # 仍然支持根目录相对路径的 include 模式。
  include: [README.md]
  exclude: ["*.log", "**/*.tmp"]
  # 显式资源映射：源文件 -> 目标文件名，源目录 -> 目标目录（保持目录内相对结构）。
  # source / target / includes / excludes 支持构建期 ${variable} 展开，
  # 例如 includes: ["app-${profile.name}.ini"]。
  # 资源文件内容中所有生效变量（例如 @{{project.version}} 与自定义变量）
  # 即使未开启 filtering 也会按 beginToken/endToken（默认 @{{ 和 }}）自动替换，
  # 只有未知占位符保持原样。
  resources:
    - source: configs
      target: etc/my-service
      includes: ["**/*.yaml", "**/*.yml"]
      excludes: ["local.*"]
      filtering: true
    - source: scripts/start.sh
      target: bin/my-service-start
      filtering: false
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
release:
  enabled: true
  version: auto
  checksum: sha256
  manifest: true
metadata:
  package: your/module/internal/version
  version: Version
  commit: Commit
  branch: Branch
  buildTime: BuildTime

# 可选生命周期钩子。命令直接执行（不经过 shell）。
# command / args / dir / env 的值支持基础构建期 ${variable} 展开。
hooks:
  preBuild:
    - name: generate-code
      command: go
      args: [generate, ./...]
      timeout: 2m
  postBuild: []
  prePackage: []
  postPackage: []
  preRelease: []
  postRelease: []

# 可选配置档：通过 --profile <name> 选择；profiles.variables 对所有运行生效。
# ${profile.name} / .Profile 的默认 profile 名称为 dev。
# 变量优先级：package.variables < profiles.variables < profiles.<name>.variables。
# 变量值可以通过 ${name} 引用其他变量，例如
# "@BUILD_PROFILE@": "${profile.name}"（递归解析并带循环保护）。
profiles:
  variables:
    app.title: my-service
  dev:
    variables:
      deploy.profile: dev
      service.port: "8080"
    # profile 的 build/test 块会整体替换顶层对应块，建议写全字段。
    build:
      output: dist/bin-dev
      goos: [windows]
      goarch: [amd64]
      cgo: 0
      tags: []
      ldflags: ["-s -w"]
      trimpath: true
      parallel: 2
    test:
      enabled: true
      race: true
      coverage: false
  prod:
    variables:
      deploy.profile: prod
      service.port: "8080"
    # 可选的 profile 命名模板覆盖；"" 表示恢复内置默认命名。
    package:
      name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}_${deploy.profile}"
    build:
      output: dist/bin
      goos: [linux, windows]
      goarch: [amd64, arm64]
      cgo: 0
      tags: []
      ldflags: ["-s -w"]
      trimpath: true
      parallel: 2
    test:
      enabled: false
      race: false
      coverage: false
```

### 顶层结构

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `version` | int | 配置版本，默认 `1` |
| `project` | object | 项目名称、类型和入口 |
| `build` | object | 编译目标、输出、编译参数 |
| `test` | object | 测试行为 |
| `package` | object | 归档格式、资源映射、变量替换和命名 |
| `release` | object | 发布流程清单相关选项 |
| `metadata` | object | 编译期版本变量注入 |
| `hooks` | object | 生命周期钩子 |
| `cache` | object | 可选编译缓存（完整示例中未列出，见 [cache](#cache)） |
| `profiles` | map | 可选配置档；`profiles.variables` 为共享变量，其余 key 为 profile（支持 `build`、`test`、`variables`、`package.name_template`） |

## project

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `name` | 自动检测 | 项目名。为空时从 `go.mod` 的 module 路径最后一段检测；仍为空则取项目目录名。用于普通 `build` / `package` 的二进制名与归档默认前缀、`name_template` 的 `.ProjectName`、`manifest.json` 的 `project` 字段和日志字段 |
| `type` | `binary` | 项目类型，只允许 `binary` 或 `library` |
| `main` | `.` | `go build` 的包入口，相对项目根目录。执行 `validate`、`build`、`package`、`release` 时检查对应路径存在；支持 `${变量名}` 展开（如 `./cmd/${profile.name}`），展开后不能是绝对路径或包含 `..` 越界 |

说明：

- `binary`：生成可执行文件。
- `library`：不产生可执行产物。单模块 `build` / `package` 遇到 `project.type: library` 会直接报 `library module <root> has no executable artifact`；`release` 以及 `build --all-modules` / `package --all-modules` 不走该字段，而是通过 `go list` 检查 `project.main` 对应入口包的包名是否为 `main` 自动识别：不是 `main` 包的模块在构建/打包阶段被跳过，测试阶段仍会执行。
- 二进制文件名取 `project.name` 的路径最后一段；为空时回退为 `app`，Windows 目标自动追加 `.exe`。
- 在 `build --all-modules`、`package --all-modules` 和 `release`（包括单模块）中，每个模块的构建入口使用配置中的 `project.main`（相对于各模块目录），该模块的 `project.name` / `module.name` 会替换为对应的 module slug；普通 `build` / `package` 保留配置的 `project.name`。

### 参考示例

省略 `name`，由 Go module 自动推断项目名：

```yaml
project:
  type: binary
  main: ./cmd/server
```

说明：若 `go.mod` 声明 `module example.com/acme/my-service`，则 `project.name` 为 `my-service`；没有 `go.mod` 时才使用项目目录名。`validate` / `build` 等命令仍要求 `go.mod` 存在。

按 profile 选择不同入口目录：

```yaml
project:
  main: ./cmd/${profile.name}
profiles:
  dev: {}
  prod: {}
```

说明：不指定 `--profile` 时 `profile.name` 为 `dev`，入口展开为 `./cmd/dev`；执行 `gomvn --profile prod build` 时入口展开为 `./cmd/prod`。如果目标目录不存在，命令会在项目校验阶段报告路径不存在。这里两个 profile 均为空块，不会替换顶层 `build` / `test`；如果 profile 中写了 `build` 或 `test` 块，注意它们是整体替换顶层块（见 [profiles](#profiles)）。

只作为库被引用的模块：

```yaml
project:
  name: my-lib
  type: library
```

说明：单模块下 `project.type: library` 时，`gomvn test` 可以正常运行，但 `gomvn build` / `gomvn package` 会报 `library module <root> has no executable artifact`。在 `go.work` 工作区中，`build --all-modules` / `package --all-modules` / `release --all-modules`（以及单模块 `release`）不读取 `project.type`，而是按各模块 `project.main` 入口包的包名自动判断：入口包不是 `main` 的模块在构建/打包阶段跳过（日志中记录 `skipping library module`），测试阶段仍会测试全部主模块。

入口就在模块根目录（`main.go` 直接放在项目根目录）时，可以省略 `main`：

```yaml
project:
  name: my-service
```

说明：`project.main` 的默认值是 `.`，即编译当前模块根目录的 main 包；`gomvn validate` 会检查入口路径存在。入口在子目录时再按实际写 `./cmd/server`。如果同一个 `gomvn.yml` 要在多个 profile 或工作区模块中共用，入口也可以写成 `./cmd/${profile.name}` 或 `./cmd/${deploy.profile}` 这样的变量展开形式，但展开结果必须位于项目根目录内。

## build

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `output` | `dist/bin` | 二进制输出根目录，相对项目根目录；二进制实际输出到 `<output>/<os>_<arch>/<binary>`；支持 `${变量名}`（可按 target 使用 `${build.goos}` / `${build.goarch}`） |
| `goos` | 当前系统 GOOS | 目标操作系统列表，例如 `[linux, windows, darwin]` |
| `goarch` | 当前系统 GOARCH | 目标架构列表，例如 `[amd64, arm64]` |
| `cgo` | `0` | `CGO_ENABLED` 值，只允许 `0` 或 `1` |
| `tags` | `[]` | 传给 `go build -tags` 的构建标签；每项支持 `${变量名}` |
| `ldflags` | `[]` | 追加的链接参数，与 `metadata` 生成的 `-X` 参数一起传给 `-ldflags`；每项支持 `${变量名}` |
| `trimpath` | `true` | 是否添加 `-trimpath`；显式配置为 `false` 可关闭 |
| `parallel` | `2` | 并发编译目标数；不能为负数，`0` 会回退为默认值 `2` |

说明：

- 目标矩阵由 `goos` 和 `goarch` 做笛卡尔积得到，例如 `[linux, windows]` × `[amd64]` 生成两个目标：`linux_amd64`、`windows_amd64`。
- 某个列表为空时，该维度使用当前运行平台的 GOOS/GOARCH。
- `build --all` 仅在配置的 `goos` 和 `goarch` 都为空时，覆盖为常见的 6 个 OS/架构组合；`build --os` / `build --arch` 必须成对使用并覆盖目标矩阵。
- `build.output` / `package.output` 必须是项目内的相对路径，不能使用绝对路径或 `..` 越出项目根目录；路径中的 `${变量名}` 展开后也会重新检查该限制。
- `build.output`、`build.tags`、`build.ldflags` 在每个目标编译前展开，可使用全部构建期变量（含 `${build.goos}` / `${build.goarch}`）；未定义变量会直接报错。
- `metadata` 注入的 `-X` 与 `build.ldflags` 会合并后传入 `go build`。
- `parallel` 仅控制普通 `gomvn build` 多目标编译的并发数；`--all-modules`、`package`、`release` 按模块和目标的顺序执行。

### 参考示例

多平台构建矩阵：

```yaml
build:
  output: dist/bin
  goos: [linux, windows, darwin]
  goarch: [amd64, arm64]
  cgo: 0
  tags: [netgo]
  ldflags: ["-s -w"]
  trimpath: true
  parallel: 2
```

说明：会生成 6 个目标（`linux_amd64`、`linux_arm64`、`windows_amd64`、`windows_arm64`、`darwin_amd64`、`darwin_arm64`），二进制路径形如 `dist/bin/linux_amd64/demo`、`dist/bin/windows_amd64/demo.exe`。普通 `gomvn build` 最多同时编译 `parallel` 个目标。若开启 `cgo: 1` 并交叉编译，需要本机具备对应的 C 交叉编译工具链。

按目标平台设置输出目录与链接参数：

```yaml
build:
  output: dist/bin/${build.goos}-${build.goarch}
  tags: ["${profile.name}"]
  ldflags:
    - "-s -w"
    - "-X main.BuildProfile=${profile.name}"
    - "-X main.TargetPlatform=${build.goos}/${build.goarch}"
```

说明：`build.*` 字段在每个目标编译前展开，因此可以使用 `${build.goos}` / `${build.goarch}`。例如 `--profile prod` 构建 `linux/amd64` 时，`build.output` 展开为 `dist/bin/linux-amd64`，实际二进制位于 `dist/bin/linux-amd64/linux_amd64/<binary>`（`<output>` 后还会追加 `<os>_<arch>` 目录），标签为 `prod`，链接参数带 `main.BuildProfile=prod` 和 `main.TargetPlatform=linux/amd64`。引用未定义变量会直接报错并指出字段位置。

本机平台快速构建：

```yaml
build:
  cgo: 0
```

说明：未写 `goos` / `goarch` 时只构建当前运行平台；`gomvn build --os linux --arch amd64` 可临时覆盖为单个目标；`gomvn build --all` 在上述两个列表均为空时构建 6 个常见目标。`gomvn build --version 1.2.3` 可覆盖本次构建的版本号，`--report dist/build-report.json` 可输出 JSON 构建报告。

在链接参数中注入自定义构建信息：

```yaml
package:
  variables:
    deploy.channel: stable
build:
  ldflags:
    - "-s -w"
    - "-X main.BuildProfile=${profile.name}"
    - "-X main.DeployChannel=${deploy.channel}"
    - "-X main.TargetPlatform=${build.goos}/${build.goarch}"
```

说明：`build.ldflags` 在每个目标编译前展开，可以使用全部构建期变量（基础变量、`${build.goos}` / `${build.goarch}`、`package.variables` 与 profile 变量）。例如 `--profile prod` 构建 `linux/amd64` 时，传给 `go build -ldflags` 的片段包含 `-s -w -X main.BuildProfile=prod -X main.DeployChannel=stable -X main.TargetPlatform=linux/amd64`。`build.ldflags` 的每一项按顺序以空格拼接后作为整个 `-ldflags` 字符串传入；值里需要空格时会原样成为参数分隔，应按 Go 链接参数格式书写。引用未定义变量会在编译开始前报 `build.ldflags[...]: unresolved variable "..."`。

按环境启用不同构建标签（完整 profile 写法，避免字段缺失）：

```yaml
build:
  output: dist/bin
  goos: [linux, windows]
  goarch: [amd64]
  cgo: 0
  tags: []
  ldflags: ["-s -w"]
  trimpath: true
  parallel: 2
profiles:
  dev:
    build:
      output: dist/bin-dev
      goos: [linux, windows]
      goarch: [amd64]
      cgo: 0
      tags: [debug]
      ldflags: []
      trimpath: true
      parallel: 1
  prod:
    build:
      output: dist/bin
      goos: [linux, windows, darwin]
      goarch: [amd64, arm64]
      cgo: 0
      tags: [release, netgo]
      ldflags: ["-s -w"]
      trimpath: true
      parallel: 2
```

说明：`build.tags` 会以逗号拼接成 `go build -tags <tag1,tag2>`，因此 `gomvn --profile prod build` 使用 `-tags release,netgo`，`gomvn --profile dev build` 使用 `-tags debug`。注意 profile 的 `build` 块会**整体替换**顶层 `build` 块：如果没有写出 `trimpath`，默认变为 `false`；没有写出 `goos` / `goarch` 则使用当前平台；没有写出 `cgo` 则为 `0`。示例中为每个 profile 都写全了字段，便于预期一致。`parallel: 1` 表示串行编译多目标。

关闭 `-trimpath` 并限制编译并发：

```yaml
build:
  output: dist/bin
  goos: [linux, windows]
  goarch: [amd64]
  trimpath: false
  parallel: 1
```

说明：`trimpath: false` 时 `go build` 不添加 `-trimpath`；`parallel: 1` 时普通 `gomvn build` 的多目标逐个编译。`build.parallel` 只影响普通 `gomvn build` 的多目标并发，`--all-modules`、`package`、`release` 按模块和目标的顺序执行；`0` 会回退为默认值 `2`，负数在配置校验时直接报 `build.parallel cannot be negative`。

## test

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `enabled` | `true` | 是否允许测试。为 `false` 时 `gomvn test` 会报错，除非加 `--force`；`gomvn release` 会跳过测试 |
| `race` | `false` | 是否为 `go test` 添加 `-race` |
| `coverage` | `false` | 是否为 `go test` 添加 `-coverprofile=coverage.out` |

命令行 `--race` / `--coverage` 会与配置中的对应值取“或”关系，即配置为 `true` 时无法通过命令行关闭。

### 参考示例

启用竞态检测与覆盖率：

```yaml
test:
  enabled: true
  race: true
  coverage: true
```

说明：单模块 `gomvn test` 实际执行 `go test ./... -race -coverprofile=coverage.out`，覆盖率文件 `coverage.out` 写入当前模块目录；`--all-modules` 时依次在每个主模块目录执行并分别生成/覆盖各自目录下的 `coverage.out`。

发布时跳过测试：

```yaml
test:
  enabled: false
```

说明：`gomvn release` 会输出跳过测试的警告并继续构建打包；`gomvn test` 会报错 `tests disabled in configuration`，可用 `gomvn test --force` 强制执行。若希望 release 也测试，保持 `enabled: true`，测试失败会中止后续构建和打包。

命令行补充测试选项：

```bash
gomvn test --race
gomvn test --coverage
gomvn test --all-modules
gomvn test --force
```

说明：`--race` / `--coverage` 只会把对应开关置为开启；`--all-modules` 对工作区所有主模块依次测试；`--force` 仅在显式传入时绕过 `test.enabled: false`。

按 profile 启用更严格的测试：

```yaml
test:
  enabled: true
  race: false
  coverage: false
profiles:
  ci:
    test:
      enabled: true
      race: true
      coverage: true
```

说明：`gomvn --profile ci test` 实际执行 `go test ./... -race -coverprofile=coverage.out`；`gomvn --profile ci release` 会在构建前执行同样的测试。注意 profile 的 `test` 块同样整体替换顶层 `test`，省略 `enabled` 时按 `false` 处理，因此示例中把三个布尔字段都写全了。

## package

### 基本字段

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `output` | `dist` | 归档输出目录，相对项目根目录。`manifest.json`、`checksums.txt` 也写入此目录；支持 `${变量名}`（如 `dist/${profile.name}`），`package`、`release`、`verify`、`clean` 均使用展开后的目录 |
| `formats` | `[tar.gz]` | 归档格式配置，支持 `tar.gz`、`zip` 和 `run`（类 Unix 目标的自解压可执行包）。支持两种写法：列表写法（对所有 OS 生效，如 `[tar.gz, zip]`）或映射写法（按目标 OS 配置格式列表，key 为 GOOS 如 `windows`、`linux`、`darwin`，忽略大小写；保留键 `default` 配置未列出 OS 的默认格式列表，不写 `default` 时默认 `[tar.gz]`）。映射中每个 OS 的格式列表不能为空 |
| `name_template` | 空（使用内置默认命名） | 归档文件名模板：支持 Go `text/template` 字段（`.ProjectName`、`.Profile` 等）、`.Vars` 变量表以及全部构建期变量的 `${变量名}` 占位符；可由 `profiles.<name>.package.name_template` 覆盖。完整说明见 [NAME_TEMPLATE.md](NAME_TEMPLATE.md) 与[产物命名](#产物命名) |
| `missingResource` | `error` | 当 `package.resources` 的 `source` 不存在时的行为：`error` 报错并终止构建/打包（默认值）；`warn` 打印警告日志并跳过该规则（不阻断构建/打包）。只能是 `error` 或 `warn` |
| `include` | `[]` | 兼容的根目录相对路径/通配符列表，匹配到的文件按相对路径打进归档 |
| `exclude` | `[]` | 从 `include` 和显式资源中排除的匹配规则 |
| `resources` | `[]` | 显式资源映射列表，详见下文 |
| `filtering` | object | 资源文本变量替换设置，详见下文 |
| `variables` | map | 自定义变量（键和值均为字符串），用于文本资源替换、命名模板和字段展开 |

每个目标按该目标 OS 对应的格式列表分别生成归档：归档根目录放置二进制文件，资源按 `target` 放入对应相对路径。普通 `gomvn package` 会构建并打包配置的所有目标；`gomvn package --all-modules` 为每个主模块分别生成归档，文件名带模块标识（见[产物命名](#产物命名)）；`gomvn release`（含单模块）也走相同的模块级打包流程，但额外生成清单与校验和。

### 输出目录与打包格式

按 OS 配置不同压缩格式：

```yaml
package:
  output: dist/${profile.name}
  formats:
    default: [tar.gz]
    windows: [zip]
    linux: [tar.gz, zip]
```

说明：

- 以 `--profile prod` 为例，归档输出到 `dist/prod/`；`release` 生成的 `manifest.json`、`checksums.txt` 同样位于该目录，`verify` / `clean` 也会使用展开后的目录。
- Windows 目标只生成 `.zip`；Linux 目标同时生成 `.tar.gz` 和 `.zip`；Darwin 等未列出的 OS 使用 `default` 的 `[tar.gz]`。如果没有写 `default`，未列出的 OS 默认使用 `[tar.gz]`。
- 键名匹配忽略大小写（`Windows` 与 `windows` 等价），但不允许出现仅大小写不同的重复 OS 键。
- 如果所有 OS 使用相同格式，直接写列表更简洁：

```yaml
package:
  formats: [tar.gz, zip]
```

> 注意：同一个 OS 的格式列表中不要重复写相同格式（如 `[zip, zip]`），否则打包时会因生成重复归档名而失败。

### 自解压可执行包（run）

在 `formats` 中加入 `run` 会生成自解压可执行程序（`.run` 文件），结构参考 `scripts/install.sh` 与 `scripts/build.sh`：文件头部是 POSIX `sh` 自解压脚本，尾部拼接 `tar.gz` 归档（二进制与全部资源）。只有类 Unix 目标支持 `run`（`linux`、`darwin`、`freebsd`、`openbsd`、`netbsd`、`dragonfly`、`solaris`、`aix`）；`windows` 目标会在打包时报错，配置映射中 `windows: [run]` 会在校验时报错。

```yaml
package:
  formats:
    default: [tar.gz]
    linux: [tar.gz, run]
    darwin: [tar.gz, run]
    windows: [zip]
```

也可以对所有 OS 统一配置 `formats: [run]`，但 Windows 目标仍会在打包时被拒绝。

执行 `.run` 文件时：

- 脚本读取自身，定位 `__ARCHIVE_BELOW__` 标记行，将标记行之后的 `tar.gz` 解压到临时目录（`mktemp -d "${TMPDIR:-/tmp}/gomvn-run.XXXXXX"`）。
- 对归档根目录下的主二进制执行 `chmod +x`，切换到解压目录后运行 `./<binary> "$@"`，命令行参数原样传给二进制。
- 程序退出时删除临时目录，并以主二进制的退出码退出。
- 运行环境需要具备 `sh`、`awk`、`tail`、`tar`、`mktemp`、`chmod` 等常见 Unix 工具。

```bash
gomvn package
chmod +x dist/demo_1.0.0_linux_amd64.run
./dist/demo_1.0.0_linux_amd64.run --port 8080
```

`run` 格式的归档扩展名为 `.run`，例如默认命名 `<project>_<version>_<goos>_<goarch>.run`；在 `name_template` 中 `.Format` / `${...}` 对应值为 `run`。`release` 与 `package --all-modules` 同样支持 `run`，生成的 `.run` 文件会纳入 `manifest.json` 和校验和。

### include / exclude

- `include` 中的模式相对项目根目录，使用 `filepath.Glob` 语法；匹配到目录时会递归收集其中的文件，并保留相对项目根目录的路径。
- `exclude` 同时按“相对项目根路径”和“文件名（basename）”匹配，使用 `filepath.Match` 语法。
- 不能使用绝对路径或 `..` 越出项目根目录；模式中的 `${变量名}` 会在打包时展开，未定义变量直接报错。
- `filepath.Glob` 不是完整的 globstar 实现：`**` 不会递归任意层目录。需要包含整个目录树时，直接把目录写入 `include`（例如 `configs`），由目录遍历递归收集。请把 `**/...` 这类增强匹配用于 `package.resources[].includes` / `excludes`（见下文）。
- `exclude` 会同时检查 basename，因此 `*.tmp`、`*.log` 这类模式可以排除任意深度下的同名文件。
- `include` 模式没有匹配到文件时不会报错，会直接忽略。
- 通过 `include` 收集的文本文件也会按 `package.filtering` 的规则进行变量替换（默认自动替换已知变量，见下文）。

参考示例：

```yaml
package:
  include:
    - README.md
    - configs
    - scripts/*.sh
  exclude:
    - "*.log"
    - "*.tmp"
    - "local.*"
```

说明：`README.md`、`scripts/*.sh` 作为文件按相对路径归档；`configs` 匹配到目录后会递归收集整个目录，归档条目保留 `configs/...` 路径。任何层级下文件名匹配 `*.log`、`*.tmp`、`local.*` 的文件不会进入归档。

### resources

显式资源映射把项目中的文件或目录复制到归档中的指定位置：

| 字段 | 是否必填 | 说明 |
| --- | --- | --- |
| `source` | 是 | 项目根目录内的源文件或目录，相对路径，不允许越界 |
| `target` | 是 | 归档中的目标路径；源是文件时表示归档文件名，源是目录时表示归档内目录，目录内相对结构保持不变 |
| `includes` | 否 | 当源为目录时，按相对源目录的路径（以及文件名）筛选文件；源为文件时按 `source` 相对项目根路径匹配；支持 `${变量名}`（如 `app-${profile.name}.ini`） |
| `excludes` | 否 | 排除匹配规则，同时也会叠加全局 `package.exclude`；支持 `${变量名}` |
| `filtering` | 否 | 是否为该资源启用完整变量替换；为 `true` 时即使全局 `filtering.enabled: false` 也会过滤（未定义变量是否报错由 `filtering.failOnMissing` 控制） |

资源处理规则：

- 源路径不存在时的行为由 `package.missingResource` 控制：默认 `error` 会报错 `resource source does not exist: <source>` 并终止构建/打包；配置为 `warn` 时会输出一条警告日志（包含规则序号、`source`、`target`、`action=skipped`）并跳过该规则，继续打包。
- 已存在的源路径解析符号链接后仍必须位于项目根目录内；源路径本身是符号链接会被拒绝；目录遍历时跳过符号链接文件和目录。
- `target` 和最终归档条目不能是绝对路径或包含 `..` 越界。
- `source`、`target`、`includes`、`excludes` 以及全局 `package.include` / `package.exclude` 中的 `${变量名}` 会在打包时用构建期变量展开（如 `${profile.name}`）；该展开不受 `filtering.enabled` 影响，未定义变量会直接报错。
- 路径与模式匹配规则：对目录源，`includes` / `excludes` 匹配相对源目录的路径（`/` 分隔）或文件名（basename）；对文件源，`includes` 匹配 `source` 相对项目根目录的路径或文件名。匹配实现支持 `filepath.Match`、basename 匹配、`**/` 前缀按 basename 匹配，以及 `**`、`**/*` 匹配全部；它不是完整 globstar。全局 `package.exclude` 也会作用于所有资源规则。
- 对 `package.include` 收集的文件和所有 `package.resources` 资源，文本内容中出现的当前生效构建变量——内置变量（如 `@{{project.name}}`、`@{{project.version}}`、`@{{profile.name}}`、`@{{build.goos}}`、`@{{build.goarch}}`）以及 `package.variables`、`profiles.variables`、所选 `profiles.<name>.variables` 合并后的自定义变量（如 `@{{service.port}}`）——在打包时会按 `filtering.beginToken` / `endToken`（默认 `@{{` / `}}`）自动替换，无需开启 `filtering`；二进制文件跳过自动替换。未定义的未知占位符在未开启 `filtering` 时保持原样且不报错。
- 不同资源规则之间、资源与二进制之间的归档条目不能重名，否则打包失败。二进制位于归档根目录，名称取 `project.name`（Windows 为 `<name>.exe`），因此资源 `target` 不能与根目录下的二进制同名。
- 资源文件在临时目录中处理后再写入归档，源文件不会被修改；复制后的文件保留源文件权限位。

#### 参考示例：目录、文件与重命名

```yaml
package:
  resources:
    - source: configs
      target: etc/my-service
      includes: ["**/*.yaml", "**/*.yml"]
      excludes: ["local.*"]
      filtering: true
    - source: scripts/start.sh
      target: bin/my-service-start
      filtering: false
    - source: LICENSE
      target: LEGAL.txt
```

说明：`configs` 是目录，归档中映射到 `etc/my-service/`，目录内相对路径保持不变，仅收集 YAML 文件并排除 `local.*`；`scripts/start.sh` 是单个文件，直接重命名为归档中的 `bin/my-service-start`；`LICENSE` 重命名为 `LEGAL.txt`。第一条规则开启资源级过滤，第二条关闭过滤（但已知变量仍会按默认规则自动替换，除非文件是二进制）。

#### 参考示例：目录筛选与全局排除叠加

```yaml
package:
  exclude: ["*.tmp", "*.bak"]
  resources:
    - source: configs
      target: etc/my-service
      includes: ["**/*.yaml", "app.ini", "**/*.conf"]
      excludes: ["local.*", "**/*.secret.yaml"]
```

说明：目录 `configs` 下任意深度的 `*.yaml`、`*.conf` 以及任意位置的 `app.ini` 会被收集；`local.*`、`*.secret.yaml` 以及全局 `*.tmp`、`*.bak` 被排除。`**/` 前缀会按文件名匹配，因此能覆盖子目录中的同名文件；但不要把 `**` 当作可匹配任意多级路径的通用 globstar。

#### 参考示例：按 profile 选择资源路径和文件名

```yaml
package:
  resources:
    - source: configs/${profile.name}
      target: etc/my-service
      includes: ["app.yaml", "app-${profile.name}.yaml"]
```

说明：不指定 profile 时（`profile.name` 为 `dev`）从 `configs/dev` 读取，只打包 `app.yaml` 与 `app-dev.yaml` 到归档的 `etc/my-service/`；执行 `--profile prod` 时改从 `configs/prod` 读取并匹配 `app-prod.yaml`。如果 `configs/prod` 不存在，默认 `missingResource: error` 会导致打包失败。`${...}` 是固定的路径/模式变量语法，不受 `filtering` 分隔符影响。

#### 参考示例：缺失资源降级为警告

```yaml
package:
  missingResource: warn
  resources:
    - source: configs/optional
      target: etc/my-service/optional
    - source: LICENSE
      target: LEGAL.txt
```

说明：`configs/optional` 不存在时不会终止构建/打包，而是记录一条 `resource source missing; skipping` 警告（包含规则序号、`source`、`target`、`action=skipped`），继续打包 `LICENSE`。只有确实允许某些目标或环境下缺少资源时才建议使用 `warn`；默认 `error` 能尽早发现路径写错。

### filtering 与 variables

```yaml
filtering:
  enabled: true
  failOnMissing: true
  beginToken: "@{{"
  endToken: "}}"
variables:
  deploy.profile: prod
  service.port: "8080"
```

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `enabled` | `false` | 是否对 `include` 收集的文件以及所有资源启用完整文本变量替换（自定义 `beginToken` / `endToken` 以及 `failOnMissing` 报错行为）；开启后资源无法通过 `filtering: false` 单独关闭（实际条件为 `resources[].filtering \| filtering.enabled`）。即使为 `false`，资源内容中的内置变量与已配置的自定义变量仍会自动替换 |
| `failOnMissing` | `false` | 发现未定义变量时是否报错；为 `false` 时保留原始占位符。对任意启用了过滤的资源生效（全局 `filtering.enabled: true` 或单条 `resources[].filtering: true`） |
| `beginToken` | `@{{` | 占位符起始标记；为空时回退默认值 |
| `endToken` | `}}` | 占位符结束标记；为空时回退默认值；起始和结束标记不能相同 |

替换行为分两层：

1. **默认自动替换（`filtering` 关闭）**：打包时对 `package.include` 收集的文件和所有 `package.resources` 资源，使用 `beginToken` / `endToken`（默认 `@{{` / `}}`）只替换当前已知的构建变量；未知占位符原样保留且不报错；二进制文件（前 8192 字节包含 NUL 字节）跳过替换；源文件不会被修改。
2. **显式完整过滤（`filtering.enabled: true` 或 `resources[].filtering: true`）**：对相应资源启用完整替换，未知占位符由 `failOnMissing` 决定保留还是报错；二进制文件不会再被跳过，因此不要对二进制资源开启过滤。

此外，资源内容中的变量查找区分大小写、精确匹配；自定义变量会覆盖同名内置变量；`beginToken` / `endToken` 只影响资源内容，配置字段、资源路径/模式、`name_template` 和钩子中的 `${...}` 不受影响。

变量替换会作用于整个文本内容（包括二进制以外的所有按文本读取的资源）。下表以默认占位符 `@{{变量名}}` 展示内置变量（`package.variables` 可覆盖同名项；完整说明见 [VARIABLES.md](VARIABLES.md)）：

| 变量名 | 值 |
| --- | --- |
| `@{{project.name}}` | 项目名；普通 `package` 为配置的 `project.name`，`package --all-modules` / `release`（含单模块）的模块产物中为模块归档标识（module slug） |
| `@{{project.version}}` | 本次构建版本号 |
| `@{{module.name}}` | 与 `project.name` 同值：普通 `package` 为配置的项目名，模块级流程为模块归档标识（module slug） |
| `@{{git.commit}}` | 12 位短提交哈希 |
| `@{{git.branch}}` | 当前分支名 |
| `@{{build.goos}}` | 当前打包目标 OS |
| `@{{build.goarch}}` | 当前打包目标 Arch |
| `@{{go.version}}` | 当前 Go 工具链版本 |
| `@{{build.time}}` | 打包时的 UTC RFC3339 时间 |
| `@{{profile.name}}` | 当前 `--profile` 名称；未指定 profile 时为 `dev` |

#### 参考示例：默认自动替换（未开启 filtering）

```yaml
package:
  resources:
    - source: configs
      target: etc/my-service
  variables:
    service.port: "8080"
profiles:
  variables:
    app.title: my-service
```

资源文件 `configs/app.yaml`：

```yaml
app:
  name: "@{{project.name}}"
  version: "@{{project.version}}"
  title: "@{{app.title}}"
  profile: "@{{profile.name}}"
  port: "@{{service.port}}"
  target: "@{{build.goos}}/@{{build.goarch}}"
  database: "@{{DB_HOST}}"
```

说明：即使没有开启 `filtering`，`@{{project.name}}`、`@{{project.version}}`、`@{{app.title}}`、`@{{profile.name}}`、`@{{service.port}}`、`@{{build.goos}}`、`@{{build.goarch}}` 等已知变量都会在打包时替换为实际值；`@{{DB_HOST}}` 未定义，保持原样，便于应用运行时自行解析。若资源目录中存在二进制文件，自动替换会跳过该文件。

#### 参考示例：严格过滤与 failOnMissing

```yaml
package:
  filtering:
    enabled: true
    failOnMissing: true
  resources:
    - source: configs
      target: etc/my-service
```

说明：开启 `enabled: true` 后，所有 `configs` 下的资源都会执行完整替换；如果资源内容出现 `@{{missing}}` 且没有定义 `missing` 变量，打包会失败并报告 `unresolved variable "missing"`。若把 `failOnMissing` 改为 `false`，未定义占位符会原样保留并继续打包。全局 `enabled: true` 时，单条资源配置 `filtering: false` 也无法关闭过滤。

只对某一个资源启用严格过滤：

```yaml
package:
  filtering:
    enabled: false
    failOnMissing: true
  resources:
    - source: configs/app.yaml
      target: etc/my-service/app.yaml
      filtering: true
    - source: configs/runtime.yaml
      target: etc/my-service/runtime.yaml
```

说明：只有 `app.yaml` 走完整过滤并对未定义变量报错；`runtime.yaml` 保持默认的“只替换已知变量、未知占位符保留”行为。`failOnMissing` 由 `package.filtering` 统一控制，单条资源没有独立的 `failOnMissing` 字段。

#### 参考示例：资源与归档二进制重名（错误与修正）

假设 `scripts/wrapper` 存在，下面的配置会失败：

```yaml
project:
  name: my-service
package:
  # 错误：归档根目录已有二进制 my-service，资源 target 不能再使用同名
  resources:
    - source: scripts/wrapper
      target: my-service
```

说明：归档根目录始终放置二进制文件，名称取 `project.name` 的路径最后一段（Windows 目标自动加 `.exe`）。在 Linux/macOS 等无 `.exe` 后缀的目标上，上例会报 `duplicate archive entry "my-service"`；Windows 目标的二进制名是 `my-service.exe`，示例的 `target: my-service` 与之不重名，但若改为 `target: my-service.exe` 同样会冲突。`duplicate resource target` 则是不同资源规则之间产生相同归档路径时的错误。把资源映射到子目录即可避免与二进制冲突：

```yaml
package:
  resources:
    - source: scripts/wrapper
      target: bin/my-service-wrapper
```

说明：不同资源规则之间也不能产生相同的归档条目。例如目录规则把 `configs/dev/app.yaml` 映射到 `etc/my-service/app.yaml`，同时另一条文件规则也写 `target: etc/my-service/app.yaml`，打包会因 `duplicate resource target` 失败。打包前在日志中确认各规则的 `target` 与目录内相对路径即可避免。

#### 参考示例：自定义分隔符

```yaml
package:
  filtering:
    enabled: false
    beginToken: "{{"
    endToken: "}}"
  variables:
    service.port: "8080"
  resources:
    - source: configs
      target: etc/my-service
```

说明：资源内容中应写成 `{{project.name}}`、`{{service.port}}`；`{{DB_HOST}}` 等未知占位符原样保留。原来的 `@{{project.name}}` 写法在 `beginToken` 改为 `{{` 后，其中的 `{{project.name}}` 仍会被替换并残留前导 `@`（得到 `@<值>`），因此切换分隔符时应同步修改资源文件，不要混用旧写法。配置字段中的 `${profile.name}`、资源路径中的 `${profile.name}` 仍使用固定 `${...}` 语法，不受这里的自定义分隔符影响。起始和结束标记相同会在配置校验时报错。

#### 参考示例：变量优先级与嵌套变量

```yaml
package:
  variables:
    service.port: "8080"
    "@BUILD_PROFILE@": "${profile.name}"
profiles:
  variables:
    app.title: my-service
    service.port: "9000"
  dev:
    variables:
      service.port: "8080"
  prod:
    variables:
      service.port: "9090"
```

资源内容：

```text
profile=@{{@BUILD_PROFILE@}}
app=@{{app.title}}
port=@{{service.port}}
```

不同命令下的结果：

| 命令 | `@{{@BUILD_PROFILE@}}` | `@{{app.title}}` | `@{{service.port}}` |
| --- | --- | --- | --- |
| `gomvn package`（未选 profile） | `dev` | `my-service` | `9000` |
| `gomvn --profile dev package` | `dev` | `my-service` | `8080` |
| `gomvn --profile prod package` | `prod` | `my-service` | `9090` |

说明：变量优先级为 `package.variables` < `profiles.variables` < `profiles.<name>.variables`；未指定 `--profile` 时只合并 `profiles.variables`（`service.port` 被覆盖为 `9000`），但 `profile.name` 仍为 `dev`。变量值中的 `${profile.name}` 会在构造变量表时递归解析为最终值，因此资源里写 `@{{@BUILD_PROFILE@}}` 会得到 `dev` / `prod`。嵌套解析带循环检测和最大深度（256 层）保护，未定义引用和循环引用保留原样且幂等。由于自定义变量可以覆盖同名内置变量，建议避免使用 `project.name`、`profile.name` 等内置键作为自定义键名，除非明确需要覆盖。

### 产物命名

#### 默认命名规则

未配置 `package.name_template` 时：

- 普通 `gomvn package`（未使用 `--all-modules`）：`<package.output>/<project.name>_<version>_<goos>_<goarch>.<format>`
- `gomvn package --all-modules` 与 `gomvn release`（包括单模块 release 和 `release --all-modules`）：`<package.output>/<moduleSlug>_<version>_<goos>_<goarch>.<format>`
  - `moduleSlug` 由模块 `Path` 将 `/` 替换为 `-` 并去掉首尾 `-`，再把非字母/数字/`-`/`_` 的字符替换为 `-`；结果为空或 `.` 时使用 `module`；`Path` 为空时先使用模块目录名；最后追加 `-` 和 `sha256(Path + "\x00" + Dir)` 前 3 字节的十六进制值（6 位）。
  - 单模块 `gomvn release` 没有工作区 `Path`，模块对象相当于 `{Path: "", Dir: <项目根目录绝对路径>}`，因此默认归档名前缀是“项目根目录名 + `-` + 6 位哈希”（例如 `<目录名>-<6位哈希>_<version>_<goos>_<goarch>.tar.gz`），**不是**配置的 `project.name`；`package` 普通模式才使用 `project.name`。需要固定名称时请配置 `name_template`。
  - 在模块级流程中，`release` 的 `.ProjectName` 仍是配置的 `project.name`，但 `.Module` / `.ModuleSlug` 以及变量 `${project.name}` / `${module.name}` 的值为 moduleSlug；例如单模块 release 中 `${project.name}` 会得到 `<目录名>-<6位哈希>`。
- 归档内部二进制名：`project.name` 的路径最后一段（模块级流程中为对应 module slug），Windows 加 `.exe`，始终位于归档根目录。

#### name_template 自定义命名

完整的变量列表、函数、渲染流程与校验规则见 [NAME_TEMPLATE.md](NAME_TEMPLATE.md)。

`package.name_template` 使用 Go `text/template` 语法（双花括号 `{{ ... }}`），用于 `package`、`package --all-modules` 和 `release` 生成的归档文件名。模板输出的是归档基础名，格式扩展名（`.tar.gz` / `.zip` / `.run`）会自动追加；如果模板输出已经以 `.<format>` 结尾，则不会重复追加。

```yaml
package:
  name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
```

上述配置在 Linux amd64 上会生成 `<project>_<version>_linux_amd64.tar.gz`。

工作区多模块场景可使用 `.Module` 或 `.ModuleSlug` 区分模块：

```yaml
package:
  name_template: "{{ .Module }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
```

需要完整模块路径时，可用 `replace` 等函数替换路径分隔符：

```yaml
package:
  name_template: '{{ replace "/" "-" .ModulePath }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}'
```

可用模板字段：

| 字段 | 说明 |
| --- | --- |
| `.ProjectName` | 配置的 `project.name` |
| `.Module` | 普通 `package` 为项目名；`package --all-modules` 和 `release`（含单模块）为模块归档标识 module slug（单模块 release 由项目根目录名与哈希组成） |
| `.ModuleSlug` | `.Module` 的别名 |
| `.ModulePath` | Go 模块路径（如 `github.com/example/my-service`）；注意路径中包含 `/`，用作文件名前需替换 |
| `.Version` | 本次构建/发布版本号 |
| `.Os` / `.OS` | 目标操作系统，如 `linux`、`windows`、`darwin` |
| `.Arch` | 目标架构，如 `amd64`、`arm64` |
| `.Format` | 当前归档格式，`tar.gz`、`zip` 或 `run` |
| `.Commit` | 12 位短提交哈希 |
| `.Branch` | 当前 Git 分支名 |
| `.GoVersion` | 运行 gomvn 的 Go 版本，如 `go1.22.0` |
| `.BuildTime` | 打包时间，UTC RFC3339 格式 |
| `.Profile` | 当前 `--profile` 名称；未指定 profile 时为 `dev` |
| `.Vars` | 全部构建期变量表（内置变量 + `package.variables` 及 profile 变量），可用 `{{ index .Vars "变量名" }}` 访问 |

除 Go template 字段外，`name_template` 还支持通过 `${变量名}` 引用全部构建期变量（与资源过滤使用同一套变量名，见 [VARIABLES.md](VARIABLES.md)），包括内置变量和自定义变量：

```yaml
package:
  variables:
    deploy.channel: stable
  name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}_${deploy.channel}"
```

- 可用内置变量：`${project.name}`、`${project.version}`、`${module.name}`、`${git.commit}`、`${git.branch}`、`${build.goos}`、`${build.goarch}`、`${go.version}`、`${build.time}`、`${profile.name}`（当前 `--profile` 名称，未指定时为 `dev`；也可用 `.Profile`）。
- 选择固定模板字段还是 `${...}` 时注意：`.ProjectName` 始终是配置的 `project.name`；而 `${project.name}` / `${module.name}` 遵循构建期变量，在 `release`（含单模块）等模块级流程中是 module slug。
- 可用自定义变量：`package.variables` 以及 `profiles.variables` / `profiles.<name>.variables` 合并后的全部变量。
- `${...}` 在 Go template 渲染之后替换，替换结果不会再被当成 Go template 解析；引用未定义变量会直接报错 `unresolved variable "<名称>"`。
- 也可以混用 Go template 与 `${...}`，例如 `{{ lower .ProjectName }}_${deploy.channel}`；用 Go template 访问变量表可写 `{{ index .Vars "deploy.channel" }}`。
- 变量值仍受文件名安全校验约束；例如 `${build.time}` 的 RFC3339 值包含 `:`，不能直接用于 Windows 文件名。

可用模板函数：

| 函数 | 示例 | 说明 |
| --- | --- | --- |
| `replace` | `{{ replace "/" "-" .ModulePath }}` | 将字符串中的旧子串替换为新子串：`replace <old> <new> <s>` |
| `lower` | `{{ lower .ProjectName }}` | 转为小写 |
| `upper` | `{{ upper .Arch }}` | 转为大写 |
| `trim` | `{{ trim .Branch }}` | 去除首尾空白 |

行为与限制：

- 模板语法和未知字段会在配置加载时校验，非法模板直接报错。
- 模板输出会去除首尾空白；结果不能为空、不能以 `.` 结尾、不能包含路径分隔符 `/` 或 `\`，也不能包含 Windows 非法字符 `< > : " | ? *` 或控制字符。
- 同一次打包过程中，各模块、目标和格式生成的最终文件名必须唯一（不区分大小写比较）；若模板未包含区分目标的变量（例如多目标时缺少 `.Os` / `.Arch`），打包会报 `duplicate archive name` 错误。
- 仅配置 `name_template` 时格式扩展名自动追加；也可以使用 `{{ .ProjectName }}.{{ .Format }}` 自行控制扩展名，效果相同。
- `release` 写入 `manifest.json` 的 `name` 以及生成的 `checksums.txt` 都会使用自定义后的文件名；`gomvn verify` 按 manifest 中的文件名校验。`release` 默认归档名前缀为 moduleSlug（单模块也是），若要使用配置的 `project.name` 请显式写模板，例如 `{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}`；注意模板中的 `${project.name}` 在 `release` 中同样是 module slug。
- `package.include` 收集的文件与 `resources` 中的资源路径/模式字段使用的变量与 `name_template` 是同一套构建期变量集合；`name_template` 支持 Go template `{{ .字段 }}` / `{{ index .Vars "变量名" }}` 以及固定 `${变量名}` 占位符，而资源文件的 `beginToken` / `endToken` 分隔符（默认 `@{{` / `}}`，可自定义）只作用于资源文件。

#### 命名参考示例

按 profile 区分发布包名：

```yaml
package:
  name_template: "{{ lower .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
profiles:
  prod:
    package:
      name_template: "${project.name}_${project.version}_prod_${build.goos}_${build.goarch}"
  local:
    package:
      # 空字符串恢复内置默认命名
      name_template: ""
```

说明：未指定 profile 时使用顶层模板；指定 `local` 时因 `name_template: ""` 恢复内置默认命名；指定 `--profile prod` 时采用 profile 模板。若 profile 模板不是合法 Go 模板或引用了未知字段，应用 profile 后的配置校验会直接报错；若 `${...}` 引用了未定义变量，则在打包渲染时报 `unresolved variable`。

自定义发布通道并混合 Go template 与 `${...}`：

```yaml
package:
  variables:
    deploy.channel: stable
  name_template: '{{ lower .ProjectName }}_${deploy.channel}_${profile.name}_${build.goos}_${build.goarch}'
profiles:
  prod: {}
```

说明：`profiles.prod` 是空 profile，未覆盖 `deploy.channel`，因此 `gomvn --profile prod package` 在 Linux amd64 上生成 `my-service_stable_prod_linux_amd64.tar.gz`（`deploy.channel` 取 `package.variables` 的值 `stable`，`profile.name` 为 `prod`）；若在 `profiles.prod.variables` 中再定义 `deploy.channel: prod`，则会生成 `my-service_prod_prod_linux_amd64.tar.gz`。若把 `${profile.name}` 换成未定义变量（如 `${missing}`），会在渲染时报 `unresolved variable`。`{{ ... }}` 输出不会再次经过 `${...}` 替换，`${...}` 替换结果也不会再被当作 Go 模板解析。

更多可直接使用的命名模板示例：

```yaml
package:
  name_template: "{{ lower .ProjectName }}_{{ .Version }}_{{ .Commit }}_{{ .Os }}_{{ .Arch }}"
```

说明：生成如 `my-service_1.2.3_29238151fefe_linux_amd64.tar.gz`（`--version 1.2.3` 时）。`.Commit` 是 12 位短提交哈希，也可换成 `${git.commit}`。多目标或工作区打包时 `.Os` / `.Arch` 仍要保留，否则会因最终文件名重复报 `duplicate archive name`。

```yaml
package:
  variables:
    deploy.channel: stable
  name_template: '{{ lower .ProjectName }}_{{ .Version }}_{{ index .Vars "deploy.channel" }}_{{ .Os }}_{{ .Arch }}'
```

说明：`{{ index .Vars "变量名" }}` 可读取全部构建期变量（内置变量 + 自定义变量）。访问不存在的 key 会返回空字符串，不会在加载或渲染时报错，但会产生连续下划线或空片段；因此拼写错误不一定立刻失败。若希望未定义变量直接报错，请使用 `${deploy.channel}` 形式（渲染时报 `unresolved variable "deploy.channel"`）。

```yaml
package:
  name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}.{{ .Format }}"
```

说明：模板自己拼出 `.Format` 扩展名时，gomvn 检测到结果已以当前格式的 `.<format>` 结尾，不会重复追加；多格式（`tar.gz`、`zip`、`run`）下会分别得到 `...tar.gz`、`...zip`、`...run`。示例展示的是可控扩展名的写法；不写 `.{{ .Format }}` 时 gomvn 也会自动追加。

```yaml
package:
  name_template: '{{ replace "/" "-" .ModulePath }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}'
```

说明：`.ModulePath` 是 Go 模块路径（如 `example.com/acme/my-service`），包含 `/`，不能直接作为文件名；`replace` 把 `/` 替换为 `-`。同一模板还可使用 `lower`、`upper`、`trim` 等函数（如 `{{ trim .Branch }}`）。注意 `${build.time}` / `.BuildTime` 的 RFC3339 值包含 `:`，不能直接放进 Windows 文件名。

## release

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `enabled` | `true` | 保留字段；当前版本的 `gomvn release` 未读取该开关，仍会执行发布流程 |
| `version` | `auto` | 保留字段；当前版本 release 版本号由 Git 信息和命令行 `--version` 决定 |
| `checksum` | `sha256` | 保留字段；当前版本固定生成 SHA256 校验文件 |
| `manifest` | `true` | 是否在发布结束时写入/更新 `manifest.json` 和 `checksums.txt`；为 `false` 时 release 不写入/更新这两个文件，也不会删除目录中已存在的旧文件 |

说明：

- 非 `--snapshot` 模式下，`release` 在展开配置和执行任何 hooks 之前先检查 `git status --porcelain`：有任意改动（包括未提交修改和未跟踪文件）会报错 `working tree is dirty; use --snapshot for an uncommitted build`；`--snapshot` 允许脏工作区，并在版本号后追加 `-snapshot`（版本中已包含小写 `snapshot` 时不重复追加）。
- 通过脏检查后依次执行：校验模块 → `preRelease` hooks → 测试（`test.enabled: true` 时）→ `preBuild` hooks → 构建 → `postBuild` hooks → `prePackage` hooks → 打包 → 计算产物 SHA256 → `postPackage` hooks → 写入 `manifest.json` 与 `checksums.txt`（`release.manifest: true` 时）→ `postRelease` hooks。
- 版本号优先级：命令行 `--version` 的显式值（非空且非 `auto`）→ 当前 HEAD 的精确 Git tag → `0.0.0-dev+<12位短提交哈希>`（无法取得提交哈希时为 `0.0.0-dev`）。
- `gomvn release` 固定使用模块级测试/构建/打包编排：单模块项目会作为一个模块对象（`Path` 为空、`Dir` 为项目根目录）处理，`package --all-modules` 和 `release --all-modules` 则依次处理全部主模块。构建/打包阶段按 `project.main` 入口包名自动识别类型，library 模块跳过构建/打包（`project.type` 不参与 release 的类型判断），但测试阶段仍会测试全部模块。模块级流程的 `project.name` 变量、默认归档名前缀和二进制名使用 moduleSlug（见[产物命名](#产物命名)）。
- `manifest.json` 记录 `project`、`version`、`commit`、`branch`、`buildTime`、`goVersion` 以及每个产物的 `name`、`module`（记录模块归档标识 module slug；单模块 release 也会记录根目录对应的 moduleSlug）、`os`、`arch`、`format`、`sha256`；`checksums.txt` 每行为 `<sha256>  <文件名>`。
- `gomvn release` 的失败语义：测试、hooks、构建或打包任一步失败都会终止，不会写入本次成功的 manifest；`--snapshot` 不跳过测试。
- `gomvn verify` 读取展开后的 `package.output` 目录下的 `manifest.json`，逐个重新计算文件 SHA256 并比较；它不读取 `checksums.txt`。若目录中没有 `manifest.json`（例如从未发布，或 `release.manifest: false` 且目录内没有旧清单），验证会因读取 manifest 失败；如果关闭 `manifest` 但目录中仍保留旧 `manifest.json`，`verify` 会按旧清单校验当前文件，可能通过也可能因文件已变化而校验和不匹配。

### 参考示例

完整发布配置：

```yaml
release:
  manifest: true
metadata:
  package: github.com/example/my-service/internal/version
```

执行：

```bash
gomvn release --version 1.2.3
gomvn verify
```

说明：工作区干净时按显式版本 `1.2.3` 打包，并在 `package.output` 生成归档、`checksums.txt` 与 `manifest.json`。若配置了 `profiles.prod` 且 `package.output` 使用 `${profile.name}`，则 release 与 verify 都要带相同的 `--profile`（如 `gomvn --profile prod release --version 1.2.3` 后执行 `gomvn --profile prod verify`），否则会解析到另一目录而找不到 `manifest.json`。`verify` 会校验 manifest 中列出的所有归档，缺失、被篡改或路径不安全都会失败。若存在未提交改动，可使用 `gomvn release --snapshot --version 1.2.3` 生成带 `-snapshot` 后缀的版本。

不生成清单：

```yaml
release:
  manifest: false
```

说明：`release` 仍会测试、构建并打包归档，但不会写入/更新 `manifest.json` 和 `checksums.txt`，也不会删除目录中已存在的旧文件。如果目录中没有旧的 `manifest.json`，`gomvn verify` 会因读取不到 manifest 而失败；若存在旧清单，`verify` 会按旧清单校验新产物，通常因校验和不匹配而失败（旧清单恰好匹配时也可能通过）。仅当由外部流水线接管校验和/清单生成时才建议关闭，并在关闭前清理旧清单。

版本号示例：

```bash
# 已提交且 HEAD 正好有 tag v1.2.3 时使用 v1.2.3；没有 tag 时使用 0.0.0-dev+<12位提交哈希>
gomvn release

# --snapshot 允许脏工作区，并在版本号后追加 -snapshot（已包含 snapshot 时不重复追加）
gomvn release --snapshot

# 显式指定版本号，优先级最高；与 --snapshot 一起使用时同样追加 -snapshot
gomvn release --version 1.2.3 --snapshot
```

固定使用项目名作为发布归档名并校验清单：

```yaml
package:
  output: dist
  formats:
    default: [tar.gz]
    windows: [zip]
  name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
release:
  manifest: true
```

执行 `gomvn release --version 1.2.3` 后，`dist/` 下会包含各目标归档、`manifest.json` 和 `checksums.txt`。`manifest.json` 的结构如下（示例只列出一个归档，`sha256` 用占位文本表示）：

```json
{
  "project": "my-service",
  "version": "1.2.3",
  "commit": "29238151fefe",
  "branch": "main",
  "buildTime": "2026-12-31T08:00:00Z",
  "goVersion": "go version go1.22.0 windows/amd64\n",
  "artifacts": [
    {
      "name": "my-service_1.2.3_linux_amd64.tar.gz",
      "module": "my-service-4f2a1c",
      "os": "linux",
      "arch": "amd64",
      "format": "tar.gz",
      "sha256": "<sha256 十六进制字符串>"
    }
  ]
}
```

说明：

- `manifest.json` 的 `buildTime` 是写入清单时（`release` 接近结束）的 UTC RFC3339 时间；`goVersion` 记录 `go version` 命令输出，末尾可能带换行。
- `artifacts[].module` 记录归档所属模块的 module slug。单模块 `release` 也按模块级流程处理，此时模块 `Path` 为空，该值的前缀取项目根目录名、后缀为 6 位哈希，因此不是 `project.name`；示例中的 `my-service-4f2a1c` 只是占位（前缀和哈希均取决于实际根目录路径）。配置了固定 `name_template` 后，归档 `name` 使用模板结果。
- `checksums.txt` 每行格式为 `<sha256>  <文件名>`（两个空格分隔）；归档使用 `name_template` 时，这里的文件名同步使用渲染后的最终文件名。
- `gomvn verify` 读取 `package.output` 目录下的 `manifest.json`，逐个重新计算归档 SHA256 并比较；删除、篡改任一归档，或 manifest 中的路径越出输出目录，都会失败。
- 当 `package.output` 使用 `${profile.name}` 等变量时，`verify` 必须带同一个 `--profile`，否则会去另一个目录查找 `manifest.json`。
- `release.manifest: false` 不会删除目录中已有的旧 `manifest.json` / `checksums.txt`；`verify` 可能按旧清单校验新产物并因校验和不匹配失败，关闭前应手动清理旧清单。

## metadata

用于把 Git/构建信息通过 `-X` 注入到 Go 变量：

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `package` | `main` | 接收注入变量的 Go 包导入路径；声明在 main 包时填 `main` |
| `version` | `Version` | 版本变量名 |
| `commit` | `Commit` | 提交哈希变量名 |
| `branch` | `Branch` | 分支变量名 |
| `buildTime` | `BuildTime` | 构建时间变量名 |

目标包需要声明字符串变量，例如：

```go
package version

var (
	Version   = "dev"
	Commit    = "unknown"
	Branch    = "unknown"
	BuildTime = "unknown"
)
```

注入值来源：

- 版本号：`build` / `package` 使用命令行 `--version`（非空且非 `auto`）→ 当前 HEAD 精确 Git tag → `0.0.0-dev+<12位短提交哈希>`（无法取得提交哈希时为 `0.0.0-dev`）；`release --snapshot` 会再追加 `-snapshot`。详见上文 [release](#release)。
- Commit：12 位短提交哈希。
- Branch：当前 Git 分支名。
- BuildTime：构建时的 UTC RFC3339 时间。

`-X` 只能注入 `string` 类型变量；变量名未配置或为空时会自动补齐默认变量名；`metadata.package` 为空时回退为 `main`。生成的 `-X` 参数会与 `build.ldflags` 合并后传入 `go build -ldflags`。`metadata` 由配置全局共用；在 `build --all-modules`、`package --all-modules` 和 `release` 中，每个参与编译的模块都会使用同一套 `metadata` 配置，各模块中的目标包都需要存在对应变量。

### 参考示例

注入到独立版本包：

```yaml
metadata:
  package: github.com/example/my-service/internal/version
```

对应的 Go 代码：

```go
package version

var (
	Version   = "dev"
	Commit    = "unknown"
	Branch    = "unknown"
	BuildTime = "unknown"
)
```

说明：构建时实际传给 `go build` 的链接参数会包含 `-X github.com/example/my-service/internal/version.Version=<version>`、`...Commit=<commit>`、`...Branch=<branch>`、`...BuildTime=<buildTime>`，并与 `build.ldflags` 中的参数合并。

注入到 main 包并使用自定义变量名：

```yaml
metadata:
  package: main
  version: AppVersion
  commit: GitCommit
  branch: GitBranch
  buildTime: ReleaseTime
```

对应的 `main` 包代码需要声明同名变量：

```go
package main

var (
	AppVersion  = "dev"
	GitCommit   = "unknown"
	GitBranch   = "unknown"
	ReleaseTime = "unknown"
)
```

说明：`-X` 注入的名字必须与 Go 代码中的变量名完全一致，且变量必须是 `string` 类型。`buildTime` 在每次构建目标时取当前时间，因此不同目标可能略有差异；启用编译缓存时，缓存指纹会把编译参数中的 `BuildTime=<值>` 归一化。默认名 `BuildTime`（以及名称以 `BuildTime` 结尾的自定义名，如 `AppBuildTime`）可稳定命中缓存；上例的 `ReleaseTime` 不包含 `BuildTime=` 片段，不会被归一化，时间变化会导致缓存失效（见 [cache](#cache) 与 [VARIABLES.md](VARIABLES.md)）。

四个变量都使用自定义变量名时：

```yaml
metadata:
  package: main
  version: AppVersion
  commit: AppCommit
  branch: AppBranch
  buildTime: AppBuildTime
```

说明：`main` 包中需要声明 `AppVersion`、`AppCommit`、`AppBranch`、`AppBuildTime` 这四个字符串变量；`AppBuildTime` 以 `BuildTime` 结尾，编译缓存的归一化仍然生效，可稳定命中缓存。若把 `buildTime` 改成 `ReleaseTime` 这类不含 `BuildTime` 的名称，时间进入编译参数后不会被归一化，启用 `cache` 时可能每次重新编译。

`metadata` 生成的 `-X` 参数会与 `build.ldflags` 合并后一起传入 `go build -ldflags`：

```yaml
build:
  ldflags: ["-s -w", "-X main.DeployChannel=stable"]
metadata:
  package: main
```

说明：最终 `-ldflags` 会包含 `-s -w`、`-X main.DeployChannel=stable`，以及 `metadata` 自动生成的 `-X main.Version=...`、`-X main.Commit=...`、`-X main.Branch=...`、`-X main.BuildTime=...`（`metadata` 的 `-X` 参数排在 `build.ldflags` 之前，彼此顺序不固定）。`main.DeployChannel` 是自定义变量名，需要在 `main` 包中声明对应字符串变量，`metadata` 的四个默认变量同理。`metadata` 由所有模块共用，工作区中每个参与编译的模块都需要有对应的目标包和变量。

## hooks

生命周期钩子按阶段执行外部命令。命令直接执行（不经过 shell），因此管道、重定向、通配符、命令连接符和 `$VAR` 展开等 shell 语法不会生效；需要 shell 特性时可显式写 `command: sh` 或 `command: cmd` 并自行传入参数。完整字段说明、执行细节和更多常见问题见 [HOOKS.md](HOOKS.md)。

| 钩子字段 | 是否必填 | 说明 |
| --- | --- | --- |
| `name` | 否 | 钩子名称，用于日志；为空时自动命名为 `hook-1`、`hook-2` 等；不参与变量展开 |
| `command` | 是 | 可执行程序路径或名称，去除空白后不能为空；支持 `${变量名}` |
| `args` | 否 | 传给命令的参数列表，每项作为一个独立参数传入；每项支持 `${变量名}` |
| `dir` | 否 | 工作目录，相对项目根目录，默认项目根目录；越出项目根目录（包括通过符号链接）会被拒绝；支持 `${变量名}`，展开后同样检查越界 |
| `env` | 否 | 追加/覆盖的环境变量键值对，会与当前进程环境合并；同名键覆盖，新键追加；每个值支持 `${变量名}`，键不展开 |
| `timeout` | 否 | 超时时间，Go duration 格式，如 `30s`、`2m`、`1h`；必须大于 0；不参与变量展开 |

可用阶段及触发时机：

| 配置键 | 触发命令 | 说明 |
| --- | --- | --- |
| `preBuild` | `build`、`package`、`release` | `build` / `package`：项目校验后、编译前；`release`：测试完成后、编译前 |
| `postBuild` | `build`、`package`、`release` | 编译成功后（所有目标/模块成功时） |
| `prePackage` | `package`、`release` | `postBuild` 之后、打包前 |
| `postPackage` | `package`、`release` | `package`：归档生成后；`release`：归档和 SHA256 计算后、写入 manifest 前 |
| `preRelease` | `release` | 发布流程开始前（模块校验后、测试之前） |
| `postRelease` | `release` | 发布流程结束前（写入 manifest 之后；`manifest: false` 时跳过清单写入后直接执行） |

说明：

- 任一钩子失败会立即终止当前命令，并输出结构化错误日志；同一阶段的多个钩子按配置顺序依次执行。
- 钩子命令的 stdout/stderr 会原样透传；日志中会记录 `running` / `completed` / `failed` 及耗时。`dir` 不存在或解析符号链接失败也会导致钩子失败。
- `timeout` 到期会取消子进程并以失败结束；未配置 `timeout` 时没有额外超时限制。
- `build` 执行完整 build 生命周期：`preBuild` → 编译 → `postBuild`；`package` 依次执行完整 build 生命周期和 package 生命周期：`preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage`（不执行 `preRelease` / `postRelease`）；`release` 依次执行 `preRelease`、测试、`preBuild`、构建、`postBuild`、`prePackage`、打包、计算 SHA256、`postPackage`、manifest、`postRelease`。
- 每个阶段的钩子在一次命令的整体流程中只执行一次，不会在每个模块内重复执行（`--all-modules` 和 `release` 也是如此）；`dir` 相对顶层项目根目录，变量按顶层项目的 `project.name` / `module.name` 和顶层 Git 信息展开（`release` 单模块同样在顶层流程执行钩子）。
- 钩子中的 `${变量名}` 在每次钩子执行前用**基础构建期变量**展开，可用：`project.name`、`project.version`、`module.name`、`git.commit`、`git.branch`、`profile.name`、`go.version`、`build.time`，以及 `package.variables` / `profiles.variables` / 所选 `profiles.<name>.variables` 合并后的自定义变量。钩子不是按编译目标执行的，因此**不提供** `build.goos` / `build.goarch`（引用会报未定义变量，除非通过 `package.variables` 显式定义同名变量）。`command`、`args`、`dir`、`env` 的值会展开，`name` 和 `timeout` 不展开。
- `hooks` 只支持顶层配置，不会被 profile 覆盖；但 profile 合并后的变量可用于钩子字段展开（例如 `${profile.name}` 默认为 `dev`，指定 `--profile prod` 时为 `prod`）。

### 参考示例

生成代码：

```yaml
hooks:
  preBuild:
    - name: generate-code
      command: go
      args: [generate, ./...]
      timeout: 2m
```

在 `web` 目录执行 `npm run build`：

```yaml
hooks:
  preBuild:
    - name: build-web
      command: npm
      args: [run, build]
      dir: web
      timeout: 5m
      env:
        NODE_ENV: production
```

说明：`dir: web` 相对于项目根目录；`gomvn build`、`gomvn package` 和 `gomvn release` 都会在编译前在 `<项目根目录>/web` 下执行 `npm run build`，并附加 `NODE_ENV=production`。`command` 和 `args` 分开书写，不能写成一整条 `command: npm run build`，也不能在 `args` 中使用 `&&`、管道或 `$VAR` 这类 shell 语法；gomvn 只会按 `${变量名}` 形式展开变量，其余参数按字面传入。

如果构建前还需要安装依赖，拆成同一阶段的多个钩子按顺序执行：

```yaml
hooks:
  preBuild:
    - name: web-install
      command: npm
      args: [ci]
      dir: web
      timeout: 5m
    - name: web-build
      command: npm
      args: [run, build]
      dir: web
      timeout: 10m
```

`gomvn package` / `gomvn release` 中 `preBuild` 与 `prePackage` 的先后关系：

```yaml
hooks:
  preBuild:
    - name: build-web-before-build
      command: npm
      args: [run, build]
      dir: web
      timeout: 5m
  prePackage:
    - name: build-web-before-package
      command: npm
      args: [run, build]
      dir: web
      timeout: 5m
```

说明：`gomvn package` 与 `gomvn release` 都会依次执行 `preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage`。`preBuild` 在编译前执行，适合生成参与 Go 编译的产物（例如 `go:embed` 的前端资源）；`prePackage` 在编译完成后、打包前执行，适合准备只进入归档的资源。若两个阶段配置同一前端构建命令，同一次 `package` / `release` 会执行两次 `npm run build`；请根据实际需要只配置一个阶段，或确保命令可重复执行。`release` 中测试在 `preBuild` 之前，如果测试依赖前端构建产物，应把生成步骤放到 `preRelease`。

使用变量、环境变量与 Windows 调用：

```yaml
hooks:
  preBuild:
    - name: build-web
      command: npm
      args: [run, build, "--", "--mode", "${profile.name}"]
      dir: web
      env:
        APP_VERSION: "${project.version}"
        BUILD_PROFILE: "${profile.name}"
      timeout: 5m
```

说明：指定 `--profile prod` 时，`args` 中的 `${profile.name}` 展开为 `prod`，`env` 中注入 `BUILD_PROFILE=prod` 与当前版本号。Windows 上若无法解析 `npm`，可改为 `command: npm.cmd`；或者显式通过 `cmd` 调用：

```yaml
hooks:
  preBuild:
    - name: build-web-windows
      command: cmd
      args: [/c, npm, run, build]
      dir: web
      timeout: 5m
```

说明：显式使用 `cmd /c` 时，后面的整条命令会交给 `cmd` 解释，可自行处理 shell 语法，gomvn 不再对参数做额外拆解。

在测试前生成代码（`release` 中测试早于 `preBuild`）：

```yaml
hooks:
  preRelease:
    - name: generate-before-test
      command: go
      args: [generate, ./...]
      timeout: 2m
```

说明：`gomvn release` 的流程是 `preRelease` → 测试（`test.enabled: true` 时）→ `preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage` → 写清单 → `postRelease`。如果测试依赖 `go generate` 产物（或前端构建产物），必须把生成步骤放在 `preRelease`，因为 `preBuild` 在测试之后才执行。`gomvn build` / `gomvn package` 不会执行 `preRelease`；它们会执行 `preBuild`，需要本地构建前也生成时在 `preBuild` 中配置同一命令即可。

打包后查看归档目录（假设 `package.output: dist/${profile.name}`）：

```yaml
package:
  output: dist/${profile.name}
hooks:
  postPackage:
    - name: list-artifacts
      command: sh
      args: ["-c", "ls -l dist/${profile.name}"]
      timeout: 30s
```

说明：该示例适用于提供 `sh` 的 Linux/macOS 环境；Windows 可改为 `command: cmd`、`args: [/c, dir, dist\${profile.name}]`。钩子变量中没有 `package.output`，不能写 `${package.output}`（会报未解析变量）；需要复用时在 `package.variables` 中定义自定义变量（如 `artifact.dir: dist/${profile.name}`），再在配置和钩子中统一写 `${artifact.dir}`。在 `release` 中 `postPackage` 在归档生成和 SHA256 计算之后、写入 `manifest.json` 之前执行，此时新清单尚未写入；需要读取更新后的 `manifest.json` 请使用 `postRelease`。`gomvn package` 不生成 manifest/checksums，`postPackage` 在归档生成后执行。

发布完成后执行自定义通知脚本（假设项目提供 `tools/notify`）：

```yaml
hooks:
  postRelease:
    - name: notify-release
      command: go
      args: [run, ./tools/notify, "--version", "${project.version}", "--profile", "${profile.name}"]
      timeout: 1m
      env:
        RELEASE_CHANNEL: "${deploy.channel}"
```

说明：`postRelease` 在 `release` 写入清单之后执行；`release.manifest: false` 时也会在跳过清单写入后执行。`${project.version}` 与 `metadata`、资源替换、命名模板使用的是同一个版本号（包含 `--snapshot` / `--version` 的处理结果）；`deploy.channel` 需要已在 `package.variables` 或 profile 变量中定义，否则钩子执行前展开会报未解析变量。钩子只支持顶层配置，不会被 profile 覆盖，但 profile 合并后的变量会参与钩子字段展开。

## cache

可选编译缓存配置（`gomvn.example.yml` 中未列出）：

```yaml
cache:
  enabled: true
```

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `enabled` | `false` | 是否启用编译缓存 |

启用后，构建会基于以下输入计算指纹并缓存到 `.gomvn/cache`：

- 相关源文件：`.go`、`.c`、`.h` 文件，以及 `go.mod`、`go.sum`、`go.work`、`go.work.sum`；
- 运行 gomvn 的 Go 工具链版本（`go version`）；
- 编译参数（包括目标、输出路径、`-tags`、`-ldflags`、`-trimpath` 等；计算指纹时会把链接参数文本中的 `BuildTime=<值>` 归一化为 `BuildTime=<BUILD_TIME>`）；
- 目标环境变量：`GOOS`、`GOARCH`、`CGO_ENABLED`。

`.git`、`.gomvn`、`dist`、`vendor` 目录不参与源文件指纹计算；资源文件（如 `configs/*.yaml`）不参与编译缓存指纹，但每次 `package` / `release` 仍会重新生成资源和归档。仅当指纹与输出文件都匹配时复用已有二进制，否则重新编译并更新缓存记录。`cache.enabled` 对 `build`、`package`、`release` 中的编译步骤都生效；工作区每个模块在其模块目录下使用自己的 `.gomvn/cache`。`gomvn clean` 只删除 `package.output` 目录，不会清除 `.gomvn/cache`。

### 参考示例

```yaml
cache:
  enabled: true
```

说明：首次 `gomvn build` 会编译并写入缓存记录；源码、构建参数或目标环境不变时，再次构建会命中缓存并在日志中标记 `target cached`。修改 `.go` 文件、`go.mod`/`go.sum` 或 `build.ldflags` 会改变指纹并重新编译。缓存归一化按字面 `BuildTime=` 匹配，因此默认变量名 `BuildTime` 或名称以 `BuildTime` 结尾的自定义名（如 `AppBuildTime`）不会因时间变化失效；若自定义名不含 `BuildTime`（如 `ReleaseTime`），其时间值不会被归一化，可能导致每次构建都未命中缓存。

缓存命中与失效场景：

```bash
# 首次构建：编译并写入 .gomvn/cache
gomvn build

# 输入未变：日志输出 target cached，直接复用已有二进制
gomvn build

# 修改源码、go.mod / go.sum 或构建参数（tags、ldflags、cgo、output 等）：重新编译
gomvn build

# 只改版本号：版本号会进入 metadata 的 -X 链接参数，指纹变化并重新编译
gomvn build --version 1.2.4

# 只修改 package.resources 中的资源文件：编译可命中缓存，打包会重新生成资源
gomvn package

# clean 只删除 package.output，不会清理 .gomvn/cache
gomvn clean
```

| 变化 | 对编译缓存的影响 |
| --- | --- |
| 修改 `.go` / `.c` / `.h` 文件 | 指纹变化，重新编译 |
| 修改 `go.mod` / `go.sum` / `go.work` / `go.work.sum` | 指纹变化，重新编译 |
| 修改 `build.tags`、`build.ldflags`、`build.output`、`build.trimpath` 等进入编译参数的字段 | 指纹变化，重新编译 |
| 切换 `GOOS` / `GOARCH` 或修改 `build.cgo` | 指纹变化，重新编译 |
| 仅修改资源文件内容，或修改只用于资源内容的变量 | 编译可命中缓存，但每次 `package` / `release` 都会重新暂存、过滤并生成归档 |
| 修改 `build.parallel` | 单个目标的编译命令不变，通常不影响缓存命中（只改变并发度） |
| 仅时间变化（`metadata.buildTime` 为 `BuildTime` 或以 `BuildTime` 结尾，如 `AppBuildTime`） | 归一化后不失效 |
| 自定义 `metadata.buildTime` 不含 `BuildTime`（如 `ReleaseTime`） | 时间每次不同，通常每次缓存未命中 |

说明：`package.variables` 中参与 `build.ldflags` / `build.tags` 展开的变量会进入编译参数并影响指纹，只用于资源内容的变量不会使编译缓存失效。`.git`、`.gomvn`、`dist`、`vendor` 目录不参与源文件指纹计算；工作区每个模块使用各自模块目录下的 `.gomvn/cache`。

## profiles

配置档用于通过 `--profile <name>` 快速切换 `build`、`test` 配置、`package.name_template` 以及构建期变量（变量会影响资源文件内容替换与过滤、路径/模式、归档命名、构建参数、钩子等支持变量展开的字段）：

```yaml
profiles:
  # 保留键：这里的变量对所有运行生效（无论是否指定 --profile）
  variables:
    app.title: my-service
  dev:
    # 仅 --profile dev 时生效的变量
    variables:
      deploy.profile: dev
      service.port: "8080"
    build:
      output: dist/bin-dev
      goos: [windows]
      goarch: [amd64]
      cgo: 0
      tags: []
      ldflags: []
      trimpath: true
      parallel: 2
    test:
      enabled: true
      race: true
      coverage: false
  prod:
    variables:
      deploy.profile: prod
      service.port: "8080"
    # 可选：按 profile 覆盖归档命名模板；空字符串表示恢复内置默认命名
    package:
      name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}_${deploy.profile}"
    build:
      output: dist/bin
      goos: [linux, windows]
      goarch: [amd64, arm64]
      cgo: 0
      tags: []
      ldflags: ["-s -w"]
      trimpath: true
      parallel: 2
    test:
      enabled: false
      race: false
      coverage: false
```

说明：

- `profiles` 是映射，`profiles.variables` 为保留键，用于配置所有环境共享的变量，不能再用作配置档名称；其余 key 为配置档名称，值支持 `build`、`test`、`variables`、`package` 四个可选块。
- 变量最终合并到 `package.variables`，用于资源文件内容替换（默认占位符 `@{{变量名}}`，由 `filtering.beginToken` / `endToken` 控制）以及资源路径/匹配模式、构建参数、钩子等字段的固定 `${...}` 展开；键和值都必须是字符串（数字等值建议加引号）。变量值内可以写固定 `${变量名}` 引用其他内置或自定义变量（如 `"@BUILD_PROFILE@": "${profile.name}"`），构造变量表时会递归展开并带循环检测（最多 256 层）；未定义或循环引用保留原样。
- 变量优先级（后者覆盖前者）：`package.variables` < `profiles.variables` < `profiles.<name>.variables`。
- 未指定 `--profile` 时，仅应用 `profiles.variables`；`${profile.name}` / `.Profile` 为 `dev`。指定 `--profile <name>` 时再叠加该 profile 的 `variables`，`${profile.name}` / `.Profile` 为该 profile 名称。
- 只写 `build` / `test` 其中一个块时，另一个块保持主配置不变。
- 命中配置档后，所选的 `build` / `test` 块会**整体替换**主配置中的对应块，而不是逐字段合并。被替换块中未写出的字段按零值处理：`build.cgo` 为 `0`、`build.trimpath` 为 `false`（不添加 `-trimpath`）、`build.tags` / `build.ldflags` 为空、`build.goos` / `build.goarch` 为空（使用当前平台）；随后 `ApplyDefaults` 会为空的 `build.output` 补回 `dist/bin`、为 `build.parallel` 为 `0` 时补回 `2`。`test` 块未写出的布尔字段均为 `false`（包括 `enabled`）。因此 profile 内建议写完整所需配置。
- `profiles.<name>.package.name_template` 可以按 profile 覆盖顶层 `package.name_template`；只写该字段时其余 `package` 配置保持不变；显式写空字符串 `""` 表示恢复内置默认命名。模板同样会在应用 profile 后重新校验。
- `--profile` 指定的名称不存在会报错；应用配置档后会重新执行默认值填充和配置校验。
- `variables` 会合并进 `package.variables`；除 `build`、`test` 和 `package.name_template` 外，其他段（如 `project`、`package` 的其他字段、`release`、`hooks`）不会通过 profile 覆盖。不过 profile 的变量和名称会影响 `project.main`、`package.output` 等字段中的 `${profile.name}` 展开结果。

### 参考示例

只共享变量、不定义具体 profile：

```yaml
package:
  resources:
    - source: configs
      target: etc/my-service
profiles:
  variables:
    app.title: my-service
    "@BUILD_PROFILE@": "${profile.name}"
```

说明：不指定 `--profile` 时 `profiles.variables` 仍然生效，资源中的 `@{{app.title}}` 替换为 `my-service`，`@{{@BUILD_PROFILE@}}` 中的嵌套变量解析为 `dev`。如果执行 `--profile prod`，必须先在 `profiles` 下定义 `prod`，否则 `load` 阶段会报 `unknown profile "prod"`；定义后会再合并 `profiles.prod.variables`，且 `profile.name` 变为 `prod`。

最小 profile 的风险示例：

```yaml
profiles:
  dev:
    build:
      goos: [linux]
      goarch: [amd64]
```

说明：该 profile 的 `build` 块整体替换顶层 `build`，未写出的字段按零值/默认值处理：`output` 补默认 `dist/bin`、`parallel` 补默认 `2`、`cgo` 为 `0`、`trimpath` 为 `false`（不添加 `-trimpath`）、`tags`/`ldflags` 为空。若顶层原本配置了 `trimpath: true` 或自定义 `output`/`tags`/`ldflags`，它们不会自动继承。推荐写完整块：

```yaml
profiles:
  dev:
    build:
      output: dist/bin-dev
      goos: [linux]
      goarch: [amd64]
      cgo: 0
      tags: []
      ldflags: []
      trimpath: true
      parallel: 2
```

切换 profile 的命令示例：

```bash
gomvn --profile dev build
gomvn --profile dev test --race
gomvn --profile prod package
gomvn --profile prod release --all-modules
gomvn --profile missing validate   # 报错 unknown profile "missing"
```

使用 profile 覆盖资源路径并保留默认命名模板：

```yaml
package:
  name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
  resources:
    - source: configs/${profile.name}
      target: etc/my-service
profiles:
  prod:
    variables:
      deploy.channel: stable
    package:
      name_template: "${project.name}_${project.version}_${deploy.channel}_${build.goos}_${build.goarch}"
  local:
    package:
      # 空字符串恢复内置默认命名
      name_template: ""
```

说明：`--profile prod` 时资源来自 `configs/prod`，归档名使用 prod 模板；`--profile local` 时资源来自 `configs/local`，`package.name_template` 被清空，恢复内置默认命名。prod 模板中的 `${project.name}` 遵循构建期变量：普通 `package` 中为配置的项目名，而在 `release` 等模块级流程中为 moduleSlug；如需始终取配置名，可用 Go 模板字段 `.ProjectName`。

按 profile 联动入口、输出目录、构建参数与命名（需要项目中存在 `cmd/dev` 和 `cmd/prod` 两个入口目录）：

```yaml
project:
  name: my-service
  main: ./cmd/${profile.name}
build:
  output: dist/${profile.name}/bin
  goos: [linux, windows]
  goarch: [amd64]
  cgo: 0
  tags: []
  ldflags: ["-s -w"]
  trimpath: true
  parallel: 2
package:
  output: dist/${profile.name}
  formats: [tar.gz]
  variables:
    deploy.channel: base
  name_template: "${project.name}_${project.version}_${deploy.channel}_${build.goos}_${build.goarch}"
profiles:
  dev:
    variables:
      deploy.channel: dev
    build:
      output: dist/dev/bin
      goos: [windows]
      goarch: [amd64]
      cgo: 0
      tags: [debug]
      ldflags: []
      trimpath: true
      parallel: 1
    test:
      enabled: true
      race: true
      coverage: false
  prod:
    variables:
      deploy.channel: stable
    build:
      output: dist/prod/bin
      goos: [linux, windows]
      goarch: [amd64, arm64]
      cgo: 0
      tags: [release]
      ldflags: ["-s -w"]
      trimpath: true
      parallel: 2
    test:
      enabled: true
      race: false
      coverage: true
```

三种调用方式的结果对照（假设版本号为 `1.2.3`）：

| 命令 | 入口 | 构建目标 | 输出目录 | 归档名（各命令取首个目标） |
| --- | --- | --- | --- | --- |
| `gomvn package` | `./cmd/dev` | 顶层 `linux, windows` × `amd64` | `dist/dev/` | `my-service_1.2.3_base_linux_amd64.tar.gz` |
| `gomvn --profile dev package` | `./cmd/dev` | `windows` × `amd64`（dev 块） | `dist/dev/` | `my-service_1.2.3_dev_windows_amd64.tar.gz` |
| `gomvn --profile prod package` | `./cmd/prod` | `linux, windows` × `amd64, arm64`（prod 块） | `dist/prod/` | `my-service_1.2.3_stable_linux_amd64.tar.gz` |

说明：

- 不指定 `--profile` 时 `${profile.name}` 仍展开为 `dev`，因此入口是 `./cmd/dev`、`package.output` 是 `dist/dev`；但 `profiles.dev` 下的 `build` / `test` / `variables` 不会被应用，`deploy.channel` 使用顶层 `package.variables` 中的 `base`。指定 `--profile dev` 后才会叠加 `profiles.dev` 的变量与完整的 `build`/`test` 块。
- `package.output`、`project.main` 只使用基础变量，因此可以在其中写 `${profile.name}`，但不能写 `${build.goos}` / `${build.goarch}`；`build.output`、`build.tags`、`build.ldflags`、资源路径/模式和 `name_template` 按目标展开，可以使用 `${build.goos}` / `${build.goarch}`。
- `verify` 与 `clean` 读取展开后的 `package.output`，必须带上与发布时相同的 `--profile`：例如 `gomvn --profile prod verify` 校验 `dist/prod/`，`gomvn verify` 校验 `dist/dev/`。
- 顶层 `build.output` 与 prod 的 `build.output` 写成相同目录不是必须的；示例中显式写出是为了让 profile 块保持自包含，避免整体替换后丢失自定义输出路径。

## 配置字段与变量展开

除资源文件内容中的 `@{{...}}` 占位符外，以下配置字段固定使用 `${变量名}` 语法展开。未定义变量会直接报错并指出字段位置；展开后的路径会重新检查越界规则。

### 可用变量

**基础构建期变量**（不含目标 OS/架构）：

- 内置：`project.name`、`project.version`、`module.name`、`git.commit`、`git.branch`、`profile.name`、`go.version`、`build.time`
- 自定义：`package.variables`、`profiles.variables`、所选 `profiles.<name>.variables` 合并后的全部变量（可覆盖同名内置变量）
- 未指定 profile 时 `profile.name` 为 `dev`。普通 `build` / `package` 中 `project.name` 为配置的项目名，`module.name` 等于 `project.name`；在 `build --all-modules`、`package --all-modules` 和 `release`（含单模块）的模块流程中，两者均为对应模块的 module slug（单模块 release 为项目根目录名 + 6 位哈希）

**按目标变量**：基础变量加上 `build.goos`、`build.goarch`。

### 展开范围汇总

| 字段 | 可用变量 | 展开时机与说明 |
| --- | --- | --- |
| `project.main`、`package.output` | 基础变量 | 命令开始时展开；`project.main` 展开后校验相对路径且不能越界；`package.output` 供 `package`、`release`、`verify`、`clean` 使用 |
| `build.output`、`build.tags`、`build.ldflags` | 按目标变量 | 每个目标编译前展开；`build.output` 展开后必须仍是项目内相对路径 |
| `package.include`、`package.exclude`、`package.resources[].source/target/includes/excludes` | 按目标变量 | 打包时展开，每个目标/模块独立计算；未定义变量报错，`target` 继续做归档路径安全校验 |
| `package.name_template` | 按目标变量 | 归档命名时渲染；Go template 之后替换 `${...}`，未定义变量报错；`filtering` 分隔符不影响它；模块级流程中 `${project.name}` / `${module.name}` 为 module slug，`.ProjectName` 仍为配置的项目名 |
| `hooks.*.command`、`args`、`dir`、`env` 的值 | 基础变量 | 每次钩子执行前展开；`name`、`timeout` 不展开；`dir` 展开后再次检查越界和符号链接 |
| 变量值内部的 `${...}` 引用 | 当前合并后的内置 + 自定义变量表 | 构造变量表时递归解析，带循环检测与 256 层深度限制；未定义/循环引用保留原样，重复解析幂等 |

补充说明：

- 在 `build --all-modules`、`package --all-modules` 和 `release`（含单模块）下，`project.main`、`package.output`、`hooks.*` 始终在顶层整体流程中按顶层项目的 `project.name` / `module.name` 和顶层 Git 信息展开一次；各模块共用一个输出目录与入口路径。资源路径/模式和 `name_template` 则在每个模块的打包阶段按该模块的 `project.name`（module slug）展开。
- `package.filtering.beginToken` / `endToken` 只作用于资源文件内容，不影响任何 `${...}` 字段展开。
- 自定义变量可以覆盖内置变量，但会同时影响资源替换、`name_template` 和字段展开，建议不要覆盖 `project.name`、`profile.name` 等核心内置键，除非明确知道影响范围。
- 命令行参数（如 `--report`、`--version`）由调用方 shell 处理，不参与构建期变量展开。

### 参考示例

展开 `project.main` 与 `package.output`：

```yaml
project:
  name: my-service
  main: ./cmd/${profile.name}
package:
  output: dist/${profile.name}/${project.version}
```

说明：不指定 profile 时入口为 `./cmd/dev`，归档输出目录为 `dist/dev/<version>`；在配置中定义了 `profiles.prod` 后执行 `gomvn --profile prod package`，分别变为 `./cmd/prod` 与 `dist/prod/<version>`。由于 `project.main` 和 `package.output` 只使用基础变量，写 `${build.goos}` 会报未定义变量。

按目标展开构建输出和链接参数：

```yaml
build:
  output: dist/bin/${build.goos}/${build.goarch}
  tags: ["${profile.name}"]
  ldflags:
    - "-s -w"
    - "-X main.Target=${build.goos}/${build.goarch}"
```

说明：`build.output`、`build.tags`、`build.ldflags` 可按目标使用 `build.goos` / `build.goarch`；在 `hooks`、`project.main`、`package.output` 中使用 `${build.goos}` 会报错。若在 `package.variables` 中显式定义了名为 `build.goos` 的自定义变量，则会以自定义值为准。

## 综合参考示例

以下示例用于展示多段配置如何协同工作。复制后请根据实际目录、module 路径和依赖工具调整。

### 示例一：单模块 CLI 项目发布配置

```yaml
version: 1
project:
  name: my-service
  type: binary
  main: ./cmd/server
build:
  output: dist/bin
  goos: [linux, windows, darwin]
  goarch: [amd64, arm64]
  cgo: 0
  ldflags: ["-s -w"]
  parallel: 2
test:
  enabled: true
  coverage: true
package:
  output: dist
  formats:
    default: [tar.gz]
    windows: [zip]
  include:
    - README.md
  resources:
    - source: configs
      target: etc/my-service
      includes: ["**/*.yaml", "**/*.yml"]
      excludes: ["local.*"]
    - source: LICENSE
      target: LEGAL.txt
  variables:
    service.port: "8080"
  filtering:
    enabled: false
    failOnMissing: false
release:
  manifest: true
metadata:
  package: github.com/example/my-service/internal/version
profiles:
  variables:
    app.name: my-service
  prod:
    variables:
      service.port: "9090"
    build:
      output: dist/bin
      goos: [linux, windows]
      goarch: [amd64, arm64]
      cgo: 0
      tags: []
      ldflags: ["-s -w"]
      trimpath: true
      parallel: 2
    test:
      enabled: true
      race: false
      coverage: true
```

说明：

- `gomvn build --all` 会构建 3 个 OS × 2 个架构共 6 个目标（因为配置中已指定目标矩阵，`--all` 使用配置矩阵），输出形如 `dist/bin/linux_amd64/my-service`。
- `gomvn package` 会为每个目标按 OS 生成归档：Windows 生成 `.zip`，其余 OS 生成 `.tar.gz`，归档包含二进制、`README.md`、`etc/my-service/` 下的 YAML 配置和 `LEGAL.txt`。
- 默认情况下资源内容中的 `@{{service.port}}` 等已知变量会自动替换，未知占位符如 `@{{DB_HOST}}` 保持原样，适合在运行时注入。
- `gomvn --profile prod release --version 1.2.3` 使用 prod 的 build/test 配置和变量，测试后构建、打包并写入 `checksums.txt` 与 `manifest.json`；随后可执行 `gomvn --profile prod verify` 校验清单（`verify` 使用同一个 `package.output`）。

### 示例二：带前端构建的 Go 项目

```yaml
version: 1
project:
  name: web-console
  type: binary
  main: ./cmd/server
build:
  output: dist/bin
  ldflags: ["-s -w"]
hooks:
  preBuild:
    - name: web-install
      command: npm
      args: [ci]
      dir: web
      timeout: 10m
    - name: web-build
      command: npm
      args: [run, build]
      dir: web
      env:
        NODE_ENV: production
        APP_VERSION: "${project.version}"
      timeout: 10m
package:
  output: dist
  resources:
    - source: web/dist
      target: web
      filtering: false
```

说明：

- `gomvn build`、`gomvn package` 和 `gomvn release` 会在编译 Go 代码前在 `web` 目录依次执行 `npm ci` 与 `npm run build`；如果 Go 代码通过 `//go:embed web/dist` 使用前端产物，该顺序保证编译时产物已存在。
- `gomvn release` 中测试发生在 `preBuild` 之前；若测试依赖前端构建产物，请把生成步骤放到 `preRelease`，或在测试前确保已有可用产物。
- 打包时 `web/dist` 目录映射为归档中的 `web/`，保留目录结构；资源文件默认自动替换已知变量，如需对未定义占位符报错可开启 `filtering`。
- `gomvn package` 同样执行完整生命周期：`preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage`，因此前端构建写在 `preBuild` 即可在编译前完成；若同时配置 `preBuild` 与 `prePackage`，同一次 `package` / `release` 会执行两次，见 [hooks](#hooks)。
- Windows 下如无法直接执行 `npm`，把 `command` 改为 `npm.cmd` 或使用 `command: cmd`、`args: [/c, npm, run, build]`。

### 示例三：Workspace 多模块配置

```yaml
version: 1
project:
  name: platform
  type: binary
  # 相对于每个模块目录；适用于各模块都在根目录提供 main 包的结构，
  # 也可改为 ./cmd/server 等每个模块共用的入口相对路径。
  main: .
build:
  output: dist/bin
  goos: [linux]
  goarch: [amd64]
  parallel: 2
test:
  enabled: true
package:
  output: dist
  formats: [tar.gz]
  name_template: "${module.name}_${project.version}_${build.goos}_${build.goarch}"
  resources:
    - source: configs
      target: etc/app
      includes: ["**/*.yaml"]
  variables:
    service.port: "8080"
metadata:
  package: main
cache:
  enabled: true
hooks:
  preBuild:
    - name: sync-workspace
      command: go
      args: [work, sync]
```

说明：

- 在包含 `go.work` 的 Workspace 根目录执行 `gomvn modules` 可查看 `go list -m -json all` 识别出的主模块；`--all-modules` 只处理主模块，不把依赖模块当作构建目标。示例中的 `preBuild` 钩子在 Workspace 根目录执行一次 `go work sync`；若需要为每个模块生成代码，可在钩子中调用脚本，而不是假定钩子会按模块重复执行。
- `gomvn build --all-modules` 依次在各模块目录构建 `main` 包；`package --all-modules` / `release --all-modules` 为每个可执行模块生成归档写入顶层 `package.output`（此处为 `dist`），并使用各模块的 module slug 作为 `project.name` / `module.name`，因此 `name_template` 中 `${module.name}` 会得到不同的模块标识，避免重名。
- `main: .` 要求每个参与构建的模块根目录是 `main` 包；非 `main` 包会被识别为 library 模块并在构建/打包阶段跳过，但仍会参与测试。若各模块可执行入口都在各自 `cmd/server` 下，把 `main` 设为 `./cmd/server` 即可。
- 资源路径相对于每个模块目录解析，因此每个需要打包资源的模块都应具备 `configs/` 目录；如果某些模块没有可选的 `configs/`，可设置 `package.missingResource: warn` 跳过缺失并输出警告。
- 钩子在整体流程中只执行一次，`dir` 相对 Workspace 根目录；`preBuild` 中的 `${profile.name}` 等基础变量也可用，但 `build.goos` / `build.goarch` 不可用。
- `cache.enabled: true` 时每个模块在自身目录的 `.gomvn/cache` 下维护编译缓存；`metadata` 配置由所有模块共用，使用 `metadata.package: main` 时每个模块的 main 包都需要声明对应变量。

### 示例四：资源模板、profile 变量与命名模板联动

```yaml
version: 1
project:
  name: my-service
  main: ./cmd/server
build:
  output: dist/bin
  goos: [linux, windows]
  goarch: [amd64]
  cgo: 0
  trimpath: true
  parallel: 2
package:
  output: dist/${profile.name}
  formats:
    default: [tar.gz]
    windows: [zip]
  missingResource: warn
  include:
    - README.md
  exclude:
    - "*.tmp"
  resources:
    - source: configs/base.yaml
      target: etc/my-service/base.yaml
      filtering: true
    - source: configs/${profile.name}
      target: etc/my-service
      includes: ["*.yaml"]
      excludes: ["*.secret.yaml"]
  filtering:
    enabled: false
    failOnMissing: false
    beginToken: "@{{"
    endToken: "}}"
  variables:
    service.port: "8080"
    deploy.channel: stable
  name_template: "${project.name}_${project.version}_${deploy.channel}_${build.goos}_${build.goarch}_${profile.name}"
profiles:
  variables:
    app.title: my-service
  dev:
    variables:
      deploy.channel: dev
  prod:
    variables:
      deploy.channel: stable
      service.port: "9090"
```

`configs/base.yaml` 内容：

```yaml
app:
  name: "@{{project.name}}"
  title: "@{{app.title}}"
  channel: "@{{deploy.channel}}"
  version: "@{{project.version}}"
  port: "@{{service.port}}"
  profile: "@{{profile.name}}"
  target: "@{{build.goos}}/@{{build.goarch}}"
  databaseHost: "@{{DB_HOST}}"
```

说明：

- `base.yaml` 规则设置了 `filtering: true`，按 `@{{` / `}}` 执行完整过滤。`project.name`、`project.version`、`app.title`、`deploy.channel`、`service.port`、`profile.name`、`build.goos`、`build.goarch` 等已知变量会被替换；`DB_HOST` 未定义，因全局 `failOnMissing: false` 而原样保留，适合应用运行时注入。若把 `failOnMissing` 改为 `true`，此处会报 `unresolved variable "DB_HOST"`。
- `configs/${profile.name}` 在未指定 profile 或 `--profile dev` 时指向 `configs/dev`，`--profile prod` 时指向 `configs/prod`；目录缺失时由 `missingResource: warn` 记录警告并跳过，不中断打包。`configs/<profile>/` 中不要放名为 `base.yaml` 的文件，否则会与第一条规则的 `etc/my-service/base.yaml` 产生重复资源目标而失败。
- 变量优先级在本例中的体现（假设版本号为 `1.2.3`）：

| 命令 | `profile.name` | `deploy.channel` | `service.port` | Linux/amd64 归档名 |
| --- | --- | --- | --- | --- |
| `gomvn package` | `dev` | `stable`（`package.variables`） | `8080` | `dist/dev/my-service_1.2.3_stable_linux_amd64_dev.tar.gz` |
| `gomvn --profile dev package` | `dev` | `dev`（`profiles.dev.variables`） | `8080` | `dist/dev/my-service_1.2.3_dev_linux_amd64_dev.tar.gz` |
| `gomvn --profile prod package` | `prod` | `stable`（`profiles.prod.variables`） | `9090` | `dist/prod/my-service_1.2.3_stable_linux_amd64_prod.tar.gz` |

- `name_template` 中 `${project.name}` 在普通 `package` 中是配置值 `my-service`，而在 `release` / `--all-modules` 的模块级流程中是 module slug；要始终取配置的 `project.name` 可改用 `{{ .ProjectName }}`。
- `package.output` 为 `dist/${profile.name}`，因此 `gomvn verify`、`gomvn clean` 也要带对应的 `--profile`（未指定 profile 时使用 `dist/dev`）。Windows 目标按 `formats.windows: [zip]` 生成 `.zip`，其他 OS 按 `formats.default` 生成 `.tar.gz`。
- `include: [README.md]` 收集的 `README.md` 也会作为文本资源执行默认的已知变量替换；`exclude: ["*.tmp"]` 同时作用于 include 与 resources。

### 示例五：多平台发布、校验清单与构建报告

```yaml
version: 1
project:
  name: my-service
  main: ./cmd/server
build:
  output: dist/bin
  goos: [linux, windows, darwin]
  goarch: [amd64, arm64]
  cgo: 0
  tags: []
  ldflags: ["-s -w"]
  trimpath: true
  parallel: 2
test:
  enabled: true
  race: false
  coverage: false
package:
  output: dist
  formats:
    default: [tar.gz]
    windows: [zip]
  missingResource: error
  resources:
    - source: configs/prod
      target: etc/my-service
      includes: ["*.yaml"]
      filtering: true
    - source: LICENSE
      target: LEGAL.txt
  filtering:
    enabled: false
    failOnMissing: true
  variables:
    service.port: "9090"
  name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
release:
  manifest: true
metadata:
  package: github.com/example/my-service/internal/version
cache:
  enabled: true
hooks:
  preBuild:
    - name: generate-code
      command: go
      args: [generate, ./...]
      timeout: 2m
```

典型执行顺序：

```bash
gomvn validate
gomvn build --os linux --arch amd64 --report dist/build-report.json
gomvn test --coverage
gomvn package
gomvn release --snapshot --version 1.2.3
gomvn verify
```

说明：

- `validate` 校验配置、`go.mod`、`./cmd/server` 入口和 `go` 工具链；`build --os linux --arch amd64` 用命令行覆盖目标矩阵，只构建 `linux_amd64`，并把包含各目标状态、输出路径、耗时和错误的 JSON 报告写到 `dist/build-report.json`。
- `test --coverage` 执行 `go test ./... -coverprofile=coverage.out`；配置中 `race: false`，不加 `-race`。
- `gomvn package` 按 `preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage` 执行：先运行 `preBuild` 中的 `go generate ./...`，再构建 3 个 OS × 2 个架构共 6 个目标，并按 OS 生成 6 个归档（Windows 为 `my-service_<version>_windows_amd64.zip`，其余为 `.tar.gz`）。
- `gomvn release --snapshot --version 1.2.3` 允许工作区有未提交改动，实际版本号为 `1.2.3-snapshot`，按 `preRelease` → 测试 → `preBuild` → 构建 → `postBuild` → `prePackage` → 打包 → SHA256 → `postPackage` → 写 `manifest.json` / `checksums.txt` → `postRelease` 执行。归档与清单写入 `dist/`；`manifest.json` 的 `artifacts` 列出本次 release 的 6 个归档，`checksums.txt` 每行一个 SHA256。之前 `gomvn package` 生成的归档仍保留在 `dist/` 中，但不会写入本次 release 的清单。
- `gomvn verify` 重新计算 `dist/` 下 manifest 列出的归档 SHA256；删除、篡改归档或 manifest 中路径越界都会失败。
- 正式发布时先提交全部改动（非 snapshot 要求工作区干净，否则报 `working tree is dirty; use --snapshot for an uncommitted build`），再运行 `gomvn release --version 1.2.3` 或让版本号自动取 HEAD 精确 tag。
- `configs/prod` 与 `LICENSE` 必须存在；缺资源默认 `missingResource: error` 会直接失败。`metadata.package` 指向 `internal/version` 时，该包需声明 `Version`、`Commit`、`Branch`、`BuildTime` 四个字符串变量，否则编译可以通过（链接器忽略不存在的符号）但运行时读不到注入值。配置中安装了 `preBuild` 钩子，测试失败时不会执行它；如果测试依赖生成产物，请把生成命令移到 `preRelease`。

### 示例六：可执行模块与纯库模块混合的 Workspace

目录结构：

```text
workspace/
  go.work
  gomvn.yml
  gateway/
    go.mod            # module example.com/platform/gateway
    main.go           # package main
    configs/dev/app.yaml
    configs/prod/app.yaml
  shared/
    go.mod            # module example.com/platform/shared
    shared.go         # package shared（库模块，不是 main 包）
    shared_test.go
```

`gomvn.yml`：

```yaml
version: 1
project:
  name: platform
  type: binary
  main: .
build:
  output: dist/bin
  goos: [linux]
  goarch: [amd64]
  cgo: 0
  trimpath: true
  parallel: 2
test:
  enabled: true
  race: false
  coverage: true
package:
  output: dist
  formats: [tar.gz]
  missingResource: warn
  name_template: "{{ .Module }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
  resources:
    - source: configs/${profile.name}
      target: etc/platform
      includes: ["*.yaml"]
      filtering: true
  filtering:
    enabled: false
    failOnMissing: false
  variables:
    service.port: "8080"
cache:
  enabled: true
metadata:
  package: main
profiles:
  variables:
    app.title: platform
  prod:
    variables:
      deploy.channel: stable
```

执行：

```bash
gomvn modules
gomvn --profile prod build --all-modules
gomvn --profile prod test --all-modules
gomvn --profile prod package --all-modules
gomvn --profile prod release --all-modules --snapshot
```

说明：

- `gomvn modules` 用 `go list -m -json all` 列出 `Main=true` 的主模块，stdout 每行输出 `<模块路径>\t<模块目录>`；依赖模块不会成为构建目标。示例工作区会列出 `gateway` 和 `shared` 两个主模块。
- `build --all-modules` 在每个模块目录执行，`project.main: .` 因此指向各自模块目录：`gateway` 入口是 `main` 包，正常构建；`shared` 入口包不是 `main`，被判为库模块并在构建/打包阶段跳过（日志记录 `skipping library module`）。
- `test --all-modules` 仍会逐个测试两个模块，并为每个模块在各自目录生成 `coverage.out`（配置中 `coverage: true`）。
- `package --all-modules` / `release --all-modules` 只为 `gateway` 生成归档并写入 Workspace 根目录的 `dist/`；`name_template` 中 `{{ .Module }}` 是 `gateway` 的 module slug（如 `example-com-platform-gateway-xxxxxx`），`.ModulePath` 是 `example.com/platform/gateway`，`.ProjectName` 仍是配置的 `platform`。同一个 `gomvn.yml` 中，模块级流程的 `${project.name}` / `${module.name}` 也变成 module slug。
- 资源 `configs/${profile.name}` 相对每个模块目录解析，`gateway` 下需要对应的 `configs/dev` 或 `configs/prod`；`shared` 被跳过，不打包资源。若某个被构建模块缺少该目录，`missingResource: warn` 会记录警告并跳过。
- 钩子若存在，只在 Workspace 根目录执行一次；`preBuild` 可使用顶层 `project.name`（`platform`）与基础变量/profiles 变量，但没有 `build.goos` / `build.goarch`。
- `cache.enabled: true` 时每个模块使用自身目录下的 `.gomvn/cache`；`metadata.package: main` 表示每个被编译模块的 main 包都要声明 `Version`、`Commit`、`Branch`、`BuildTime` 字符串变量，库模块不参与编译。

### 示例七：自定义分隔符、严格过滤与运行时占位符

```yaml
version: 1
project:
  name: my-service
  main: ./cmd/server
build:
  output: dist/bin
  goos: [linux, windows]
  goarch: [amd64]
package:
  output: dist
  formats:
    default: [tar.gz]
    windows: [zip]
  resources:
    - source: configs/base.yaml
      target: etc/my-service/base.yaml
      filtering: false
    - source: configs/strict.yaml
      target: etc/my-service/strict.yaml
      filtering: true
  filtering:
    enabled: false
    failOnMissing: true
    beginToken: "{{"
    endToken: "}}"
  variables:
    service.port: "8080"
    deploy.channel: stable
profiles:
  dev:
    variables:
      deploy.channel: dev
  prod:
    variables:
      deploy.channel: stable
      service.port: "9090"
```

`configs/base.yaml`：

```yaml
app:
  name: "{{project.name}}"
  version: "{{project.version}}"
  channel: "{{deploy.channel}}"
  port: "{{service.port}}"
  runtimeOnly: "{{DB_HOST}}"
```

`configs/strict.yaml`：

```yaml
app:
  name: "{{project.name}}"
  secret: "{{MISSING_SECRET}}"
```

说明：

- `beginToken: "{{"` / `endToken: "}}"` 只改变资源文件内容中的占位符标记；配置字段、资源路径/模式、`name_template` 和钩子仍固定使用 `${...}`，例如 `name_template: "${project.name}_${project.version}"` 不受影响。
- `base.yaml` 未开启 `filtering`：打包时只自动替换已知变量。`--profile prod package` 时 `project.name`、`project.version`、`deploy.channel`（`stable`）、`service.port`（`9090`）被替换；`{{DB_HOST}}` 未定义，原样保留且不报错。未指定 profile 时 `deploy.channel` 为 `stable`（来自 `package.variables`），`--profile dev` 时为 `dev`。
- `strict.yaml` 设置了 `filtering: true`，且全局 `failOnMissing: true`，其中 `{{MISSING_SECRET}}` 未定义，因此打包失败并报 `unresolved variable "MISSING_SECRET"`。将其加入 `package.variables` 或在 `strict.yaml` 中删除后即可通过。
- 若把 `failOnMissing` 改为 `false`，`strict.yaml` 中的未定义占位符会原样保留而不是报错；注意此时 `strict.yaml` 的 `filtering: true` 不再起到“遇未知变量报错”的作用。
- 若把全局 `filtering.enabled` 改为 `true`，所有资源（包括 `base.yaml`）都会进入严格过滤，`base.yaml` 中的 `{{DB_HOST}}` 也会因 `failOnMissing: true` 而失败；此时单条资源配置 `filtering: false` 不能关闭全局过滤。想保留运行时占位符时，应保持全局 `filtering.enabled: false` 且不要对包含运行时占位符的资源设置 `filtering: true`，或把 `failOnMissing` 设为 `false`（未定义占位符会原样保留，但也不会报错）。
- 未定义占位符报错时错误信息形如 `resource rule <序号> (<source>): filter <源文件>: unresolved variable "MISSING_SECRET"`，可按规则序号定位配置。

## 常见配置片段速查

下表汇总常见需求的最小配置片段与对应命令，详细说明见各字段章节：

| 需求 | 配置片段 | 命令 / 说明 |
| --- | --- | --- |
| 最小可运行配置 | `project: {name: demo, main: ./cmd/server}` | `gomvn validate`、`gomvn build`、`gomvn package`；其余字段使用默认值 |
| 只构建当前平台 | 不写 `build.goos` / `build.goarch` | `gomvn build`；`build --all` 在两者均为空时构建 6 个常见目标 |
| 临时构建单个目标 | 不需要修改配置 | `gomvn build --os linux --arch amd64`（两个参数必须同时给出） |
| 为不同 OS 选择归档格式 | `package.formats` 使用映射，`default` + `windows` 等 | 见[输出目录与打包格式](#输出目录与打包格式)；同一 OS 不要重复写相同格式 |
| 只包含部分资源文件 | `package.include` + `package.exclude` 或 `package.resources` | `include` 用 `filepath.Glob`，目录需直接写入以递归收集；复杂筛选使用 `resources[].includes/excludes` |
| 资源缺失不阻断打包 | `package.missingResource: warn` | 缺失规则会输出警告并跳过；默认 `error` 适合尽早发现路径错误 |
| 资源内容中写入版本、profile、自定义变量 | 资源中用 `@{{project.version}}`、`@{{profile.name}}`、`@{{service.port}}` | 即使不开启 `filtering` 也会自动替换已知变量；未知占位符保留 |
| 未定义变量必须报错 | `package.filtering.failOnMissing: true` 且对目标资源启用完整过滤（`filtering.enabled: true` 或 `resources[].filtering: true`） | 仅设 `failOnMissing: true` 而不启用严格过滤不会对自动替换的未知占位符报错 |
| 使用其它占位符标记 | `package.filtering.beginToken: "{{"`、`endToken: "}}"` | 只影响资源内容；结束标记不能与开始标记相同 |
| 按环境切换变量 | `profiles.<name>.variables` | `gomvn --profile prod ...`；优先级 `package.variables` < `profiles.variables` < `profiles.<name>.variables` |
| 按环境切换构建目标/参数 | `profiles.<name>.build` 完整块 | 会整体替换顶层 `build`，建议写全字段（例如 `trimpath`、`output`、`goos`、`goarch`、`cgo`、`tags`、`ldflags`、`parallel`） |
| 按环境切换测试开关 | `profiles.<name>.test` 完整块 | 会整体替换顶层 `test`，未写出的布尔字段为 `false` |
| 嵌入版本号等构建信息 | `metadata.package` + 变量名 | `gomvn build` 生成 `-X <pkg>.<变量>=<值>` 并与 `build.ldflags` 合并；Go 代码需声明字符串变量 |
| 自定义归档文件名 | `package.name_template` 或 `profiles.<name>.package.name_template` | 模板中多目标需包含 `.Os` / `.Arch`，多模块需包含 `.Module` 等区分项，否则重名报错 |
| 按 profile 区分输出目录 | `package.output: dist/${profile.name}` | `release`、`verify`、`clean` 都要带同一 `--profile` |
| 构建前生成代码 | `hooks.preBuild` 执行 `go generate ./...` | `build`、`package`、`release` 编译前都会执行；`release` 中测试早于 `preBuild`，测试依赖生成物时改放 `hooks.preRelease` |
| 启用编译缓存 | `cache.enabled: true` | 缓存写入 `.gomvn/cache`；`clean` 不清理缓存；资源变化不影响编译缓存命中 |
| 生成发布清单并校验 | `release.manifest: true`（默认） | `gomvn release --version 1.2.3` 后执行 `gomvn verify`；`manifest: false` 时不写清单也不删除旧清单 |
| 对工作区所有主模块操作 | — | `gomvn build/test/package/release --all-modules`；库模块在构建/打包阶段跳过，测试仍执行 |

## 校验与常见错误

配置加载或执行阶段会检查以下内容：

- `project.type` 只能是 `binary` 或 `library`。
- `build.cgo` 只能是 `0` 或 `1`；`build.parallel` 不能为负数。
- `package.formats` 中的格式只能是 `tar.gz`、`zip` 或 `run`；`run` 仅支持类 Unix 目标（`linux`、`darwin`、`freebsd` 等），`windows` 的映射配置不能包含 `run`。映射写法（按 OS）中每个 OS 的格式列表不能为空，键名不能为空且忽略大小写后不能重复，值必须是列表。
- `package.filtering.beginToken` 和 `endToken` 不能相同。
- `package.missingResource` 只能是 `error`（默认）或 `warn`。
- `package.name_template` 必须是合法的 Go 模板且只能引用支持的字段；`${变量名}` 在打包渲染时替换，引用未定义变量会报错；渲染结果必须是非空、安全的单段文件名，且同一次打包内不能出现重复的归档名。
- `build.output`、`package.output` 必须是项目内相对路径，禁止绝对路径和 `..` 越界；`${变量名}` 展开后会重新校验。
- `project.main` 展开后必须是项目内相对路径，禁止绝对路径和 `..` 越界。
- `project.main`、`package.output`、`package.include`/`exclude`、`package.resources` 路径与模式、`build.output`、`build.tags`、`build.ldflags`、钩子的 `command`/`args`/`dir`/`env` 中包含未定义变量时会直接报错。
- `package.resources[].source` 和 `target` 必填，且不能越界；打包时还会检查源是否存在、是否通过符号链接逃逸。
- 归档内不能出现重复条目，资源不能覆盖二进制或彼此重名。
- 项目根目录（或 `--all-modules` / `release` 下的每个模块目录）必须存在 `go.mod`，且 `project.main` 路径存在。`validate`、普通 `build` / `package`、`release` 会检查项目/模块的 `go.mod` 与 `main` 路径；`build --all-modules` / `package --all-modules` 通过各模块的 `go list` 解析入口包。
- 钩子的 `command` 必填、`timeout` 必须是合法正 duration、`dir` 不能越出项目根目录且必须可解析。
- 开启 `package.filtering`（全局 `enabled: true` 或单条 `resources[].filtering: true`）且 `failOnMissing: true` 时，文本中出现未定义变量会报错；未开启过滤或 `failOnMissing: false` 时自动替换只替换已知变量，未知占位符原样保留。

常见错误排查：

| 错误/现象 | 常见原因 | 处理方式 |
| --- | --- | --- |
| `unsupported package format "rar"` | `package.formats` 使用了不支持的格式 | 只使用 `tar.gz`、`zip` 或 `run` |
| `build.cgo must be 0 or 1` | `build.cgo` 写了其他数值 | 改为 `0`（默认）或 `1` |
| `build.parallel cannot be negative` | `build.parallel` 为负数 | 改为正整数，或写 `0` 使用默认值 `2` |
| `package.filtering beginToken and endToken must differ` | 起止标记相同 | 设置不同的 `beginToken` / `endToken`，或删除自定义使用默认 `@{{` / `}}` |
| `package.missingResource must be warn or error` | 拼写错误（如 `ignore`） | 使用 `error` 或 `warn` |
| `package.formats.windows cannot be empty` / `duplicate OS keys` | 映射中 OS 格式列表为空，或出现仅大小写不同的重复键 | 至少填写一个格式；删除重复 OS 键 |
| `build.output must be a relative path inside the project` / `package.output ...` | 输出目录是绝对路径、包含 `..`，或变量展开后越界 | 使用项目内相对路径，并确保展开后的变量值安全 |
| `project.main ... must be a relative path inside the project` | `project.main` 是绝对路径、包含 `..`，或展开后越界 | 改为项目内相对入口路径 |
| `package.resources[0] requires source and target` / `invalid target` | 资源规则缺少字段或 `target` 越界 | 补齐 `source` 与 `target`；`target` 使用归档内相对路径 |
| `unresolved variable "missing"` | 字段中使用了未定义变量，或资源开启了 `failOnMissing` 且存在未知占位符 | 检查变量名拼写、是否处于所选的 profile 或 `package.variables` 中；或为资源补充变量 / 调整 `failOnMissing` |
| `build.ldflags[1]: unresolved variable "deploy.channel"` | `build.ldflags` 引用了未定义的自定义变量，或写入了字段引用（如 `${package.output}`） | 在 `package.variables` 或对应 profile 的 `variables` 中定义该变量；`ldflags` 只能使用基础/自定义变量与 `${build.goos}` / `${build.goarch}`，没有 `package.*` 字段变量 |
| `package.name_template: unresolved variable "deploy.channel"` | `name_template` 的 `${...}` 引用了未定义变量（`.Vars` 访问不存在的 key 则返回空字符串而不报错） | 定义该变量或修正拼写；需要未定义时明确报错可保留 `${...}`，需要可选值时使用 `{{ index .Vars "key" }}` |
| `resource source does not exist: ...` | 源路径写错、profile 路径不存在，或工作区模块目录缺少该资源 | 修正 `source`；可选资源使用 `package.missingResource: warn`；工作区中确保各模块目录结构符合配置 |
| `symlink source is not allowed` / `escapes project root` | 资源源是符号链接或解析后越出项目根目录 | 使用项目根目录内的常规文件/目录，移除逃逸符号链接 |
| `duplicate resource target "..."` / `duplicate archive entry "..."` | 多条资源映射到同一归档路径，或资源 `target` 与归档根目录二进制同名 | 调整 `target`，避免与二进制名称（如 `my-service` / `my-service.exe`）或其他资源重复 |
| `package.name_template: template: ...` / 未知字段 | Go 模板语法错误或引用了不存在的 `.字段` | 检查模板语法，只使用[字段表](#name_template-自定义命名)中的字段 |
| `duplicate archive name "..."` | 多目标/多模块/多格式生成了相同文件名 | 在 `name_template` 中加入 `.Os` / `.Arch` / `.Module` / `.Format` 等区分项 |
| `invalid archive name ...: must not contain ...` | 模板输出含 `/`、`\`、Windows 非法字符或控制字符，或以 `.` 结尾/为空 | 去掉非法字符；例如 `${build.time}` 含 `:`，不要直接用于文件名 |
| `unknown profile "..."` | `--profile` 名称未在 `profiles` 中定义（或写到了保留键 `variables` 上） | 定义对应 profile 或修正 `--profile` 名称 |
| `working tree is dirty; use --snapshot for an uncommitted build` | 非 snapshot 发布时存在未提交/未跟踪改动 | 提交或清理工作区，或使用 `gomvn release --snapshot` |
| `project validation: ...` | 缺少 `go.mod` 或 `project.main` 路径不存在（含变量展开后不存在） | 确认在项目根目录执行，并修正 `project.main` 或补充入口目录 |
| `library module ... has no executable artifact` | 单模块 `build` / `package` 时配置为 `project.type: library` | 库项目只运行 `gomvn test`；需要构建/打包时改为 `type: binary` 并提供可执行入口。`release` 与 `--all-modules` 不走该字段，而按入口包名自动跳过库模块 |
| `tests disabled in configuration` | `test.enabled: false` 时执行了 `gomvn test` | 启用 `test.enabled` 或执行 `gomvn test --force`；`release` 会跳过测试 |
| `manifest.json` 不存在导致 `verify` 失败 | 未执行 release，或 `release.manifest: false` 且目录内没有旧清单 | 使用 `release.manifest: true` 并执行 `gomvn release`，确认 `verify` 使用了同一个 profile 与 `package.output`；关闭 manifest 前先清理旧清单 |
| 钩子报 `command is required` / `invalid timeout` / `dir ... escapes project root` / `resolve working directory` | 钩子缺少 `command`、`timeout` 非法、`dir` 越界或绝对路径，或 `dir` 不存在/无法解析 | 检查钩子字段；`dir` 使用项目内相对路径且目录存在，`timeout` 使用 `30s`、`2m` 等合法正时长 |

## 命令行与配置的关系

### 全局参数

以下参数适用于所有子命令（通常写在子命令前或后均可，示例采用写在命令前的形式）：

| 参数 | 影响 |
| --- | --- |
| `-c` / `--config` | 指定配置文件路径，默认 `gomvn.yml`；相对路径相对当前工作目录解析；文件不存在时使用默认配置 |
| `--profile` | 选择 `profiles` 中的配置档；名称必须存在（保留键 `variables` 除外）；影响变量合并、`build` / `test` 块替换及 `package.name_template` 覆盖 |
| `-v` / `--verbose` | 输出更详细的日志（例如构建时打印实际 `go build` 命令） |
| `--log-level` | `debug`、`info`、`warn`、`error`（默认 `info`） |
| `--log-format` | `pretty` 或 `json`（默认 `pretty`；`json` 为每行一个 JSON 事件） |
| `--no-color` | 禁用终端颜色；同时遵循 `NO_COLOR` 环境变量 |

`--version` 不是全局参数，而是 `build` 和 `release` 各自的命令参数（见下文）。

### 子命令与配置的关系

| 子命令 | 使用的配置与行为 |
| --- | --- |
| `init` | 在当前目录生成 starter `gomvn.yml`（已存在则报错），不加载现有配置 |
| `validate` | 加载并展开基础配置（`project.main`、`package.output`），检查配置校验、`go.mod`、`project.main` 路径和 `go` 工具链；不执行 hooks |
| `info` | 加载并展开配置，输出项目名、根目录和 `project.main` 等信息 |
| `build` | 使用 `project`、`build`、`metadata`、`cache` 以及钩子 `preBuild` / `postBuild`；支持 `--all`、`--os/--arch`、`--version`、`--report`、`--all-modules`；不执行资源收集与打包（配置加载时仍会校验完整的 `package` 等字段） |
| `test` | 使用 `test` 配置（以及 profile 应用后的 `test` 块）；支持 `--race`、`--coverage`、`--force`、`--all-modules`；不执行 hooks、构建或打包 |
| `package` | 使用 `project`、`build`、`package`、`metadata`、`cache`；执行完整 build 与 package 钩子：`preBuild` / `postBuild` / `prePackage` / `postPackage`（不执行 `preRelease` / `postRelease`）；支持 `--all-modules`；不执行测试，也不生成 `manifest.json` / `checksums.txt` |
| `release` | 使用 `test`、`build`、`package`、`metadata`、`release`、`cache` 及全部 hooks；非 snapshot 要求工作区干净；支持 `--snapshot`、`--version`、`--all-modules`；`release.manifest: true` 时写入 `manifest.json` 与 `checksums.txt` |
| `verify` | 加载并展开 `package.output`，读取并校验该目录下的 `manifest.json` 中列出的归档 SHA256；路径不安全、归档缺失或被修改均失败；不读取 `checksums.txt` |
| `clean` | 加载并展开 `package.output`，安全删除该目录；拒绝删除项目根目录或越界路径；不会单独清理 `build.output`（若其位于 `package.output` 之外）或 `.gomvn/cache` |
| `modules` | 通过 `go list -m -json all` 列出所有 `Main=true` 的 Workspace 主模块；stdout 每行输出 `<模块路径>\t<模块目录>` |
| `deps` | 通过 `go list -m -json all` 输出 `{"root": ..., "dependencies": [...]}` 格式 JSON；默认到 stdout，可用 `--output` 写入文件（相对路径相对项目根目录） |

### 命令常用参数示例

| 参数 | 影响 |
| --- | --- |
| `build --os` / `build --arch` | 覆盖目标矩阵为单个目标；必须同时指定 |
| `build --all` | 当配置未指定目标矩阵（`goos` 与 `goarch` 均为空）时，使用 6 个常见 OS/架构组合 |
| `build --report <path>` | 输出 JSON 构建报告文件（路径可为项目内相对路径或绝对路径；仅普通构建流程使用，工作区 `--all-modules` 分支不写报告；部分目标编译失败时不会执行 `postBuild`，但仍会写出报告并随后以失败退出；若 `postBuild` 钩子本身失败则不写报告） |
| `build/package/test/release --all-modules` | 对工作区所有主模块执行；`build`/`package`/`release` 中入口非 `main` 的库模块在构建/打包阶段跳过，`test` 覆盖所有主模块 |
| `build --version` / `release --version` | 覆盖构建/发布版本号；`auto` 或空值不覆盖 |
| `release --snapshot` | 允许脏工作区并在版本号后追加 `-snapshot` |
| `test --race` / `--coverage` | 将对应测试开关置为开启（与配置取“或”） |
| `test --force` | 即使 `test.enabled: false` 也执行测试 |

常用命令组合（以下示例假设配置中已定义 `prod` profile 及相应目录/工具）：

```bash
# 校验配置和入口
gomvn validate

# 本地构建并输出构建报告
gomvn build --report dist/build-report.json

# 指定平台与版本构建单个目标
gomvn build --os linux --arch amd64 --version 1.2.3

# 使用 prod profile 测试（带覆盖率）并打包
gomvn --profile prod test --coverage
gomvn --profile prod package

# 带未提交改动生成 snapshot 或显式版本发布
gomvn --profile prod release --snapshot
gomvn --profile prod release --version 1.2.3

# 校验发布清单并清理 package.output
gomvn --profile prod verify
gomvn --profile prod clean
```

## 相关文档

- [构建变量说明](VARIABLES.md)
- [归档命名模板说明](NAME_TEMPLATE.md)
- [生命周期钩子说明](HOOKS.md)
- [技术设计](DESIGN.md)
- 仓库根目录的 [gomvn.example.yml](../gomvn.example.yml)
