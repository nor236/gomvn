 设计一个**轻量级、配置驱动、面向企业研发团队的 Go 项目构建与发布工具**。

核心思路是：

- **借鉴 Maven**：项目生命周期、统一命令、依赖管理、构建配置、插件扩展。
- **借鉴 GoReleaser**：多平台交叉编译、版本管理、产物打包、校验和、发布。
- **保持 Go 原生**：底层直接调用 `go`、`git` 等工具，不重新实现 Go 编译器和依赖系统。

我建议 MVP 暂定名称为 `gobuild`。

## **一、产品定位**

**GoBuild：统一 Go 项目构建、测试、打包与发布工具。**

它解决的不是 Go 语言本身的编译问题，而是企业项目中重复、分散、不规范的工程化问题。

## **GoBuild 核心能力**

**项目配置**

统一构建描述、环境变量、构建参数

**生命周期**

初始化、编译、测试、打包、发布

**多平台构建**

Linux、Windows、macOS、AMD64、ARM64

**制品发布**

压缩包、校验和、版本信息、发布目录

**质量检查**

格式检查、静态检查、单元测试

**扩展能力**

自定义命令、构建钩子、插件预留

MVP 的原则：**常用功能开箱即用，复杂功能通过配置开启，不做重量级插件平台。**

## **二、MVP 功能边界**

我建议把 MVP 控制在 8 个核心模块，不要一开始就引入复杂的构建插件生态。

| 模块     | MVP 功能                                       | 优先级 |
| -------- | ---------------------------------------------- | ------ |
| 项目识别 | 自动识别 go.mod、项目名称、入口包              | P0     |
| 构建配置 | YAML 配置、默认值、环境变量                    | P0     |
| 生命周期 | validate、build、test、package、release、clean | P0     |
| 编译构建 | go build、CGO、ldflags、构建标签               | P0     |
| 交叉编译 | GOOS、GOARCH、多目标批量构建                   | P0     |
| 制品管理 | 二进制、配置文件、资源文件、压缩包             | P0     |
| 版本管理 | Git Tag、Commit、构建时间、版本注入            | P0     |
| 发布管理 | SHA256、manifest、release 目录                 | P0     |

### **1. 命令设计**

尽量做到类似 Maven 的使用体验。

```
# 初始化配置
gobuild init

# 检查配置和项目
gobuild validate

# 编译
gobuild build

# 单元测试
gobuild test

# 构建并打包
gobuild package

# 多平台构建
gobuild package --all

# 发布构建
gobuild release

# 清理
gobuild clean

# 查看项目信息
gobuild info

# 查看版本
gobuild version
```

核心命令语义：

| 命令       | 执行行为                                  |
| ---------- | ----------------------------------------- |
| `validate` | 检查 go.mod、配置、入口包、工具链         |
| `build`    | 执行 Go 编译，生成二进制                  |
| `test`     | 执行 go test                              |
| `package`  | 编译 + 整理资源 + 压缩打包                |
| `release`  | 版本解析 + 多平台构建 + 校验和 + 发布清单 |
| `clean`    | 清理构建目录                              |
| `info`     | 输出项目、Go 环境、版本信息               |

其中有一个关键设计：

**执行后置生命周期命令时，自动执行前置阶段。**

例如：

```
gobuild package
```

自动执行：

```
validate
   ↓
build
   ↓
package
   ↓
checksum
   ↓
manifest
```

这借鉴了 Maven 的生命周期机制，但不必复制 Maven 的几十个 Phase。Maven 的核心价值是阶段顺序与统一入口，而不是阶段数量。

Maven+1



### **2. 项目配置文件**

统一使用项目根目录的 `gobuild.yml`。

下面是建议的 MVP 配置：

```
# gobuild.yml
version: 1

project:
  name: my-service
  type: binary
  main: ./cmd/server

build:
  output: dist/bin
  goos:
    - linux
    - windows
  goarch:
    - amd64
    - arm64
  cgo: 0
  tags: []
  ldflags:
    - "-s -w"

test:
  enabled: true
  race: false
  coverage: false

package:
  output: dist
  formats:
    - tar.gz
    - zip
  include:
    - configs/**
    - scripts/**
    - README.md
  exclude:
    - "*.log"

release:
  enabled: true
  version: auto
  checksum: sha256
  manifest: true

metadata:
  version: main.version
  commit: main.commit
  buildTime: main.buildTime
```

设计原则：

- 默认自动读取 `go.mod` 的 module 信息。
- `project.name` 可以覆盖自动识别结果。
- 默认构建当前操作系统和架构。
- 不配置交叉编译时，不强制构建多个平台。
- 不需要的模块可以关闭。
- 所有构建参数最终转换为标准 Go 命令参数。

注意：`main.version` 等是待注入的 Go 变量路径，实际实现时要在配置中明确 Go 包路径与变量名称，不能直接假设所有项目都使用相同的变量。

## **三、构建生命周期设计**

我建议采用 6 个标准阶段：

## **GoBuild Lifecycle**

1. **Validate**

   项目结构、配置、Go 环境、入口包检查

2. **Build**

   依赖准备、编译、版本信息注入

3. **Test**

   单元测试、可选覆盖率和竞态检查

4. **Package**

   二进制、配置、脚本、资源文件整理和压缩

5. **Verify**

   制品检查、SHA256、Manifest 生成

6. **Release**

   生成最终发布目录、版本发布清单

这里有个细节：`test` 不应该被强制绑定到所有 `build` 操作。开发时用户可以快速编译，CI 发布时则默认执行测试。

推荐默认行为：

| 命令    | 执行阶段                                             |
| ------- | ---------------------------------------------------- |
| build   | Validate → Build                                     |
| test    | Validate → Test                                      |
| package | Validate → Build → Package → Verify                  |
| release | Validate → Test → Build → Package → Verify → Release |

`clean` 独立执行，不属于默认生命周期。

## **四、核心构建能力设计**

### **1. Go 编译器封装**

不重新造编译器，只封装 Go 官方工具链。

实际执行：

```
go build \
  -trimpath \
  -ldflags="-s -w -X main.version=1.0.0" \
  -o dist/bin/my-service \
  ./cmd/server
```

需要支持以下参数：

| 参数          | 作用                       |
| ------------- | -------------------------- |
| `main`        | 指定入口包                 |
| `output`      | 输出文件路径               |
| `GOOS`        | 目标操作系统               |
| `GOARCH`      | 目标 CPU 架构              |
| `CGO_ENABLED` | 是否启用 CGO               |
| `tags`        | 编译标签                   |
| `ldflags`     | 注入版本信息、去除调试符号 |
| `trimpath`    | 去除本地构建路径           |
| `buildmode`   | 编译模式，默认 exe         |

**重要：CGO 不应被简单理解为设置成 0 就能解决所有交叉编译问题。** CGO=1 时，目标平台还需要匹配的 C 编译器和系统库。MVP 可以支持 CGO 参数，但不承担 C/C++ 交叉工具链管理。

### **2. 多平台交叉编译**

默认支持常见目标：

| OS      | AMD64 | ARM64 |
| ------- | ----- | ----- |
| Linux   | 支持  | 支持  |
| Windows | 支持  | 支持  |
| macOS   | 支持  | 支持  |

执行：

```
gobuild package --all
```

输出：

```
dist/
├── bin/
│   ├── my-service_linux_amd64
│   ├── my-service_linux_arm64
│   ├── my-service_windows_amd64.exe
│   ├── my-service_windows_arm64.exe
│   ├── my-service_darwin_amd64
│   └── my-service_darwin_arm64
├── my-service_1.0.0_linux_amd64.tar.gz
├── my-service_1.0.0_linux_arm64.tar.gz
├── my-service_1.0.0_windows_amd64.zip
├── my-service_1.0.0_windows_arm64.zip
├── my-service_1.0.0_darwin_amd64.tar.gz
├── my-service_1.0.0_darwin_arm64.tar.gz
├── checksums.txt
└── manifest.json
```

Windows 使用 ZIP，Linux/macOS 默认使用 TAR.GZ。

建议借鉴 GoReleaser 的构建矩阵和产物组织方式，但 MVP 暂时不实现 Docker、多种 Linux 包管理器、Homebrew、GitHub Release 等发布渠道。GoReleaser 的本地构建、快照版本、归档、校验和流程值得参考。

GoReleaser+1



### **3. 版本管理**

版本信息建议分成四个维度：

| 信息      | 来源                 |
| --------- | -------------------- |
| Version   | Git Tag，或 snapshot |
| Commit    | Git Commit SHA       |
| Branch    | Git Branch           |
| BuildTime | 构建时间 UTC         |

Go 程序中统一约定：

```
package version

var (
    Version   = "dev"
    Commit    = "unknown"
    Branch    = "unknown"
    BuildTime = "unknown"
)
```

通过 `-ldflags -X` 注入：

```
go build \
  -ldflags="-X 'your-module/internal/version.Version=v1.0.0' \
            -X 'your-module/internal/version.Commit=abc123'"
```

支持：

```
gobuild release --snapshot
gobuild release --version 1.0.0
gobuild release
```

版本解析规则：

1. 显式指定 `--version` 优先。
2. 其次读取最近 Git Tag。
3. 没有 Tag 时生成 `0.0.0-dev+commit`。
4. Snapshot 模式不要求存在正式 Tag。
5. 正式发布时检查 Git 工作区状态，默认拒绝脏工作区。

### **4. 制品管理**

这是 MVP 非常重要的一部分。

除了二进制，还要支持：

- 配置文件复制。
- Shell 启动脚本。
- Windows 批处理脚本。
- README、LICENSE。
- 自定义资源目录。
- 排除不需要的文件。
- ZIP、TAR.GZ 两种格式。
- SHA256 校验文件。
- JSON 制品清单。

建议 Manifest：

```
{
  "project": "my-service",
  "version": "1.0.0",
  "commit": "abc123",
  "buildTime": "2026-12-24T01:00:00Z",
  "artifacts": [
    {
      "name": "my-service_1.0.0_linux_amd64.tar.gz",
      "os": "linux",
      "arch": "amd64",
      "format": "tar.gz",
      "sha256": "..."
    }
  ]
}
```

Manifest 是后续接入 CI/CD、制品仓库和部署系统的关键接口。

## **五、整体技术架构**

建议使用 Go 自身实现，保持轻量化，优先选择成熟的开源依赖。

**CLI Layer**

Cobra · 命令解析 · 参数处理 · 交互提示

**Application Layer**

Build Orchestrator · Lifecycle · Task Runner

**Project**

项目识别、配置解析

**Builder**

Go Build、交叉编译

**Packager**

文件整理、归档

**Release**

版本、校验和、Manifest

**Infrastructure Layer**

Go Toolchain · Git · Filesystem · Archive · Logger

### **推荐技术选型**

| 组件     | 选型                                                         | 用途            |
| -------- | ------------------------------------------------------------ | --------------- |
| CLI      | [Cobra](https://github.com/spf13/cobra?utm_source=chatgpt.com) | 命令行框架      |
| YAML     | [go-yaml](https://github.com/goccy/go-yaml?utm_source=chatgpt.com) | 配置解析        |
| 日志     | [zerolog](https://github.com/rs/zerolog?utm_source=chatgpt.com) | 结构化日志      |
| 终端输出 | [Lip Gloss](https://github.com/charmbracelet/lipgloss?utm_source=chatgpt.com) | 美化输出        |
| 文件匹配 | Go filepath                                                  | include/exclude |
| 压缩     | Go archive/zip、archive/tar                                  | 打包            |
| 校验     | Go crypto/sha256                                             | SHA256          |
| Git      | Go os/exec 调用 Git CLI                                      | 版本信息        |
| 编译     | Go os/exec 调用 Go CLI                                       | 构建            |

不建议 MVP 引入数据库、消息队列、远程构建服务或者独立插件运行时。

### **目录结构**

建议采用模块化单体，而不是过度拆分。

```
gobuild/
├── cmd/
│   └── gobuild/
│       └── main.go
├── internal/
│   ├── cli/
│   │   ├── root.go
│   │   ├── init.go
│   │   ├── build.go
│   │   ├── test.go
│   │   ├── package.go
│   │   ├── release.go
│   │   └── clean.go
│   ├── config/
│   │   ├── config.go
│   │   ├── loader.go
│   │   └── validator.go
│   ├── project/
│   │   ├── detect.go
│   │   └── metadata.go
│   ├── lifecycle/
│   │   ├── lifecycle.go
│   │   └── task.go
│   ├── builder/
│   │   ├── builder.go
│   │   ├── go.go
│   │   └── target.go
│   ├── packager/
│   │   ├── archive.go
│   │   └── files.go
│   ├── release/
│   │   ├── version.go
│   │   ├── checksum.go
│   │   └── manifest.go
│   ├── vcs/
│   │   └── git.go
│   └── runner/
│       └── command.go
├── examples/
├── docs/
├── go.mod
├── gobuild.yml
└── README.md
```

这里最重要的是 `lifecycle` 和 `builder` 分离：

- Lifecycle 决定执行顺序。
- Builder 负责具体编译。
- Packager 负责制品生成。
- Release 负责版本和发布清单。

未来需要支持自定义任务时，不必推翻现有结构。

## **六、MVP 暂时不做什么**

为了避免项目膨胀，我建议明确划分边界。

| 功能                  | MVP              | 后续版本              |
| --------------------- | ---------------- | --------------------- |
| Go Module 依赖管理    | 使用 Go 原生能力 | 依赖缓存优化          |
| 多平台交叉编译        | 实现             | 更多目标参数          |
| 多模块项目            | 单 Module        | Workspace / 多 Module |
| CGO                   | 基础参数支持     | 交叉工具链管理        |
| 压缩打包              | ZIP、TAR.GZ      | DEB、RPM              |
| Git 版本识别          | 实现             | 更多版本策略          |
| SHA256                | 实现             | 签名、SBOM            |
| 本地发布目录          | 实现             | 远程制品仓库          |
| Docker                | 不做             | 可选扩展              |
| GitHub/GitLab Release | 不做             | 可选扩展              |
| 插件系统              | 暂不实现         | 生命周期 Hook         |
| 增量构建缓存          | 不做             | 可选扩展              |
| 多项目并发编排        | 不做             | 后续支持              |

特别建议：**MVP 只支持单 Go Module，但代码结构预留多 Module 能力。** 不要一开始就做 Maven 那种复杂的 Reactor 和依赖拓扑。

## **七、关键工程设计要求**

有几个基础能力，我认为虽然不是显性功能，但第一版就应该设计好。

| 设计点     | 要求                                     |
| ---------- | ---------------------------------------- |
| 配置优先级 | CLI 参数 > 环境变量 > YAML > 默认值      |
| 错误处理   | 明确失败阶段、原始命令、错误输出         |
| 执行控制   | 支持 Ctrl+C 中断，正确清理子进程         |
| 并发构建   | 支持配置最大并发数，默认 2               |
| 输出隔离   | 每个 OS/ARCH 使用独立临时目录            |
| 文件安全   | 防止打包路径穿越和意外覆盖               |
| 日志       | 支持普通模式、Verbose 模式               |
| 构建可追溯 | 记录 Go 版本、Git Commit、构建参数       |
| 幂等性     | 相同配置重复执行不产生重复或脏制品       |
| 测试       | 配置、生命周期、编译、打包都有自动化测试 |

另外，我建议 MVP 就提供两个模式：

```
# 开发模式：快速编译
gobuild build

# CI 模式：严格校验和完整测试
gobuild release --snapshot
```

Snapshot 特别适合 CI 验证，不需要正式 Git Tag。GoReleaser 也采用了类似的本地快照发布思路。

GoReleaser+1



## **八、开发实施计划**

建议分成三个小版本，避免一次性开发过多。

**V0.1 基础构建**

第一优先级

目标：替代项目中零散的 Go Build Shell 脚本

- CLI 命令框架

- YAML 配置

- 项目自动识别

- Validate / Build / Test / Clean

- ldflags 版本注入

  **V0.2 工程打包**

  目标：实现完整的本地构建和多平台制品生成

- GOOS / GOARCH 矩阵

- 并发构建

- 文件资源收集

- ZIP / TAR.GZ

- SHA256

- Manifest

  **V0.3 发布管理**

  目标：具备 CI/CD 可使用的发布能力

- Git Tag 版本识别

- Snapshot 模式

- Release 生命周期

- 构建报告

- 构建结果验证

- 配置及命令文档

## **九、MVP 验收标准**

至少要通过以下实际场景：

1. 一个普通 Go 服务可以通过一条命令完成编译。
2. 一个项目可以同时构建 Linux、Windows、macOS 的 AMD64、ARM64 版本。
3. 可以自动注入版本号、Commit、构建时间。
4. 可以将配置文件、启动脚本和二进制一起打包。
5. 每个发布制品都能生成 SHA256 校验值。
6. 能够识别 Git Tag，并支持无 Tag 的 Snapshot 构建。
7. 任意一个平台编译失败，整个 Release 返回失败，并明确指出失败目标。
8. 能在 Linux、Windows、macOS 上运行 CLI（分别验证原生运行）。

## **十、我最终建议的产品形态**

# **GoBuild**

Lightweight Go Build & Release Tool

MVP

**一句话定位**

一个配置驱动、生命周期管理、多平台编译、标准化制品打包的轻量级 Go 工程构建工具。

**核心命令**

```
gobuild init
gobuild validate
gobuild build
gobuild test
gobuild package
gobuild release
gobuild clean
```

**核心技术原则**

- Go 原生工具链，不重复造轮子。
- Maven 式生命周期，不复制复杂插件体系。
- GoReleaser 式制品管理，不依赖外部发布平台。
- 单文件配置，开箱即用。
- 模块化设计，为后续扩展留出空间。

**我的一个额外建议：** 不要把它设计成单纯的 `go build` 命令包装器。它真正的价值应该是统一企业内部 Go 项目的构建标准，让不同团队的项目拥有一致的构建入口、版本规范、产物目录、校验机制和发布流程。

这也方便后续接入你正在规划的 AI Coding / Agentic SDLC 平台，让 Coding Agent 完成代码开发后，可以调用 GoBuild 执行标准化构建、测试和制品验证。

 
