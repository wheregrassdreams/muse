# internal/shell 迁移进度（V3）

> 设计源：[shell-design.md](shell-design.md)（FROZEN v3.0，未经用户授权不得修改）。
> 本文件只记录进度、偏差和遗留项，可以更新；不要在这里改设计。

状态：S1 完成；S2–S6 待执行（2026-12-14）。

## S1 · 冻结与守卫

- [x] `docs/shell-design.md` 落盘（FROZEN v3.0）
- [x] `docs/shell-design.sha256` 锁
- [x] `scripts/check-shell-design.sh`
- [x] `scripts/check-architecture.sh` 调用设计锁
- [ ] `scripts/check-shell-packages.sh`（S6）

## S2 · 词汇与 host 合并（纯移动）

- [ ] Page→Content：`layout.Page*`、`window/page_frame.go`、`PageBounds`、
  `render_page.go`、`page_test.go`、`InspectorTogglePageHeader`、`tabpeek/page.go`
- [ ] `titlebar` → `chrome`
- [ ] `overlay/host` → `overlay`
- [ ] `split` → `layout`
- [ ] `sidebarhost` + `features/sidebar` → `sidebar`（host + view 同包）
- [ ] `editor/surface` → `noteeditor`
- 验收：build/vet；相关包测试无新增失败；生产净增 ≤ 0

## S3 · window 合并

- [ ] `workbench` + `panes/workspace` + root `session.go` → `window/`
- [ ] chrome 的 App readers 归 root `wire_hosts.go`
- [ ] e2e harness 移出生产树（优先 `e2e/harness/`）
- [ ] window 接管 overlay/panes 的 host 组装
- 验收：window/定向 shell；e2e；生产净增 ≤ 0

## S4 · tabs 合并

- [ ] root `tabs.go` / `tabs_preview.go` + `tabsstate` + `features/tabstrip` + `features/tabpeek`
  → `features/tabs/`
- [ ] root `tabs_adapter.go` 删除；root 只调用 `features/tabs`
- [ ] projection 唯一快照；mutation 走 session + refresh
- 验收：tabs/workbench 定向测试；build/vet；生产净增 ≤ 0

## S5 · feature 合并

- [ ] `settings.go` → `features/settings` + `wire_features.go`
- [ ] `quickopen` + `commandpalette` → `features/palette`
- [ ] `search/{workspace,findreplace}` → `features/search`
- [ ] `dialogs/{document,export,files}` → `features/dialogs`
- [ ] `linkpreview` → `linkpeek`
- [ ] root `types.go`/`states.go`/`sidebar.go`/`document.go` → `app_types.go` + `wire_*.go`
- 验收：相关 feature 测试；build/vet；纯移动部分生产净增 ≤ 0

## S6 · App 瘦身与守卫

- [ ] `app.go` 按窗口/菜单/输入/对话框拆分
- [ ] root 生产 ≤ 5,000
- [ ] `scripts/check-shell-packages.sh`（package name = dir、无空目录、目标树之外无包、
  禁止 `Page*`/`*host`/`*_adapter`）
- [ ] `check-workbench.sh` 改名/并入 `check-window.sh`
- [ ] 全部 shell 定向测试 + guard 绿
- [ ] 更新本文件；**不修改 shell-design.md**

## 偏差记录

实现中发现设计不可行时，先写这里并等用户裁决；不要直接改设计。

| 日期 | 阶段 | 冲突/偏差 | 裁决 |
|---|---|---|---|
| — | — | — | — |
