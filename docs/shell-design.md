# internal/shell 目标设计（FROZEN v1.0）

> **状态：FROZEN（2026-12-14）。**
> **所有者：用户。** 没有用户的明确授权，任何人或 agent **不得修改本文件、不得偏离本设计、
> 不得新增目标树之外的包**。实现如果发现本设计不可行，必须先停下来报告，由用户授权后再改设计；
> 不允许“先做再改文档”。
>
> 本文件是 `internal/shell` 的唯一设计源。进度与勾选放在
> [`shell-migration.md`](shell-migration.md)，那份可以更新；本文件不行。
>
> 防篡改：`docs/shell-design.sha256` + `scripts/check-shell-design.sh`。任何修改都会让
> `check-architecture.sh` 失败，直到用户授权并更新锁。

## 0. 一句话

`internal/shell` = **一个 App + 一组 host + 一组 view + 一个 window composition**。
每层只有一个 owner，每个概念只在一个包里有权威定义；根包只做装配与适配。

## 1. 目标

1. 根包 `internal/shell` 只保留 App 组合、窗口/菜单/输入、适配器；不再拥有 feature 状态、
   feature 用例或 feature 视图。
2. 每个概念只有一个权威 owner；同一概念在不同层出现时，包名必须表明层。
3. package name = 目录名；不留空目录壳；不为“搬家方便”保留两个同义包。
4. 依赖单向：root → workbench/window/tabs/noteeditor/features/hosts/layout/ui/public；
   下层不反向 import。
5. 生产代码预算：root ≤ 6,000 行；workbench ≤ 2,500；window ≤ 1,500；tabs ≤ 2,500；
   layout ≤ 1,500；chrome ≤ 600；overlay ≤ 1,500；panes ≤ 600；noteeditor ≤ 2,500；
   每个 feature ≤ 3,000。超出必须先获授权。

## 2. 分层

```
┌──────────────────────────────────────────────────────────────┐
│ internal/shell (package shell)                               │
│   App composition / window / menu / input / adapters          │
├──────────────────────────────────────────────────────────────┤
│ workbench (window composition)   window (runtime/session)    │
│ tabs (projection/controller)     noteeditor (editor surface) │
├──────────────────────────────────────────────────────────────┤
│ hosts: chrome · sidebarhost · overlay · panes                 │
├──────────────────────────────────────────────────────────────┤
│ layout (pure geometry: window/page/split)                     │
├──────────────────────────────────────────────────────────────┤
│ internal/ui (design system) + public domain/application       │
└──────────────────────────────────────────────────────────────┘
```

层职责：

| 层 | 拥有 | 不拥有 |
|---|---|---|
| `internal/ui` | 设计原语、主题、控件、motion、popup、band 原语 | shell、feature、app 状态 |
| `layout` | 纯几何：窗口、页面、split tree | UI 元素、状态、feature |
| hosts | 窗口级 retained 状态与放置：chrome/sidebar/overlay/pane | feature 视图、App 业务 |
| `workbench` | 一个窗口的组装：Frame/Surface/Action、surface 注册、host 组装 | 几何公式、feature 实现、App 状态 |
| `window` | 窗口运行时：session、close gate、result pump、lifecycle | feature 视图、App 业务 |
| `tabs` | tabs 投影、controller、preview 逻辑 | tab strip/peek 的绘制、App |
| `noteeditor` | 编辑器 surface 视图适配 | 引擎状态、App |
| `features/*` | view + 局部 transient state + typed intent | App、窗口、其他 feature、领域真相 |
| root `shell` | App 组合与适配 | feature 状态/用例/视图 |

## 3. 目标目录（冻结）

```text
internal/shell/
├── app.go                  # App 组合、窗口创建、菜单/输入入口
├── app_types.go            # 只属于 App 的类型；不再有 types.go grab bag
├── chrome_adapter.go       # App → chrome.Host 的 readers/slot 配置
├── sidebar_adapter.go      # App ↔ sidebar feature 的适配（≤300 行/文件）
├── settings_adapter.go     # 原生设置效果与 config 接线
├── document_adapter.go     # 文档打开/保存适配
├── search_adapter.go       # 搜索/quick open 的 App 适配（如需要）
├── render.go               # root 渲染入口
├── render_page.go
├── render_panel.go
├── render_overlays.go
├── render_chrome.go
├── tabs_adapter.go
├── input.go
├── menu.go
├── run.go
├── e2e_harness.go
├── contract/               # ComponentFrame、Slot、OverlayLayer、Dispatch
├── layout/                 # Compute / ComputePage / Split（唯一纯几何 owner）
├── chrome/                 # ChromeHost + title band render + slots
├── sidebarhost/            # SidebarHost
├── overlay/                # OverlayStack + Placement + OverlayHost（合并）
├── panes/                  # Pane UI controller（package panes）
├── tabs/                   # tabs projection + controller + preview
├── window/                 # Runtime + window session + close gate + result pump
├── workbench/              # window composition host（package workbench）
├── noteeditor/             # editor surface adapter（package noteeditor）
└── features/
    ├── agent/
    ├── backlinks/
    ├── commandpalette/
    ├── dialogs/
    │   ├── documentdialogs/
    │   ├── exportdialogs/
    │   └── filedialogs/
    ├── explorer/
    ├── linkpreview/
    ├── naviconpicker/
    ├── outline/
    ├── properties/
    ├── quickopen/
    ├── search/
    │   ├── workspace/
    │   └── findreplace/
    ├── settings/
    ├── sidebar/
    ├── tabpeek/
    ├── tabstrip/
    ├── vaulthome/
    └── viewer/
```

规则：

- 目标树之外的包一律不建；需要新包时先获授权。
- `features/dialogs/*` 的目录名必须等于 package 名（`documentdialogs` / `exportdialogs` /
  `filedialogs`），不再出现 `document` 目录里 package `exportdialogs` 这种错位。
- 纯空目录删除；`features/search`、`features/dialogs` 只作为子包容器保留（不建顶层
  package/Go 文件）；`internal/shell/editor` 容器随 `noteeditor` 迁移删除。
- `internal/shell/editor/surface` → `internal/shell/noteeditor`；`panes/workspace` →
  `panes`；`titlebar`、`split`、`overlay/host`、`tabsstate` 不再作为独立目录存在。

## 4. 概念所有权（唯一 owner）

| 概念 | 唯一 owner | 说明 |
|---|---|---|
| 窗口几何 | `layout.Compute` | 标题带、侧栏、PaneArea、Tabs、系统区 |
| 页面几何 | `layout.ComputePage` | card/flat/home、page/tabs row、inspector column |
| split tree 几何 | `layout.Split` | 从 `split` 并入；只算树与 rect |
| 标题带状态/放置 | `chrome.Host` | slots、tabs rect、window controls 避让 |
| 标题带绘制 | `chrome.Render` | 从 `titlebar` 并入 |
| band 原语 | `internal/ui/band` | 只描述 band 的几何原语，不知道窗口 |
| 侧栏状态 | `sidebarhost.Host` | open/width/reveal/drag/surface |
| 侧栏视图 | `features/sidebar` | 行、品牌、拖拽 wash、滚动条 |
| 侧栏 App 适配 | root `sidebar_adapter.go` | 只做映射，不持状态 |
| overlay 状态/放置/宿主 | `overlay` | stack + placement + host 同包 |
| pane UI | `panes` | 使用 `layout.Split` + `ui/panes/hosting` |
| tabs 投影/controller/preview | `tabs` | 从 `tabsstate` + root `tabs.go`/`tabs_preview.go` 合并 |
| tabs strip/peek 视图 | `features/tabstrip`、`features/tabpeek` | 各自 view model，不读 workspace |
| 窗口运行时 | `window` | session/close/result pump/lifecycle |
| 窗口组装 | `workbench` | Frame/Surface/Action、surface 注册、host 组装 |
| 编辑器 surface | `noteeditor` | 引擎 ↔ MyGo 视图适配 |
| settings 视图/状态 | `features/settings` | root 只留 `settings_adapter.go` |
| App | root `shell` | 组合与适配，不拥有上述状态 |

## 5. 包契约

### `contract`
- 只放组件共享的最小契约：`ComponentFrame`、`Slot`、`SlotSize`、`Dispatch`、`Action`、
  `OverlayLayer`、`Placement`、`DismissPolicy`、`FocusPolicy`。
- 不放 app/feature 状态、不放几何计算。
- **重命名**：`contract.Frame` → `contract.ComponentFrame`，避免与 `workbench.Frame` 同名不同义。

### `layout`
- 纯函数：不 import `ui.Current`、不读 theme/global、不 import shell/feature。
- 拥有 `Compute`（窗口）、`ComputePage`（页面）、`Split`（split tree）。
- 不画任何元素；`PageInput` 保持扁平（已记录的理由）。

### `chrome`
- `Host`：一个窗口的 retained 标题带；slots、tabs rect、window controls 避让。
- `Render`：从 `titlebar` 并入，画 band 与 slots；不拥有 slot 内容。
- 不 import `sidebarhost`、`workbench`、feature、root；App 的 slot 宽度在 root `chrome_adapter.go`。

### `sidebarhost`
- 拥有一个窗口左右侧栏的 open/width/reveal/surface/drag。
- 不 import feature、workbench、root；侧栏内容由 `features/sidebar` 画。

### `overlay`
- 合并原 `overlay` + `overlay/host`：`Stack`（纯状态）、`Place`（纯几何）、`Host`（retained 层）。
- 拥有 z-order、backdrop、Escape/outside dismiss、focus return、anchor placement。
- 不 import feature、workbench、root；feature 只提交 `Request`。

### `panes`
- 拥有 pane UI controller：把 `workspace` 的 tab/pane 状态投影到 `ui/panes/hosting`。
- split 几何来自 `layout.Split`；不再自带第二套树。
- 不 import `workbench`、root、feature。

### `tabs`
- 拥有 `Projection`（唯一快照）、controller（open/close/move/activate 经 session 后 refresh）、
  preview 逻辑。
- 不 import `features/tabstrip`/`tabpeek`；view model 留在 feature，root adapter 做映射。
- 不 import root/workbench。

### `window`
- 拥有 `Runtime`、window session、close gate、result pump、workspace lifecycle。
- 不 import feature、workbench、root；可以用 MyGo 的 window/ui 与公共包。

### `workbench`
- 拥有 `Frame`/`MainSurface`/`SidebarSurface`/`Action`、surface 注册、action 转发、host 组装
  （chrome/sidebar/overlay/panes）。
- 不拥有几何公式、页面常量、feature 实现、App 状态。
- `page.go` 只保留绘制脚手架；不出现 `PageInput` 或 rect 推导。

### `noteeditor`
- 编辑器 surface 的视图适配；import `internal/editor`、`ui`、`contract`、公共包。
- 不 import root/workbench/feature。

### `features/*`
- 只画、只发 typed intent；局部 transient state 可以留，但领域真相不在这里。
- 不 import root、workbench、window、tabs、其他 feature。
- 可以 import `internal/ui`、`contract`、`layout`、公共领域/application 端口。
- 每个 feature 最多一个对外入口（`Render`/`View`/`Controller`），不互相 reach-through。

### root `shell`
- 只做 App 组合、窗口/菜单/输入、`*_adapter.go`。
- 不出现 feature 状态/用例/视图；单个 adapter 文件 ≤ 300 行，超出则提取 controller 到对应包。

## 6. 依赖规则（脚本强制）

| 包 | 可以 import | 禁止 import |
|---|---|---|
| `internal/ui` | MyGo、`document/types`（仅类型） | shell/application/core/editor |
| `layout` | 标准库、`ui` 的 rect 类型、`workspace` 的 ID 类型 | ui.Current、theme、shell/feature |
| `chrome` | `layout`、`contract`、`ui`、公共包 | `sidebarhost`、`workbench`、feature、root |
| `sidebarhost` | `layout`、`contract`、`ui`、公共包 | `chrome`、`workbench`、feature、root |
| `overlay` | `contract`、`ui`、公共包 | feature、workbench、root |
| `panes` | `layout`、`contract`、`ui`、`ui/panes/hosting`、`workspace` | feature、workbench、root |
| `tabs` | `workspace`、公共包 | feature、workbench、root、ui 视图 |
| `window` | 公共包、MyGo window/ui | feature、workbench、root |
| `workbench` | `chrome`、`sidebarhost`、`overlay`、`panes`、`layout`、`contract`、`ui`、公共包 | feature、window、root |
| `noteeditor` | `internal/editor`、`ui`、`contract`、公共包 | feature、workbench、root |
| `features/*` | `ui`、`contract`、`layout`、公共领域/application 端口 | root、workbench、window、tabs、其他 feature |
| root `shell` | 全部下层 | 反向被下层 import |

新增守卫：`scripts/check-shell-packages.sh`（package name = dir、无空目录、目标树之外无包），
由 `check-architecture.sh` 调用；`check-workbench.sh` 保留。

## 7. 命名规则

1. **package name = 目录名**。冲突时用 import alias，不改包名。
2. `Host` 只给窗口级 retained host：`chrome.Host`、`sidebarhost.Host`、`overlay.Host`。
   `panes` 是 pane UI controller（`panes.Controller`），feature 内的宿主叫 `Controller` 或
   `Renderer`。
3. `Frame` 只给两层：`workbench.Frame`（窗口快照）与 `contract.ComponentFrame`（组件 rect）。
   不再有第二个 `Frame` 表示同一概念。
4. `Surface` 只给 `workbench.SidebarSurface`；feature 内用 `Options`/`Content`，加包名限定。
5. 不再新增 `types.go` grab bag；文件按概念命名（`app_types.go` 只放 App-only 类型）。
6. 纯空目录删除；只含子包的容器目录可以保留，但不得有顶层 package/Go 文件。

## 8. 当前 → 目标映射

| 当前 | 目标 | 动作 |
|---|---|---|
| `internal/shell/titlebar` | `chrome/render.go` | 合并，package `chrome` |
| `internal/shell/overlay/host` | `overlay/host.go` | 合并，package `overlay` |
| `internal/shell/split` | `layout/split.go` | 合并，package `layout` |
| `internal/shell/panes/workspace` | `panes/` | 目录改名，package `panes` |
| `internal/shell/editor/surface` | `noteeditor/` | 目录改名，package `noteeditor` |
| `internal/shell/tabsstate` + root `tabs.go` + `tabs_preview.go` | `tabs/` | 合并；root 只留 `tabs_adapter.go` |
| root `settings.go` | `features/settings/` + root `settings_adapter.go` | 拆视图/状态与适配 |
| root `session.go` + `workbench/runtime.go` + `result_pump.go` + `workspace_lifecycle.go` | `window/` | 合并，package `window` |
| `workbench/chrome_host.go` | root `chrome_adapter.go` | App 专用 readers/slots 归 root |
| `workbench/page_frame.go` | `workbench/page.go` | 只留绘制脚手架 |
| root `types.go` | `app_types.go` + 各 owner 包 | 按概念拆 |
| root `sidebar.go` | `sidebar_adapter.go` + `features/sidebar` 状态 | 只留适配 |
| root `document.go` | `document_adapter.go` | 只留适配 |
| root `render_overlays.go` 的 overlay host 组装 | `workbench` | workbench 组装 overlay host；root 只提供 entry factory |
| `features/dialogs/{document,export,files}` | `documentdialogs` / `exportdialogs` / `filedialogs` | 目录/包名对齐 |
| `internal/shell/editor`、`features/search`、`features/dialogs` 顶层空壳 | — | 删除 |

## 9. 迁移顺序（杨哥按此执行）

### S1 · 冻结与守卫
- 落本文件、`shell-migration.md`、`shell-design.sha256`、`check-shell-design.sh`。
- `check-architecture.sh` 调用设计锁检查。
- 验收：脚本绿；设计文件 hash 与锁一致。

### S2 · host 合并（纯移动）
- `titlebar` → `chrome`；`overlay/host` → `overlay`；`split` → `layout`；
  `panes/workspace` → `panes`；`editor/surface` → `noteeditor`。
- 不改行为、不改几何、不改测试意图；包名/import 同步。
- 验收：build/vet；相关包测试不新增失败；生产净增 ≤ 0。

### S3 · tabs 收口
- `tabsstate` + root `tabs.go` + `tabs_preview.go` → `tabs/`；root 留 `tabs_adapter.go`。
- projection 是唯一快照；mutation 走 session + refresh；view model 留在 feature。
- 验收：tabs 定向测试、workbench、build/vet；无新增失败；生产净增 ≤ 0。

### S4 · window 与 host 组装收口
- root `session.go` + workbench runtime/result pump/lifecycle → `window/`。
- workbench 接管 overlay/panes 的 host 组装；root 只提供 entry factory 与 renderer。
- workbench 只做窗口组装；root 只持 App。
- 验收：window/workbench/定向 shell 测试；e2e；生产净增 ≤ 0。

### S5 · feature 收口
- `settings.go` → `features/settings` + `settings_adapter.go`。
- `sidebar.go` → `sidebar_adapter.go` + feature 状态归位。
- `types.go` 按 owner 拆；`document.go` → adapter。
- dialogs 目录/包名对齐；空壳目录删除。
- 验收：相关 feature 测试、build/vet；生产净增 ≤ 0（纯移动部分）。

### S6 · App 瘦身与守卫
- `app.go` 按窗口/菜单/输入/对话框拆分；root 生产 ≤ 6,000。
- 新增 `check-shell-packages.sh`：package name = dir、无空目录、目标树之外无包。
- 更新 `shell-migration.md` 勾选；**不修改本设计**。
- 验收：build/vet；全部 shell 定向测试；guard 绿；生产预算达标。

## 10. 变更控制

- 本文件 FROZEN；修改必须由用户明确授权。
- 未经授权的修改会让 `scripts/check-shell-design.sh` 失败；不要绕过锁。
- 实现中如发现设计不可行：停止，写 `docs/shell-deviations.md` 说明冲突，等用户裁决；
  不允许直接改设计或“先做后补文档”。
- 进度、勾选、遗留项写 `docs/shell-migration.md`；不要写进本文件。

## 11. 验收口径

- `CGO_ENABLED=0 go build ./...`、`go vet ./...` 绿。
- 每个阶段的目标包测试与基线一致（新增失败 0）；视觉阶段跑 e2e 或 `tools/shots`。
- `scripts/check-architecture.sh`、`scripts/check-layering.sh`、`scripts/check-workbench.sh`、
  `scripts/check-shell-packages.sh`、`scripts/check-shell-design.sh` 全绿。
- 目标树之外没有新包；package name = 目录名；无空目录。
- root/各包生产 LOC 满足 §1 预算，或已有用户授权的例外。
