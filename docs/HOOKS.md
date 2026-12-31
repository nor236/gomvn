# gomvn Hooks 配置说明

Hooks（生命周期钩子）用于在 `build`、`package`、`release` 流程的特定阶段前后执行外部命令，例如在编译 Go 代码前先在 `web` 目录构建前端资源。本文档说明 hooks 的配置字段、触发时机、变量展开、执行规则和常见问题。

## 快速示例：在 `web` 目录执行 `npm run build`

在 `gomvn.yml` 顶层配置 `hooks.preBuild`：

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

效果是在 `<项目根目录>/web` 下执行 `npm run build`，并附加环境变量 `NODE_ENV=production`。`gomvn build`、`gomvn package` 和 `gomvn release` 都会在开始编译前执行该钩子。

如果构建前还需要安装依赖，可以按顺序配置多个钩子：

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

`gomvn package` 既会编译 Go 代码也会打包，因此按完整生命周期执行：`preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage`。`preBuild` 在编译前执行，适合生成参与 Go 编译的产物（例如 `go:embed` 的前端资源）；`prePackage` 在编译完成后、打包前执行，适合准备只进入归档的资源：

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

注意：同时配置这两个阶段时，`gomvn package` 和 `gomvn release` 都会执行两次 `npm run build`。建议只配置实际需要的阶段，或确保重复执行是幂等的。更多说明见[常见问题](#常见问题)。

## 配置字段

`hooks` 是顶层配置，包含 6 个阶段键，每个阶段是一个钩子列表。每个钩子的字段如下：

| 字段 | 是否必填 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `name` | 否 | `hook-N` | 钩子名称，用于日志和错误信息；为空时按列表位置自动命名为 `hook-1`、`hook-2` 等；不参与变量展开 |
| `command` | 是 | 无 | 可执行文件名称或路径；支持 `${变量名}`；空值会在执行时报 `command is required` |
| `args` | 否 | `[]` | 传给命令的参数数组，每项作为独立参数传入，不做 shell 拆分；每项支持 `${变量名}` |
| `dir` | 否 | 项目根目录 | 工作目录，必须是项目根目录内的相对路径；支持 `${变量名}`，展开后重新校验；目录不存在时执行失败 |
| `env` | 否 | `{}` | 追加或覆盖的环境变量键值对，与当前进程环境合并；同名键覆盖，新键追加；每个值支持 `${变量名}` |
| `timeout` | 否 | 无超时 | 超时时间，Go duration 格式，如 `30s`、`2m`、`1h`；必须大于 0；不参与变量展开 |

执行前会检查：

- `command` 去除空白后不能为空；
- `dir` 不能是绝对路径，也不能通过 `..` 或符号链接越出项目根目录；
- `timeout` 必须是合法的正 duration。

以上字段校验发生在钩子即将执行时，而不是配置加载时；校验失败同样会终止当前命令。

## 可用阶段与触发时机

| 配置键 | 触发命令 | 执行时机 |
| --- | --- | --- |
| `preBuild` | `build`、`package`、`release` | 编译开始前 |
| `postBuild` | `build`、`package`、`release` | 编译成功后 |
| `prePackage` | `package`、`release` | `postBuild` 之后、打包开始前 |
| `postPackage` | `package`、`release` | 打包成功后（`release` 中在计算 SHA256 之后、写入 `manifest.json` 之前） |
| `preRelease` | `release` | 发布流程开始前（测试之前） |
| `postRelease` | `release` | 发布流程结束前（写入 `manifest.json` 之后） |

各命令的执行顺序：

- `gomvn build`：`preBuild` → 编译 → `postBuild`
- `gomvn package`：`preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage`
- `gomvn release`：`preRelease` → 测试（`test.enabled: true` 时）→ `preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → 计算制品 SHA256 → `postPackage` → 写入 `manifest.json`（启用时）→ `postRelease`

补充说明：

- 构建或测试失败时，后续阶段的钩子不会执行。例如编译失败不会执行 `postBuild`。
- `release` 中的 `preBuild` 在测试之后；如果测试本身依赖前端构建产物等生成文件，应把钩子配置在 `preRelease`。
- 每个阶段在单次命令中只执行一次，与构建目标数、Workspace 模块数无关。Workspace 的 `--all-modules` / `release` 模式下，钩子在整体流程外执行一次，而不是每个 Module 执行一次。

## 执行规则

### 不经过 shell

gomvn 直接执行 `command` 和 `args`，不会调用 shell。因此以下内容不会生效：

- `&&`、`||`、`;` 等命令连接符；
- `|` 管道、`>` / `<` 重定向；
- 通配符、命令替换、`$VAR` 环境变量展开。

需要多个步骤时，应拆成同一阶段的多个钩子，按列表顺序执行：

```yaml
hooks:
  preBuild:
    - name: step-one
      command: go
      args: [generate, ./...]
    - name: step-two
      command: golangci-lint
      args: [run]
```

确实需要 shell 特性时，可以显式调用 shell，并自行处理参数转义：

```yaml
hooks:
  preBuild:
    - name: build-web-and-copy
      command: cmd
      args: [/c, "npm --prefix web run build && xcopy /E /I /Y web\\dist webdist"]
```

Linux / macOS 对应使用 `command: sh`、`args: [-c, "..."]`。显式调用 shell 后，shell 语法由该 shell 解释，gomvn 不会额外处理。

### 日志与输出

- 钩子的 stdout / stderr 会原样输出到当前命令的输出流。
- 日志会记录 `running`（包含钩子名称和命令）、`completed` / `failed`（包含名称和耗时；失败时包含错误信息）。
- 节点流程日志中会显示 `running pre-build hooks`、`running post-build hooks` 等提示。
- 任一钩子失败会立即终止当前命令，错误信息格式为 `hook <名称> failed: ...`，并输出结构化错误日志。

### 超时、环境变量与工作目录

- `timeout` 到期时会取消子进程，钩子以失败结束，后续流程中止。
- `env` 会与当前进程环境合并：同名变量覆盖原值，新增变量追加到环境中。父进程已有的其他环境变量仍然可见。
- `dir` 在每次钩子执行时解析；使用 `${变量名}` 时先展开再校验越界和符号链接。
- 钩子不会修改 gomvn 的内存状态，也不能注册新的生命周期阶段。

### 与 Profile 的关系

`hooks` 只支持顶层配置，不会被 `profiles.<name>` 覆盖。不过 profile 合并后的变量会参与钩子字段的 `${变量名}` 展开，例如 `${profile.name}` 会得到当前 `--profile` 名称（未指定时为 `dev`）。

## 变量展开

钩子中的变量使用固定 `${变量名}` 语法（不受 `package.filtering.beginToken` / `endToken` 影响）。

会展开的字段：

- `command`
- `args` 的每一项
- `dir`
- `env` 的每个值

`name` 和 `timeout` 不展开。

可用变量为**基础构建期变量**，即：

- 内置变量：`project.name`、`project.version`、`module.name`、`git.commit`、`git.branch`、`profile.name`、`go.version`、`build.time`
- 自定义变量：`package.variables`、`profiles.variables`、所选 `profiles.<name>.variables` 合并后的全部变量（自定义值可覆盖同名内置变量）

钩子不在单个编译目标的上下文中执行，因此**不提供** `build.goos` / `build.goarch`；引用它们会报未定义变量，除非在 `package.variables` 中显式定义了同名变量。

展开在每次钩子执行前进行。引用未定义变量会直接报错并终止当前命令，错误信息包含字段位置。变量值中的嵌套 `${...}` 引用在构造变量表时已递归解析完成，钩子直接拿到最终值。

示例：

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

工作区 `--all-modules` / `release` 模式下，`dir` 相对于顶层项目（Workspace 根目录），变量也按顶层项目的 `project.name` / `module.name` 展开。

完整的变量名称、取值规则和优先级见 [VARIABLES.md](VARIABLES.md)。

## 常见问题

### 1. `gomvn package` 会执行哪些钩子阶段？

`package` 按 `preBuild` → 编译 → `postBuild` → `prePackage` → 打包 → `postPackage` 执行完整的 build 生命周期和 package 生命周期；不执行 `preRelease` / `postRelease`。生成参与 Go 编译的产物应放在 `preBuild`，只准备归档资源的步骤应放在 `prePackage`。

### 2. 为什么 `gomvn package` / `gomvn release` 中 `npm run build` 执行了两次？

同时配置了 `preBuild` 和 `prePackage`。两种命令都会先执行 `preBuild`，再在编译后执行 `prePackage`，因此两个阶段的钩子都会执行。只保留一个阶段，或确保前端构建脚本可重复执行。

### 3. Windows 下找不到 `npm` 怎么办？

Windows 上 npm 通常以 `npm.cmd` 提供。如果 `command: npm` 无法解析，可改为：

```yaml
command: npm.cmd
```

或者显式通过 `cmd` 调用：

```yaml
command: cmd
args: [/c, npm, run, build]
```

### 4. 为什么 `args` 中的 `&&`、管道或通配符不生效？

gomvn 不经过 shell 执行钩子，这些符号会被当作普通参数传给可执行程序。请将步骤拆分为多个钩子，或显式使用 `sh -c` / `cmd /c`。

### 5. 日志里的 `hook-1` 是什么？

未配置 `name` 时，钩子按当前列表位置自动命名：`hook-1`、`hook-2`……。建议为钩子设置可读的 `name`，便于在日志中定位。

### 6. 测试依赖前端构建产物，应该用哪个阶段？

`release` 中测试在 `preBuild` 之前执行。如果测试需要 `npm run build` 的产物，把构建钩子放在 `preRelease`。

### 7. 为什么在钩子里使用 `${build.goos}` 报未定义变量？

钩子不是按编译目标执行的，基础构建期变量不包含 `build.goos` / `build.goarch`。请改用固定值或在 `package.variables` 中自定义同名变量。

## 相关文档

- [配置说明](CONFIGURATION.md#hooks)
- [构建变量说明](VARIABLES.md)
- [归档命名模板变量](NAME_TEMPLATE.md)



## 钩子与命令生命周期绑定

- gomvn build：preBuild → 编译 → postBuild
- gomvn package：preBuild → 编译 → postBuild → prePackage → 打包 → postPackage
- gomvn release 保持完整流程：preRelease → 测试（开启时）→ preBuild → 编译 → postBuild → prePackage → 打包 → 计算 SHA256 → postPackage → 写 manifest → postRelease
