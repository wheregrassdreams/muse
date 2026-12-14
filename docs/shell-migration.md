# internal/shell 迁移进度

> 设计源：[shell-design.md](shell-design.md)（FROZEN，未经用户授权不得修改）。
> 本文件只记录进度、偏差和遗留项，可以更新；不要在这里改设计。

状态：S1 完成；S2–S6 待执行（2026-12-14）。

## S1 · 冻结与守卫

- [x] `docs/shell-design.md` 落盘（FROZEN v1.0）
- [x] `docs/shell-design.sha256` 锁
- [x] `scripts/check-shell-design.sh`
- [x] `scripts/check-architecture.sh` 调用设计锁
- [ ] `scripts/check-shell-packages.sh`（S6）

## S2 · host 合并（纯移动）

- [ ] `titlebar` → `chrome`
- [ ] `overlay/host` → `overlay`
- [ ] `split` → `layout`
- [ ] `panes/workspace` → `panes`（package `panes`）
- [ ] `editor/surface` → `noteeditor`（package `noteeditor`）
- [ ] 空壳目录清理
- 验收：build/vet；相关包测试无新增失败；生产净增 ≤ 0

## S3 · tabs 收口

- [ ] `tabsstate` + root `tabs.go` + `tabs_preview.go` → `tabs/`
- [ ] root 只留 `tabs_adapter.go`
- [ ] projection 唯一快照；mutation 走 session + refresh
- 验收：tabs/workbench 定向测试；build/vet；生产净增 ≤ 0

## S4 · window 收口

- [ ] root `session.go` + workbench `runtime.go` / `result_pump.go` / `workspace_lifecycle.go` → `window/`
- [ ] workbench 只做窗口组装
- 验收：window/workbench/定向 shell；e2e；生产净增 ≤ 0

## S5 · feature 收口

- [ ] `settings.go` → `features/settings` + `settings_adapter.go`
- [ ] `sidebar.go` → `sidebar_adapter.go` + feature 状态归位
- [ ] `types.go` 按 owner 拆
- [ ] `document.go` → `document_adapter.go`
- [ ] `features/dialogs/*` 目录/包名对齐
- 验收：相关 feature 测试；build/vet；纯移动部分生产净增 ≤ 0

## S6 · App 瘦身与守卫

- [ ] `app.go` 按窗口/菜单/输入/对话框拆分
- [ ] root 生产 ≤ 6,000
- [ ] `scripts/check-shell-packages.sh`（package name = dir、无空目录、目标树之外无包）
- [ ] 全部 shell 定向测试 + guard 绿
- [ ] 更新本文件；**不修改 shell-design.md**

## 偏差记录

实现中发现设计不可行时，先写这里并等用户裁决；不要直接改设计。

| 日期 | 阶段 | 冲突/偏差 | 裁决 |
|---|---|---|---|
| — | — | — | — |
