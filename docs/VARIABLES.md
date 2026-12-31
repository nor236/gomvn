# gomvn 构建变量说明

本文档说明 gomvn 在构建和打包过程中提供的各类变量，包括编译期注入到 Go 程序中的变量、资源文件模板替换变量、归档命名模板变量，以及传给 `go build` 的进程环境变量。

## 概览

| 类别 | 用途 | 生效阶段 | 配置位置 |
| --- | --- | --- | --- |
| 编译期注入变量 | 通过 `-ldflags -X` 写入 Go 字符串变量 | `build`、`package`、`release` | `metadata` |
| 资源模板变量 | 打包时默认按 `@{{变量名}}` 替换资源文件内容中的构建期变量（内置变量与 `package.variables`/`profiles` 合并后的自定义变量），并展开资源路径与包含/排除模式中的 `${...}` | `package`、`release` | `package.filtering`、`package.variables`、`profiles.variables`、`profiles.<name>.variables` |
| 归档命名模板变量 | 自定义归档文件名；支持 Go template 字段、`.Vars` 和 `${变量名}`（含 `${profile.name}`） | `package`、`release` | `package.name_template`、`profiles.<name>.package.name_template` |
| 构建环境变量 | 设置 `go build` 目标平台和 CGO 开关 | `build`、`package`、`release` | `build.cgo`、目标矩阵 |

> 说明：资源模板变量虽然通常需要在 `package` / `release` 阶段才会进行替换（`build` 只编译二进制，不打包资源），但其中包含版本、Git、目标平台等信息，因此一并归入构建变量说明。

占位符语法区分：

- 资源文件内容使用 `package.filtering.beginToken` / `endToken`，默认是 `@{{` 和 `}}`，即 `@{{变量名}}`；
- 资源路径与匹配模式、`package.name_template`、配置路径与命令字段（`project.main`、`build.*`、钩子等）以及变量值内部的嵌套引用，固定使用 `${变量名}`。

---

## 一、编译期注入变量（metadata）

构建时 gomvn 会生成 `-X <package>.<变量名>=<值>` 形式的链接参数，通过 `go build -ldflags` 注入到指定的 Go 字符串变量中。

### 变量列表

| 配置字段 | 默认变量名 | 注入值来源 |
| --- | --- | --- |
| `metadata.package` | `main` | 接收变量的 Go 包导入路径，不是变量名 |
| `metadata.version` | `Version` | 版本号，见下方规则 |
| `metadata.commit` | `Commit` | Git 12 位短提交哈希；不在 Git 仓库中时为空 |
| `metadata.branch` | `Branch` | Git 当前分支名；不在 Git 仓库中时为空 |
| `metadata.buildTime` | `BuildTime` | 构建时的 UTC 时间，RFC3339 格式 |

### 版本号规则

版本号按以下优先级确定：

1. 命令行传入的 `--version <值>`（值为空或 `auto` 时忽略）；
2. 当前 HEAD 精确匹配的 Git tag（`git describe --tags --exact-match`）；
3. 没有 tag 时使用 `0.0.0-dev+<12位短提交哈希>`；
4. 不在 Git 仓库中且没有显式版本时使用 `0.0.0-dev`。

`release --snapshot` 会在上述结果后追加 `-snapshot`；如果结果中已包含 `snapshot` 则不会重复追加。

### 配置示例

```yaml
metadata:
  package: github.com/example/my-service/internal/version
  version: Version
  commit: Commit
  branch: Branch
  buildTime: BuildTime
```

对应的 Go 包需要声明字符串变量：

```go
package version

var (
	Version   = "dev"
	Commit    = "unknown"
	Branch    = "unknown"
	BuildTime = "unknown"
)
```

如果变量声明在 `main` 包中，设置：

```yaml
metadata:
  package: main
```

### 行为说明

- `-X` 只能设置 `string` 类型变量，目标变量需要可被链接器修改（通常为包级变量，不可是常量）。
- 变量名可以自定义，例如 `version: AppVersion`，但必须与 Go 代码中的变量名一致。
- `metadata` 中不写某个字段（或写为空字符串）时会自动补齐默认值；`metadata.package` 为空时回退为 `main`，四个变量名默认分别为 `Version`、`Commit`、`Branch`、`BuildTime`。
- 生成的 `-X` 参数会与 `build.ldflags` 合并后一起传给 `go build -ldflags`。
- `BuildTime` 在每次构建目标时获取当前时间，因此不同目标或不同模块的构建时间可能略有差异。
- 启用编译缓存（`cache.enabled: true`）时，计算缓存指纹会将默认变量名 `BuildTime=` 的值归一化为占位符，避免仅因时间变化导致缓存失效；如果自定义了 `metadata.buildTime` 变量名，该变量值目前不会被归一化，可能导致每次构建都缓存未命中。
- 工作区 `--all-modules` 模式下所有模块共用同一份 `metadata` 配置，每个模块中的目标包都需要存在对应变量。

---

## 二、资源模板变量（package.filtering）

打包归档时，gomvn 可以对资源文件做文本占位符替换。默认使用 `@{{` 和 `}}` 作为起止标记，即 `@{{变量名}}` 形式（例如 `@{{project.name}}`）。

同一套构建期变量也用于展开资源路径与匹配模式：`package.resources[].source`、`target`、`includes`、`excludes` 以及 `package.include` / `package.exclude` 中的 `${变量名}` 会在打包时替换（固定使用 `${...}` 语法，不受 `filtering.enabled` 影响；未定义变量会报错）。例如 `includes: ["app-${profile.name}.ini"]` 在 `--profile dev` 时会打包 `app-dev.ini`。

### 生效条件

- **默认（未开启 `filtering`）自动替换已知构建变量**：即使 `package.filtering.enabled: false` 且 `resources[].filtering: false`，对 `package.include` 收集的文件和所有 `package.resources` 资源（包括应用配置文件）的文本内容中出现的所有当前生效构建变量——内置变量（如 `@{{project.name}}`、`@{{project.version}}`、`@{{profile.name}}`、`@{{build.goos}}`、`@{{build.goarch}}`）以及 `package.variables`、`profiles.variables`、所选 `profiles.<name>.variables` 合并后的自定义变量（如 `@{{service.port}}`）——都会按当前 `beginToken` / `endToken`（默认 `@{{` / `}}`）自动替换；只有未知占位符（如 `@{{DB_HOST}}`）保持原样且不报错，便于应用运行时自行处理。二进制资源（前 8192 字节包含 NUL）跳过自动替换。
- `package.filtering.enabled: true` 时，对 `package.include` 收集的文件以及所有 `package.resources` 资源启用完整文本变量替换（全部变量，使用 `beginToken` / `endToken`）；
- `package.filtering.enabled: false`（默认）时，单独为某条资源配置 `resources[].filtering: true` 也可以开启完整替换；
- 只要全局 `filtering.enabled: true`，资源无法通过 `filtering: false` 关闭，实际条件为 `resources[].filtering || filtering.enabled`；
- `filtering.beginToken` / `filtering.endToken` 默认分别为 `@{{` 和 `}}`；为空时回退到默认值，二者不能相同（加载配置时校验）。

### 内置变量

下表以默认占位符 `@{{变量名}}` 展示：

| 变量 | 值 | 说明 |
| --- | --- | --- |
| `@{{project.name}}` | 项目名 | 普通模式为 `project.name`（为空时自动检测）；工作区 `--all-modules` / `release` 模式下为模块归档标识 module slug |
| `@{{project.version}}` | 版本号 | 与 `metadata.version` 使用相同的版本号规则 |
| `@{{module.name}}` | 模块名 | 普通模式下与 `project.name` 相同；工作区模式下为 module slug |
| `@{{git.commit}}` | 12 位短提交哈希 | 工作区模式下取各模块目录的 Git 信息 |
| `@{{git.branch}}` | 当前分支名 | 工作区模式下取各模块目录的 Git 信息 |
| `@{{build.goos}}` | 目标操作系统 | 如 `linux`、`windows`、`darwin` |
| `@{{build.goarch}}` | 目标架构 | 如 `amd64`、`arm64` |
| `@{{go.version}}` | Go 工具链版本 | 如 `go1.27.3`，取自运行 gomvn 的 Go 运行时版本 |
| `@{{build.time}}` | 打包时间 | UTC 时间，RFC3339 格式 |
| `@{{profile.name}}` | 当前 profile 名称 | 来自 `--profile <name>`；未指定 profile 时为 `dev` |

### 普通模式与工作区模式差异

- **普通 `package`**：`project.name` 和 `module.name` 都是 `project.name`。
- **`package --all-modules` / `release`**：每个主模块按 module slug 打包，因此 `project.name` 和 `module.name` 都是该模块的 module slug。

module slug 生成规则：

1. 取模块 `Path`，把 `/` 替换为 `-` 并去掉首尾 `-`；
2. 非字母、数字、`-`、`_` 的字符替换为 `-`；
3. 追加 `-` 和 `sha256(Path + "\x00" + Dir)` 前 3 字节的十六进制值（6 位）。

例如模块路径 `example.com/acme/api` 的 slug 类似 `example-com-acme-api-177b8c`。

### 自定义变量与覆盖

自定义变量可以配置在 `package.variables` 和 `profiles` 中。

全局变量（所有环境生效）与分环境变量（仅指定 `--profile` 时生效）：

```yaml
package:
  variables:
    service.port: "8080"
profiles:
  variables:
    app.title: my-service
  dev:
    variables:
      deploy.profile: dev
      service.port: "8080"
  prod:
    variables:
      deploy.profile: prod
      service.port: "9090"
```

- 变量合并优先级（后者覆盖前者）：`package.variables` < `profiles.variables` < `profiles.<name>.variables`。
- `profiles.variables` 对所有运行生效（包括不传 `--profile`），适合放所有环境共用的键值；`profiles.<name>.variables` 只在 `gomvn --profile <name>` 时叠加，适合放不同环境的差异化键值。
- `profiles.variables` 是保留键，不能作为配置档名称使用。
- `package.variables`、`profiles.variables` 和 `profiles.<name>.variables` 的键和值都必须是字符串，建议用引号包住纯数字等值（如 `"8080"`）。
- 自定义变量中的键会**覆盖**同名的内置变量。
- 变量值中可以使用固定 `${变量名}` 语法引用其他内置变量或已合并的自定义变量，支持多层嵌套；构造变量表时会递归展开（不受 `filtering.beginToken` / `endToken` 影响）。例如 `"@BUILD_PROFILE@": "${profile.name}"` 最终值为当前 profile 名（`dev` / `prod` 等）。未定义的引用和循环引用会保留原样，不会报错；解析带循环检测和最大深度（256 层）保护，不会死循环，重复解析结果保持一致。
- 查找是精确匹配，区分大小写，不能使用表达式或函数。

嵌套变量示例：

```yaml
profiles:
  variables:
    "@BUILD_PROFILE@": "${profile.name}"
package:
  resources:
    - source: configs
      target: etc/app
```

应用配置文件 `configs/app.yaml` 内容为 `profiles.active : "@{{@BUILD_PROFILE@}}"` 时，即使未开启 `filtering`，打包后也会输出 `profiles.active : "dev"`（未指定 `--profile` 时 `profile.name` 为 `dev`）。若自定义了 `beginToken` / `endToken`，请按自定义标记书写应用配置中的占位符。

### 配置示例

`gomvn.yml`：

```yaml
package:
  output: dist
  formats: [tar.gz]
  resources:
    - source: configs
      target: etc/my-service
      includes: ["**/*.yaml", "**/*.yml"]
      # 未开启 filtering 时也会自动替换已知构建变量；
      # 如需对未定义变量报错（failOnMissing），可设 filtering: true。
  filtering:
    enabled: false
    failOnMissing: true
    beginToken: "@{{"
    endToken: "}}"
  variables:
    deploy.profile: prod
```

资源文件 `configs/app.yaml`：

```yaml
app:
  name: @{{project.name}}
  version: @{{project.version}}
  commit: @{{git.commit}}
  branch: @{{git.branch}}
  profile: @{{deploy.profile}}
  port: @{{service.port}}
  target: @{{build.goos}}/@{{build.goarch}}
  builtAt: @{{build.time}}
```

打包结果中的 `etc/my-service/app.yaml` 会被替换为实际值，例如：

```yaml
app:
  name: my-service
  version: 0.0.0-dev+29238151fefe
  commit: 29238151fefe
  branch: main
  profile: prod
  port: 8080
  target: linux/amd64
  builtAt: 2026-12-29T07:00:00Z
```

### 处理规则与注意事项

- 替换发生在打包时，并写入临时目录中的副本，不会修改项目源文件。
- 替换按文本方式处理资源文件；自动变量替换会跳过二进制文件；显式对二进制文件开启过滤可能损坏内容，应只为文本资源开启过滤。
- 开启 `filtering` 时，`filtering.failOnMissing: true` 遇到未定义变量会直接报错并终止打包，错误信息为 `unresolved variable "<名称>"`。
- `filtering.failOnMissing: false`（默认）时，未定义的 `@{{xxx}}` 会原样保留在输出文件中。
- 同一资源文件中的多个占位符都会替换；`beginToken`/`endToken` 默认是 `@{{` 和 `}}`，支持自定义但两者不能相同，例如可设置 `beginToken: "{{"`、`endToken: "}}"`，占位符写作 `{{project.name}}`。
- 工作区模式下 `build.time` 按模块/目标在打包时分别计算，不同归档中的时间可能略有不同。

### 配置路径与命令字段中的变量展开

除资源文件内容的占位符外，以下配置字段固定使用 `${变量名}` 语法，不使用 `filtering.beginToken` / `endToken`，未定义变量会直接报错：

| 字段 | 可用变量 | 展开时机 |
| --- | --- | --- |
| `project.main`、`package.output` | 基础变量 | 命令开始时；`package.output` 用于 `package`、`release`、`verify`、`clean` |
| `package.include`、`package.exclude`、`package.resources[].source/target/includes/excludes` | 按目标变量 | 打包时，每个目标/模块独立展开 |
| `package.name_template` | 按目标变量 | 打包/归档命名时 |
| `build.output`、`build.tags`、`build.ldflags` | 按目标变量 | 每个目标编译前 |
| `hooks.*.command`、`args`、`dir`、`env` 的值 | 基础变量 | 每次钩子执行前（`name`、`timeout` 不展开） |

- **基础变量**：`project.name`、`project.version`、`module.name`、`git.commit`、`git.branch`、`profile.name`、`go.version`、`build.time`，以及 `package.variables` / `profiles.*.variables` 合并后的自定义变量。基础变量不包含 `build.goos`、`build.goarch`，除非在 `package.variables` 中显式自定义同名变量。
- **按目标变量**：基础变量加上 `build.goos`、`build.goarch`。
- 工作区 `--all-modules` / `release` 模式下，`project.main`、`package.output`、`hooks.*` 在顶层的整体流程中按顶层项目的 `project.name` / `module.name` 展开；各模块的资源路径、匹配模式和 `name_template` 按模块的 `project.name`（module slug）展开。
- `project.main`、`package.output`、`build.output` 展开后必须是项目内相对路径，禁止绝对路径和 `..` 越界；`hooks.*.dir` 展开后同样执行越界与符号链接检查。
- 命令行参数（如 `--report`）不参与构建期变量展开，由调用方 shell 处理。

---

## 三、归档命名模板变量（package.name_template）

`package.name_template` 的完整说明见 [NAME_TEMPLATE.md](NAME_TEMPLATE.md)。

`package.name_template` 使用 Go `text/template` 语法，通过 `{{ .字段名 }}` 引用以下字段生成归档文件名：

| 字段 | 值 |
| --- | --- |
| `.ProjectName` | 配置的 `project.name` |
| `.Module` | 普通 `package` 为项目名；`package --all-modules` 和 `release` 为模块归档标识 module slug |
| `.ModuleSlug` | `.Module` 的别名 |
| `.ModulePath` | Go 模块路径，如 `github.com/example/my-service`（含 `/` 时需用 `replace` 替换） |
| `.Version` | 构建/发布版本号 |
| `.Os` / `.OS` | 目标操作系统，如 `linux` |
| `.Arch` | 目标架构，如 `amd64` |
| `.Format` | 归档格式，`tar.gz`、`zip` 或 `run` |
| `.Commit` | 12 位短提交哈希 |
| `.Branch` | Git 分支名 |
| `.GoVersion` | 运行 gomvn 的 Go 版本 |
| `.BuildTime` | 打包时间，UTC RFC3339 格式 |
| `.Profile` | 当前 `--profile` 名称；未指定 profile 时为 `dev` |
| `.Vars` | 全部构建期变量表，可用 `{{ index .Vars "变量名" }}` 访问 |

同时支持直接用 `${变量名}` 引用第二节的全部构建期变量（内置变量 + `package.variables` + profile 变量）：

```yaml
package:
  variables:
    deploy.channel: stable
  name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}_${deploy.channel}"
```

内置变量名：`project.name`、`project.version`、`module.name`、`git.commit`、`git.branch`、`build.goos`、`build.goarch`、`go.version`、`build.time`、`profile.name`（当前 `--profile` 名称，未指定时为 `dev`；也可用字段 `.Profile` 或 `{{ index .Vars "profile.name" }}`）。`${...}` 在 Go template 渲染之后替换；引用未定义变量会报错 `unresolved variable "<名称>"`。变量值仍需通过文件名安全校验（例如 `${build.time}` 含 `:`，不能直接用于 Windows 文件名）。

另外可以在 profile 中用 `package.name_template` 覆盖顶层命名模板，例如：

```yaml
profiles:
  prod:
    variables:
      deploy.channel: stable
    package:
      name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}_${deploy.channel}"
```

只有使用 `--profile prod` 时该模板生效；空字符串 `""` 表示恢复内置默认命名。

示例：

```yaml
package:
  name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
```

- 模板输出的基础名会自动追加当前归档格式扩展名（`.tar.gz` / `.zip` / `.run`）；如果输出已以该扩展名结尾，则不会重复追加。
- 可用函数：`replace old new s`、`lower s`、`upper s`、`trim s`。
- 字段作用、模板函数、文件名安全限制及重名规则详见 [CONFIGURATION.md 的产物命名章节](CONFIGURATION.md#产物命名)。
- 资源模板变量与命名模板使用同一套构建期变量；命名模板支持 `${变量名}` 占位符、Go template 字段以及 `{{ index .Vars "变量名" }}`。

---

## 四、构建进程环境变量

执行 `go build` 时，gomvn 会基于当前进程环境额外设置以下变量：

| 环境变量 | 值 | 说明 |
| --- | --- | --- |
| `GOOS` | 当前目标 OS | 来自目标矩阵或命令行 `--os` |
| `GOARCH` | 当前目标架构 | 来自目标矩阵或命令行 `--arch` |
| `CGO_ENABLED` | `0` 或 `1` | 来自 `build.cgo`，默认 `0` |

这些变量只作用于 `go build` 子进程，不会写入源码或模板。`build.goos` / `build.goarch` 模板变量的值与对应的目标 `GOOS` / `GOARCH` 一致。

---

## 五、常见问题

### 1. `metadata` 变量和资源模板变量有什么区别？

- `metadata` 变量通过 `-ldflags -X` 进入编译后的 Go 程序，需要在 Go 代码中声明变量并通过 `metadata.*` 指定包路径和变量名。
- 资源模板变量只替换打包进归档的资源文本文件中的 `@{{...}}` 占位符，不需要在 Go 代码中声明变量。

### 2. 为什么 `@{{project.version}}` 没有被替换？

依次检查：

1. 是否在执行 `package` 或 `release`（`build` 不打包资源，不会执行替换）；
2. 未开启 `filtering` 时，只能替换当前已定义的构建变量（内置变量 + `package.variables` / profiles 变量）；自定义变量需确保已配置并在当前 profile 下生效；
3. 资源是否为二进制文件（前 8192 字节包含 NUL 时，自动替换会跳过）；
4. 占位符拼写和大小写是否与内置变量一致；
5. `beginToken` / `endToken` 是否被修改而占位符仍使用 `@{{` / `}}`；
6. 如果开启了 `filtering` 且 `failOnMissing: true`，未定义变量会直接导致打包失败。

### 3. 如何自定义版本号？

使用命令行参数覆盖配置文件中的版本规则：

```bash
gomvn build --version 1.2.3
gomvn release --version 1.2.3
```

当前 `package` 命令不提供 `--version` 参数，版本号由 Git 信息自动确定；如需自定义版本号，请使用 `release --version`。

### 4. 工作区模式下为什么 `@{{project.name}}` 变成了带哈希的名字？

`package --all-modules` 和 `release` 按模块分别打包，使用 module slug 区分不同模块。普通 `gomvn package` 使用 `project.name`。

---

## 相关文档

- [配置说明](CONFIGURATION.md)
- [生命周期钩子](HOOKS.md)
- 仓库根目录的 `gomvn.example.yml`
