# internal/shell 后续 backlog

> 这不是设计文档；设计见 [shell-design.md](shell-design.md)（FROZEN v3.0）。
> 本文件只记录 S1–S6 之后**不属于结构收敛**的遗留项，避免它们和包边界工作混在一起。

## 1. Root ≤5k（S7 ports）

- 现状：root 生产 **11,374 行**；设计预算是 ≤5,000。
- Owner 决策 C（2026-12-14）：先完成文件拆分，预算延后。
- 继续压到 5k 需要把 App 私有状态/回调拆成 ports，让 feature controller 独立；属于行为/边界重构。
- 建议：只在出现真实维护痛点时做；先选一个 cluster（sidebar 或 document）做 spike，测 LOC/测试/风险后再推广。

## 2. E2E 基线失败（3）

在 `GOWORK=... sh tools/headless/test.sh -tags=e2e -count=1 -p 1 ./e2e/...` 下：

- `TestE2ETabCloseButtonClosesTab`：`关闭 beta` 的 close 点击被遮挡/无命中。
- `TestE2ETabDragReorders`：tab 拖放后顺序不变。
- `TestE2ETableCmdEnterAddsRow`：Cmd+Enter 后 frontmatter 仍在，行数断言失败。

已在基线 `cd5710c2` 的独立 worktree 复跑，**同样 3 条失败**；不是 S4/S5b/S6 引入。
下一步应单独 triage：是 retained 命中/几何问题，还是测试对 frontmatter 的旧假设。

## 3. 包级/像素基线失败

- `features/tabs`：`TestTabstripPixelParity`、`TestTabstripParityNegativeControl`（本机字体/渲染 golden 差异）。
- `features/settings`：`TestSettingsBarOnlyWhileScrolling`（与基线同名同报错）。
- root `internal/shell`：headless 环境下 autosave/tab preview/多窗口等既有失败；与重构前基线逐项一致。

## 4. 工具限制

见 [tools/refactor/README.md](../tools/refactor/README.md) 的 KNOWN ISSUES：

- `move-pkg.sh` 仍拒绝已存在目标；合并用 `merge-pkg.sh`。
- `merge-pkg.sh` 不支持子包/非 Go 文件；同名合并是语法级。
- `rename-driver` 要求代码可 type-check；batch list 路径不能含 `:`。
- `gorename` 不可靠，不要用。

## 5. 验收提醒

- 结构改动：`build` + `vet` + `check-architecture.sh`（含 shell-packages/design lock）必须绿。
- 视觉/行为改动：再跑 e2e 或 `tools/shots`；不要把基线失败当成本次回归。
