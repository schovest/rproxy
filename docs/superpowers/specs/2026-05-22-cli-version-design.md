# CLI 版本号显示功能设计

**日期**：2026-05-22
**作者**：协作设计（用户 + Claude）
**状态**：已批准，待实施

## 背景

`rproxy` 当前在 `cmd/rproxy/main.go:18` 已通过 ldflags 注入 `version` 变量（默认 `"dev"`），Desktop 和 Web UI 模式已经通过 `ui.NewApp(cfg, version, ...)` 把版本号传给前端展示。但**纯 CLI 模式（`!desktop` build tag）下用户无法查看版本号**——既没有 `version` 子命令，也没有 `--version` flag。

附带发现：Makefile 第 13 行 `LDFLAGS` 已注入 `-X main.commit=$(COMMIT)`，但 `cmd/rproxy/main.go` 里**没有声明 `commit` 变量**，注入实际无效；`buildDate` 完全未注入。

## 目标

为 `rproxy` 命令行新增三种查看版本号的入口，并修复构建元数据的注入缺口。

## 非目标

- 不修改 Desktop / Wails 路径（`cli_desktop.go`），它已经能拿到 version
- 不在 IPC / Web API 暴露版本（前端通过 `ui.NewApp` 已经有了）
- 不引入 `runtime/debug.ReadBuildInfo()` 作为 ldflags 缺失时的回退（保持简单）

## 用户接口

### 短版本（一行）

`rproxy --version`、`rproxy -v`、`rproxy --help` 顶部均输出：

```
rproxy version v1.1.2, build 5b43c08
```

### 详细版本（多行）

`rproxy version` 子命令输出：

```
rproxy v1.1.2
  Commit:     5b43c08
  Built:      2026-05-22T10:30:00Z
  Go version: go1.23.4
  OS/Arch:    linux/amd64
```

### 未注入 ldflags 时的回退

- `version` 默认值：`dev`
- `commit` 默认值：`unknown`
- `buildDate` 默认值：`unknown`
- `Go version`、`OS/Arch` 始终由 `runtime` 包提供，无回退需求

短版本输出形如 `rproxy version dev, build unknown`，详细版本相应字段为 `unknown`。

## 实施细节

### 1. `Makefile`（修改 line 10-13）

```makefile
# Build-time metadata
VERSION    ?= $(shell git describe --tags --dirty --always 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS    := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(BUILD_DATE)
```

`BUILD_DATE` 使用 `:=` 立即赋值，保证一次 `make allarch` 期间所有交叉编译产物共享同一时间戳。

所有现有 14 个交叉编译 target（`linux-amd64`、`windows-arm64-desktop-debug` 等）都引用 `$(LDFLAGS)`，自动继承新注入字段，**无需逐个修改**。

### 2. `cmd/rproxy/main.go`

- 新增包级变量：
  ```go
  var (
      configPath  string
      controlAddr string
      version     = "dev"
      commit      = "unknown"
      buildDate   = "unknown"
  )
  ```
- `init()` 中新增（在 `AddCommand` 之前）：
  ```go
  rootCmd.Version = formatShortVersion(version, commit)
  rootCmd.SetVersionTemplate("{{.Version}}\n")
  ```
  - 不覆盖模板时，cobra 默认输出 `rproxy version v1.1.2, build 5b43c08`（即在 `rootCmd.Version` 前加 `<Use> version `），会变成 `rproxy rproxy version ...`，重复。`SetVersionTemplate("{{.Version}}\n")` 直接输出原值
- `AddCommand` 列表新增 `versionCmd`

### 3. `cmd/rproxy/version.go`（新文件）

```go
package main

import (
    "fmt"
    "runtime"

    "github.com/spf13/cobra"
)

var versionCmd = &cobra.Command{
    Use:   "version",
    Short: "Show version information",
    Run: func(cmd *cobra.Command, args []string) {
        fmt.Println(formatLongVersion(
            version, commit, buildDate,
            runtime.Version(),
            runtime.GOOS+"/"+runtime.GOARCH,
        ))
    },
}

func formatShortVersion(version, commit string) string {
    return fmt.Sprintf("rproxy version %s, build %s", version, commit)
}

func formatLongVersion(version, commit, buildDate, goVersion, osArch string) string {
    return fmt.Sprintf(
        "rproxy %s\n  Commit:     %s\n  Built:      %s\n  Go version: %s\n  OS/Arch:    %s",
        version, commit, buildDate, goVersion, osArch,
    )
}
```

### 4. `cmd/rproxy/version_test.go`（新文件）

测试两个纯函数，避免启动 cobra 或 spawn 进程：

- `TestFormatShortVersion`：
  - 注入场景：`("v1.1.2", "5b43c08")` → `"rproxy version v1.1.2, build 5b43c08"`
  - 未注入场景：`("dev", "unknown")` → `"rproxy version dev, build unknown"`
- `TestFormatLongVersion`：
  - 验证输出包含 5 行
  - 验证字段顺序：`rproxy <ver>` → `Commit:` → `Built:` → `Go version:` → `OS/Arch:`
  - 验证缩进为两个空格

## 文件清单

| 文件 | 操作 |
|---|---|
| `Makefile` | 修改 line 10-13 |
| `cmd/rproxy/main.go` | 修改：新增 2 个变量、`init()` 中 3 行 |
| `cmd/rproxy/version.go` | 新建 |
| `cmd/rproxy/version_test.go` | 新建 |

## 风险与注意事项

1. **cobra 版本模板**：必须 `SetVersionTemplate("{{.Version}}\n")`，否则 `--version` 输出会包含 `rproxy` 前缀导致重复
2. **build tag 兼容性**：`version`、`commit`、`buildDate` 三个变量位于 `cmd/rproxy/main.go`，在 `desktop` 和 `!desktop` 两种 tag 下都被编译，无问题
3. **`date` 命令兼容性**：BSD `date`（macOS）与 GNU `date` 都支持 `-u +%Y-%m-%dT%H:%M:%SZ`，无兼容性问题
4. **测试运行**：`go test ./cmd/rproxy/` 即可触发（之前 `cmd/rproxy/` 无测试文件，这是首个）

## 验证

- `make build-server && ./build/rproxy --version` 输出 `rproxy version vX.Y.Z, build <hash>`
- `./build/rproxy version` 输出 5 行详细信息，所有字段非 `unknown`
- `./build/rproxy --help` 顶部出现版本号
- `go run ./cmd/rproxy version` 输出 `dev` + 三个 `unknown`
- `make test` 通过
