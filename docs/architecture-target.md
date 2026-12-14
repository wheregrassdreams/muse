# 目标架构：分层模块化单体（2026-12-11）

本文是 tarn 的目标架构与迁移排期，取代“按 feature 散包”的默认生长方式。
原则：**先分层，再分用例；feature 是视图，不是边界。**

## 1. 为什么改

迁移前 `internal/app` 根包 + 22 个 feature 子包一度能工作，但边界是“按功能”长的：

- `App` 约 179 个字段，窗口/标签/文档/预览/搜索的状态都挂在同一个对象上；
- feature 子包混合了 state、use case、view、平台适配，跨 feature 只能互相 import；
- tabs 之类功能被拆成“根 host + 子包 view”，没有一个稳定的应用层；
- 新增多 pane 时，`activePane`、单 pane 快捷路径会把假设扩散到 UI。

目标不是“更小的包”，而是**依赖方向稳定、状态归属唯一、视图可替换**。

## 2. 分层

```text
┌─────────────────────────────────────────────────────────────┐
│ internal/boot            composition root（唯一知道全部实现） │
├─────────────────────────────────────────────────────────────┤
│ internal/shell           App / 窗口 / 菜单 / feature views   │
│   features/*             只画、只发 typed intent              │
│   editor/*               编辑器视图适配                       │
├─────────────────────────────────────────────────────────────┤
│ internal/application     用例服务 + 窄端口（不 import MyGo）  │
│   window/ documents/ library/ preview/ search/ ports          │
├─────────────────────────────────────────────────────────────┤
│ internal/core            纯状态与规则（不 import UI/平台）     │
│   workspace/                                                 │
├─────────────────────────────────────────────────────────────┤
│ document/ vault/ search/ platform/   公共领域与适配器         │
└─────────────────────────────────────────────────────────────┘
```

- **core**：标签、窗格、布局树、历史、Place、策略（如 `MaxPanes`）。纯 Go，不碰文件、不碰 MyGo。
- **application**：用例。打开/保存/关闭文档、切换标签、前进后退、查询、预览。定义端口，不实现平台。
- **shell**：把 application 的用例接到 MyGo 视图与输入；feature 包只保留 view/geometry/motion 和 typed intent。
- **editor**：文本引擎（源码 ↔ 渲染）与编辑器视图最终分开；只有 shell/editor 可以 import shell。
- **boot**：唯一装配所有具体实现的地方。

## 3. 依赖规则

| 层 | 可以 import | 禁止 import |
|---|---|---|
| 公共包（document/vault/search/platform/config/i18n/events/workspace/typography/markdown/cache/agent） | 彼此、标准库 | `internal/*` |
| `platform` | 公共领域、标准库、系统库 | `internal/*`（后续用端口外移重边） |
| `internal/core` | 公共领域、标准库 | `internal/ui`、`internal/shell`、`internal/application`、MyGo |
| `internal/application` | `internal/core`、公共领域、标准库 | MyGo、`internal/ui`、`internal/shell`、`internal/editor` |
| `internal/ui` | MyGo、`document/types`（仅类型） | `internal/application`、`internal/shell`、`internal/core` |
| `internal/shell` | application、core、ui、editor、公共领域 | 反向被上述层 import |
| `internal/editor` | 公共领域、ui（视图层）、标准库 | `internal/shell`、`internal/application` |
| `internal/boot` | 全部 | — |
| `e2e` | 公共包、`internal/shell` 的 e2e harness | 生产内部实现 |

`scripts/check-architecture.sh` 最终用 `go list -deps` 强制这些边；本阶段先落规则和 core 移动。

## 4. 多 pane：现在支持，产品单 pane

未来产品会做多 pane，但当前 UI 只展示一个 pane。架构必须**先支持 N pane**：

- `core/workspace.Tab` 永远持有 `LayoutNode` 树（leaf/split），不引入“单 pane”字段；
- `application/window` 提供 `SplitPane/ClosePane/FocusPane` 用例，策略由 `Policy{MaxPanes int}` 控制；
- 当前 `Policy.MaxPanes = 1`：Split 返回 typed `ErrPaneLimit`，UI 不显示分屏入口；
- 所有 pane 操作以 `PaneID` 为参数，禁止用 `activePane` 代替目标 pane；
- 多 pane 的布局/几何/持久化测试保留；产品级单 pane 只影响命令可见性与策略，不影响 core/application 的形态；
- 打开第二个 pane 时只需要把 `MaxPanes` 调大并接上视图，不改 core/application 的接口。

## 5. 目标目录

```text
document/ vault/ search/ platform/ config/ i18n/ events/ workspace/
typography/ markdown/ cache/ agent/            # 公共领域 + 适配器 + 共享模型
internal/
  core/
    workspace/        # Tab/Pane/Layout/History/Place/Policy
  application/
    window/           # WindowService: 标签/窗格/历史/Place/recents
    documents/        # DocumentService: 打开/保存/关闭/改名/恢复
    library/          # 集合/查询投影
    preview/          # preview/peek/viewer 编排
    search/           # 查询会话
    ports/            # 跨用例的窄接口（可选）
  ui/                 # design system（MyGo）
  shell/              # App/窗口/菜单
    workbench/        # 窗口框架：布局/宿主/结果泵（package workbench）
    features/         # sidebar/tabs/... 仅视图
    editor/           # 编辑器视图适配
  editor/             # 文本引擎（逐步从 shell/editor 分离）
  boot/               # composition root
  testutil/
e2e/
```

`internal/app` 与 `internal/app/<feature>` 已分别并入 `internal/shell`（App 根包 + `shell/workbench`）与 `internal/shell/features/<feature>`；P6.4 之后旧路径不再存在。

## 5.1 适配层要薄

适配层（`internal/shell`、`internal/shell/workbench`、`internal/shell/editor`、平台回调）只做四件事：

1. **类型映射**：application 的 typed action/结果 ↔ MyGo 事件/视图模型；
2. **输入路由**：把点击、键盘、滚轮、窗口事件翻译成 application 用例调用；
3. **调度**：`onMain`、`invalidate`、异步结果回到窗口；
4. **投影**：把用例结果装进 view model，不在这里做业务判断。

禁止：

- 适配层持有业务状态副本（窗口/标签/文档的真相在 core/application）；
- 在适配层写保存/恢复/关闭/重命名策略；
- 解析 frontmatter、路径、属性或做领域校验；
- 重复 application 已经做过的分支；
- 为“方便”在 adapter 新增 public API 或 App 字段。

验收时看两点：**功能/外观不变**；**adapter 的 diff 只包含映射/路由/调度/投影**。如果一段逻辑能在 application 单测里测，就不应留在 adapter。

## 6. 排期

每个阶段都可独立构建、可回滚；不合并“搬家”和“改逻辑”。

### P6.0 架构基线（本次）
- 落本文 + 更新 `docs/reorg-plan.md` 排期；
- `internal/workspace` → `internal/core/workspace`（纯移动）；
- `scripts/check-architecture.sh` 增加分层规则骨架（先检查 core 不 import UI/MyGo、application 不 import UI/MyGo）。
- 验收：`go build ./...`、`go vet ./...`、workspace 包测试、`check-architecture.sh` 绿。

### P6.1 WindowService（多 pane 预留）— 已完成
- `internal/application/window`：`Session`（ID/Tab/Pane/History/Primary）、`Service`（Focus/Activate/Split/ClosePane/PaneCount）、`Policy{MaxPanes:1}` + `ErrPaneLimit`；
- `internal/core/workspace.SplitLeaf` 提供布局拆分；
- `internal/shell.windowSession` 只保留 `win/workbench`，逻辑状态委托 `window.Session`；辅助窗口的 activate/focus 走 service；
- Place 由 `History` 条目持有；recents 保持 workspace 级（per-window 复制无意义）；
- 验收：window/core 单测、定向 app、e2e 11/11、layering 绿。

### P6.2 DocumentService — 已完成
- `internal/application/documents` 提供 UI 侧只读门面：`Open/Editable/Drafts/History/ReadHistory`；
- Save/SaveAs/Autosave/Recover/Conflict 的业务已在 `document.SessionWorkflows`（公共 document 模块的 application 逻辑；editor/surface 也复用它，故不搬进 internal，避免 editor→application 反向依赖）；
- App 只做端口映射：`paneWorkflow` 把 editor Commands 映射成 `Editing/Save/Replace`，`documents.Service` 负责读取与类型校验；SaveAs 仍由 editor SaveActions 调度；
- 验收：documents 单测、保存/恢复定向测试、e2e 11/11、layering 绿。

### P6.3 Library / Preview / Search — 已完成
- `application/library`：集合/查询投影（已落）。
- preview/search 的领域逻辑在公共 `search` 与 `ui/preview/viewer`；feature 包只持有 UI state 和 typed intent，位于 `shell/features`。不为纯视图再建重复 application 服务。
- 验收：各 feature 包无 state/use case，build/vet + 定向测试。

### P6.4 Shell 收口（已完成）
- `internal/app` 根 → `internal/shell`（package `shell`，含测试与 e2e harness）；
- `internal/app/shell` → `internal/shell/workbench`（package `workbench`，按包名直接 import）；
- `internal/app/<feature>` → `internal/shell/features/<feature>`（仅视图）；
- 根包只保留 App/WindowHost/Menu/Input 适配；
- 验收：`shell → application` 单向；无 feature 反向 import；UI 截图对比。

### P6.5 Editor 分层
- `internal/editor` 保留文本引擎（session/render measurement/commands）；
- 视图适配 `surface` 已迁到 `internal/shell/editor`；navigationrail/ime/floattoolbar/blockcaps/dragghost 属于编辑器内部，保留。
- `blockcaps/floattoolbar/dragghost/linkfmt` 归编辑器；
- 验收：编辑器定向测试、e2e、无 `editor → shell`。

### P6.6 App 瘦身 / WindowSession
- `App` ≤ 40 字段：只留 shell 级状态与 application 服务引用；
- `WindowSession` 聚合窗口的 tab/pane/history/Place/recents；
- 删除 `SetDependencies`（测试统一 `NewWithDependencies`）；
- 验收：字段清单、build/vet、全量轻测试、e2e。

### P6.7 契约重写（原 P6）
- 公共包 internal 依赖清零、check-architecture 全量、identifier 改名、doc 对齐。

### P6.8 Workbench 收敛（2026-12-14）
- workbench 只做窗口组装，不造第二套 layout；详见
  [workbench-roadmap.md](workbench-roadmap.md)。
- 阶段：W1 band 原语回框架层 → W2 `Layout`→`Composer` 拆文件 → W3 页面几何收口
  → W4 依赖守卫 → W5 package 身份收尾 → W6 复杂度回款。

### P6.9 internal/shell 收敛（2026-12-14）
- **包级设计已冻结（V3）**：[shell-design.md](shell-design.md)。未经用户授权不得修改该文件或
  偏离目标树；进度见 [shell-migration.md](shell-migration.md)。
- V3 把 `workbench` + `panes` + window runtime 合并为 `window`；`sidebarhost` + `features/sidebar`
  合并为 `sidebar`；tabs 全家合并为 `features/tabs`；root 只留 App 与 `wire_*.go`。
- **Page 是 shell 层禁用词**：`MainArea` 是容器，`Pane` 是 split 叶，`Content` 是叶内内容；
  `Page` 只允许在 editor/渲染层表示实际文档页/纸张。
- 本文件 §5 的 `internal/shell` 子树以 `shell-design.md` 为准；两者冲突时以冻结设计为准。

## 7. 非目标

- **不做全局模型优先**：Markdown 源码仍是真相；块内结构化模型只做局部投影（决策 19/24）。
- **不做 Kero 式 daemon**：当前是单进程 App；窗口/会话状态进程内持久化，不引入独立 daemon。
- **不做微服务/插件总线**：分层模块化单体，端口足够；不为未来多 pane 提前抽象消息总线。
- **不追求 LOC 下降**：以边界、可读性、可测试性为验收；合并/搬家的净 LOC 只作参考。

## 8. 验收口径

- 每阶段：`go build ./...` + `go vet ./...` + 目标包/定向测试；重测试由 owner 指定。
- 视图搬家：`tools/shots` 截图对比，或至少 e2e 11/11。
- 依赖：`scripts/check-architecture.sh` 对分层规则 0 失败。
- 文档：`docs/architecture.md` 与本文件保持一致；历史 audit 不改。
