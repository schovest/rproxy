# CLI 版本号显示功能 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为 rproxy CLI 模式新增 `--version` flag、`version` 子命令、`--help` 顶部版本行；同时修补 Makefile 让 `commit` 真正生效并注入 `buildDate`。

**Architecture:** 在 `cmd/rproxy/main.go` 新增 `commit`、`buildDate` 两个 ldflags 接收变量；用纯函数 `formatShortVersion` / `formatLongVersion` 拼装输出（便于单元测试）；通过 cobra 的 `rootCmd.Version` + `SetVersionTemplate` 接管 `--version` 行为；新建 `versionCmd` 子命令输出五行详细信息。Makefile 端只改 `LDFLAGS` 变量定义一行，14 个交叉编译 target 自动继承。

**Tech Stack:** Go 1.23+, cobra CLI, 标准 `runtime` 包

---

## File Structure

| 文件 | 职责 |
|---|---|
| `Makefile` | 注入 `version` / `commit` / `buildDate` 到二进制 |
| `cmd/rproxy/main.go` | 接收 ldflags 变量；注册 cobra 版本模板与 versionCmd |
| `cmd/rproxy/version.go`（新） | `versionCmd` 定义；`formatShortVersion` / `formatLongVersion` 纯函数 |
| `cmd/rproxy/version_test.go`（新） | 两个纯函数的格式断言 |

---

## Pre-flight

- [ ] **Step 0: 确认所在 worktree**

按 CLAUDE.md 要求，本任务**必须在 git worktree 中进行**。开始任何代码改动前先确认：

Run: `git rev-parse --show-toplevel && git branch --show-current`

Expected: 输出路径包含 `.claude/worktrees/` 或类似隔离路径，且分支名**不是 `main`**。如果发现自己在 `main` 上，先调用 `superpowers:using-git-worktrees` skill 创建 worktree。

---

## Task 1: 新增 `formatShortVersion` 纯函数 + 测试

**Files:**
- Create: `cmd/rproxy/version.go`
- Create: `cmd/rproxy/version_test.go`

- [ ] **Step 1: 写失败测试**

创建 `cmd/rproxy/version_test.go`：

```go
package main

import "testing"

func TestFormatShortVersion(t *testing.T) {
	tests := []struct {
		name    string
		version string
		commit  string
		want    string
	}{
		{
			name:    "injected",
			version: "v1.1.2",
			commit:  "5b43c08",
			want:    "rproxy version v1.1.2, build 5b43c08",
		},
		{
			name:    "not injected",
			version: "dev",
			commit:  "unknown",
			want:    "rproxy version dev, build unknown",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatShortVersion(tt.version, tt.commit)
			if got != tt.want {
				t.Errorf("formatShortVersion(%q, %q) = %q, want %q",
					tt.version, tt.commit, got, tt.want)
			}
		})
	}
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `go test -count=1 -run TestFormatShortVersion ./cmd/rproxy/`

Expected: FAIL，编译错误 `undefined: formatShortVersion`

- [ ] **Step 3: 写最小实现**

创建 `cmd/rproxy/version.go`：

```go
package main

import "fmt"

func formatShortVersion(version, commit string) string {
	return fmt.Sprintf("rproxy version %s, build %s", version, commit)
}
```

- [ ] **Step 4: 运行测试验证通过**

Run: `go test -count=1 -run TestFormatShortVersion ./cmd/rproxy/`

Expected: PASS（两个子测试都通过）

- [ ] **Step 5: Commit**

```bash
git add cmd/rproxy/version.go cmd/rproxy/version_test.go
git commit -m "feat(cli): add formatShortVersion helper"
```

---

## Task 2: 新增 `formatLongVersion` 纯函数 + 测试

**Files:**
- Modify: `cmd/rproxy/version.go`
- Modify: `cmd/rproxy/version_test.go`

- [ ] **Step 1: 在 `version_test.go` 中追加失败测试**

在文件末尾追加：

```go
func TestFormatLongVersion(t *testing.T) {
	got := formatLongVersion(
		"v1.1.2",
		"5b43c08",
		"2026-05-22T10:30:00Z",
		"go1.23.4",
		"linux/amd64",
	)
	want := "rproxy v1.1.2\n" +
		"  Commit:     5b43c08\n" +
		"  Built:      2026-05-22T10:30:00Z\n" +
		"  Go version: go1.23.4\n" +
		"  OS/Arch:    linux/amd64"
	if got != want {
		t.Errorf("formatLongVersion output mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatLongVersionUnknown(t *testing.T) {
	got := formatLongVersion("dev", "unknown", "unknown", "go1.23.4", "linux/amd64")
	want := "rproxy dev\n" +
		"  Commit:     unknown\n" +
		"  Built:      unknown\n" +
		"  Go version: go1.23.4\n" +
		"  OS/Arch:    linux/amd64"
	if got != want {
		t.Errorf("formatLongVersion (unknown) output mismatch:\n got: %q\nwant: %q", got, want)
	}
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `go test -count=1 -run TestFormatLongVersion ./cmd/rproxy/`

Expected: FAIL，编译错误 `undefined: formatLongVersion`

- [ ] **Step 3: 在 `version.go` 中追加实现**

在文件末尾追加：

```go
func formatLongVersion(version, commit, buildDate, goVersion, osArch string) string {
	return fmt.Sprintf(
		"rproxy %s\n  Commit:     %s\n  Built:      %s\n  Go version: %s\n  OS/Arch:    %s",
		version, commit, buildDate, goVersion, osArch,
	)
}
```

- [ ] **Step 4: 运行测试验证通过**

Run: `go test -count=1 -run TestFormatLongVersion ./cmd/rproxy/`

Expected: PASS（两个测试都通过）

- [ ] **Step 5: Commit**

```bash
git add cmd/rproxy/version.go cmd/rproxy/version_test.go
git commit -m "feat(cli): add formatLongVersion helper"
```

---

## Task 3: 注册 `versionCmd` 子命令

**Files:**
- Modify: `cmd/rproxy/version.go`
- Modify: `cmd/rproxy/main.go:172` (AddCommand 行)

- [ ] **Step 1: 修改 `cmd/rproxy/version.go`，增加 cobra import 和 versionCmd**

在 `version.go` 文件顶部修改 import，并在文件中追加 `versionCmd` 定义。完整文件内容：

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

- [ ] **Step 2: 在 `cmd/rproxy/main.go` 中声明 `commit` 和 `buildDate` 变量**

修改 `cmd/rproxy/main.go:15-19` 的 var 块：

```go
var (
	configPath  string
	controlAddr string
	version     = "dev"
	commit      = "unknown"
	buildDate   = "unknown"
)
```

- [ ] **Step 3: 在 `init()` 中注册 versionCmd**

修改 `cmd/rproxy/main.go:172`，把：

```go
rootCmd.AddCommand(runCmd, addCmd, removeCmd, listCmd, statusCmd, updateCmd)
```

改为：

```go
rootCmd.AddCommand(runCmd, addCmd, removeCmd, listCmd, statusCmd, updateCmd, versionCmd)
```

- [ ] **Step 4: 编译验证**

Run: `go build -tags server -o /tmp/rproxy-test ./cmd/rproxy/ && /tmp/rproxy-test version`

Expected: 输出五行详细版本信息（version=dev、commit=unknown、buildDate=unknown，因为没用 Makefile），如：
```
rproxy dev
  Commit:     unknown
  Built:      unknown
  Go version: go1.23.x
  OS/Arch:    linux/amd64
```

- [ ] **Step 5: Commit**

```bash
git add cmd/rproxy/version.go cmd/rproxy/main.go
git commit -m "feat(cli): add 'version' subcommand"
```

---

## Task 4: 启用 `--version` flag 与 help 顶部版本行

**Files:**
- Modify: `cmd/rproxy/main.go:21-25` (rootCmd 定义)
- Modify: `cmd/rproxy/main.go:171-188` (init 函数)

- [ ] **Step 1: 在 `init()` 函数开头设置 `rootCmd.Version` 和模板**

修改 `cmd/rproxy/main.go` 的 `init()` 函数（line 171），在第一行 `rootCmd.AddCommand(...)` 之前插入两行：

```go
func init() {
	rootCmd.Version = formatShortVersion(version, commit)
	rootCmd.SetVersionTemplate("{{.Version}}\n")

	rootCmd.AddCommand(runCmd, addCmd, removeCmd, listCmd, statusCmd, updateCmd, versionCmd)
	// ... 后续不变
```

- [ ] **Step 2: 编译并验证 `--version`**

Run: `go build -tags server -o /tmp/rproxy-test ./cmd/rproxy/ && /tmp/rproxy-test --version`

Expected: `rproxy version dev, build unknown`

- [ ] **Step 3: 验证 `-v` short flag**

Run: `/tmp/rproxy-test -v`

Expected: 同上 `rproxy version dev, build unknown`

> 注：cobra 在 `rootCmd.Version` 非空时自动注册 `-v` / `--version`。如果发生 short flag 冲突（罕见，需要其他子命令也用 `-v`），cobra 会发出警告但仍能工作。

- [ ] **Step 4: 验证 `--help` 顶部出现版本**

Run: `/tmp/rproxy-test --help | head -3`

Expected: 输出包含 `rproxy version dev, build unknown` 或包含版本字段（cobra help 模板会在 Usage 行附近渲染 `Version` 字段）

> 如果 cobra 默认 help 模板没显示 Version 字段，需要额外调用 `SetHelpTemplate` 或 `SetUsageTemplate`。验证后如果发现 help 没显示版本，按下方 Step 4a 处理。

- [ ] **Step 4a (条件性): 如 help 未显示版本，自定义 usage 模板**

仅当 Step 4 验证失败时执行。在 `init()` 中追加：

```go
rootCmd.SetUsageTemplate(`{{.UseLine}}{{if .HasAvailableSubCommands}}

` + rootCmd.Version + `

{{end}}{{.UsageString}}`)
```

更稳妥的做法：在 `rootCmd.Long` 中嵌入版本字符串，因为 cobra 默认 help 模板会展示 `Long`：

```go
rootCmd = &cobra.Command{
	Use:               "rproxy",
	Short:             "A reverse proxy tool for TCP, UDP, HTTP, and WebSocket forwarding",
	Long:              formatShortVersion(version, commit) + "\n\nA reverse proxy tool for TCP, UDP, HTTP, and WebSocket forwarding.",
	CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
}
```

但 `rootCmd` 是 package 级变量初始化，那时 `version` / `commit` 还未注入完成（init 顺序）——所以要把 Long 的设置移到 `init()` 里：

```go
func init() {
	rootCmd.Long = formatShortVersion(version, commit) + "\n\nA reverse proxy tool for TCP, UDP, HTTP, and WebSocket forwarding."
	rootCmd.Version = formatShortVersion(version, commit)
	rootCmd.SetVersionTemplate("{{.Version}}\n")
	// ... AddCommand 等不变
}
```

再次运行 Step 4 验证 help 顶部能看到版本信息。

- [ ] **Step 5: 跑全套测试确保没破坏其它逻辑**

Run: `make test`

Expected: 全部测试通过（包括新增的 version 测试 + 现有所有测试）

- [ ] **Step 6: Commit**

```bash
git add cmd/rproxy/main.go
git commit -m "feat(cli): wire --version flag and help-header version line"
```

---

## Task 5: Makefile 注入 `buildDate`

**Files:**
- Modify: `Makefile:10-13`

- [ ] **Step 1: 修改 LDFLAGS 注入 buildDate**

把 `Makefile` 第 10-13 行：

```makefile
# Build-time metadata
VERSION  ?= $(shell git describe --tags --dirty --always 2>/dev/null || echo dev)
COMMIT   ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
LDFLAGS  := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)
```

改为：

```makefile
# Build-time metadata
VERSION    ?= $(shell git describe --tags --dirty --always 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS    := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(BUILD_DATE)
```

注意 `BUILD_DATE` 使用 `:=` 立即赋值，使一次 `make allarch` 中所有产物共享同一时间戳。

- [ ] **Step 2: 验证注入生效**

Run: `make build-server && ./build/rproxy --version && ./build/rproxy version`

Expected:
- `--version` 输出形如 `rproxy version v1.1.2-... , build <hash>`（VERSION 来自 git describe，commit 来自 git rev-parse）
- `version` 子命令输出 5 行，所有字段都不再是 `unknown`：
  ```
  rproxy v1.1.2-...
    Commit:     <7位hash>
    Built:      2026-05-22T...Z
    Go version: go1.23.x
    OS/Arch:    linux/amd64
  ```

> 如果 `build-frontend` 报错（npm 不可用），可以临时用 `mkdir -p internal/ui/frontend/dist && touch internal/ui/frontend/dist/index.html` 跳过。但需在验证完后清理。

- [ ] **Step 3: 验证交叉编译 target 也继承 LDFLAGS**

Run: `make build-server > /dev/null && go tool nm ./build/rproxy 2>/dev/null | grep -E 'main\.(version|commit|buildDate)' | head -3`

Expected: 输出包含三个符号 `main.version`、`main.commit`、`main.buildDate`，证明都被 ldflags 注入。

或更直接：

Run: `strings ./build/rproxy | grep -E '^(v1\.|unknown|2026-)' | head -10`

Expected: 能看到注入的 version 字符串和 build date。

- [ ] **Step 4: Commit**

```bash
git add Makefile
git commit -m "build: inject buildDate into LDFLAGS for version subcommand"
```

---

## Task 6: 最终全套验证

- [ ] **Step 1: 跑全部测试（含竞态检测）**

Run: `make test`

Expected: PASS

> 注：CLAUDE.md "Known Issues" 提到 `TestUpdateRule` 在 `-race` 下会失败，所以**不**跑 `make test-race`。

- [ ] **Step 2: 跑 vet**

Run: `make vet`

Expected: 无输出（无 vet 警告）

- [ ] **Step 3: 完整手测四种入口**

```bash
make build-server
./build/rproxy --version       # 短格式一行
./build/rproxy -v              # 同上
./build/rproxy version         # 详细五行
./build/rproxy --help | head -10   # help 顶部带版本
```

Expected: 四种调用都正确显示版本号。

- [ ] **Step 4: 验证 desktop tag 仍可编译（不破坏 Wails 模式）**

Run: `go build -tags desktop -o /tmp/rproxy-desktop-test ./cmd/rproxy/`

Expected: 编译通过（无 unused variable 等错误）。`commit` / `buildDate` 在 desktop tag 下虽然 versionCmd 也会被注册——这是 OK 的，desktop 模式启动后通常不会通过 CLI 调用 version，但功能依然可用。

- [ ] **Step 5: 准备 PR（不自动 push）**

如在 worktree 中，用 `git log --oneline main..HEAD` 查看本次所有 commit。让用户决定如何合并：rebase、merge 或 PR。

```bash
git log --oneline main..HEAD
```

Expected: 看到 5 个 commit（Task 1-5 各一个）。

---

## Self-Review

**1. Spec coverage check:**
- [✓] `rproxy --version` / `-v` → Task 4
- [✓] `rproxy version` 详细 → Task 3
- [✓] `--help` 顶部 → Task 4 Step 4 (+ 4a 兜底)
- [✓] 未注入时回退 → Task 1 / Task 2 测试覆盖
- [✓] Makefile 注入 `buildDate` → Task 5
- [✓] 14 个交叉编译 target 自动继承 → Task 5 Step 3 验证
- [✓] 不动 desktop / IPC / Web API → 未列入任何 task
- [✓] `cmd/rproxy/version_test.go` → Task 1+2

**2. Placeholder scan:** 无 TBD/TODO/`add appropriate ...`/`similar to Task N`。所有代码块完整。

**3. Type consistency:**
- `formatShortVersion(version, commit string) string` — Task 1 定义，Task 3 调用，Task 4 调用 ✓
- `formatLongVersion(version, commit, buildDate, goVersion, osArch string) string` — Task 2 定义，Task 3 调用 ✓
- 变量名 `commit` / `buildDate` — Task 3 Step 2 声明，Task 5 注入键名 `main.commit` / `main.buildDate` 匹配 ✓
