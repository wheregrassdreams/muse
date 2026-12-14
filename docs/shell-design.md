# internal/shell 目标设计（FROZEN v3.0）

> **状态：FROZEN（2026-12-14，用户授权 V3）。**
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

`internal/shell` = **一个 App + 一个 window 包 + 三个 host + 一组 feature**。
-container 用 MainArea，split 叶用 Pane，pane 里的内容用 Content；shell 层不再用 Page。

## 1. 目标

1. 根包 `internal/shell` 只保留 App 组合、窗口/菜单/输入、`wire_*.go` 与 render adapter；
   不再拥有 feature 状态/用例/视图。
2. 一个 feature 一个顶层包；同一概念只有一个权威 owner。
3. package name = 目录名；禁止 `*host`、`*_adapter`、`*_page` 后缀；不留空目录壳。
4. **Page 是 shell 层禁用词**：容器 = `MainArea`，split 叶 = `Pane`，叶内内容 = `Content`；
   `Page` 只允许在 editor/渲染层表示实际文档页/纸张。
5. 依赖单向：root → window/features/hosts/layout/ui/public；下层不反向 import。
6. 生产预算：root ≤ 5,000；window ≤ 4,000；sidebar ≤ 4,000；features/tabs ≤ 6,000；
   layout ≤ 1,500；chrome ≤ 600；overlay ≤ 1,500；noteeditor ≤ 2,500；其他 feature ≤ 3,000；
   `contract` ≤ 200。超出必须先获授权。

## 2. 分层

```
┌──────────────────────────────────────────────────────────────┐
│ internal/shell (package shell)                               │
│   App composition / window / menu / input / wire / render     │
├──────────────────────────────────────────────────────────────┤
│ window (runtime + session + composition + panes)              │
│ features/* (one package per feature)                          │
│ noteeditor (editor surface)                                   │
├──────────────────────────────────────────────────────────────┤
│ hosts: chrome · sidebar · overlay                             │
├──────────────────────────────────────────────────────────────┤
│ layout (pure geometry: window/content/split)                  │
├──────────────────────────────────────────────────────────────┤
│ internal/ui (design system) + public domain/application       │
└──────────────────────────────────────────────────────────────┘
```

| 层 | 拥有 | 不拥有 |
|---|---|---|
| `internal/ui` | 设计原语、主题、控件、motion、popup、mainarea、band | shell、feature、app 状态 |
| `layout` | 纯几何：窗口、Content、split tree | UI 元素、状态、feature |
| hosts | 窗口级 retained 状态与放置：chrome/sidebar/overlay | feature 视图、App 业务 |
| `window` | runtime/session/close/result pump + 一帧组装 + pane controller | feature 实现、App 状态 |
| `features/*` | 一个 feature 的 view + 局部 transient state + controller/intent | App、其他 feature、窗口真相 |
| `noteeditor` | 编辑器 surface 视图适配 | 引擎状态、App |
| root `shell` | App 组合与 wiring | feature 状态/用例/视图 |

## 3. 目标目录（冻结）

```text
internal/shell/
├── app.go
├── app_types.go
├── wire_hosts.go          # chrome/sidebar/overlay 的 readers 与 host 组装
├── wire_features.go       # tabs/settings/sidebar 等 feature 接线
├── wire_documents.go      # document/search/diagnostics 接线
├── render.go              # root 渲染入口
├── render_main.go         # 原 render_page.go
├── render_panel.go
├── render_overlays.go
├── render_chrome.go
├── input.go
├── menu.go
├── run.go
│
├── contract/              # ComponentFrame / Slot / OverlayRequest / Dispatch
├── layout/
│   ├── window.go          # Compute
│   ├── content.go         # ComputeContent（原 ComputePage）
│   └── split.go           # Split（原 split 包）
├── chrome/                # Host + title band render
├── sidebar/               # Host + view + drop + scrollbar
├── overlay/               # Stack + Placement + Host
├── window/                # runtime/session/close/result pump + composer/content/frame/surface/action + panes
├── noteeditor/            # editor surface adapter
└── features/
    ├── agent/
    ├── backlinks/
    ├── dialogs/           # document.go / export.go / files.go
    ├── explorer/
    ├── linkpeek/
    ├── naviconpicker/
    ├── outline/
    ├── palette/           # quickopen.go / commandpalette.go
    ├── properties/
    ├── search/            # workspace.go / findreplace.go
    ├── settings/
    ├── tabs/              # controller/projection/strip/peek/types
    ├── vaulthome/
    └── viewer/
```

规则：

- 不再有 `workbench`、`panes`、`sidebarhost`、`tabsstate`、`tabstrip`、`tabpeek`、
  `quickopen`、`commandpalette`、`titlebar`、`split`、`overlay/host` 作为独立顶层包。
- `features/tabs` 是唯一允许超过 3k 的 feature（≤6k）；超过 6k 时只加 `features/tabs/peek`
  子包，不恢复顶层 tab 包。
- 纯空目录删除；只含子包的容器目录可以保留，但不得有顶层 package/Go 文件。
- `e2e_harness` 不是生产文件：e2e 测试只在根 `e2e/`；harness 作为 test support
  （优先 `e2e/harness/`，若必须访问 App 私有装配则保留 `internal/shell/harness_e2e.go`，
  且明确只随 `e2e` tag 编译）。

## 4. 概念所有权（唯一 owner）

| 概念 | 唯一 owner | 说明 |
|---|---|---|
| 窗口几何 | `layout.Compute` | 标题带、侧栏、PaneArea、Tabs、系统区 |
| Content 几何 | `layout.ComputeContent` | card/flat/home、content/tabs row、inspector column |
| split tree 几何 | `layout.Split` | 只算树与 rect |
| MainArea 容器 | `internal/ui/mainarea` | header/metadata/body/sheet 的共享 frame |
| Pane | `window`（panes.go）+ `layout.Split` | split 叶与 pane 生命周期 |
| 标题带状态/放置 | `chrome.Host` | slots、tabs rect、window controls 避让 |
| 标题带绘制 | `chrome.Render` | band + slots |
| 侧栏 | `sidebar` | host 状态 + 行/品牌/滚动/drop 同一个包 |
| overlay | `overlay` | stack/placement/host 同包 |
| 窗口运行时 | `window` | session/close/result pump/lifecycle |
| 窗口组装 | `window` | Frame/Surface/Action、surface 注册、host 组装 |
| 编辑器 surface | `noteeditor` | 引擎 ↔ MyGo 视图适配 |
| tabs | `features/tabs` | controller/projection/strip/peek 同一 feature |
| settings | `features/settings` | view/state；root 只做 wiring |
| link hover | `features/linkpeek` | 与 `tabpeek`/`ui/preview/peek` 统一 |
| App | root `shell` | 组合与 wiring，不拥有上述状态 |

## 5. 包契约

### `contract`
- 只放组件共享的最小契约：`ComponentFrame`、`Slot`、`SlotSize`、`Dispatch`、`Action`、
  `OverlayLayer`、`Placement`、`DismissPolicy`、`FocusPolicy`、`OverlayRequest`。
- 它是 host/feature 之间唯一的 leaf 包；不放 app/feature 状态、不放几何计算。
- `contract.Frame` → `contract.ComponentFrame`；`window.Frame` 保留为窗口快照。

### `layout`
- 纯函数：不 import `ui.Current`、不读 theme/global、不 import shell/feature。
- 拥有 `Compute`（窗口）、`ComputeContent`（Content）、`Split`（split tree）。
- `content.go` 的类型是 `ContentInput/ContentOutput/ContentFlags/ComputeContent`；
  **不再有 `PageInput/PageOutput/ComputePage/PageFlags/PageTrailing`**。
- `Page` 只允许在 editor/渲染层表示实际文档页/纸张。

### `chrome`
- `Host`：一个窗口的 retained 标题带；slots、tabs rect、window controls 避让。
- `Render`：从 `titlebar` 并入，画 band 与 slots；不拥有 slot 内容。
- 不 import `sidebar`、`window`、feature、root；App 的 slot 宽度在 root `wire_hosts.go`。

### `sidebar`
- 一个包拥有：host 的 open/width/reveal/surface/drag + 行/品牌/树/滚动条/drop wash。
- 不 import `chrome`、`window`、feature、root；内容由本包 view 画。
- 删除 `sidebarhost` + `features/sidebar` 的二分。

### `overlay`
- 合并原 `overlay` + `overlay/host`：`Stack`（纯状态）、`Place`（纯几何）、`Host`（retained 层）。
- 拥有 z-order、backdrop、Escape/outside dismiss、focus return、anchor placement。
- 不 import feature、window、root；feature 只提交 `Request`。

### `window`
- 一个包拥有：runtime、session、close gate、result pump、workspace lifecycle、一帧组装
  （原 workbench）、pane controller（原 panes）。
- 拥有 `Frame/MainSurface/Action`、surface 注册、host 组装、content 绘制脚手架。
- 不拥有几何公式、feature 实现、App 状态；不 import features/root。
- `content.go` 只保留绘制脚手架；不出现 `ContentInput` 或 rect 推导。

### `noteeditor`
- 编辑器 surface 的视图适配；import `internal/editor`、`ui`、`contract`、公共包。
- 不 import root/window/feature。

### `features/*`
- 一个 feature 一个顶层包；只画、只发 typed intent；局部 transient state 可以留。
- 不 import root、window、chrome、sidebar、overlay、其他 feature。
- 可以 import `internal/ui`、`contract`、`layout`、公共领域/application 端口。
- `features/tabs` 是例外：它拥有 tabs controller/projection/strip/peek，是完整的 tab feature。
- `features/dialogs`、`features/search`、`features/palette` 是单包多文件，不再拆子包。

### root `shell`
- 只做 App 组合、窗口/菜单/输入、`wire_*.go`、render adapter。
- 不出现 feature 状态/用例/视图；不出现 `*_adapter.go`、`*_page.go`。
- `app.go` 只放 App 类型/构造/窗口生命周期；按概念拆 file，不建 `types.go` grab bag。

## 6. 依赖规则（脚本强制）

| 包 | 可以 import | 禁止 import |
|---|---|---|
| `internal/ui` | MyGo、`document/types`（仅类型） | shell/application/core/editor |
| `layout` | 标准库、`ui` 的 rect 类型、`workspace` 的 ID 类型 | ui.Current、theme、shell/feature |
| `chrome` | `layout`、`contract`、`ui`、公共包 | `sidebar`、`window`、feature、root |
| `sidebar` | `layout`、`contract`、`ui`、公共包 | `chrome`、`window`、feature、root |
| `overlay` | `contract`、`ui`、公共包 | feature、window、root |
| `window` | `chrome`、`sidebar`、`overlay`、`layout`、`contract`、`ui`、`ui/panes/hosting`、公共包 | feature、root |
| `noteeditor` | `internal/editor`、`ui`、`contract`、公共包 | feature、window、root |
| `features/*` | `ui`、`contract`、`layout`、公共领域/application 端口 | root、window、chrome、sidebar、overlay、其他 feature |
| root `shell` | 全部下层 | 反向被下层 import |

新增守卫：`scripts/check-shell-packages.sh`（package name = dir、无空目录、目标树之外无包、
禁止 `Page*`/`*host`/`*_adapter` 命名），由 `check-architecture.sh` 调用；
`check-workbench.sh` 在 `window` 合并后改名为 `check-window.sh` 或并入 `check-shell-packages.sh`。

## 7. 命名规则

1. **package name = 目录名**。冲突时用 import alias，不改包名。
2. `Host` 只给窗口级 retained host：`chrome.Host`、`sidebar.Host`、`overlay.Host`。
   `window` 内的 pane controller 叫 `Controller`；feature 内的宿主叫 `Controller`/`Renderer`。
3. **Page 禁用（shell/window/layout）**：
   - 容器 = `MainArea`；
   - split 叶 = `Pane`；
   - 叶内内容 = `Content`；
   - `Page` 只允许在 `internal/editor` / 渲染层表示实际文档页/纸张；
   - feature 里的产品“页”用 `Overview`/`Home`/`Document`，不用 `Page*` 类型。
4. 强制改名清单：
   - `layout.PageInput/PageOutput/PageFlags/PageTrailing/ComputePage` →
     `ContentInput/ContentOutput/ContentFlags/ContentTrailing/ComputeContent`
   - `layout/page.go` → `layout/content.go`
   - `window/page_frame.go` → `window/content.go`
   - `window.PageBounds` → `window.ContentBounds`
   - `render_page.go` → `render_main.go`
   - `page_test.go` → `render_main_test.go`
   - `InspectorTogglePageHeader` → `InspectorToggleMainHeader`
   - `features/tabpeek/page.go` → `features/tabpeek/snapshot.go`
5. `Frame` 只给两层：`window.Frame`（窗口快照）与 `contract.ComponentFrame`（组件 rect）。
6. 不再新增 `types.go` grab bag；文件按概念命名。
7. 纯空目录删除；只含子包的容器目录可以保留，但不得有顶层 package/Go 文件。

## 8. 当前 → 目标映射

| 当前 | 目标 | 动作 |
|---|---|---|
| `internal/shell/titlebar` | `chrome/render.go` | 合并，package `chrome` |
| `internal/shell/overlay/host` | `overlay/host.go` + `drag.go` | 合并，package `overlay` |
| `internal/shell/split` | `layout/split.go` | 合并，package `layout` |
| `internal/shell/sidebarhost` + `features/sidebar` | `sidebar/` | 合并，host + view 同包 |
| `internal/shell/workbench` + `panes/workspace` + root `session.go` | `window/` | 合并，runtime + composition + panes |
| `tabsstate` + root `tabs.go`/`tabs_preview.go` + `features/tabstrip` + `features/tabpeek` | `features/tabs/` | 合并，controller + strip + peek |
| `internal/shell/editor/surface` | `noteeditor/` | 目录改名，package `noteeditor` |
| root `settings.go` | `features/settings/` + root `wire_features.go` | 拆视图/状态与 wiring |
| `features/quickopen` + `features/commandpalette` | `features/palette/` | 合并，两个文件 |
| `features/search/{workspace,findreplace}` | `features/search/` | 合并，两个文件 |
| `features/dialogs/{document,export,files}` | `features/dialogs/` | 合并，三个文件 |
| `features/linkpreview` | `features/linkpeek` | 命名统一（peek 家族） |
| root `types.go` / `states.go` | `app_types.go` + 各 owner | 按概念拆 |
| root `sidebar.go` | `wire_hosts.go` + `sidebar/` | 只留 wiring；view/state 归 `sidebar` |
| root `document.go` | `wire_documents.go` | 只留 wiring |
| root `render_page.go` | `render_main.go` | Page→Main 命名 |
| root `page_test.go` | `render_main_test.go` | 命名 |
| `workbench/page_frame.go` | `window/content.go` | Page→Content 命名 |
| `layout/page.go` | `layout/content.go` | Page→Content 命名 |
| `e2e_harness.go` | test support（优先 `e2e/harness/`） | 移出生产树 |

## 9. 迁移顺序（杨哥按此执行）

### S1 · 冻结与守卫
- 落本文件、`shell-migration.md`、`shell-design.sha256`、`check-shell-design.sh`。
- `check-architecture.sh` 调用设计锁检查。
- 验收：脚本绿；设计文件 hash 与锁一致。

### S2 · 词汇与 host 合并（纯移动）
- Page→Content 改名：`layout.Page*`、`window/page_frame.go`、`PageBounds`、
  `render_page.go`、`page_test.go`、`InspectorTogglePageHeader`、`tabpeek/page.go`。
- `titlebar` → `chrome`；`overlay/host` → `overlay`；`split` → `layout`。
- `sidebarhost` + `features/sidebar` → `sidebar`。
- `editor/surface` → `noteeditor`。
- 不改行为/几何；生产净增 ≤ 0。
- 验收：build/vet；相关包测试无新增失败。

### S3 · window 合并
- `workbench` + `panes/workspace` + root `session.go` → `window/`。
- `chrome_adapter` 类逻辑 → root `wire_hosts.go`；e2e harness 移出生产树。
- `window` 接管 overlay/panes 的 host 组装；root 只提供 entry factory/renderer。
- 验收：window/定向 shell 测试；e2e；生产净增 ≤ 0。

### S4 · tabs 合并
- root `tabs.go` / `tabs_preview.go` + `tabsstate` + `features/tabstrip` + `features/tabpeek`
  → `features/tabs/`。
- root `tabs_adapter.go` 删除；root 只调用 `features/tabs`。
- projection 是唯一快照；mutation 走 session + refresh。
- 验收：tabs/workbench 定向测试；build/vet；生产净增 ≤ 0。

### S5 · feature 合并
- `settings.go` → `features/settings` + `wire_features.go`。
- `quickopen` + `commandpalette` → `features/palette`。
- `search/{workspace,findreplace}` → `features/search`。
- `dialogs/{document,export,files}` → `features/dialogs`。
- `linkpreview` → `linkpeek`。
- root `types.go`/`states.go`/`sidebar.go`/`document.go` → `app_types.go` + `wire_*.go`。
- 验收：相关 feature 测试；build/vet；纯移动部分生产净增 ≤ 0。

### S6 · App 瘦身与守卫
- `app.go` 按窗口/菜单/输入/对话框拆分；root 生产 ≤ 5,000。
- 新增 `check-shell-packages.sh`：package name = dir、无空目录、目标树之外无包、
  禁止 `Page*`/`*host`/`*_adapter` 命名。
- 验收：build/vet；全部 shell 定向测试；全部 guard 绿；预算达标。

## 10. 变更控制

- 本文件 FROZEN；修改必须由用户明确授权。
- 未经授权的修改会让 `scripts/check-shell-design.sh` 失败；不要绕过锁。
- 实现中如发现设计不可行：停止，写 `docs/shell-migration.md` 的偏差记录，等用户裁决；
  不允许直接改设计或“先做后补文档”。
- 进度、勾选、遗留项写 `docs/shell-migration.md`；不要写进本文件。

## 11. 验收口径

- `CGO_ENABLED=0 go build ./...`、`go vet ./...` 绿。
- 每个阶段的目标包测试与基线一致（新增失败 0）；视觉阶段跑 e2e 或 `tools/shots`。
- `scripts/check-architecture.sh`、`check-layering.sh`、`check-window.sh`（或
  `check-shell-packages.sh`）、`check-shell-design.sh` 全绿。
- 目标树之外没有新包；package name = 目录名；无空目录；无 `Page*`/`*host`/`*_adapter`。
- root/各包生产 LOC 满足 §1 预算，或已有用户授权的例外。
