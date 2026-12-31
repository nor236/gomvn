# gomvn `package.name_template` 说明

本文档说明归档文件名模板 `package.name_template` 的完整语法、可用变量、可用函数、渲染流程及校验规则。实现位于 `internal/archivename/archivename.go`。

## 概述

`package.name_template` 用于自定义 `gomvn package`、`gomvn package --all-modules` 和 `gomvn release` 生成的归档文件名。

```yaml
package:
  output: dist
  name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
```

- 模板输出的是**归档基础名**，最终写入 `<package.output>/<渲染结果>.<format>`。
- 模板同时支持 Go `text/template` 语法（`{{ ... }}`）和构建期变量占位符 `${变量名}`，两者可混用。
- `name_template` 为空时使用内置默认命名。
- 渲染结果不允许包含目录分隔符，因此不能通过模板生成子目录。

## 默认命名

未配置 `package.name_template` 时：

- 普通 `gomvn package`：
  `<package.output>/<project.name>_<version>_<goos>_<goarch>.<format>`
- 工作区 `gomvn package --all-modules` / `gomvn release`：
  `<package.output>/<moduleSlug>_<version>_<goos>_<goarch>.<format>`

`moduleSlug` = 模块 `Path` 中的 `/` 替换为 `-` 并去掉首尾 `-`，非字母/数字/`-`/`_` 字符替换为 `-`，再追加 `-` 和 `sha256(Path + "\x00" + Dir)` 前 3 字节的十六进制值（6 位）。

## 渲染流程

1. **Go template 渲染**：若配置了 `name_template`，按 Go `text/template` 解析并执行模板。
2. **去除首尾空白**：对 Go template 输出执行 `TrimSpace`。
3. **`${变量名}` 替换**：从左到右扫描 `${` ... `}` 占位符，使用全部构建期变量（内置变量 + 自定义变量）替换。替换结果不会被再次解析；未定义变量直接报错。
4. **空值检查**：结果为空，或以 `.` 结尾时报错。
5. **追加格式扩展名**：自动追加当前归档格式扩展名（`.tar.gz`、`.zip` 或 `.run`）；如果结果已以该扩展名结尾，则不重复追加。
6. **文件名安全校验**：拒绝非法字符、路径分隔符等。
7. **重名检测**：同一次打包过程中，最终文件名（不区分大小写）不能重复。

说明：

- `name_template` 为空时跳过第 1、3 步，直接使用默认基础名。
- 配置加载时只校验 Go template 语法和字段引用（未知字段会报错）；`${变量名}` 的未定义检查发生在打包渲染时，因为自定义变量可能来自 `package.variables` 或 profile。

## Go template 字段

`name_template` 的 Go template 上下文提供以下字段：

| 字段 | 说明 |
| --- | --- |
| `.ProjectName` | 配置的 `project.name` |
| `.Module` | 普通 `package` 模式为项目名；`package --all-modules` 和 `release` 模式为模块归档标识 module slug |
| `.ModuleSlug` | `.Module` 的别名 |
| `.ModulePath` | Go 模块路径（如 `github.com/example/my-service`）；路径包含 `/`，用作文件名前需用 `replace` 替换 |
| `.Version` | 本次构建/发布版本号 |
| `.Os` / `.OS` | 目标操作系统，如 `linux`、`windows`、`darwin` |
| `.Arch` | 目标架构，如 `amd64`、`arm64` |
| `.Format` | 当前归档格式：`tar.gz`、`zip` 或 `run` |
| `.Commit` | 12 位短提交哈希 |
| `.Branch` | 当前 Git 分支名 |
| `.GoVersion` | 运行 gomvn 的 Go 版本，如 `go1.22.0` |
| `.BuildTime` | 打包时间，UTC RFC3339 格式 |
| `.Profile` | 当前 `--profile` 名称；未指定 profile 时为 `dev` |
| `.Vars` | 全部构建期变量表（`map[string]string`），可用 `{{ index .Vars "变量名" }}` 访问 |

注意：工作区模式下 `.ProjectName` 仍是配置的 `project.name`，而模块相关的 `.Module` / `.ModuleSlug` 为 module slug；对应的构建期变量 `project.name` / `module.name` 的值是 module slug（见下一节）。

## 构建期变量（`${变量名}`）

`${变量名}` 与资源文件内容替换使用同一套构建期变量（资源文件内容默认按 `@{{变量名}}` 占位符替换，见 [VARIABLES.md](VARIABLES.md)），包括内置变量以及 `package.variables`、`profiles.variables`、`profiles.<name>.variables` 合并后的自定义变量。

### 内置变量

| 变量名 | 值 | 对应字段 |
| --- | --- | --- |
| `${project.name}` | 项目名；工作区模式下为模块归档标识 module slug | 普通模式同 `.ProjectName` |
| `${project.version}` | 构建/发布版本号 | `.Version` |
| `${module.name}` | 模块名；普通模式等于 `project.name`，工作区模式为 module slug | `.Module` |
| `${git.commit}` | 12 位短提交哈希 | `.Commit` |
| `${git.branch}` | 当前 Git 分支名 | `.Branch` |
| `${build.goos}` | 当前目标操作系统，如 `linux` | `.Os` / `.OS` |
| `${build.goarch}` | 当前目标架构，如 `amd64` | `.Arch` |
| `${go.version}` | 运行 gomvn 的 Go 工具链版本，如 `go1.22.0` | `.GoVersion` |
| `${build.time}` | 打包时间，UTC RFC3339 格式 | `.BuildTime`（与 `${build.time}` 同一值） |
| `${profile.name}` | 当前 `--profile` 名称（如 `prod`）；未指定 profile 时为 `dev` | `.Profile` |

### 自定义变量

以下配置中的变量都会合并进构建期变量，可用于 `${变量名}` 及 `{{ index .Vars "变量名" }}`：

```yaml
package:
  variables:
    service.port: "8080"
profiles:
  variables:
    app.title: my-service
  dev:
    variables:
      deploy.channel: dev
  prod:
    variables:
      deploy.channel: stable
```

- 变量优先级（后者覆盖前者）：`package.variables` < `profiles.variables` < `profiles.<name>.variables`。
- 变量键名和值都必须是字符串；键名区分大小写，精确匹配，不支持表达式。变量值可以使用固定 `${变量名}` 引用其他内置或自定义变量（支持多层嵌套，构造变量表时递归展开并带循环检测；未定义或循环引用保留原样）。
- 未指定 `--profile` 时，应用 `package.variables` 与 `profiles.variables`，`${profile.name}` / `.Profile` 为 `dev`；指定 `--profile <name>` 时再叠加该 profile 的变量。

## 模板函数

除 Go `text/template` 内置函数（如 `index`、`printf`、`len`、`if`、`range` 等）外，额外提供：

| 函数 | 示例 | 说明 |
| --- | --- | --- |
| `replace` | `{{ replace "/" "-" .ModulePath }}` | 将字符串中的旧子串替换为新子串：`replace <old> <new> <s>` |
| `lower` | `{{ lower .ProjectName }}` | 转为小写 |
| `upper` | `{{ upper .Arch }}` | 转为大写 |
| `trim` | `{{ trim .Branch }}` | 去除首尾空白 |

## 变量引用方式

| 写法 | 示例 | 说明 |
| --- | --- | --- |
| Go template 字段 | `{{ .ProjectName }}` | 固定字段，见字段表 |
| Go template 变量表 | `{{ index .Vars "deploy.channel" }}` | 可访问全部构建期变量（内置 + 自定义）；访问不存在的 key 返回空字符串，不会报错 |
| `${变量名}` 占位符 | `${project.name}_${deploy.channel}` | 可访问全部构建期变量；未定义变量会报错 |

`${...}` 在 Go template 渲染之后替换，因此可以在同一模板中混用：

```yaml
package:
  name_template: '{{ lower .ProjectName }}_${project.version}_${build.goos}_${deploy.channel}'
```

## profile 覆盖

可以通过 profile 为不同环境配置不同的 `name_template`：

```yaml
package:
  name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
profiles:
  prod:
    variables:
      deploy.channel: stable
    package:
      name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}_${deploy.channel}"
```

- 只有执行 `gomvn --profile prod ...` 时，`profiles.prod.package.name_template` 才会覆盖顶层的 `package.name_template`；未指定该 profile 时使用顶层配置。
- 未配置 `profiles.<name>.package.name_template` 时保持顶层 `package.name_template` 不变。
- 显式配置空字符串 `""` 表示恢复内置默认命名。
- profile 覆盖的模板在应用 profile 后会重新执行 Go template 校验，非法模板会在命令开始时直接报错。

## 配置示例

### 基础命名

```yaml
package:
  name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
```

Linux amd64 上生成 `<project>_<version>_linux_amd64.tar.gz`。

### 使用当前 profile 名称

`${profile.name}`（或 `.Profile`、`{{ index .Vars "profile.name" }}`）不需要在 `profiles` 中配置变量，值是当前 `--profile` 的名称；未指定 profile 时为 `dev`：

```yaml
package:
  name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}_${profile.name}"
```

- `gomvn --profile prod package` 生成 `<project>_<version>_linux_amd64_prod.tar.gz`
- `gomvn package` 生成 `<project>_<version>_linux_amd64_dev.tar.gz`

### 使用 `${变量名}` 与自定义变量

```yaml
package:
  variables:
    deploy.channel: stable
  name_template: "${project.name}_${project.version}_${build.goos}_${build.goarch}_${deploy.channel}"
```

### 工作区多模块

```yaml
package:
  name_template: "{{ .Module }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
```

使用完整模块路径（需替换 `/`）：

```yaml
package:
  name_template: '{{ replace "/" "-" .ModulePath }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}'
```

### 自行控制扩展名

```yaml
package:
  name_template: "{{ .ProjectName }}.{{ .Format }}"
```

模板输出已以当前格式扩展名结尾时不会重复追加。

### 自定义基础名（自动补扩展名）

```yaml
package:
  name_template: "{{ .ProjectName }}-{{ .Version }}-{{ .Os }}-{{ .Arch }}"
```

模板输出的基础名之后会由 gomvn 自动补上 `.tar.gz`、`.zip` 或 `.run`。

## 规则与限制

### 格式扩展名

- 自动追加当前归档格式扩展名：`.tar.gz`、`.zip` 或 `.run`。
- 如果渲染结果已以 `.<format>` 结尾（区分大小写匹配当前格式），不会重复追加。
- 多格式打包时（例如同时生成 `tar.gz`、`zip` 和 `run`），模板通常应包含 `.Format` 或确保基础名唯一；否则会在追加扩展名后得到不同文件名（如 `app.tar.gz` / `app.zip` / `app.run`），不会重名。

### 文件名安全

渲染后的最终文件名不能：

- 为空；
- 以 `.` 结尾；
- 为 `.` 或 `..`；
- 包含路径分隔符 `/` 或 `\`（不能生成子目录）；
- 包含 `<`、`>`、`:`、`"`、`|`、`?`、`*`；
- 包含控制字符（`< 0x20` 或 `0x7f`）。

违反时打包失败，错误信息形如：

```text
invalid archive name "...": must not contain ...
```

注意：`${build.time}` / `.BuildTime` 的 RFC3339 值包含 `:`，不能直接用于 Windows 文件名；如需时间，应通过自定义变量提供已格式化的安全值。

### 文件名唯一性

同一次打包（`Namer` 实例）内，所有模块、目标平台、归档格式生成的最终文件名不能重复（不区分大小写比较）。重复时报错：

```text
duplicate archive name "<name>": package.name_template must produce a unique name for each module, target and format
```

常见原因：多目标时模板缺少 `.Os` / `.Arch`，或多模块时模板缺少 `.Module` / `.ModuleSlug` / `.ModulePath`。多格式场景下如果基础名相同，自动追加的 `.tar.gz`、`.zip` 与 `.run` 扩展名不同，通常不会冲突。

### `${变量名}` 替换规则

- 占位符语法固定为 `${变量名}`，不支持自定义起止标记；`package.filtering.beginToken` / `endToken` 只影响资源文件过滤，不影响 `name_template`。
- 变量名精确匹配、区分大小写，不支持空格、表达式或函数调用。
- 引用未定义变量直接报错：`package.name_template: unresolved variable "<名称>"`。
- 替换结果不会再次被当作 `${...}` 或 Go template 解析。
- 未闭合的 `${` 会原样保留在输出中。
- 替换发生在 Go template 渲染之后；变量值仍需通过文件名安全校验。

### 加载时校验

`Load` / 配置校验阶段调用 `archivename.ValidateTemplate`：

- 检查 Go template 语法是否合法；
- 使用示例数据执行模板，检测未知字段引用（如 `{{ .UnknownField }}`）；
- 不检查 `${变量名}` 是否存在（运行时渲染时检查）。

### 与 manifest / verify 的关系

- `release` 写入 `manifest.json` 的 `name` 和生成的 `checksums.txt` 使用自定义后的最终文件名。
- `gomvn verify` 按 manifest 中的文件名校验归档。

## 与相关概念的区别

- **资源过滤变量**（默认 `@{{...}}`，用于 `package.resources` / `include` 文本）：与 `name_template` 共享同一套构建期变量；资源文件支持通过 `package.filtering.beginToken` / `endToken` 自定义分隔符（默认 `@{{` / `}}`），而 `name_template` 固定为 `${...}`。
- **`metadata` 变量**：`metadata` 配置的是通过 `-ldflags -X` 注入 Go 程序的变量名；`name_template` 不直接读取 `-X` 变量，但版本、提交、分支、构建时间等值可通过 `project.version`、`git.commit`、`git.branch`、`build.time` 等构建期变量获得。
- **`build.output` / `package.output`**：`name_template` 只决定归档文件名，不改变输出目录。

## 常见错误

| 错误 | 原因与处理 |
| --- | --- |
| `package.name_template: template: ...` | Go template 语法错误或引用了未知字段 |
| `package.name_template: unresolved variable "xxx"` | `${xxx}` 变量未定义，检查内置变量名拼写，或确认 `package.variables` / profile 中已配置 |
| `invalid archive name ...: must not contain path separators` | 模板输出包含 `/` 或 `\`，替换 `.ModulePath` 中的 `/` 或去掉路径 |
| `invalid archive name ...: must not contain < > : " | ? *` | 模板输出包含 Windows 非法字符，例如未格式化的 `build.time` |
| `invalid archive name ...: must be a file name` | 输出为 `.` 或 `..` |
| `invalid archive name ...: must not end with a dot` | 输出以 `.` 结尾 |
| `package.name_template rendered an empty name` | 模板输出为空，例如条件分支未命中 |
| `duplicate archive name ...` | 同一次打包出现重名，模板中补充区分模块/目标/格式的变量 |

## 相关文档

- [配置说明](CONFIGURATION.md)
- [构建变量说明](VARIABLES.md)
- 仓库根目录的 `gomvn.example.yml`
