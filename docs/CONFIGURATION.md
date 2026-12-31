# gomvn 配置说明

本文档基于仓库中的 `gomvn.example.yml` 和当前实现编写，说明 `gomvn.yml` 各配置项的含义、默认值、校验规则及实际行为。

## 基本规则

- 默认读取当前目录下的 `gomvn.yml`，可通过 `-c` / `--config` 指定其他文件。
- 项目根目录是命令执行时的工作目录；配置中的所有相对路径（除 `metadata.package` 为 Go 导入路径外）都相对于项目根目录，而不是配置文件所在目录。
- 配置文件不存在时使用默认配置；配置文件存在时会先基于默认值反序列化，再执行校验。
- YAML 顶层版本号目前为 `1`。
- 打包格式、路径安全、资源映射等配置在加载或打包时校验，不合法会直接报错退出。
- 日志统一输出到 stderr；`deps` 的 JSON 等数据输出仍在 stdout。
- Pretty 日志中 Warning 整行显示为橙色、Error 整行显示为红色（包括命令失败退出前的最后一行 `gomvn failed` 日志）；其他级别的图标单独着色。仅在输出为终端且未指定 `--no-color`、未设置 `NO_COLOR` 时启用；JSON 格式不带颜色。

## 完整示例

以下是 `gomvn.example.yml` 的完整内容（包含所有常用配置段）：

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
  tags: []
  ldflags: ["-s -w"]
  parallel: 2
test:
  enabled: true
  race: false
  coverage: false
package:
  output: dist
  # formats can be a list for all OSes, or a mapping keyed by GOOS with an
  # optional "default" entry for unlisted OSes (defaults to [tar.gz]).
  formats: [tar.gz, zip]
  # Per-OS example:
  # formats:
  #   default: [tar.gz]
  #   windows: [zip]
  #   linux: [tar.gz, zip]
  # Behavior when a package.resources source path does not exist:
  # error (default): fail the build/package
  # warn: log a warning and skip the rule, keep packaging
  missingResource: error
  # Optional archive base name template (Go text/template syntax).
  # The format extension (.tar.gz/.zip) is appended automatically.
  # Default: <project>_<version>_<goos>_<goarch> (or <moduleSlug>_... in workspace mode).
  # name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
  # All build-time variables (built-in + package.variables/profiles) are also available.
  # ${profile.name} is the active --profile name ("dev" when none):
  # name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}_${profile.name}"
  # Legacy root-relative includes remain supported.
  include: [README.md]
  exclude: ["*.log", "**/*.tmp"]
  # Explicit resource mappings: source file -> target filename,
  # source directory -> target directory (relative layout is preserved).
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

# Optional lifecycle hooks. Commands are executed directly (not through a shell).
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

# 可选配置档：--profile <name> 选择；profiles.variables 对所有环境生效。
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
    test:
      enabled: true
      race: true
      coverage: false
  prod:
    variables:
      deploy.profile: prod
      service.port: "8080"
    package:
      name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}_${deploy.profile}"
    build:
      output: dist/bin
      goos: [linux, windows]
      goarch: [amd64, arm64]
      cgo: 0
      tags: []
      ldflags: ["-s -w"]
      parallel: 2
    test:
      enabled: false
      race: false
      coverage: false
```

顶层结构：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `version` | int | 配置版本，默认 `1` |
| `project` | object | 项目名称、类型和入口 |
| `build` | object | 编译目标、输出、编译参数 |
| `test` | object | 测试行为 |
| `package` | object | 归档格式、资源映射和过滤 |
| `release` | object | 发布流程清单相关选项 |
| `metadata` | object | 编译期版本变量注入 |
| `hooks` | object | 生命周期钩子 |
| `cache` | object | 可选编译缓存（示例中未出现） |
| `profiles` | map | 可选配置档；`profiles.variables` 为共享变量，其余 key 为 profile（支持 `build`、`test`、`variables`、`package.name_template`） |

## project

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `name` | 自动检测 | 项目名。为空时从 `go.mod` 的 module 路径最后一段检测；仍为空则取项目目录名。用于二进制名、归档名和日志字段 |
| `type` | `binary` | 项目类型，只允许 `binary` 或 `library` |
| `main` | `.` | `go build` 的包入口，相对项目根目录。校验时要求对应路径存在；支持 `${变量名}` 展开（如 `./cmd/${profile.name}`），展开后不能是绝对路径或包含 `..` 越界 |

说明：

- `binary`：生成可执行文件。
- `library`：不产生可执行产物；单独执行 `build` / `package` 会报错，工作区 `--all-modules` 模式会自动跳过 library 模块。
- 二进制文件名取 `project.name` 的路径最后一段；为空时回退为 `app`，Windows 目标自动追加 `.exe`。

## build

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `output` | `dist/bin` | 二进制输出根目录，相对项目根目录；二进制实际输出到 `<output>/<os>_<arch>/<binary>`；支持 `${变量名}`（可按 target 使用 `${build.goos}` / `${build.goarch}`） |
| `goos` | 当前系统 GOOS | 目标操作系统列表，例如 `[linux, windows, darwin]` |
| `goarch` | 当前系统 GOARCH | 目标架构列表，例如 `[amd64, arm64]` |
| `cgo` | `0` | `CGO_ENABLED` 值，只允许 `0` 或 `1` |
| `tags` | `[]` | 传给 `go build -tags` 的构建标签；每项支持 `${变量名}` |
| `ldflags` | `[]` | 追加的链接参数，与 `metadata` 生成的 `-X` 参数一起传给 `-ldflags`；每项支持 `${变量名}` |
| `trimpath` | `true` | 是否添加 `-trimpath`；配置为 `false` 可关闭 |
| `parallel` | `2` | 并发编译目标数；不能为负数，`0` 会回退为默认值 `2` |

说明：

- 目标矩阵由 `goos` 和 `goarch` 做笛卡尔积得到，例如 `[linux, windows]` × `[amd64]` 生成两个目标：`linux_amd64`、`windows_amd64`。
- 某个列表为空时，该维度使用当前运行平台的 GOOS/GOARCH。
- `build --all` 在配置未指定目标矩阵时会覆盖为常见的 6 个 OS/架构组合；`build --os` / `build --arch` 必须成对使用并覆盖目标。
- `build.output` / `package.output` 必须是项目内的相对路径，不能使用绝对路径或 `..` 越出项目根目录；路径中的 `${变量名}` 展开后也会重新检查该限制。
- `build.output`、`build.tags`、`build.ldflags` 在每个目标编译前展开，可使用全部构建期变量（含 `${build.goos}` / `${build.goarch}`）；未定义变量会直接报错。
- `metadata` 注入的 `-X` 与 `build.ldflags` 会合并后传入 `go build`。

## test

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `enabled` | `true` | 是否允许测试。为 `false` 时 `gomvn test` 会报错，除非加 `--force`；`gomvn release` 会跳过测试 |
| `race` | `false` | 是否为 `go test` 添加 `-race` |
| `coverage` | `false` | 是否为 `go test` 添加 `-coverprofile=coverage.out` |

命令行 `--race` / `--coverage` 会与配置中的对应值取“或”关系。

## package

### 基本字段

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `output` | `dist` | 归档输出目录，相对项目根目录。`manifest.json`、`checksums.txt` 也写入此目录；支持 `${变量名}`（如 `dist/${profile.name}`），`package`、`release`、`verify`、`clean` 均使用展开后的目录 |
| `formats` | `[tar.gz]` | 归档格式配置，仅支持 `tar.gz` 和 `zip`。支持两种写法：列表写法（对所有 OS 生效，如 `[tar.gz, zip]`）或映射写法（按目标 OS 配置格式列表，key 为 GOOS 如 `windows`、`linux`、`darwin`，忽略大小写；保留键 `default` 配置未列出 OS 的默认格式列表，不写 `default` 时默认 `[tar.gz]`）。映射中每个 OS 的格式列表不能为空 |
| `name_template` | 空（使用内置默认命名） | 归档文件名模板：支持 Go `text/template` 字段（`.ProjectName`、`.Profile` 等）、`.Vars` 变量表以及全部构建期变量的 `${变量名}` 占位符；可由 `profiles.<name>.package.name_template` 覆盖。完整说明见 [NAME_TEMPLATE.md](NAME_TEMPLATE.md) 与“产物命名” |
| `missingResource` | `error` | 当 `package.resources` 的 `source` 不存在时的行为：`error` 报错并终止构建/打包（默认值）；`warn` 打印警告日志并跳过该规则（不阻断构建/打包）。只能是 `error` 或 `warn` |
| `include` | `[]` | 兼容的根目录相对路径/通配符列表，匹配到的文件按相对路径打进归档 |
| `exclude` | `[]` | 从 `include` 和显式资源中排除的匹配规则 |
| `resources` | `[]` | 显式资源映射列表，详见下文 |
| `filtering` | object | 资源文本变量替换设置，详见下文 |
| `variables` | map | 自定义变量（键和值均为字符串），用于文本资源替换 |

每个目标按该目标 OS 对应的格式列表分别生成归档：普通项目中归档包含二进制文件和所有资源；工作区 `--all-modules` 模式下每个主模块分别生成归档，文件名带模块标识（见“产物命名”）。

按 OS 配置不同压缩格式示例（Windows 只打 zip，Linux 打 tar.gz 和 zip，其他 OS 使用 `default`；未写 `default` 时其他 OS 默认只打 tar.gz）：

```yaml
package:
  formats:
    default: [tar.gz]
    windows: [zip]
    linux: [tar.gz, zip]
```

如果所有 OS 使用相同格式，可直接写列表：

```yaml
package:
  formats: [tar.gz, zip]
```

### include / exclude

- `include` 中的模式相对项目根目录，使用 `filepath.Glob` 语法；匹配到目录时会递归收集其中的文件，并保留相对项目根目录的路径。
- `exclude` 同时按“相对项目根路径”和“文件名（basename）”匹配；`filepath.Match` 语法。
- 不能使用绝对路径或 `..` 越出项目根目录。
- 通配符仅支持 `filepath.Match` 语义：`**` 不是完整的 globstar 实现；当前实现额外支持 `**/` 前缀按文件名匹配，以及 `**`、`**/*` 匹配全部。
- `include` 模式没有匹配到文件时不会报错，会直接忽略。

### resources

显式资源映射把项目中的文件或目录复制到归档中的指定位置：

| 字段 | 是否必填 | 说明 |
| --- | --- | --- |
| `source` | 是 | 项目根目录内的源文件或目录，相对路径，不允许越界 |
| `target` | 是 | 归档中的目标路径；源是文件时表示归档文件名，源是目录时表示归档内目录，目录内相对结构保持不变 |
| `includes` | 否 | 当源为目录时，按相对源目录的路径（以及文件名）筛选文件；源为文件时也可用于匹配；支持 `${变量名}`（如 `app-${profile.name}.ini`） |
| `excludes` | 否 | 排除匹配规则，同时也会叠加全局 `package.exclude`；支持 `${变量名}` |
| `filtering` | 否 | 是否为该资源启用变量替换；为 `true` 时即使全局 `filtering.enabled: false` 也会过滤 |

资源处理规则：

- 源路径不存在时的行为由 `package.missingResource` 控制：默认 `error` 会报错 `resource source does not exist: <source>` 并终止构建/打包；配置为 `warn` 时会输出一条警告日志（包含规则序号、`source`、`target`、`action=skipped`）并跳过该规则，继续打包。
- 已存在的源路径解析符号链接后仍必须位于项目根目录内；源路径本身是符号链接会被拒绝。
- `target` 和最终归档条目不能是绝对路径或包含 `..` 越界。
- `source`、`target`、`includes`、`excludes` 以及全局 `package.include` / `package.exclude` 中的 `${变量名}` 会在打包时用构建期变量展开（如 `${profile.name}`）；该展开不受 `filtering.enabled` 影响，未定义变量会直接报错。
- 对 `package.include` 收集的文件和所有 `package.resources` 资源，文本内容中出现的当前生效构建变量——内置变量（如 `@{{project.name}}`、`@{{project.version}}`、`@{{profile.name}}`、`@{{build.goos}}`、`@{{build.goarch}}`）以及 `package.variables`、`profiles.variables`、所选 `profiles.<name>.variables` 合并后的自定义变量（如 `@{{service.port}}`）——在打包时会按 `filtering.beginToken` / `endToken`（默认 `@{{` / `}}`）自动替换，无需开启 `filtering`；二进制文件跳过自动替换。未定义的未知占位符在未开启 `filtering` 时保持原样且不报错。
- 不同资源规则之间、资源与二进制之间的归档条目不能重名，否则打包失败。
- 资源文件在临时目录中处理后再写入归档，源文件不会被修改。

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
| `enabled` | `false` | 是否对 `include` 收集的文件以及所有资源启用完整文本变量替换（自定义 `beginToken`/`endToken` 以及 `failOnMissing` 报错行为）；开启后资源无法通过 `filtering: false` 单独关闭。即使为 `false`，资源内容中的内置变量与已配置的自定义变量仍会自动替换 |
| `failOnMissing` | `false` | 发现未定义变量时是否报错；为 `false` 时保留原始占位符 |
| `beginToken` | `@{{` | 占位符起始标记 |
| `endToken` | `}}` | 占位符结束标记；起始和结束标记不能相同 |

变量替换会作用于整个文本内容（包括二进制以外的所有按文本读取的资源）。下表以默认占位符 `@{{变量名}}` 展示内置变量（`package.variables` 可覆盖同名项；完整说明见 [VARIABLES.md](VARIABLES.md)）：

| 变量名 | 值 |
| --- | --- |
| `@{{project.name}}` | 项目名；工作区模式下为模块归档标识（module slug） |
| `@{{project.version}}` | 本次构建版本号 |
| `@{{module.name}}` | 模块名；工作区模式下为模块归档标识，普通模式下等于 `project.name` |
| `@{{git.commit}}` | 12 位短提交哈希 |
| `@{{git.branch}}` | 当前分支名 |
| `@{{build.goos}}` | 当前打包目标 OS |
| `@{{build.goarch}}` | 当前打包目标 Arch |
| `@{{go.version}}` | 当前 Go 工具链版本 |
| `@{{build.time}}` | 打包时的 UTC RFC3339 时间 |
| `@{{profile.name}}` | 当前 `--profile` 名称；未指定 profile 时为 `dev` |

### 产物命名

#### 默认命名规则

未配置 `package.name_template` 时：

- 普通 `gomvn package`：`<package.output>/<project.name>_<version>_<goos>_<goarch>.<format>`
- 工作区 `gomvn package --all-modules` / `gomvn release`：`<package.output>/<moduleSlug>_<version>_<goos>_<goarch>.<format>`
  - `moduleSlug` = 模块 `Path` 中的 `/` 替换为 `-`、非法字符替换为 `-`，再追加 `-` 和 `sha256(Path + "\x00" + Dir)` 前 3 字节的十六进制值（6 位）。
- 归档内部二进制名：`project.name` 的路径最后一段，Windows 加 `.exe`。

#### name_template 自定义命名

完整的变量列表、函数、渲染流程与校验规则见 [NAME_TEMPLATE.md](NAME_TEMPLATE.md)。

`package.name_template` 使用 Go `text/template` 语法（双花括号 `{{ ... }}`），用于 `package`、`package --all-modules` 和 `release` 生成的归档文件名。模板输出的是归档基础名，格式扩展名（`.tar.gz` / `.zip`）会自动追加；如果模板输出已经以 `.<format>` 结尾，则不会重复追加。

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
| `.Module` | 普通 `package` 为项目名；`package --all-modules` 和 `release` 为模块归档标识 module slug |
| `.ModuleSlug` | `.Module` 的别名 |
| `.ModulePath` | Go 模块路径（如 `github.com/example/my-service`）；注意路径中包含 `/`，用作文件名前需替换 |
| `.Version` | 本次构建/发布版本号 |
| `.Os` / `.OS` | 目标操作系统，如 `linux`、`windows`、`darwin` |
| `.Arch` | 目标架构，如 `amd64`、`arm64` |
| `.Format` | 当前归档格式，`tar.gz` 或 `zip` |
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
- `release` 写入 `manifest.json` 的 `name` 以及生成的 `checksums.txt` 都会使用自定义后的文件名；`gomvn verify` 按 manifest 中的文件名校验。
- `package.includes` / `resources` 的资源模板变量与 `name_template` 使用相同的构建期变量集合；`name_template` 支持 Go template `{{ .字段 }}` / `{{ index .Vars "变量名" }}` 以及固定 `${变量名}` 占位符，而资源文件的 `beginToken` / `endToken` 分隔符（默认 `@{{` / `}}`，可自定义）只作用于资源文件。

## release

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `enabled` | `true` | 保留字段；当前版本的 `gomvn release` 未读取该开关，仍会执行发布流程 |
| `version` | `auto` | 保留字段；当前版本 release 版本号由 Git 信息和命令行 `--version` 决定 |
| `checksum` | `sha256` | 保留字段；当前版本固定生成 SHA256 校验文件 |
| `manifest` | `true` | 是否在发布结束时写入 `manifest.json` 和 `checksums.txt`；为 `false` 时两者都不会生成 |

说明：

- `gomvn release` 会依次执行：`preRelease` hooks → 测试（`test.enabled: true` 时）→ `preBuild` hooks → 构建 → `postBuild` hooks → `prePackage` hooks → 打包 → `postPackage` hooks → 生成产物校验信息 → `manifest`（若启用）→ `postRelease` hooks。
- `--snapshot` 允许工作区存在未提交改动，并在版本号后追加 `-snapshot`。
- 版本号优先级：命令行 `--version` 的显式值（非空且非 `auto`）→ 当前 HEAD 的精确 Git tag → `0.0.0-dev+<12位短提交哈希>`（没有提交信息时为 `0.0.0-dev`）。
- `manifest.json` 记录 `project`、`version`、`commit`、`branch`、`buildTime`、`goVersion` 以及每个产物的 `name`、`module`、`os`、`arch`、`format`、`sha256`；`checksums.txt` 每行为 `<sha256>  <文件名>`。
- `gomvn verify` 读取 `package.output` 目录下的 `manifest.json` 并逐个重新计算校验和；如果 `release.manifest: false`，验证会因缺少 manifest 失败。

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

- 版本号：见上文 `release` 中的版本号规则。
- Commit：12 位短提交哈希。
- Branch：当前 Git 分支名。
- BuildTime：构建时的 UTC RFC3339 时间。

`-X` 只能注入 `string` 类型变量；变量名未配置或为空时会自动补齐默认变量名。工作区模式下所有模块共用同一套 `metadata` 配置。

完整的构建变量说明见 [VARIABLES.md](VARIABLES.md)。

## hooks

生命周期钩子按阶段执行外部命令。命令直接执行（不经过 shell），因此管道、重定向、通配符等 shell 语法不会生效；需要 shell 特性时可显式写 `command: sh` 或 `command: cmd` 并自行传入参数。

| 钩子字段 | 是否必填 | 说明 |
| --- | --- | --- |
| `name` | 否 | 钩子名称，用于日志；为空时自动命名为 `hook-1` 等 |
| `command` | 是 | 可执行程序路径或名称，不能为空；支持 `${变量名}` |
| `args` | 否 | 传给命令的参数列表；每项支持 `${变量名}` |
| `dir` | 否 | 工作目录，相对项目根目录，默认项目根目录；越出项目根目录（包括通过符号链接）会被拒绝；支持 `${变量名}`，展开后同样检查越界 |
| `env` | 否 | 追加/覆盖的环境变量键值对，会与当前进程环境合并；每个值支持 `${变量名}` |
| `timeout` | 否 | 超时时间，Go duration 格式，如 `30s`、`2m`；必须大于 0 |

可用阶段及触发时机：

| 配置键 | 触发命令 | 说明 |
| --- | --- | --- |
| `preBuild` | `build`、`release` | 编译开始前 |
| `postBuild` | `build`、`release` | 编译成功后 |
| `prePackage` | `package`、`release` | 打包开始前 |
| `postPackage` | `package`、`release` | 打包成功后 |
| `preRelease` | `release` | 发布流程开始前 |
| `postRelease` | `release` | 发布流程结束前（manifest 之后） |

说明：

- 任一钩子失败会立即终止当前命令，并输出结构化错误日志。
- 工作区 `--all-modules` 模式下，钩子在整体工作区流程外只执行一次。
- 钩子命令的 stdout/stderr 会原样透传；日志中会记录 `running` / `completed` / `failed` 及耗时。
- 钩子中的 `${变量名}` 在每次钩子执行前用基础构建期变量展开，未定义变量会报错；钩子不是按 target 执行的，因此不提供 `build.goos` / `build.goarch`（引用会报未定义变量，除非在 `package.variables` 中自定义同名变量）。可用变量：`project.name`、`project.version`、`module.name`、`git.commit`、`git.branch`、`profile.name`、`go.version`、`build.time` 以及 `package.variables` / profile 合并的自定义变量。`command`、`args`、`dir`、`env` 的值会展开，`name` 和 `timeout` 不展开。

## cache

可选编译缓存配置（示例文件未列出）：

```yaml
cache:
  enabled: true
```

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `enabled` | `false` | 是否启用编译缓存 |

启用后，构建会基于 `.go`/`.c`/`.h` 源文件、`go.mod`/`go.sum`/`go.work`/`go.work.sum`、Go 工具链版本、编译参数（忽略 `BuildTime` 差异）及目标环境变量计算指纹，并缓存到 `.gomvn/cache`。指纹与输出文件都匹配时复用已有二进制；`dist`、`.gomvn`、`.git`、`vendor` 不参与源文件指纹计算。

## profiles

配置档用于通过 `--profile <name>` 快速切换 `build`、`test` 配置以及构建期变量（影响资源文件内容替换与过滤、路径/模式、归档命名、构建参数、钩子等支持变量展开的字段）：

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
- 命中配置档后，所选的 `build` / `test` 块会**整体替换**主配置中的对应块，而不是逐字段合并。未填写的字段按零值处理（只有 `ApplyDefaults` 中显式补齐的 `project.main`、`build.output`、`build.parallel`、`package`、`metadata` 等会恢复默认），因此 profile 内建议写完整所需配置。
- `profiles.<name>.package.name_template` 可以按 profile 覆盖顶层 `package.name_template`；只写该字段时其余 `package` 配置保持不变；显式写空字符串 `""` 表示恢复内置默认命名。模板同样会在应用 profile 后重新校验。
- `--profile` 指定的名称不存在会报错；应用配置档后会重新执行默认值填充和配置校验。
- `variables` 会合并进 `package.variables`；除 `build`、`test` 和 `package.name_template` 外，其他段（如 `project`、`package` 的其他字段、`release`）不会通过 profile 覆盖。

## 校验与常见错误

配置加载或执行阶段会检查以下内容：

- `project.type` 只能是 `binary` 或 `library`。
- `build.cgo` 只能是 `0` 或 `1`；`build.parallel` 不能为负数。
- `package.formats` 中的格式只能是 `tar.gz` 或 `zip`；映射写法（按 OS）中每个 OS 的格式列表不能为空，键名不能为空且忽略大小写后不能重复，值必须是列表。
- `package.filtering.beginToken` 和 `endToken` 不能相同。
- `package.missingResource` 只能是 `error`（默认）或 `warn`。
- `package.name_template` 必须是合法的 Go 模板且只能引用支持的字段；`${变量名}` 在打包渲染时替换，引用未定义变量会报错；渲染结果必须是非空、安全的单段文件名，且同一次打包内不能出现重复的归档名。
- `build.output`、`package.output` 必须是项目内相对路径，禁止绝对路径和 `..` 越界；`${变量名}` 展开后会重新校验。
- `project.main` 展开后必须是项目内相对路径，禁止绝对路径和 `..` 越界。
- `project.main`、`package.output`、`package.include`/`exclude`、`package.resources` 路径与模式、`build.output`、`build.tags`、`build.ldflags`、钩子的 `command`/`args`/`dir`/`env` 中包含未定义变量时会直接报错。
- `package.resources[].source` 和 `target` 必填，且不能越界；打包时还会检查源是否存在、是否通过符号链接逃逸。
- 归档内不能出现重复条目，资源不能覆盖二进制或彼此重名。
- `project.main` 必须存在 `go.mod` 且 `main` 路径存在（执行构建/校验类命令时检查）。
- 钩子的 `command` 必填、`timeout` 必须是合法正 duration、`dir` 不能越出项目根目录。
- 开启 `package.filtering` 或 `resources[].filtering` 且 `failOnMissing: true` 时，文本中出现未定义变量会报错；未开启过滤时自动替换只替换已知变量，未知占位符原样保留。

## 命令行与配置的关系

常用命令行参数会覆盖或补充配置：

| 参数 | 影响 |
| --- | --- |
| `-c` / `--config` | 指定配置文件路径 |
| `--profile` | 选择 `profiles` 中的配置档 |
| `--version` | 覆盖构建/发布版本号 |
| `build --os/--arch` | 覆盖目标矩阵（必须同时指定） |
| `build --all` | 配置无目标矩阵时使用常见 6 目标矩阵 |
| `build/package/test/release --all-modules` | 对工作区所有主模块执行 |
| `release --snapshot` | 允许脏工作区并生成 snapshot 版本号 |
| `test --force` | 即使 `test.enabled: false` 也执行测试 |
| `test --race` / `--coverage` | 覆盖/补充 `test.race`、`test.coverage` |
| `--log-level` / `--log-format` / `--no-color` | 控制日志级别、输出格式与颜色 |
