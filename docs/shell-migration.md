# internal/shell 迁移进度（V3）

> 设计源：[shell-design.md](shell-design.md)（FROZEN v3.0，未经用户授权不得修改）。
> 本文件只记录进度、偏差和遗留项，可以更新；不要在这里改设计。

状态：S1–S6 完成（2026-12-14）；S7 进行中：S7.0–S7.2 完成（2026-12-15），root 生产 10,896 行 / 24 文件，目标 ≤5,000 行 / 冻结目标 13 文件 + `harness_e2e.go`。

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

- [x] `settings.go` → `features/settings` + `wire_features.go`（S5b）。`e9fc1cef` / merge `f8664d78`
- [x] `quickopen` + `commandpalette` → `features/palette`。`9a1c8c19` / merge `5a48c0fb`
- [x] `search/{workspace,findreplace}` → `features/search`。同上
- [x] `dialogs/{document,export,files}` → `features/dialogs`。同上
- [x] `linkpreview` → `linkpeek`。同上
- [x] root `types.go`/`states.go`/`sidebar.go`/`document.go` → `app_types.go` + `wire_*.go`（S5b）。`5b261d1e` / merge `f8664d78`
- 验收：相关 feature 测试；build/vet；纯移动部分生产净增 ≤ 0

## S6 · App 瘦身与守卫

- [x] `app.go` 按窗口/菜单/输入/对话框等 concern 拆分。`ec9f0ec4` / merge `70426f58`
- [ ] root 生产 ≤ 5,000（owner 决策 C：延后，先完成文件拆分；当前 11,209）
- [x] `scripts/check-shell-packages.sh`（package name = dir、无空目录、目标树之外无包、
  禁止 `Page*`/`*host`/`*_adapter`）。`ac99e3b8` / merge `44f652c9`
- [x] `check-workbench.sh` → `check-window.sh`（S3 完成，`check-layering.sh` 已调用）
- [x] 全部 shell 定向测试 + guard 绿（定向失败均为 headless/环境基线；guard 全绿）
- [x] 更新本文件；**不修改 shell-design.md**
- [x] `contract.Frame` → `contract.ComponentFrame`（V3 命名项）

## S6 预算偏差（2026-12-14，待 owner 裁决）

S5b 后 root 生产行数 **11,209**，设计预算是 **≤5,000**，缺口约 **6,200 行**。
当前分布：

| 文件 | 行数 |
|---|---:|
| `app.go` | 3,194 |
| `wire_features.go` | 1,999 |
| `app_types.go` | 1,451 |
| `wire_hosts.go` | 1,007 |
| `session.go` | 779 |
| `view.go` | 488 |
| `render_overlays.go` | 489 |
| `wire_documents.go` | 372 |
| 其余 | ~1,430 |

继续压到 5k 需要把 App 私有状态/回调拆成 ports，属于行为/边界重构（S7 级），不是 S6 的
文件拆分。需 owner 选择：
- A. 接受修订预算（例如 root ≤10k），S6 只做文件拆分 + 守卫；
- B. 授权 S7 ports，继续向 5k 收敛；
- C. 先完成 S6 文件拆分，预算留待后续。

未获授权前不改变冻结设计中的 5k 预算。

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

## 后续

结构收敛之外的遗留项见 [shell-backlog.md](shell-backlog.md)。

## S7 · root 收口与通用 hover→弹窗（2026-12-15 启动）

> 提案已获 owner 批准（默认值：冻结预算不预先放宽、目标包超预算停下请示、
> hover 保留各 provider 现有策略值、root 文件对齐冻结目标树 + harness_e2e 例外、
> cluster 顺序 C1→C2→C3→C4）。

### S7.0 基线

- 生产计数口径：`internal/shell` 默认构建 Go 文件，排除 `*_test.go` 与 e2e 的
  `harness_e2e.go`；root **11,347 行 / 27 文件**（含 harness 为 11,618 / 28）。
- 目标 root 文件：`app.go`、`app_types.go`、`wire_hosts.go`、`wire_features.go`、
  `wire_documents.go`、`render.go`、`render_main.go`、`render_panel.go`、
  `render_overlays.go`、`render_chrome.go`、`input.go`、`menu.go`、`run.go`，
  外加设计允许的 `harness_e2e.go`。
- 当前 root 越界生产文件 15 个：`assistant.go`、`diagnostics_memory_diagnostics.go`、
  `dialogs.go`、`documents.go`、`editor.go`、`editor_ports.go`、`editor_text.go`、
  `links.go`、`previews.go`、`properties.go`、`search.go`、`session.go`、`vault.go`、
  `view.go`、`window.go`。
- 预算报告：`scripts/check-shell-budgets.sh`（当前 report 模式；S7.6 接入
  `check-architecture.sh` 强制模式）。当前只有 root 超预算（11,347 / 5,000），
  其余包均在冻结预算内；需要注意的近上限包：noteeditor 2,179/2,500（余 321）、
  sidebar 3,548/4,000（余 452）、properties 2,594/3,000（余 406）、overlay
  1,304/1,500（余 196）、layout 1,170/1,500（余 330）。
- 测试基线（S7.0 固化）：headless 环境下 shell/root/feature/e2e 既有失败沿用
  [shell-backlog.md](shell-backlog.md) 记录；每次阶段验收逐项比较，不新增失败。
- 死代码审计：`diagnostics_memory_diagnostics.go` 的 `Start`/`Log` 与 `app.go`
  `memoryDiagnosticsSnapshot` 无调用点，计划在 S7.2 删除（除非发现外部引用）。

### S7.1 通用 hover→弹窗框架 + link hover（完成，534bf067 + 后续预算修正）

- [x] `internal/ui/popup/hover.go`：通用 `HoverMachine` 生命周期（dwell / leave
  grace / card hover 取消 / quick-pass / mute / closing fade）、`HoverPolicy`
  （含 `WaitDwellOnRetarget` 与 `ExitDuration`）及 `HoverInput/HoverChange`；
  单测覆盖 lifecycle 与策略差异。
- [x] 通用触发桥 `internal/ui/popup/hover_bridge.go`：`HoverBridge`（文档
  range/point → `popup.Anchor`）、`AnchorResolver`、`HoverHost`；不依赖
  shell/App/linkpeek；App 字段命名为 `hoverBridge` / `hoverAnchor`。
- [x] `features/linkpeek` 改为 DocumentAnchor provider；`features/tabs` peek 改为
  Rect provider；保留各自现有 dwell/grace/mute/travel/snapshot 策略值（link
  450/220ms；tabs 700/220/110ms + mute）。两套独立生命状态机收敛为 1 套。
- [x] `internal/shell/links.go` 删除 `hoverWikiLink`/`hoverWikiLinkAt`/
  `previewAnchorNote`/`resolvePreviewAnchor`；App 只通过 `hoverBridge`/
  `hoverAnchor` 与 `linkPreview` 接线；noteeditor 提供
  `AnchorNote`/`PointerOffset`/`RangeRectFor` 小 helper。
- [x] 验收：`internal/ui/popup`、`linkpeek` 全绿；`tabs` 行为测试通过（完整
  包保留基线 2 个 parity 失败）；root 编译通过；root linkpreview 失败集与基线
  一致（headless timer/clock 基线）。root 生产 11,347 → 11,313（S7.1 单独）。

> 预算偏差记录：S7.1 曾把 `HoverBridge`/`AnchorResolver` 放 noteeditor（153 行）；
> 叠加 S7.2 迁入的 editor port/text adapter 后 noteeditor 达到 2,564 > 2,500，
> 因此把通用 hover bridge 下沉到 `internal/ui/popup`（通用 UI 层），noteeditor
> 只保留约 50 行 anchor/offset/range helper，最终 2,458 ≤ 2,500。未修改冻结设计预算。

### S7.2 低风险适配器归位（完成，7559b544）

- [x] `editor_ports.go` + `editor_text.go` + 对应测试 → `noteeditor`
  （`EditorTextProvider` 导出；root 调用点改用 `noteeditor.*`）。
- [x] 删除无调用的 `diagnostics_memory_diagnostics.go` 与
  `app.memoryDiagnosticsSnapshot`（全仓 grep 无引用）及对应无用 import。
- [x] 验收：build/vet/`check-architecture.sh` 绿；moved adapter tests 全过；
  noteeditor 失败集与基线 4 条一致；root 编译通过。
- [x] 行数：S7.2 单独 root 11,347 → 10,927（−420）；noteeditor 2,179 → 2,411；
      叠加 S7.1 通用 bridge 重排后最终 root 10,896 / noteeditor 2,458 /
      linkpeek 1,026。

### S7.3 Feature clusters

- [ ] C1 tabs / image / strip / preview → `features/tabs`、`features/viewer`
  （root 目标削减 1,200–1,800）。
- [ ] C2 sidebar / explorer / home / library / rename → `sidebar`、
  `features/explorer`、`features/vaulthome`、`features/properties`
  （root 目标削减 1,500–2,200；sidebar/properties 超预算即停）。
- [ ] C3 overlays / search / palette / dialogs / settings / agent / properties /
  preview wiring → 对应 feature + `overlay`（root 目标削减 1,000–1,500；
  overlay 余量仅 196）。
- [ ] C4 session / window / workspace / documents / pane / place → `window`
  （+ `noteeditor` 必要 adapter）（root 目标削减 1,500–2,200）。

### S7.4 渲染 adapter 收口与 root 文件树对齐

- [ ] 剩余 render 逻辑按 owner 归位，剩余 wiring 合并进冻结目标 13 文件；
- [ ] 复核 root 生产 ≤5,000 行；如果做不到，停下报告差额与取舍方案，
  不修改 `shell-design.md`。

### S7.5 守卫固化与验收

- [ ] `scripts/check-shell-budgets.sh --check` 接入 `scripts/check-architecture.sh`；
- [ ] 更新本文件与 `shell-backlog.md`（不修改冻结设计/哈希锁）；
- [ ] 全量 gate：build/vet、架构守卫、定向/基线测试、必要像素/e2e。
