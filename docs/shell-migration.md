# internal/shell 迁移进度（V3）

> 设计源：[shell-design.md](shell-design.md)（FROZEN v3.0，未经用户授权不得修改）。
> 本文件只记录进度、偏差和遗留项，可以更新；不要在这里改设计。

状态：S2/S3/S4/S5a 完成（2026-12-14）；S5b/S6 待执行。

## S1 · 冻结与守卫

- [x] `docs/shell-design.md` 落盘（FROZEN v3.0）
- [x] `docs/shell-design.sha256` 锁
- [x] `scripts/check-shell-design.sh`
- [x] `scripts/check-architecture.sh` 调用设计锁
- [x] `scripts/check-shell-packages.sh`（package name = dir、无空目录、目标树之外无包、
  禁止 `Page*`/`*host`/`*_adapter`）；已接入 `check-architecture.sh`

## S2 · 词汇与 host 合并（纯移动）

- [x] Page→Content：`layout.Page*`、`window/page_frame.go`、`PageBounds`、
  `render_page.go`、`page_test.go`、`InspectorTogglePageHeader`、`tabpeek/page.go`。`248212a8` / merge `b2ffd96b`
- [x] `titlebar` → `chrome`。`81244dbb` / merge `68b79659`
- [x] `overlay/host` → `overlay`。同上
- [x] `split` → `layout`。同上
- [x] `sidebarhost` + `features/sidebar` → `sidebar`（host + view 同包）。同上
- [x] `editor/surface` → `noteeditor`。同上
- 验收：build/vet；相关包测试无新增失败；生产净增 ≤ 0

## S3 · window 合并

- [x] `workbench` + `panes/workspace` + root `session.go` → `window/`。`f66dfcd9` / merge `ab4586c6`
- [x] chrome 的 App readers 归 root `wire_hosts.go`。同上
- [x] e2e harness 按设计例外保留为 `harness_e2e.go`（访问 App 私有装配，只在 e2e tag 编译）
- [x] window 接管 overlay/panes 的 host 组装。同上
- 验收：window/定向 shell；e2e；生产净增 ≤ 0

## S4 · tabs 合并

- [x] root `tabs.go` / `tabs_preview.go` + `tabsstate` + `features/tabstrip` + `features/tabpeek`
  → `features/tabs/`（controller/projection/strip/peek/preview；App 方法留在 root `wire_features.go`）
- [x] root 无 `tabs.go`/`tabs_preview.go`/`tabs_adapter.go`；root 只调用 `features/tabs`
- [x] projection 唯一快照；mutation 走 session + refresh
- 验收：tabs/workbench 定向测试；build/vet；生产净增 ≤ 0

## S5 · feature 合并

- [ ] `settings.go` → `features/settings` + `wire_features.go`（S5b）
- [x] `quickopen` + `commandpalette` → `features/palette`。`9a1c8c19` / merge `5a48c0fb`
- [x] `search/{workspace,findreplace}` → `features/search`。同上
- [x] `dialogs/{document,export,files}` → `features/dialogs`。同上
- [x] `linkpreview` → `linkpeek`。同上
- [ ] root `types.go`/`states.go`/`sidebar.go`/`document.go` → `app_types.go` + `wire_*.go`（S5b）
- 验收：相关 feature 测试；build/vet；纯移动部分生产净增 ≤ 0

## S6 · App 瘦身与守卫

- [ ] `app.go` 按窗口/菜单/输入/对话框拆分
- [ ] root 生产 ≤ 5,000
- [ ] `scripts/check-shell-packages.sh`（package name = dir、无空目录、目标树之外无包、
  禁止 `Page*`/`*host`/`*_adapter`）
- [x] `check-workbench.sh` → `check-window.sh`（S3 完成，`check-layering.sh` 已调用）
- [ ] 全部 shell 定向测试 + guard 绿
- [ ] 更新本文件；**不修改 shell-design.md**

## 排期（V3，相对估算，非承诺）

前提：每个阶段独立 commit；验收 gate 绿才进下一阶段；纯移动阶段生产净增 ≤ 0；
不并发跑全量 `go test ./...`。

| 阶段 | 内容 | 依赖 | 相对工作量 | 建议并行 |
|---|---|---|---|---|
| S1 | 冻结设计 + 锁 + 守卫 | — | 已完成 | — |
| S2a | Page→Content 词汇清洗 | S1 | 0.5–1 天 | 与 S2b 并行 |
| S2b | host 合并（chrome/overlay/split/sidebar/noteeditor） | S1 | 1–2 天 | 与 S2a 并行 |
| S3 | window 合并（workbench + panes + session） | S2 | 2–3 天 | 与 S5a 并行 |
| S5a | palette / dialogs / search / linkpeek 合并 | S2 | 1–2 天 | 与 S3 并行 |
| S4 | tabs 合并（root tabs + tabsstate + tabstrip + tabpeek） | S3 | 2–3 天 | S3 后 |
| S5b | settings / types / sidebar wiring 收口 | S3 | 1–2 天 | 与 S4 并行 |
| S6 | App 瘦身 + check-shell-packages | S3/S4/S5 | 2–4 天 | 最后 |

总量：约 **10–16 工程师日**；一个熟悉 shell 的人约 **2–3 周**，2–3 个并行 agent
约 **1–1.5 周**（含冲突解决与验收）。建议预留 20–30% 缓冲。

### 建议波次

- **Wave 1（S2）**：S2a 与 S2b 并行。
  - S2a 独占：`layout/page.go`、`workbench/page_frame.go`、`render_page.go`、`page_test.go`、
    `tabpeek/page.go`、`composer.go` 的 Page 引用。
  - S2b 独占：`chrome/`、`titlebar/`、`overlay/`、`split/`、`sidebar/` + `features/sidebar`、
    `editor/surface`、host 相关的 root view/wire。
  - 合并顺序：S2a → S2b；小冲突由 S2b 解。
- **Wave 2（S3 + S5a）**：S3 与 S5a 并行，文件所有权：
  - S3：`workbench/`、`panes/workspace/`、root `session.go`、`wire_hosts.go`、`window/`。
  - S5a：`features/palette/`、`features/dialogs/`、`features/search/`、`features/linkpeek/`、
    `wire_features.go` 的对应段。
  - 不要同时改 `app.go`；S3 只改 session 相关片段，S5a 不动 app.go。
- **Wave 3（S4 + S5b）**：S3 合并后，S4 与 S5b 并行。
  - S4 独占：`tabsstate/`、root `tabs*.go`、`features/tabstrip/`、`features/tabpeek/`、
    `features/tabs/`。
  - S5b 独占：`settings.go`、`types.go`、`app_types.go`、root sidebar wiring。
- **Wave 4（S6）**：S3/S4/S5 合并后，App 拆分 + 命名守卫 + 最终验收。

### 每阶段 gate

1. `CGO_ENABLED=0 go build ./...`、`go vet` 绿；
2. 目标包测试与基线逐项一致（新增失败 0）；
3. 纯移动阶段生产净增 ≤ 0；
4. `check-architecture.sh` / `check-shell-design.sh` 绿（S6 后加 `check-shell-packages.sh`）；
5. S3/S4 跑 e2e；涉及视觉的阶段跑 `tools/shots` 对比。

## 偏差记录

实现中发现设计不可行时，先写这里并等用户裁决；不要直接改设计。

| 日期 | 阶段 | 冲突/偏差 | 裁决 |
|---|---|---|---|
| — | — | — | — |
