# mygo v1 UI 结构设计

> 目的：停止“逐症状打补丁”，先把 retained UI 的布局、状态和组件边界设计清楚，再按阶段实现。
> 当前 `feat/mygo-v1` 的 editor/render 迁移可保留；本文针对 shell / workbench / sidebar / tabs / page 布局层。
>
> **实施状态（2026-12-14）**：`ChromeHost` / `OverlayHost` 已接线；`SidebarHost` P1a/P1b
> 已接管左右侧栏的 open/width/reveal/drag 与 trailing inspector；`MainArea` / pane rect 已落。
> tabs 已收成单一 `tabsstate.Projection`（`workspaceState.state` 字段删除，写点清零）。
> workbench 的收敛单独排在 [workbench-roadmap.md](workbench-roadmap.md)（W1–W5）。
> **未完成**：Sidebar 的 surface host（`SetSurface(any)` 仍由壳层组装）、workbench 的页面几何
> 收口、以及 §28 的动画按类别迁移。本文其余部分是设计与边界，不是完成声明。

## 1. 问题定义

旧 UI 是 immediate mode：每帧重新执行 View，所有几何都当帧重算，所以 page 布局、sidebar 宽度、header 位置、tree 行高、tab gap 天然自洽。

v1 是 retained：View 只运行一次，之后只有 signal / binding 变化的部分才重算。当前迁移保留了这些静态假设：

- `panelState.panelWidth` 是一次性 fit；
- `sidebar.ViewModel.Width` 是普通 float；
- `renderEditorHeaderOverlay` 用绝对 page rect / zlayers；
- tree 行用不参与高度布局的 `Box + Translate`；
- tab 拖拽 gap 依赖每帧 `settle`；
- image page 与 note page 各自维护 header。

这些不是独立 bug，而是同一个结构缺口：**没有统一的 layout state / signal 图**。

## 2. 设计原则

1. **单一布局来源**：窗口尺寸、panel 宽度、page 类型、header 高度、tab strip 模式，由一个 `LayoutModel` 拥有。
2. **派生值用 memo/signal**：`panelWidth`、page inset、content rect 从 LayoutModel 派生，不手工存两份。
3. **组件只接收读者**：feature 接收 `ui.Reader[T]` 或 signal，不接收一次性 float。
4. **header 属于 page 布局**：header 是 PageShell 的第一个子元素，不是 window overlay。
5. **image 只是内容**：PageShell 只有一种，note/image 只替换 body；不存在独立 image page header。
6. **状态写入发生在事件/effect 中**：View/Draw 构建期间不写 signal。
7. **动画只影响绘制，不影响布局尺寸**：需要布局尺寸的动画用 `ui.Animated` 绑定 style，不用 `Translate` 假装布局。
8. **测试断言几何**：不只断言 label 存在，要断言 rect 关系（header 在 page 内、行不重叠、宽度变化）。

## 3. 分层

```
App (domain/actions)
 └─ WorkspaceLayoutModel (signals + memos)
     └─ Workbench
         ├─ Chrome (title band, tab strip)
         ├─ Panel (sidebar / search / outline / agent)
         └─ PageShell
             ├─ PageHeader
             └─ PageBody (note editor | image viewer | home)
```

### 3.1 LayoutModel

新增 `internal/shell/layout`（或 `shell/layout_state.go`）：

```go
type Model struct {
    WindowSize   ui.Reader[ui.Size]

    PanelOpen    *ui.Signal[bool]
    PanelPinned  *ui.Signal[bool]
    PanelWidth   *ui.Signal[float32] // 用户拖拽后的固定值
    PanelSurface *ui.Signal[Surface]

    PageKind     *ui.Signal[PageKind]  // Editor | Home；Image 不是 kind
    PageFlat     *ui.Signal[bool]
    TabsInside   *ui.Signal[bool] // false: tabs in the title band; true: tabs on the page card
    InspectorOpen *ui.Signal[bool]
}
```

派生：

```go
func (m *Model) EffectivePanelWidth() ui.Reader[float32] {
    return ui.NewMemo(func() float32 {
        if m.PanelPinned.Get() && m.PanelWidth.Get() > 0 {
            return m.PanelWidth.Get()
        }
        w := m.WindowSize.Get().Width
        return initialPanelWidth(w)
    })
}
```

规则：

- 用户拖动 panel 边缘：只写 `PanelPinned=true` 与 `PanelWidth`；
- 窗口 resize / page 布局变化：未 pinned 时宽度自动跟随；
- sidebar 的 `model.Width` 改为 `ui.Reader[float32]`，由 PageShell/Panel 容器传入；
- 不再在 View 中调用 `fitPanelWidth()`。

### 3.2 PageShell

唯一 page 组件：

```go
func RenderPage(model PageModel, header func(), body func())
```

结构：

```
PageShell
  PageCard (background / radius / clip)
    Column
      PageHeader  (height = model.HeaderHeight, in flow)
      PageBody    (Fill, MinHeight 0)
```

- note body：editor View；
- image body：image viewer（只画图片/工具栏，不画 header）；
- home body：collection overview（可无 header 或共享 header）；
- header 不再使用 `zlayers.OpenPage` / `PageChrome` 绝对定位；
- ScrollEdge 只作用于 PageBody 的滚动内容，不覆盖 header；
- `PageHeader` 高度参与 page 布局，page 内容自然下移。

这直接消除：

- header 跑到 tab 栏；
- image page 重复 header；
- scroll edge 盖 header；
- 改 page 布局 header 不跟随。

### 3.3 Sidebar

- Panel 容器宽度由 `EffectivePanelWidth` 绑定：
  ```go
  ui.Column().Style(s.Width(func() float32 { return width.Get() }))
  ```
- sidebar 内容不再自己保存 `Width float32`；需要宽度的 brand row / row wash 读取父容器 `Size()` reader 或同一 signal。
- tree 行：

  ```
  Column (Fill)
    Row (folder, height 32)
    Column (descendants, auto height)
  ```

  不再用 `Box + Translate` 包裹行；滑动动画用 `ui.Animated` 的 transform，只影响绘制。
- 展开/折叠只更新 `expanded` signal；行数、容器高度由 Column 自动布局。
- 选中态是 `Selected` signal 派生的 style 绑定；选中行宽度为整行，不扣 scrollbar track。

### 3.4 Tabs

- tab 列表、active、scroll、drag 都是 signal：
  ```go
  type TabsModel struct {
      Tabs     *ui.Signal[[]Tab]
      Active   *ui.Signal[TabID]
      Drag     *DragState // 内部全是 signal：Active, From, Index, GapWidth
  }
  ```
- 拖拽：
  - `OnDragging` 只写 `Drag.Active`；
  - `OnDragMove` 写 `Drag.Index`；
  - gap/避让由 `Drag.Index` 派生的 style 绑定计算；
  - 不需要 `settle` 每帧重算；
  - drop 读 `Drag.Index`，不读局部 `insertAt`。
- 进场/关闭动画用 `ui.Animated` 宽度，不用“下一帧再算”。

### 3.5 Editor 与 page 的关系

- editor 不再是 page 的 header 拥有者；`Options.Header` 不再由 shell 设置。
- editor 只接收 body rect / TopInset；header 由 PageShell 提供。
- image viewer 同理，只接收 body。
- `zlayers` 保留 block chrome / overlay 的层级，但 page header 不再使用 `PageChrome`。

## 4. 数据流

```
pointer/key event
  -> Action / command
    -> App/controller 更新 domain + signals
      -> bound style / Dynamic 重算对应子树
        -> layout
          -> paint
```

禁止：

- 在 View/Draw 构建中 `signal.Set`；
- 在 action 里直接改另一个组件的静态字段；
- 用 `invalidate()` 当作“重建 View”；
- 用 `ui.Box + Translate` 承担布局高度。

## 5. 迁移阶段

### Phase A：LayoutModel

- 引入 `LayoutModel`，只替换 panel 宽度与 page kind/flags 的读取；
- sidebar 的 `Width` 改成 reader；
- 不加新交互，只保证 resize / page 变化时宽度跟随；
- 验证：窗口 resize 后 sidebar 宽度变化；page 切换不改变 panel 固定值。

### Phase B：PageShell

- 新建 PageShell；
- note/image/home 都走 PageShell；
- 删除 `renderEditorHeaderOverlay`、image 的 Header 选项；
- header 进入 page flow；
- 验证：header rect 在 page card 内；image 只有一份 header；scroll 后 edge 不覆盖 header。

### Phase C：Sidebar 布局

- tree scope/row 改用 Column；
- 展开/折叠只改 signal；
- 选中态宽度整行；
- 验证：展开后 sibling 行不重叠；选中态转移；宽度不缩。

### Phase D：Tabs

- drag 状态 signal 化；
- gap/避让由 signal 驱动；
- 修正 drag source 命中（pill 标题也作为 source）；
- 验证：拖动后 gap 避让、释放顺序、关闭不消失。

### Phase E：测试与视觉

- 几何断言 + 截图对比；
- 记录 GradedBlur / DragScale / HoverSuppressed 差异。

每个 phase 单独 commit，build/vet/e2e 必须绿；不允许混合多个结构改动。

## 6. 测试设计

### 单元 / 组件

- `layout_test.go`：窗口宽度 -> panel width；pinned 后不跟随；page 切换不重置。
- `page_shell_test.go`：header rect 在 page card 内；body 从 header 下方开始；image/note 都只有一个 header。
- `sidebar_test.go`：展开后 rows 的 Y 单调递增且不重叠；selected row 宽度 = 容器宽。
- `tabs_test.go`：drag Index 信号 -> gap x；release 使用同一 Index；关闭后 tab 消失但其他 tab 保留。

### e2e（真实 View）

- 窗口 resize 后 sidebar 宽度变化；
- 点 folder 展开，Day/Zeta 不重叠；
- 点 tab 切换/关闭；
- 拖 tab 到另一位置，顺序变化且不消失；
- 打开图片页，只有一份 page header；
- 滚动后 header 仍可见、不被 edge 盖。

### 截图

- 常规 page、image page、展开 sidebar、tab drag、dark/light 各一张；
- 对比旧 `reorg/tarn` 基线，记录差异。

## 7. 非目标 / 暂不做

- 不重写 editor 的 block/text 引擎；
- 不恢复 GradedBlur 的 band-only 多层模糊（记录差异）；
- 不恢复 DragScale（v1 无等价 API，记录差异）；
- 不用 fork 补丁绕过布局问题。

## 8. 验收

- `go build ./...` 绿；
- `go vet ./...` 绿；
- e2e 全绿（含 geometry 用例）；
- 关键截图通过；
- 结构上只有一个 PageShell / 一个 header 路径 / 一个 panel width 来源。

## 9. Title bar / window chrome

title bar 必须和 page/sidebar 一样进入 LayoutModel，不能再用零散的 `bar.Left`、`bar.Right`、`HeaderInset` 临时算。

### 9.1 输入

v1 只暴露一个 reader：

```go
type ui.TitleBar struct {
    Height, Left, Right, Bottom float32
    ControlsLeft, ControlsRight float32
}
```

含义：

- `Left/Right`：窗口控件**占用的空间**，给内容留白用；
- `ControlsLeft/ControlsRight`：控件**实际盒子**，用来避免绘制/命中到按钮；
- `Height`：隐藏 title bar 时系统报告的 band 高度；全屏/普通标题栏时为 0；
- macOS：traffic lights 在左，`Left > 0`，`Right = 0`；
- Windows/Linux：caption buttons 在右，`Right > 0`，`Left = 0`；
- 全屏：全为 0。

ChromeLayout 不读 `runtime.GOOS`。平台差异只通过这组数值进入。

### 9.2 输出

```go
type ChromeLayout struct {
    BandHeight      float32
    SidebarLeading  float32 // brand/rows 必须让开 traffic lights
    PageLeading     float32 // page card 左边
    StripLeading    float32 // 第一个 tab
    Trailing        float32 // tab/page 右边，让开 caption buttons
    PanelToggleX    float32
    InspectorToggleX float32
    ControlsClear   []ui.Rect // native controls 的不可绘制/不可命中区
    DragRegion      ui.Rect
}
```

纯函数：

```go
func ComputeChrome(bar ui.TitleBar, windowW float32, panelReveal float32,
    panelOpen bool, inspector bool) ChromeLayout
```

不依赖 `ui.Current()`，可直接表驱动测试。

### 9.3 计算规则

设：

- `band = max(bar.Height, appearance.ChromeBand)`：系统隐藏标题栏时用应用 band；普通标题栏也有自己的 band，不能变成 0；
- `panel = panelReveal`（动画中的 sidebar 宽度，0..target）；
- `nativeLeading = max(bar.Left, bar.ControlsLeft)`；
- `nativeTrailing = max(bar.Right, bar.ControlsRight)`.

则：

1. `BandHeight = band`
2. `SidebarLeading = nativeLeading`：sidebar 品牌行/行内容必须让开 traffic lights
3. `PageLeading = panelOpen ? panel : nativeLeading`
   - sidebar 展开时 page 从 sidebar 右缘开始，traffic lights 在 sidebar 里；
   - sidebar 关闭时 page 从窗口控件之后开始。
4. `StripLeading = panelOpen ? panel + tabStripGap : nativeLeading + CanvasInset`
5. `Trailing = max(nativeTrailing, inspectorToggleReserve)`
6. `PanelToggleX = panelOpen ? panel + toggleInset : nativeLeading + toggleInset`
7. `InspectorToggleX = windowW - Trailing + toggleInset`（如果 inspector 开启）
8. `ControlsClear`：
   - macOS：`{0, 0, ControlsLeft, band}`
   - Windows：`{windowW - ControlsRight, 0, ControlsRight, band}`
   - 全屏：empty
9. `DragRegion`：band 内减去 `ControlsClear`、tab pills、所有按钮；空白 band 和空 tab strip 可 `DragWindow`。

动画期间 `panelReveal` 连续变化，`PageLeading/StripLeading/PanelToggleX` 都连续跟随，不需要每帧重建。

### 9.4 sidebar 两种状态

**panel open**

- sidebar 占 `[0, panel)`；
- 品牌行从 `SidebarLeading` 开始，不压 traffic lights；
- tab strip 从 `panel + gap` 开始；
- page card 从 `panel` 开始；
- panel toggle 在 sidebar 右缘。

**panel closed**

- 没有 sidebar；
- 品牌行不画；
- tab strip 从 `nativeLeading + CanvasInset` 开始；
- page 从 `nativeLeading` 开始；
- panel toggle 在 `nativeLeading + inset`，不能压 traffic lights。

**动画中**

- 用 `panelReveal` 而不是 target bool；
- 所有 leading/toggle 值从同一 reveal 派生；
- 不允许一部分组件用 target、一部分用动画值。

### 9.5 macOS / Windows / 全屏

- macOS：
  - traffic lights 的左边界由 `ControlsLeft` 给出；
  - 不在 lights 上画 tab、按钮、drag 命中；
  - `Right` 可能为 0；
  - 全屏时 traffic lights 隐藏，`Left/ControlsLeft = 0`，page/tab 自动回到窗口左缘。
- Windows/Linux：
  - caption buttons 在右，`ControlsRight` 是按钮区；
  - tab strip 和 page 的 trailing 都减去 `ControlsRight`；
  - 不在按钮区画 inspector toggle；
  - 全屏时 `Right/ControlsRight = 0`，trailing 只剩 inspector toggle。
- 普通标题栏（非 hidden title bar）：
  - `Height = 0`，`Left/Right = 0`；
  - 应用仍画自己的 `appearance.ChromeBand`，不依赖系统按钮；
  - 此时没有 `ControlsClear`。

### 9.6 与 page header 的关系

- title bar band 在 page 外；
- page header 在 PageShell 的 Column 内，从 band 下方开始；
- header 不参与 title bar 的 leading/trailing 计算；
- sidebar 的 leading 只影响 sidebar 内容，不影响 page header；
- page header 的宽度由 page card 宽度决定，不由 `bar.Right` 直接决定；page card 已经按 `Trailing` 收窄。

### 9.7 测试

纯函数表驱动：

| 场景 | 断言 |
| --- | --- |
| macOS panel closed | tab/page x ≥ `bar.Left`; 内容不与 `ControlsClear[0]` 相交 |
| macOS panel open 0/50/100% | `StripLeading`/`PageLeading` 连续且 ≥ panel；brand x ≥ `bar.ControlsLeft` |
| Windows panel closed | tab/page 右缘 ≤ `windowW - bar.Right`; 不与 caption 区相交 |
| Windows panel open | 同上；panel toggle 不在 caption 区 |
| 全屏 | leading/trailing 只由 app inset 决定；无 ControlsClear |
| 普通标题栏 | band = ChromeBand；Left/Right = 0 |
| inspector 开 | trailing 至少 inspector toggle 宽度 |

集成/e2e：

- 窗口 resize：panel closed 时 page 左边距随 `bar.Left` 变；
- panel open/close 动画：tab strip 连续移动，不跳；
- macOS/Windows 用注入的 `ui.TitleBar` 值跑同一套几何断言；
- 截图：macOS 左灯、Windows 右按钮、全屏三态各一张。

测试注入方式：`ChromeModel` 接受 `ui.Reader[ui.TitleBar]`；App 生产实现用 `ui.Current().TitleBar()`，测试用固定 `ui.NewSignal(ui.TitleBar{...})`。不在新代码里读 `runtime.GOOS`。

## 10. Title bar 里给 tab bar 的空间

> 上一节只定义了 `StripLeading/Trailing`，还不够：tab strip 是 title band 里的一个**行区域**，必须和 brand row、traffic lights、caption buttons、window drag 区一起分区。

### 10.1 TitleZones

```go
type TitleZones struct {
    Band      ui.Rect // 整个 title band
    Brand     ui.Rect // sidebar 品牌行（open 时）
    Tabs      ui.Rect // tab strip 行（TabsOutside 时）
    Drag      []ui.Rect // 剩余可拖窗口区
    Controls  []ui.Rect // 不可绘制/命中区
}
```

输入：

```go
type TitleInput struct {
    Bar          ui.TitleBar
    WindowW      float32
    PanelReveal  float32 // 0..target
    PanelOpen    bool
    TabsOutside  bool
    TabHeight    float32
    BrandInset   float32
    TabGap       float32
    TabTop       float32 // 0 = 垂直居中
}
```

### 10.2 Band

```go
bandH := max(Bar.Height, appearance.ChromeBand)
Band  = {0, 0, WindowW, bandH}
```

- 有 tabs outside：`bandH >= TabHeight + 2*TabTop`
- 没有 tabs outside：band 仍保留给窗口控件和 drag；tab 行在 page header 内，不在 band 里。

### 10.3 Brand 区

panel open（含动画中）：

```go
brandX := max(nativeLeading, 0)
brandW := max(PanelReveal - brandX, 0)
Brand  = {brandX, 0, brandW, bandH}
```

- macOS traffic lights 在 `nativeLeading` 之内，品牌行从灯后开始；
- panel 宽度小于 lights 区时，Brand 宽度为 0，不画品牌文字；
- panel closed 时 Brand 为空。

### 10.4 Tabs 区

`TabsOutside=true`：

```go
tabsX := max(PanelReveal, nativeLeading)
if PanelOpen {
    tabsX += TabGap
} else {
    tabsX += CanvasInset
}
tabsRight := WindowW - Trailing
tabsY := 0
if TabTop == 0 {
    tabsY = max((bandH-TabHeight)/2, 0)
} else {
    tabsY = TabTop
}
Tabs = {tabsX, tabsY, max(tabsRight-tabsX, 0), TabHeight}
```

`TabsOutside=false`：

- `Tabs` 在 page card 的 header 行里，不在 band；
- band 里只有 Brand、控件、drag；
- tab 的左右边界复用 PageShell 的 `PageLeading/Trailing`，保证和 page card 对齐。

约束：

- `Tabs.X >= nativeLeading`，绝不相交 `ControlsClear`；
- `Tabs.X + Tabs.W <= WindowW - nativeTrailing`；
- panel 动画时 `tabsX` 用 `PanelReveal` 连续变化；
- panel open 但 `PanelReveal < nativeLeading` 时，tabs 仍从 `nativeLeading` 开始，不能压 traffic lights。

### 10.5 Drag 区

从 Band 减去以下区域：

- `Controls`（traffic lights / caption buttons）；
- `Brand`；
- `Tabs`（tab pill 和 + 按钮是子命中；空 tab strip 仍可拖）；
- 任何标题栏按钮（panel toggle / inspector toggle / window menu）。

结果写入 `Drag []Rect`，只对空白 band 和空 tab strip 调 `DragWindow()`。不能对整个 band 无条件 `DragWindow()`，否则会像当前 tab 一样把子元素拖拽吞掉。

### 10.6 sidebar 开/关时的 title 布局

**open**

```
[lights][ brand ][ tabs ................ ][ caption ]
        panel edge
```

- 品牌区在 sidebar 内；
- tab 从 sidebar 右缘开始；
- page 从 sidebar 右缘开始。

**closed**

```
[lights][ tabs .......................... ][ caption ]
```

- 无品牌区；
- tab 从 lights 后开始；
- page 也从 lights 后开始。

**动画中**

- `Brand` 宽度和 `Tabs.X` 都从 `PanelReveal` 连续派生；
- 不允许一个用 target bool、一个用动画值；
- `TabTop` 固定，不随 panel 变化。

### 10.7 与 `TabsOutside` 配置

- `TabsOutside=true`：tab 行就是 title band 的一行，page 从 band 下开始；
- `TabsOutside=false`：tab 行在 page card 顶部；title band 不为其留高度，但仍保留控件和 drag；
- 两种模式共用 `TitleZones`，只是 `Tabs` 的父容器不同；
- 用户切换配置时只改 `TabsOutside` signal，不重建整树。

### 10.8 测试

纯函数表驱动：

| 场景 | 断言 |
| --- | --- |
| macOS panel closed | Tabs.X ≥ Bar.Left；Tabs 不与 Controls[0] 相交 |
| macOS panel open 0/50/100% | Tabs.X 连续；Brand 从 lights 后开始；Brand 与 Tabs 不相交 |
| Windows panel open/closed | Tabs 右缘 ≤ WindowW - Bar.Right；Tabs 不与 caption 区相交 |
| 全屏 | Controls 为空；Tabs.X 只由 app inset 决定 |
| TabsOutside=false | Tabs 不在 Band；Band 的 Drag 覆盖剩余空白 |
| 极窄窗口 | Tabs.W 不为负；低于最小宽度时 tab 横向滚动，不挤掉控件 |

集成/e2e：

- 拖动 tab：pointer 起点在 Tabs 区内，不触发 window drag；
- 点击空 tab strip：能拖窗口；
- 点击 traffic lights 右侧空白：不误触 tab；
- resize：Tabs.W 连续变化，tab 数不变；
- 截图：macOS open/closed、Windows open/closed、全屏、tabs inside/outside。


## 11. Title bar 最终命名与平台分区（覆盖第 10 节的 Brand/Caption 命名）

### 11.1 `TabsInside`，默认 false

```go
TabsInside *ui.Signal[bool] // default false
```

语义：

| 值 | tab strip 位置 |
| --- | --- |
| `false`（默认） | title band 内，page 上方 |
| `true` | page card 的 header 行内 |

旧字段 `TabsOutside` 删除，不再保留同义字段，避免两处布尔值打架。

### 11.2 通用 slot，不再叫 brand / caption

title band 从外到内是：

```go
type TitleZones struct {
    Band ui.Rect
    // 平台窗口控件：不可绘制、不可命中
    LeadingNative  ui.Rect // macOS traffic lights；Windows 为空
    TrailingNative ui.Rect // Windows/Linux caption buttons；macOS 为空
    // 应用自己的槽位：内容由页面决定
    LeadingAccessory  ui.Rect // 品牌、左侧 sidebar toggle、菜单等
    TrailingAccessory ui.Rect // inspector toggle、右侧 sidebar toggle 等
    Tabs ui.Rect
    Drag []ui.Rect
}
```

`LeadingAccessory` / `TrailingAccessory` 是**通用槽位**，不再假设一定是 brand 或 caption：

- 左侧：可以放 brand，也可以放 sidebar toggle，或两者组合；
- 右侧：可以放 inspector toggle，也可以放 sidebar toggle；
- 槽位只给 rect 和宽度，内容由 App 注入；
- 平台窗口控件永远单独占 `LeadingNative/TrailingNative`，不混入 accessory。

### 11.3 正确的平台布局

macOS（traffic lights 在左，无右侧 caption）：

```
[ traffic lights ][ leading accessory ][ tabs ................ ][ trailing accessory ]
                   ^ sidebar brand / toggle
```

Windows/Linux（caption buttons 在右，左侧可放 brand）：

```
[ leading accessory ][ tabs ................ ][ trailing accessory ][ caption buttons ]
  ^ brand or sidebar toggle
```

- **Windows 的 controls 不在左边**；`LeadingNative` 为空，`TrailingNative` 是 caption buttons。
- macOS 的 `TrailingNative` 为空，`TrailingAccessory` 直接到窗口右缘。
- 两侧都可以放一个 sidebar toggle：左侧控制左侧 panel，右侧控制 inspector/右侧 panel。
- Windows 左侧允许放 brand；macOS 左侧 brand 必须在 traffic lights 之后。

### 11.4 槽位宽度

```go
type TitleInput struct {
    Bar ui.TitleBar
    WindowW float32
    PanelReveal float32
    PanelOpen bool
    TabsInside bool
    TabHeight float32
    LeadingAccessoryWidth float32
    TrailingAccessoryWidth float32
    TabGap, CanvasInset float32
}
```

宽度规则：

```go
leadingNative  = max(bar.Left, bar.ControlsLeft)
trailingNative = max(bar.Right, bar.ControlsRight)

LeadingAccessory.X = leadingNative
LeadingAccessory.W = max(LeadingAccessoryWidth, 0)

Tabs.X = leadingNative + LeadingAccessory.W + TabGap
Tabs.Right = WindowW - trailingNative - TrailingAccessory.W
```

panel open 时：

- 若左侧 accessory 是 sidebar 的 brand，它位于 sidebar 内：
  `LeadingAccessory.X = leadingNative`
  `LeadingAccessory.W = max(PanelReveal - leadingNative, 0)`
  `Tabs.X = max(PanelReveal, leadingNative+LeadingAccessoryWidth) + TabGap`
- 若左侧 accessory 是 sidebar toggle，toggle 仍放在 sidebar 外/边缘，宽度固定。
- `Tabs.X` 不能小于 `leadingNative + LeadingAccessory.W`，也不能大于 `Tabs.Right`。

panel closed 时：

- `LeadingAccessory` 在窗口左侧，`X=leadingNative`；
- Windows 可放 brand，macOS 只能放 toggle；
- `Tabs.X = leadingNative + LeadingAccessory.W + TabGap`。

### 11.5 垂直与窄窗口

- **垂直居中**：`Tabs.Y = round((BandHeight - TabHeight)/2)`；不随 panel/page 变化。
- **横向滚动**：`Tabs.W` 变窄时不隐藏/压缩控件；tab strip 内部 `ScrollView` 横向滚。
- 最小 tab strip 宽度：`MinTabStrip = tabHeight + tabGap + plusWidth`；低于它仍保留滚动，不把 tab 挤成 0 宽。
- 控件优先：`LeadingNative/TrailingNative/Accessories` 永远先占位，剩余空间给 `Tabs`；`Tabs.W = max(Tabs.Right-Tabs.X, MinTabStrip)` 时允许越过 trailing accessory 吗？不允许；窗口窄到不够时，accessory 收起优先级由 App 定义（先隐藏 brand 文本，再隐藏 toggle 文本，但按钮本身保留）。

### 11.6 Drag 区

`Drag = Band - Controls - Accessories - Tabs - 标题栏按钮`。

- tab pill / + 不拖窗口；
- 空 tab strip 可拖窗口；
- accessory 内按钮不拖窗口；
- 平台控件区绝不拖窗口、绝不绘制。

### 11.7 测试

| 场景 | 断言 |
| --- | --- |
| 默认 `TabsInside=false` | Tabs 在 Band 内，page 从 Band 下开始 |
| `TabsInside=true` | Tabs 在 page header，Band 内无 Tabs |
| macOS 左 lights | `LeadingAccessory.X >= ControlsLeft`，Tabs 不压 lights |
| Windows 右 caption | `Tabs.Right <= WindowW - ControlsRight`，caption 不与 tabs/accessory 相交 |
| Windows 左侧 brand | brand 在 leading accessory，tabs 从 brand 右缘开始 |
| 两侧 toggle | leading/trailing accessory 各一个，互不相交 |
| 垂直居中 | `Tabs.Y == (BandHeight-TabHeight)/2` |
| 窄窗口 | Tabs.W 不小于最小宽度；tab 横向滚动；caption 仍完整 |
| panel open 0/50/100% | brand/tabs 连续移动，不跳 |

## 12. 组件拆分与解耦

目标：改 `LayoutModel` / `ComputeChrome` 时，brand、toggle、tabs、page body、sidebar 内容都不需要改。

### 12.1 包边界

```
internal/shell/layout       纯几何：LayoutModel、ComputeChrome、TitleZones
internal/ui/pageshell         已有的 page frame/slots，复用，不重写
internal/shell/titlebar       渲染 title band 和 slots，不知道 slot 内容
internal/shell/page            PageShell 组合：page card + header + body
internal/shell/features/tabs   只接收 TabStripModel + ui.Rect
internal/shell/features/sidebar 只接收 PanelFrame + ui.Reader[float32]
internal/shell/workbench       唯一同时 import layout 和 features 的包
internal/shell/app             动作/状态装配
```

依赖方向：

```
layout  <- workbench -> features
   ^          |
   |          v
  app      pageshell
```

- `layout` 不 import 任何 feature / editor / image；
- feature 不 import `layout`；
- feature 不读 `App` 全局状态；
- 只有 workbench 做“几何 -> 组件”的接线。

### 12.2 组件只接收矩形/读者

title bar：

```go
type Slot struct {
    // Width 的约束由 layout 决定；View 只负责在给定矩形里画。
    Width SlotWidth
    View  func(rect ui.Rect)
}

type SlotWidth struct {
    Fixed float32
    Min   float32
    Max   float32
    Flex  bool
}

type TitleSlots struct {
    Leading  []Slot
    Trailing []Slot
    Tabs     func(rect ui.Rect)
}
```

- `BrandSlot`、`PanelToggleSlot`、`InspectorToggleSlot` 都是 `Slot`；
- layout 改变时只改 `rect`，`View` 不变；
- slot 内部需要宽度做截断时，用 `rect.W` 或 `ui.Reader[float32]`，不读 panel/window 全局值。

page：

```go
type PageContent struct {
    Header func()
    Body   func()
}
```

- `PageShell` 只负责 PageCard、Header 高度、Body Fill；
- note/image 只提供 `Body`，不提供 header；
- 改 page 布局只改 PageShell 的 frame，不改 note/image。

panel：

```go
type PanelFrame struct {
    Width   ui.Reader[float32]
    Leading float32
}

type PanelContent struct {
    View     func()
    OnResize func(delta float32)
}
```

- sidebar/search/outline/agent 只实现 `View`；
- panel 宽度由 workbench 传入；
- feature 不读 `panelState`。

tabs：

```go
type TabStripFrame struct {
    Rect ui.Rect
}
```

- tabs 只拿 Rect、Tab 列表、active/drag signals；
- 不知道 panel/page/table。

### 12.3 为什么改 LayoutModel 不影响填充组件

例如把 `PageLeading` 从 `nativeLeading` 改成 `nativeLeading + 8`：

- `ComputeChrome` 输出新 `TitleZones`；
- `TitleBar` 把新的 `rect` 传给 `BrandSlot.View` / `PanelToggleSlot.View`；
- slot 内部仍然只是 `ui.Box().Style(s.Width(rect.W), ...)`；
- 不读 `panelWidth`、不读 `bar.Left`，所以不用改。

同理：

- tab strip 从 268 改到 280：tabs 只收到新 `Rect`；
- page header 高度改：PageShell 自己改，note/image body 不变；
- sidebar 宽度改：PanelFrame.Width reader 变，sidebar 内部不读全局。

### 12.4 动作向上，不向下

组件只发意图：

```go
type TitleAction int
const (
    ToggleLeftPanel TitleAction = iota
    ToggleRightPanel
    OpenWindowMenu
)
```

- slot 的 `View` 调 `onAction(ToggleLeftPanel)`；
- App 改 `PanelOpen/Pinned` signal；
- layout 重算矩形；
- 组件不直接改 `LayoutModel`。

### 12.5 共享 pageshell

现有 `internal/ui/pageshell` 已经有 `Frame` / `Slots` / `Render`，应该复用：

- note 和 image 都 mount 同一个 `pageshell.Render`；
- header 作为 `Slots.Chrome` 或 in-flow header；
- body 由 owner 提供；
- 不再新增第二套 page shell。

### 12.6 测试隔离

- `layout`：纯函数表驱动，mac/windows/fullscreen/panel 状态；
- `titlebar`：固定 Rect 的 slot 渲染测试，不依赖 App；
- `page`：固定 frame 的 header/body 几何测试；
- `sidebar`：给定 PanelFrame 的行/展开/选中测试；
- `tabs`：给定 Rect 的点击/拖拽/滚动测试；
- e2e 只验证组合，不替代组件测试。

### 12.7 禁止事项

- feature 里出现 `a.panelState` / `a.window...` / `ui.Current().TitleBar()`；
- slot 内部重新算 panel 宽度；
- page body 自己画 header；
- tabs 自己算 title band 的 y；
- 用 `ui.Box + Translate` 承担布局高度；
- 在 View 构建中写 signal。

## 13. 为什么是这个包布局

### 13.1 先看 Go 的依赖方向

现有依赖：

```
internal/editor  -> internal/ui/*
internal/shell   -> internal/editor, internal/ui/*
```

因此：

- editor 不能 import `internal/shell`，否则循环；
- 共享的 page frame 必须放在 `internal/ui` 或更中立的包；
- shell 专属布局不能塞进 editor。

这决定了 `pageshell` 留在 `internal/ui/pageshell`，而不是 `internal/shell/page`。

### 13.2 三层职责

| 层 | 例子 | 能 import | 不能 import |
| --- | --- | --- | --- |
| UI 原语 | `ui/pageshell`, `ui/theme`, `ui/zlayers` | 标准库、mygo、自身常量 | shell、feature、editor |
| Shell 策略 | `shell/layout`, `shell/workbench` | UI 原语、feature 的 model | editor 内部？可 |
| Feature | `features/sidebar`, `features/tabs` | UI 原语、自己的 model | geometry、App 全局状态 |

- **UI 原语**没有 App/domain 知识，可被 editor 和 shell 共用；
- **Shell 策略**知道 panel/page/tabs 的关系，但不画具体 feature；
- **Feature** 只知道自己那块内容，不知道 window/panel/page 拓扑。

### 13.3 为什么 layout 单独成包

候选方案：

1. 放进 `workbench`：
   - 路径短；
   - 但 workbench 已经同时管 `Layout`、渲染、动作、平台，几何无法独立测试；
   - 测试得开 `ui.Tester`，正是当前反复出问题的原因。
2. 放进 `internal/ui`：
   - 方便 editor 用；
   - 但 panel/tabs/page 是 shell 策略，不是通用 UI 原语；会污染 toolkit。
3. 每个 feature 自己算：
   - 重复公式，macOS/Windows 分支散落，必然再次不一致。
4. 单独 `internal/shell/layout`：
   - 纯函数、无 `ui.Current`、无 feature import；
   - 可用表驱动测试所有平台/panel 状态；
   - workbench 是唯一调用方，feature 不 import。

选 4。

> 包名用 `layout`；类型叫 `WorkbenchLayout` / `TitleLayout`，避免和 `workbench.Layout` 同名混淆。

### 13.4 为什么 titlebar 渲染独立

`internal/shell/titlebar`（不是 `chrome/titlebar`，减少一层）：

- 只做 band、slot、drag 区、原生控件避让；
- 不决定 slot 里是 brand 还是 toggle；
- slot 内容由 App 注入；
- 可以脱离 App 用固定 `TitleZones` 做渲染测试。

如果放进 workbench：

- workbench 会重新变成“几何 + 渲染 + 动作”大包；
- titlebar 的 slot/drag 测试又得走整窗。

### 13.5 为什么 App 仍是装配层

App 知道 domain、document、settings、platform，但它不应该知道“tab 从 x=268 开始”。

- App 提供 feature 内容、动作、状态；
- layout 输出矩形；
- titlebar/page/panel/tabs 按矩形渲染；
- workbench 把三者接起来。

这样改 `LayoutModel` 只影响 layout 和 workbench，不影响 feature。

### 13.6 最终包名修正

- `internal/shell/layout` → **`internal/shell/layout`**（纯函数，避免和 workbench.Layout 混淆）
- `internal/shell/chrome/titlebar` → **`internal/shell/titlebar`**
- `internal/ui/pageshell` 保持不动，继续作为 note/image 共享 page frame。

### 13.7 依赖规则（可 CI 检查）

- `internal/shell/layout` 不得 import `internal/shell/features/*`、`internal/editor`、`internal/shell/app`；
- `internal/shell/features/*` 不得 import `internal/shell/layout`、`internal/shell/workbench`；
- `internal/ui/*` 不得 import `internal/shell/*`；
- 只有 `internal/shell/workbench` 和 `internal/shell/app` 可以同时依赖 layout 与 features。

## 14. 命名审查与最终命名

命名原则：

1. **方向中性**：布局用 `Leading/Trailing`，不用 `Left/Right`；`Left/Right` 只保留给 mygo 的物理字段。
2. **枚举优先于布尔**：能有两种以上含义的，不用 bool。
3. **通用层不放产品词**：`brand` / `caption` / `inspector` 不进入 titlebar/layout 的通用契约。
4. **区分系统与 App**：原生窗口控件是 `System`，App 自己放的是 `Slot`。
5. **页面不叫 editor**：note 和 image 都是 document content，image 不是 page kind。
6. **避免 package 名 stutter**：包已经叫 `layout`，类型不再叫 `Geometry`。

### 14.1 推荐命名表

| 现在/草案 | 建议 | 理由 |
| --- | --- | --- |
| `LayoutModel` | `WorkspaceLayout` | 包含 window/panel/page/tabs，不只是“layout model” |
| `ChromeLayout` | `TitleLayout` | 实际只描述 title bar |
| `TitleZones` | `TitleLayout` | zones + rects 是同一结果 |
| `ComputeChrome` | `ComputeTitleLayout` | 明确计算对象 |
| `TabsInside bool` | `TabStripDock` enum | bool 语义反直觉；以后可能有第三种位置 |
| `TabStripDock` 值 | `DockTitleBar`（默认）/ `DockPageHeader` | 直接说停靠位置 |
| `PageKind` | `PageMode` | 不是“页面类型”而是展示模式 |
| `PageEditor` | `PageDocument` | image 也是 document，不是 editor |
| `PageHome` | `PageOverview` | 和产品语义一致 |
| `PageFlat bool` | `PageDress` enum | `Card` / `Flat`，以后可扩展 |
| `Panel`（新模型） | `Sidebar` | 产品语言是 sidebar；panel 太泛 |
| `PanelOpen` | `LeadingSidebarOpen` | 方向明确；右侧可有另一个 sidebar |
| `PanelWidth` | `LeadingSidebarWidth` | 同上 |
| `TrailingSidebar` | inspector/右侧 sidebar | 不再混用 panel/inspector |
| `PanelFrame` | `SidebarFrame` | 只给 sidebar 内容 |
| `PanelContent` | `SidebarContent` | 同上 |
| `PageContent` | `PageParts` | Header/Body 是 parts，不是 content 数据 |
| `Slot` | `TitleSlot` | 通用词加限定 |
| `SlotWidth` | `TitleSlotSize` | 含 fixed/min/max/flex |
| `LeadingNative` | `LeadingSystem` | 原生窗口控件 |
| `TrailingNative` | `TrailingSystem` | 同上 |
| `LeadingAccessory` | `LeadingApp` / `LeadingSlotZone` | App 自己的槽位 |
| `TrailingAccessory` | `TrailingApp` | 同上 |
| `ControlsClear` | `SystemHitAreas` | 不可绘制/不可命中区 |
| `Drag []Rect` | `DragRegions` | 复数，明确 |
| `PageLeading` | `ContentLeading` | 同时用于 page/tab，不只 page |
| `StripLeading` | `TabStripLeading` | 明确对象 |

**2026-12-14 落定**：上表早期的 `PageMode`/`PageDocument`/`PageOverview`/`PageSpec` 没有采用。实际落地的名字是 `workbench.Mode`（值 `Document`/`Overview`）、`workbench.MainSurface`（`Surface` 已被侧栏 surface 占用，不能复用）、`theme.MainColumn`/`theme.MainGutter`、`surface.Options`。

### 14.2 为什么 `TabStripDock` 比 `TabsInside` 好

`TabsInside=false` 需要读者记住“false 是外面”，非常容易写反；实际已经出现过一次 `TabsOutside/TabsInside` 混淆。

```go
type TabStripDock uint8

const (
    DockTitleBar TabStripDock = iota // default
    DockPageHeader
)
```

- 默认值就是 `DockTitleBar`，不需要“false 代表什么”；
- 第三个位置（例如底部）可以直接加值；
- 日志里打印 `DockTitleBar` 比 `false` 可读。

### 14.3 为什么 `PageDocument` 而不是 `PageEditor`

- image viewer 不是 editor，但它和 note 共享 PageShell；
- `PageDocument` 表示“文档内容页”，内容可以是 note/image；
- `PageOverview` 表示 collection home；
- `Image` 不进入 PageMode，避免再次分叉。

### 14.4 为什么保留 `Leading/Trailing`

- macOS/Windows 的物理位置不同，但逻辑上都是“前/后”；
- RTL 时 `Leading` 自然映射到右侧；
- 物理 API 的 `Left/Right/ControlsLeft/ControlsRight` 保持原名，只在 `ComputeTitleLayout` 入口转换一次。

### 14.5 建议冻结

Phase A 开始前先冻结这些名字，后续不再重命名。重命名成本远低于语义混淆成本。

## 15. Page 的命名与拆分

### 15.1 只有一个 PageShell

`page` 不是一种“编辑器页面”或“图片页面”，而是窗口里的内容容器：

```
Page
 ├─ PageHeader
 ├─ PageMetadata
 └─ PageBody
     ├─ note editor
     ├─ image viewer
     └─ overview
```

- `PageMode` 只区分 `PageDocument` / `PageOverview`；
- image 不是 PageMode，是 `PageDocument` 的 body；**2026-12-13 起该 body 住在 note editor 的页 surface**（`internal/shell/editor/surface` 的 media body：`media.go`/`media_view.go`），不再是独立页包；
- header 属于 Page，不属于 editor/image；图片页的 frame/header/metadata/lifecycle 因此全部由 note editor 页提供；
- `features/imagepage` 已删除：`imagepage` 不能再有自己的 page/header 概念；lightbox/viewer 仍是独立 overlay，不并入页。

### 15.2 共享 frame：`internal/ui/mainarea`

不新建 `internal/shell/page`，复用共享 frame 包 `internal/ui/mainarea`（包名 `mainarea`）：

| 现在 | 建议 | 原因 |
| --- | --- | --- |
| `pageshell.Frame` | `mainarea.MainFrame` | 避免通用 `Frame` |
| `pageshell.Slots` | `mainarea.MainSlots` | 明确 slot 属于主内容区 |
| `pageshell.Render` | `mainarea.RenderMain` | 动词 + 对象 |
| `pageshell.MetadataRow` | `mainarea.MainMetadata` | 明确是主内容区的 metadata |
| `Slots.Chrome` | `MainSlots.Header` | header 不是“chrome” |
| `Slots.Content` | `MainSlots.Body` | 内容就是 body |
| `Slots.Metadata` | `MainSlots.Metadata` | 保持 |

**2026-12-14 supersession**：上表早先的 `PageFrame`/`PageSlots`/`RenderPage`/`PageMetadata` 重命名已被取代。包 `internal/ui/pageshell` 改为 `internal/ui/mainarea`，公开名只保留 `MainFrame`/`MainSlots`/`RenderMain`/`MainMetadata`，方法 `PageTop` 改为 `MainTop`；`ContentTop`、`MetadataGap` 和 `MainSlots` 的 `Header/Metadata/Body/Sheet` 字段不变。不再有 `Page*` 名字，也不保留别名。最终决策见 §17.4。

**2026-12-14 补充（W3 回归与 V3 修正）**：W3 的页面几何 API 又引入了
`layout.PageInput/PageOutput/ComputePage`、`workbench/page_frame.go`、`render_page.go`、
`PageBounds` 等 shell 层 `Page*` 名字，和本节“不再有 Page* 名字”冲突。冻结设计
[`shell-design.md`](shell-design.md) V3 已把它们统一改为 `Content*`：
`ContentInput/ContentOutput/ComputeContent`、`window/content.go`、`render_main.go`、
`ContentBounds`；`Page` 只保留在 editor/渲染层表示实际文档页/纸张。
容器仍叫 `MainArea`，split 叶仍叫 `Pane`。

`MainFrame` 字段：

```go
type MainFrame struct {
    BodyTop        float32 // body 第一行的 y
    HeaderHeight   float32
    MetadataHeight float32
    Dress          MainDress // Card | Flat
    Radius         float32
}
```

### 15.3 workbench 侧的 PageSpec

workbench 不再叫 `PageSurface`（和 UI 元素 surface 混淆）：

```go
type PageSpec struct {
    Mode  PageMode
    Dress PageDress
}
```

- `Mode`：`PageDocument` / `PageOverview`
- `Dress`：`PageCard` / `PageFlat`
- 只有 workbench 决定 spec；
- body 和 header 由 workbench 按 spec 注入。

**2026-12-14 supersession**：类型名最终定为 `MainSurface`（同包已有侧栏的 `Surface`，直接叫 `Surface` 会冲突）；字段仍是 `Kind Mode` 和 `Flat bool`，`PageSpec`/`PageDress` 提案未采用。小写 helper 最终是 `mainSurface`/`topInset`/`drawn`/`override`。

### 15.4 Page 相关命名表

| 现在 | 建议 | 理由 |
| --- | --- | --- |
| `PageKind` | `PageMode` | 已定 |
| `PageEditor` | `PageDocument` | image 也是 document |
| `PageHome` | `PageOverview` | 产品语义 |
| `PageSurface` | `PageSpec` | 避免和 ui.Element/Surface 混淆 |
| `PageSurface.Kind` | `PageSpec.Mode` | 同上 |
| `PageSurface.Flat` | `PageSpec.Dress` | 枚举优先 |
| `renderEditorCanvas` | `renderPageBody` | 它画的是 page body，不是 editor canvas |
| `renderCollectionHome` | `renderOverviewBody` | 明确 body |
| `renderEditorHeaderOverlay` | 删除 | header 由 Page 画 |
| `editorHeaderModel` | `documentHeaderModel` | note/image 共用 |
| `editorHeaderH` | `documentHeaderH` | 同上 |
| `pageTopInset` | `pageBodyTop` | 明确 body |
| `editorEdge` | `pageScrollEdge` | edge 属于 page |
| `imageSurfaceOptions.Header` | 删除 | image 只是 body，header 由 note editor 页画 |
| `imagepage.SurfaceOptions` | `noteeditor.PageOptions` + `MediaCallbacks` | 图片并入 note editor 页 surface：page chrome 选项与 note 共用，media 回调只留开 viewer/复制/加载完成 |

**2026-12-13 supersession**：`imagepage` 一行已被取代——图片 body 并入 note editor 页 surface（`internal/shell/editor/surface` 的 media body：`media.go`/`media_view.go`），`internal/shell/features/imagepage` 删除；原则不变：image 仍是 `PageDocument` 的 body、header 属于 Page。三份预览面（image/table/mermaid）另合并为 `internal/shell/features/viewer`，`internal/ui/preview/viewer` 只留渲染契约（详见 reorg-plan 决策 25）。

**2026-12-14 supersession**：上表 `PageKind`/`PageEditor`/`PageHome` 已落为 `Mode`/`Document`/`Overview`；`PageSurface` 落为 `MainSurface`（`PageSpec` 未采用，`Kind`/`Flat` 字段名不变）；`theme.PageColumn`/`theme.PageGutter` 落为 `MainColumn`/`MainGutter`；`noteeditor.PageOptions` 落为 `noteeditor.Options`。同一批里 `pageSurface`/`pageTopInset`/`drawnPage`/`pageOverride` 落为 `mainSurface`/`topInset`/`drawn`/`override`，`notePageFrame`/`recordNotePage`/`assertNotePageStill` 落为 `noteFrame`/`recordNote`/`assertNoteStill`。

### 15.5 Page 组件契约

```go
type PageModel struct {
    Spec   PageSpec
    Header func()
    Body   func()
}

func RenderPage(model PageModel)
```

- `Page` 只负责 card/dress、header 高度、metadata、body 区域；
- `Body` 不知道 panel/title bar/tabs；
- `Header` 不知道 note/image；
- note/image/overview 只提供 `Body`。

### 15.6 为什么不再建 `internal/shell/page`

- `pageshell` 已是共享布局原语，editor 也能用；
- 再建 `shell/page` 会出现第二套 page frame；
- workbench 已经是 page 的组装者，不需要多一层；
- 只有以后 page host 出现独立状态（多 page 缓存、page 动画）才值得抽 `shell/pagehost`，届时叫 `Host`，避免 `page.Page` stutter。

### 15.7 测试

- `pageshell`：给定 `PageFrame` 的 header/body/metadata 几何；
- workbench：`PageSpec` + body 注入，不测 note/image 内容；
- note/image：只测自己的 body；
- e2e：note/image 都只有一个 header；body 从 header 下方开始。

## 16. Main content area 的命名：Page / MainArea / Buffer

### 16.1 候选比较

| 名字 | 优点 | 问题 |
| --- | --- | --- |
| `Page` | 和 card/header/body/paper 视觉一致；note/image 共用 | 容易和“分页”混淆；overview 不是纸页 |
| `Buffer` | 开发者熟悉 | 它是**数据**不是视图；`textengine.NewBuffer` 已存在；image/overview 不是 buffer |
| `Main` | 直观 | 和 `main` 函数/包冲突；单独一个 `Main` 太泛 |
| `MainArea` | 明确“主内容区域”；不暗示文本 | 稍长，但只用于布局区域 |
| `Canvas` | 形象 | 和 workbench canvas、editor paint canvas 冲突 |
| `Content` | 通用 | 和 editor Content 类型、页面 content 语义冲突 |
| `Surface` | UI 术语 | 和 `ui.Element`/Surface 冲突 |

### 16.2 结论

**两个概念分开：**

```go
MainArea   // 窗口布局区域：title bar + sidebar 之外的主内容区
Page       // MainArea 里的页面壳：card/header/metadata/body
Buffer     // 只表示文本/文档数据，不表示视图
```

树：

```
Window
 ├─ Chrome (title bar / tabs)
 └─ MainArea
     ├─ Sidebar(s)
     └─ Page (PageDocument | PageOverview)
         ├─ PageHeader
         ├─ PageMetadata
         └─ PageBody (note | image | overview)
```

- `MainArea` 是**几何区域**，只有 rect/insets，不含 header/body；
- `Page` 是**视觉页面壳**，可以 card 或 flat；
- `Buffer` 留给 `textengine`/document 数据层，不进入 shell 布局。

### 16.3 为什么不叫 Buffer

- note 有 buffer，image 没有，overview 更没有；
- buffer 表示可变文本内容，不表示“主内容区”；
- 已有 `textengine.NewBuffer`，再叫 Buffer 会混淆数据与视图；
- 如果以后支持多 buffer，buffer 是文档模型，不是窗口区域。

### 16.4 为什么不叫 Main

- Go 里 `main` 是入口语义；
- `Main` 单独出现无法判断是区域、函数还是包；
- `MainArea` 明确是布局区域，且能和 `Sidebar` 对称。

### 16.5 重命名

| 现在 | 建议 |
| --- | --- |
| `contentPane` / `canvas`（布局区域） | `MainArea` |
| `RenderCanvas` port | `RenderMainArea` |
| `renderEditorCanvas` | `renderMainArea` |
| `pageTopInset` | `mainAreaTop`（如果描述区域）或保留 `pageBodyTop`（如果描述 page body） |
| `ContentLeading` | `MainAreaLeading`（区域） |
| `PageLeading` | 保留（page card 的左缘） |
| `PageSpec` | 保留 |
| `PageMode` | 保留 |
| `PageFrame` | 保留 |
| `Buffer` | 只用于 textengine/document |

### 16.6 边界规则

- `MainArea` 不知道 header/body，只知道自己从哪开始、到哪里结束；
- `Page` 不知道 sidebar/title bar，只知道自己的 card/frame；
- `PageBody` 不知道 MainArea/Page，只填满 given rect；
- `Buffer` 不知道 UI，只被 editor/document 读写。

这样命名后：

- 说“主内容区”时用 `MainArea`；
- 说“页面壳/卡片/header”时用 `Page`；
- 说“文本数据”时用 `Buffer`；
- 三者不会再互相借用名字。

## 17. Page 是否保留：建议取消 Page，统一为 MainArea

### 17.1 Page 的问题

`Page` 只在 note 的“纸张/卡片”形态下自然：

- image viewer 不是 page，它是内容；
- overview 是 cardless 主内容，不是 paper page；
- flat 模式没有 page card；
- 未来可能有并排 pane、preview、diff，不是 page；
- `PageMode/PageSpec/PageBody/PageHeader/PageFrame` 一路带着 paper 隐喻，命名负担越来越重；
- 真正稳定的概念是“窗口主内容区”，不是“页”。

所以 `Page` 不是最佳选择。它应该是 **Card 这种 dress 的名字**，不是主内容容器的名字。

### 17.2 统一为 MainArea

```go
MainArea
 ├─ MainHeader
 ├─ MainMetadata
 └─ MainBody
     ├─ note editor
     ├─ image viewer
     └─ overview
```

- `MainArea` 是主内容区，也是唯一的容器；
- `MainHeader` / `MainBody` 不再叫 PageHeader/PageBody；
- `MainMode`：`MainDocument` / `MainOverview`；
- `MainDress`：`MainCard` / `MainFlat`；
- image 只是 `MainDocument` 的 body；
- card 只是 `MainDress` 的一种，不再是一个页面类型。

### 17.3 命名表

| 旧 | 新 | 说明 |
| --- | --- | --- |
| `Page` | `MainArea` | 主内容容器 |
| `PageMode` | `MainMode` | `MainDocument` / `MainOverview` |
| `PageDocument` | `MainDocument` | note/image |
| `PageOverview` | `MainOverview` | overview |
| `PageDress` | `MainDress` | `MainCard` / `MainFlat` |
| `PageSpec` | `MainSpec` | Mode + Dress |
| `PageFrame` | `MainFrame` | geometry |
| `PageHeader` | `MainHeader` | header |
| `PageMetadata` | `MainMetadata` | metadata |
| `PageBody` | `MainBody` | body |
| `PageSlots` | `MainSlots` | Header/Body/Metadata |
| `PageLeading` | `MainLeading` | 主内容左缘 |
| `pageTopInset` | `mainTop` | 主内容区顶部 |
| `renderPageBody` | `renderMainBody` | 画 body |
| `imagepage` | `imagebody`（note editor 的 media body） | 不是独立页：body 并入 `shell/editor/surface`（`media.go`/`media_view.go`），`features/imagepage` 删除 |
| `pageshell` | `mainarea`（包名可后定） | 共享 frame |

`MainArea` 的“Area”不是布局区域的重复，而是明确它是主内容容器；`MainFrame` 是它的几何。

**2026-12-13 supersession**：上表 `imagepage → imagebody` 一行按“body 住在 note editor 页 surface”落——`features/imagepage` 删除，page frame/header/metadata/lifecycle 由 note editor 页提供，viewer 仍是独立 overlay；`MainArea`/`MainBody` 的命名结论不受影响（image 仍是 body，不是 page kind）。

### 17.4 包命名（已落定）

共享 frame 包已由 `internal/ui/pageshell` 改为 `internal/ui/mainarea`，包名 `mainarea`：

```go
mainarea.MainFrame
mainarea.MainSlots
mainarea.RenderMain
mainarea.MainMetadata
```

- 和 `MainArea` 概念一致；
- editor/image 都能 import；
- 不引入 Page 隐喻；
- 公开名不再保留任何 `Page*`：`MainFrame.MainTop`（`ContentTop` 不变）、`MainSlots` 的 `Header/Metadata/Body/Sheet`、`MetadataGap` 均不变；
- **2026-12-14 supersession**：此前“包名 `pageshell`、类型 `PageFrame`/`PageSlots`/`RenderPage`/`PageMetadata`”的命名决定作废。包名与类型名一起改为 `Main*`，不保留别名、不再讨论第二个包名；§15.2 的表与本条是同一个决定。
- **2026-12-14 identifier 收尾**：workbench 的公开名也不再带 Page：`workbench.Mode`（`Document`/`Overview`）、`workbench.MainSurface`、`theme.MainColumn`/`theme.MainGutter`、`noteeditor.Options`。

### 17.5 为什么不是 Buffer/Main/Canvas

- `Buffer`：数据层，不是视图；
- `Main`：Go 入口语义，单用太泛；
- `MainArea`：明确区域，和 `Sidebar` 对称；
- `Canvas`：和 workbench canvas/editor paint 冲突。

### 17.6 边界

- `MainArea` 不知道 sidebar/title bar，只知道自己的 frame；
- `MainHeader` 不知道 note/image；
- `MainBody` 只填满 given rect；
- `Buffer` 仍然是 textengine/document 的数据，不进入 UI 命名。

### 17.7 结论

**Page 不是最佳命名；它应该被降级为 `MainDress=Card` 的视觉描述，而不是主内容容器。**  
主内容统一叫 `MainArea`，下有 `MainHeader/MainMetadata/MainBody`；image/overview 只是 body。

## 18. 业界命名调研

### 18.1 主内容区

| 产品/框架 | 主内容区叫法 | 备注 |
| --- | --- | --- |
| VS Code | `Editor` / `EditorPart` / `EditorGroup` | Workbench Parts：Title Bar、Activity Bar、Side Bar、Editor、Panel、Status Bar |
| Qt | `centralWidget` | `QMainWindow` 的中央区域；toolbar/dock 在四周 |
| libadwaita / GTK | `content` | `AdwNavigationSplitView` 的 `sidebar` + `content`；`AdwHeaderBar` 是标题栏 |
| SwiftUI | `content` / `detail` | `NavigationSplitView(sidebar:content:detail:)` |
| Web / ARIA | `main` | `<main>` 是 primary content landmark；CSS grid area 也常用 `main` |
| Zed | `workspace` / `pane` / `item` | workspace 含 pane、tab、dock |
| Obsidian | `workspace` / `leaf` / `view` | workspace 管 splits、leaves、views |
| 设计工具（Figma 等） | `canvas` | 画布，不是文档页 |

观察：

- **Page** 基本只用于文档/网页分页，不用于桌面应用主内容区；
- `EditorPart` 是编辑器中心化命名，不适合 overview/image；
- `centralWidget` 是 Qt 特有；
- `content` 在 GTK/SwiftUI 中最常见；
- `main` 在 Web/ARIA/CSS 中最标准；
- `workspace` 通常指更大的整体，不是单个内容区；
- `canvas` 适合设计工具，不适合文档/图片/overview 混合。

### 18.2 title bar 相关

| 概念 | 常见叫法 |
| --- | --- |
| 标题栏 | `TitleBar`（VS Code/Electron）、`HeaderBar`（GTK/libadwaita）、`Toolbar`/`titlebar`（AppKit） |
| tab 行 | `TabStrip`（Chrome/VS Code）、`TabView`（AppKit） |
| 左侧栏 | `SideBar`（VS Code）、`sidebar`（SwiftUI/GTK）、`Dock`（Zed）、`Tool Window`（JetBrains）、`Navigator`（Xcode） |
| 底部/辅助面板 | `Panel`（VS Code）、`bottom dock`（Zed）、`Debug Area`（Xcode） |
| macOS 窗口按钮 | `traffic lights`（Electron/Apple 社区） |
| Windows 窗口按钮 | `caption buttons` / `caption controls`（Win32/AppWindowTitleBar） |
| 可拖区域 | `drag region`（Windows/Electron） |
| 控件避让 | `titleBarOverlay`（Electron Windows）、`ControlsLeft/Right`（mygo） |

### 18.3 buffer

`Buffer` 在编辑器领域是**数据**：

- Emacs buffer；
- Vim/Neovim buffer；
- VS Code 的 text model / document；
- Zed 的 buffer。

它不表示窗口主内容区。image/overview 没有 buffer。

### 18.4 对命名的结论

1. **Page 不适合作为主内容容器**：业界没有这个用法，且 image/overview 不是纸页。
2. **Buffer 不适合**：它是数据，不是视图。
3. **MainArea 是合理的消歧名，但不是最通用**：
   - 更通用的是 `Content` / `ContentArea` / `Main` / `centralWidget` / `EditorPart`；
   - 我们没有选 `Content`，因为和 editor `Content` 类型冲突；
   - 没有选 `Main`，因为 Go `main` 语义和单独类型名太泛；
   - `MainArea` 明确“主内容区域”，与 `Sidebar` 对称。
4. 如果更贴近业界，可用：
   - `ContentArea`（最像 GTK/SwiftUI）；
   - `CentralArea`（最像 Qt）；
   - `EditorPart`（只在编辑器中心化时可接受，不推荐）。
5. title bar 用 `TitleBar` / `TitleLayout` / `TabStrip` / `SideBar` / `Panel`，与业界一致；平台控件用 `SystemControls`，避免 `caption`/`traffic lights` 进入通用契约。

### 18.5 最终建议

保持：

```
WorkspaceLayout
MainArea / MainHeader / MainMetadata / MainBody
MainMode / MainDress / MainFrame / MainSpec
TitleLayout / TitleSlot / TabStripDock
LeadingSystem / TrailingSystem / LeadingApp / TrailingApp
SidebarFrame / SidebarContent
```

如果团队更看重“业界最常见”，把 `MainArea` 换成 `ContentArea` 即可；两者都不影响组件边界。`Page` 和 `Buffer` 不建议作为主内容容器名。

### 18.6 参考

- VS Code Workbench Parts：<https://github.com/microsoft/vscode/blob/main/src/vs/workbench/services/layout/browser/layoutService.ts>
- Qt `QMainWindow::centralWidget`：<https://doc.qt.io/qt-6/qmainwindow.html>
- libadwaita `NavigationSplitView` sidebar/content：<https://gnome.pages.gitlab.gnome.org/libadwaita/doc/main/class.NavigationSplitView.html>
- SwiftUI `NavigationSplitView`：<https://developer.apple.com/documentation/swiftui/navigationsplitview>
- ARIA `main` landmark：<https://www.w3.org/WAI/ARIA/apg/patterns/landmarks/examples/main.html>
- Windows title bar customization（caption controls / drag region）：<https://learn.microsoft.com/windows/apps/develop/title-bar>
- Electron window customization（traffic lights / titleBarOverlay）：<https://www.electronjs.org/docs/latest/tutorial/window-customization>
- Chrome tab strip design：<https://chromium.googlesource.com/chromium/src/+/main/docs/ui/views/tab_strip.md>
- Zed workspace/panes：<https://zed.dev/docs/>
- Obsidian Workspace API（splits/leaves/views）：<https://docs.obsidian.md/Reference/TypeScript+API/Workspace>

## 19. 为什么用 Pane，以及分屏后的层级

### 19.1 Pane 不该表示整个主内容区

后续有分屏时，主内容区会包含 **多个** pane：

```
MainArea
 ├─ Pane A
 └─ Pane B
```

如果 `MainArea` 本身叫 `Pane`，就会出现：

```
Pane
 ├─ Pane A
 └─ Pane B
```

同名包含同名，语义立刻坏掉。

所以：

- `MainArea` = 主内容区 / split host；
- `Pane` = 一个 split leaf；
- `Split` = 非叶节点，负责方向与比例；
- 一个 pane 里再有 header/body/tabs。

### 19.2 与现有 workspace.PaneID 对齐

仓库已有：

```go
workspace.PaneID
workspace.Tab
workspace.Split...
```

UI 层应该复用同一套 `PaneID`，而不是再造一个 `PageID`。这能保证：

- 分屏树、tab、document 的 id 一致；
- 保存/恢复 workspace 不需要 UI 映射；
- e2e/命令系统可以直接用 PaneID。

### 19.3 分屏后的组件树

```
Window
 ├─ Chrome
 └─ MainArea                 // split host, 无 header/body
     └─ SplitLayout
         ├─ Split (row/column, ratio)
         │   ├─ Pane A
         │   └─ Pane B
         └─ ...
             Pane         // leaf
               ├─ PaneHeader
               ├─ PaneMetadata
               └─ PaneBody
                   ├─ note editor
                   ├─ image viewer
                   └─ overview
```

- `MainArea` 只知道 split tree、方向、比例；
- `Split` 只负责子节点布局；
- `Pane` 才是内容容器，拥有 header/metadata/body；
- `PaneBody` 是 note/image/overview；
- `Pane` 的 id 用 `workspace.PaneID`。

### 19.4 命名修正

| 之前的 Main* | 建议 | 理由 |
| --- | --- | --- |
| `MainArea` | 保留 | split host / 主区域 |
| `MainHeader` | `PaneHeader` | header 属于 pane |
| `MainMetadata` | `PaneMetadata` | 同上 |
| `MainBody` | `PaneBody` | 同上 |
| `MainMode` | `PaneMode` | 每个 pane 独立 Document/Overview |
| `MainDress` | `PaneDress` | 每个 pane 独立 Card/Flat |
| `MainFrame` | `PaneFrame` | pane 几何 |
| `MainSpec` | `PaneSpec` | pane 内容规格 |
| `MainArea` 的 split 状态 | `SplitLayout` / `SplitTree` | 与 pane 内容分离 |

`MainArea` 仅保留：

```go
type MainArea struct {
    Split *SplitTree
    // 没有 Header/Body/Mode/Dress
}
```

### 19.5 单 pane 情况

单 pane 是 split tree 的退化：

```
MainArea
 └─ Pane (only leaf)
```

不引入“single page”特例；所有内容都在 pane 里。这样加第二 pane 时不需要改 Page/Main 类型。

### 19.6 tab strip 与 pane

分屏后 tab strip 有两种可能：

1. **全局 strip 显示 active pane 的 tabs**（当前布局的延伸）；
2. **每个 pane 自己的 tab row**（VS Code editor groups）。

建议：

- 第一版保留全局 title strip，显示 `ActivePane` 的 tabs；
- `TabStripModel` 带 `PaneID`，切换 active pane 时整条 strip 切换；
- 后续若每 pane 都要 tab row，可在 `Pane` 内加 `PaneTabs`，title strip 只保留全局控件；
- 不论哪种，`TabStripDock` 仍只描述位置，不拥有 tab 数据。

### 19.7 分屏后的 title layout

`TitleLayout` 的 `TabStripLeading/Trailing` 仍由 MainArea 的几何决定，不由某个 pane 决定：

- panel open/closed 决定 leading；
- system controls 决定 trailing；
- active pane 只决定“显示哪组 tabs”，不决定 strip 的 x/y。

### 19.8 测试

- 单 pane：PaneHeader/Body 几何正确；
- 两 pane row/column：每个 Pane 的 frame 不重叠，split ratio 正确；
- active pane 切换：tab strip 切到对应 pane 的 tabs；
- pane 关闭：split tree 收缩，剩余 pane 填满；
- pane id 与 workspace.PaneID 一致；
- 分屏下 title strip 的 leading/trailing 不随 pane 改变。

### 19.9 结论

**Pane 要用，而且应该在分屏设计里用；但它表示 split leaf，不表示整个主内容区。**

最终层级：

```
WorkspaceLayout
  MainArea (split host)
    SplitTree
      Pane (workspace.PaneID)
        PaneHeader / PaneMetadata / PaneBody
          note | image | overview
  TitleLayout / TitleSlot / TabStripDock
  SidebarFrame / SidebarContent
```

这也意味着之前 `MainHeader/MainBody` 的命名要降级为 `PaneHeader/PaneBody`；`MainArea` 只保留 split host 角色。

## 20. Window 层模型重组：Sidebar、Pane、Overlay 的归属

### 20.1 先分清三类东西

| 类型 | 是否参与窗口布局 | 例子 |
| --- | --- | --- |
| **区（Region）** | 是，占一行/一列 | `LeadingSidebar`、`MainArea`、`TrailingSidebar` |
| **叶（Leaf）** | 是，在区内部 | `Pane`、`PaneHeader`、`PaneBody` |
| **浮层（Overlay）** | 否，盖在布局上 | search、command palette、dialog、link preview、image preview、toast、menu |

sidebar 是区，不是 pane；search 是浮层，不是 pane；viewer 要看是 tab 内容还是 preview。

### 20.2 Window 结构

```
Window
 ├─ Chrome                 // title bar + tab strip + window controls
 ├─ Body
 │   ├─ LeadingSidebar     // 左 sidebar（可折叠）
 │   ├─ MainArea           // split host
 │   │   └─ SplitTree
 │   │       └─ Pane (workspace.PaneID)
 │   │           ├─ PaneHeader
 │   │           ├─ PaneMetadata
 │   │           └─ PaneBody
 │   └─ TrailingSidebar    // 右 sidebar / inspector
 └─ OverlayHost            // 全局浮层，覆盖整个 window
```

- sidebar 是 `Body` 的兄弟，不是 `Pane` 的子节点；
- `MainArea` 只负责 split tree，不知道 sidebar；
- `OverlayHost` 在布局之上，不参与 row/column 尺寸；
- 只有 Chrome 知道 window controls，Body/Overlay 不知道。

### 20.3 Sidebar 放哪

```go
type SidebarSlot struct {
    Side    SidebarSide // Leading | Trailing
    Open    *ui.Signal[bool]
    Width   *ui.Signal[float32]
    Surface *ui.Signal[Surface] // files/search/outline/agent
    Content func()
}
```

归属：

- `LeadingSidebar`：文件树、搜索、outline、agent 等，放在 MainArea 左边；
- `TrailingSidebar`：inspector、属性、右侧 tool，放在 MainArea 右边；
- 它们属于 `Window.Body`，不属于任何 `Pane`；
- 关闭时宽度动画到 0，MainArea 扩张；
- 打开时 MainArea 收缩，但不重建 Pane 内容；
- 未来分屏时，sidebar 宽度只影响 MainArea 的总宽度，不影响 split 比例。

几何：

```
Body = Rect{0, chromeH, windowW, windowH-chromeH}
LeadingSidebar = {0, bodyY, leadingW, bodyH}
TrailingSidebar = {windowW-trailingW, bodyY, trailingW, bodyH}
MainArea = {leadingW, bodyY, windowW-leadingW-trailingW, bodyH}
```

- 宽度从 `WorkspaceLayout` 派生；
- sidebar 内容只接收 `SidebarFrame{Rect, Width reader}`；
- 不读 MainArea/Pane。

### 20.4 Viewer 放哪

分两种：

1. **作为 tab 的图片文档**
   - `PaneBody` 的一种内容；
   - 有 PaneHeader/metadata；
   - 参与 split/tab/保存/恢复；
   - 不是全局 overlay。

2. **预览类 viewer**
   - link preview、image preview、mermaid/table preview、peek；
   - 是 `OverlayHost` 的 floating panel；
   - 可以锚定到 Pane 内元素，但渲染在 window overlay，避免被 pane clip；
   - 不参与 split/tab/保存。

规则：

- 有 `workspace.PaneID` / tab 的 → PaneBody；
- 只有临时预览、可 Escape 关闭、不持久化的 → OverlayHost。

### 20.5 Search / Command Palette 放哪

它们是**全局 floating panel**，不是 sidebar，也不是 pane：

```go
type OverlayKind uint8
const (
    OverlayPopover OverlayKind = iota
    OverlayFloatingPanel
    OverlayModal
    OverlayToast
)
```

- `OverlayHost` 全窗口覆盖，`Position Absolute`，默认 `PassThrough`，只有具体 panel 接收输入；
- search 的 panel 居中/顶部浮动，带 backdrop（modal）或轻遮罩；
- focus/escape/backdrop 由 OverlayHost 统一管理；
- 不塞进 MainArea，所以分屏、sidebar 开关、pane resize 都不会移动/裁剪它；
- 需要锚定的 preview 记录 anchor element，overlay 打开后用 anchor.Bounds 定位。

层级（从低到高）：

```
1. Drag ghost
2. Popover / context menu / tooltip
3. Floating panel (search, quick open, command palette)
4. Modal (settings, save dialog, conflict)
5. Toast
```

具体数值由 `OverlayHost` 统一，不让 feature 自己写 z-index。

### 20.6 模型重组：四个 host + 一个 layout

```go
type WindowModel struct {
    Chrome   *ChromeHost
    Sidebars *SidebarHost
    Panes    *PaneHost
    Overlays *OverlayHost
    Layout   *WorkspaceLayout // 纯几何
}
```

职责：

| host | 拥有 |
| --- | --- |
| `ChromeHost` | title layout、tab strip、window controls 避让 |
| `SidebarHost` | leading/trailing sidebar 的 open/width/surface |
| `PaneHost` | split tree、active pane、pane tabs、pane content |
| `OverlayHost` | overlay stack、modal focus、escape、backdrop、anchor |
| `WorkspaceLayout` | 只算 rect，不拥有 UI 状态 |

依赖方向：

```
WorkspaceLayout <- ChromeHost / SidebarHost / PaneHost / OverlayHost
        ^                    |
        |                    v
       App  ------------ actions
```

- layout 不知道 host 的内容；
- host 不互相 import；
- 只有 App/workbench 组装；
- feature 只实现自己的 `View`。

### 20.7 为什么不是“把 sidebar 放进 MainArea”

- 分屏后 MainArea 是 split tree，sidebar 不是 pane；
- sidebar 宽度影响整个 MainArea，不影响单个 pane 比例；
- sidebar 在分屏之间共享，不随 active pane 切换；
- 放进 Pane 会导致每个 pane 复制 sidebar、焦点/滚动状态分裂。

### 20.8 为什么 search 不放进 Pane

- search 是全局的，结果可跨 pane/vault；
- 分屏时只应有一个 search；
- pane resize/split 不应裁剪 search；
- 打开/关闭不应重建 pane；
- 它是 overlay，生命周期由 OverlayHost 管。

### 20.9 测试

- sidebar 宽度变化：MainArea rect 变，Pane 内容不重建；
- 分屏：sidebar 仍只有一个，宽度不影响 split ratio；
- search 打开：盖住 sidebar/main/pane，不改变布局 rect；
- pane resize：search 位置不变（除非它的 anchor 变化）；
- overlay 层级：modal > floating > popover > drag；
- 关闭 sidebar：MainArea 扩张，overlay 不动；
- pane 关闭：split tree 收缩，sidebar/overlay 不动。

### 20.10 结论

- **Sidebar**：`Window.Body` 的 leading/trailing 区，不是 Pane；
- **Viewer**：有 pane/tab 的是 `PaneBody`；临时预览是 `OverlayHost`；
- **Search/Command Palette**：`OverlayHost` 的 floating panel；
- 需要一次模型重组：`ChromeHost + SidebarHost + PaneHost + OverlayHost + WorkspaceLayout`，而不是把一切塞进 MainArea/Page。

## 21. 普通小弹窗：Popover / Menu / Tooltip / Dialog

### 21.1 先分类，不按“大小”分

“小弹窗”不是一个类型，行为差异很大：

| 类型 | 是否模态 | 是否有 backdrop | 焦点 | 定位 | 例子 |
| --- | --- | --- | --- | --- | --- |
| `Tooltip` | 否 | 否 | 不取焦点 | 锚定 | 按钮提示 |
| `Menu` | 否 | 否 | 取焦点、方向键 | 锚定/鼠标点 | 右键菜单、下拉菜单 |
| `Popover` | 否 | 否 | 取焦点 | 锚定 | 图标选择、颜色选择、快捷编辑 |
| `Dialog` | 是 | 是 | 焦点陷阱 | 窗口居中 | 确认、重命名、保存 |
| `Sheet` | 是 | 可选 | 焦点陷阱 | 窗口边缘 | 设置、详情 |
| `Toast` | 否 | 否 | 不取焦点 | 窗口角落 | 保存成功/失败 |

判断规则：

- 需要用户确认/阻止继续 → `Dialog`；
- 依附某个按钮/行、点外面关闭 → `Popover` 或 `Menu`；
- 只是悬停说明 → `Tooltip`；
- 从窗口边缘滑出的大面板 → `Sheet`；
- 自动消失的状态 → `Toast`。

### 21.2 都归 OverlayHost

feature 不自己算坐标、不自己写 z-index、不自己挂 backdrop。

```go
type OverlayRequest struct {
    ID        OverlayID
    Layer     OverlayLayer
    Placement Placement
    Modal     bool
    Backdrop  bool
    Focus     FocusPolicy
    Dismiss   DismissPolicy
    Anchor    *ui.Element
    Content   func()
}
```

`OverlayHost` 负责：

- 定位（锚定/居中/翻转/夹紧）；
- 层级；
- backdrop；
- 焦点进入/返回；
- Escape/点外关闭；
- anchor 消失时关闭；
- 与 title bar 系统控件避让。

### 21.3 Placement

```go
type Placement struct {
    Kind   PlacementKind // Anchored | Centered | AtPoint | WindowEdge
    Anchor *ui.Element
    Side   Side          // Below | Above | Right | Left
    Align  Align         // Start | Center | End
    Offset ui.Point
    Margin float32
}
```

规则：

- `Anchored`：优先 `Below`，下方放不下翻到 `Above`；
- 水平方向先 `Start`，超出窗口就 shift，最后 clamp；
- 不覆盖 `SystemHitAreas`（traffic lights / caption buttons）；
- 不越过 `TitleLayout.Trailing`，菜单从 title bar 打开时从 band 下方开始；
- `Centered`：在 **window content area** 居中，不是 MainArea 居中；
- `AtPoint`：右键菜单用，clamp 到窗口内；
- `WindowEdge`：Sheet 用。

### 21.4 普通小弹窗的默认选择

| 场景 | 类型 |
| --- | --- |
| 确认删除/丢弃修改 | `Dialog` |
| 重命名/保存为/冲突解决 | `Dialog` |
| 图标选择、颜色选择、字体选择 | `Popover` |
| 右键菜单、更多菜单 | `Menu` |
| 按钮/图标说明 | `Tooltip` |
| 保存成功、同步失败 | `Toast` |
| 设置、属性详情 | `Sheet`（或 Dialog，按产品） |

不要因为“内容少”就用绝对定位的小盒子；行为由类型决定。

### 21.5 焦点与关闭

- `Tooltip`：不取焦点，不拦截指针；
- `Menu`：打开时焦点进第一项，方向键移动，Escape 关闭，焦点返回 anchor；
- `Popover`：焦点进第一个可交互项，点外/Escape 关闭，焦点返回 anchor；
- `Dialog`：焦点陷阱，Tab 不离开；Escape 关闭（可配置禁止）；关闭后焦点返回打开它的元素；
- `Sheet`：同 Dialog，但动画从边缘；
- `Toast`：不取焦点，不阻挡输入，自动消失。

嵌套：

- Menu 可以开在 Dialog 内；
- Escape 只关最上层；
- 点外只关最上层非模态；
- Modal 的 backdrop 阻止下层点击。

### 21.6 层级

```
Drag ghost
Popover / Menu / Tooltip
FloatingPanel (search, quick open, command palette)
Modal / Sheet
Toast
```

- Tooltip 不应盖住 Menu；
- Menu 打开时，其父 Popover 不关闭，但失去焦点；
- Modal 打开时，下层 overlay 不接收输入；
- 所有层级由 OverlayHost 分配，feature 不写数字。

### 21.7 与 title bar / sidebar / pane 的关系

- 小弹窗不参与 Body 布局，不改变 sidebar/pane rect；
- 锚定到 sidebar 行的 Popover 可以超出 sidebar 边界，但不能被 sidebar 的 `Overflow(Clip)` 裁掉 → 渲染在 OverlayHost；
- 锚定到 Pane 内元素的 preview 同理；
- 从 title bar 按钮打开的 Menu 从 band 下方开始，不盖系统控件；
- 小弹窗不因为 pane split/resize 重建；anchor 消失才关闭。

### 21.8 测试

- 锚定 popover 下方空间不足时翻到上方；
- 靠近窗口右缘时水平 shift，不越界；
- 不覆盖 `SystemHitAreas`；
- Escape 只关最上层；
- 点外关闭非模态，不关闭模态；
- Dialog 焦点陷阱，关闭后焦点回 anchor；
- Tooltip 不取焦点；
- sidebar/pane resize 时 popover 不重建，除非 anchor 消失；
- 截图：menu、popover、dialog、toast 各一张。

## 22. 先定 framework，再定组件

### 22.1 目标

framework 定完后，新增/修改一个组件不应改 framework；改 framework 也不应改组件实现。

要做到这一点，framework 只能定义：

- 几何类型；
- host 生命周期；
- slot / overlay 协议；
- action 协议；
- 组件渲染契约。

组件只能定义：

- 自己的视觉内容；
- 自己的内部状态；
- 自己的可访问性；
- 自己的事件到 action 的映射。

组件不定义：

- 自己在哪里；
- 自己多宽；
- z-index；
- 是否 modal；
- 和谁相邻。

### 22.2 framework 的五个契约

```go
// 1. 几何：只有 rect / reader
type Frame struct {
    Rect  ui.Rect
    Width ui.Reader[float32]
}

// 2. 组件：只接收自己的 props
type Component interface {
    View()
}

// 3. Slot：title bar / sidebar 的通用槽位
type Slot struct {
    ID   SlotID
    Size SlotSize
    View func(ui.Rect)
}

// 4. Overlay：浮层的通用请求
type OverlayRequest struct {
    ID        OverlayID
    Layer     OverlayLayer
    Placement Placement
    Modal     bool
    Backdrop  bool
    Focus     FocusPolicy
    Dismiss   DismissPolicy
    Anchor    *ui.Element
    Content   func()
}

// 5. Action：组件只发意图
type Action any
type Dispatch func(Action)
```

framework 不认识 `Search`、`Brand`、`Inspector`、`Tab`。

### 22.3 组件 props 模板

每个组件有自己的 props，但只含三类：

```go
type FooProps struct {
    // 1. 几何
    Rect  ui.Rect
    Width ui.Reader[float32]

    // 2. 只读状态
    Open   ui.Reader[bool]
    Title  ui.Reader[string]

    // 3. 动作
    Dispatch Dispatch
}
```

组件内部：

- 可以有自己的 signal；
- 可以按 `Rect.W` 做截断；
- 可以发 `ToggleFoo` / `OpenFoo`；
- 不读 `WorkspaceLayout`、`App`、`TitleLayout`。

### 22.4 host 与组件的边界

| host | framework 负责 | 组件负责 |
| --- | --- | --- |
| `ChromeHost` | band、slots、tab strip rect、system controls 避让 | brand 内容、toggle 图标、tab pill 内容 |
| `SidebarHost` | 宽度、open/close、rect | 文件树、搜索、outline、agent 内容 |
| `PaneHost` | split tree、pane rect、active pane、tabs 归属 | note/image/overview body |
| `OverlayHost` | 定位、层级、焦点、backdrop、dismiss | search/dialog/popover 的内容 |

- host 不 import 具体组件；
- 组件不 import host；
- App/workbench 是唯一同时认识两边的层。

### 22.5 组件只通过 slot/overlay 注册

App 组装时：

```go
chrome.Slots.Leading = append(chrome.Slots.Leading, TitleSlot{
    ID: "brand",
    Size: TitleSlotSize{Flex: true, Min: 80, Max: 220},
    View: func(r ui.Rect) { brand.View(BrandProps{Rect: r, Dispatch: dispatch}) },
})
```

framework 只做：

- 按 `Size` 分配 rect；
- 调 `View(rect)`；
- 把 action 交给 App。

它不知道 `brand` 是品牌、按钮还是空白。

### 22.6 framework 先行的实现顺序

1. **冻结 contract**
   - `Frame`、`Slot`、`OverlayRequest`、`Dispatch`、`Action`；
   - 写编译期 fake component；
   - 不改任何现有行为。
2. **实现 layout + host 骨架**
   - 用 fake slot/overlay 渲染空 band/空 sidebar/空 pane/空 overlay；
   - 只验证 rect、层级、焦点、dismiss。
3. **逐个接组件**
   - 先 brand/toggle（最简单）；
   - 再 tabs；
   - 再 sidebar 内容；
   - 再 pane body（note/image/overview）；
   - 最后 search/dialog/popover。
4. **删除旧路径**
   - 每个组件迁移完成后删旧 render 分支；
   - 不允许新旧两套长期并存。

### 22.7 隔离保证

- 改 `TitleLayout`：只改 geometry + host contract test；slot 组件不变。
- 改 sidebar 宽度：只改 `SidebarHost`；tree/search 组件不变。
- 改 split ratio：只改 `PaneHost`；note/image body 不变。
- 改 overlay 层级：只改 `OverlayHost`；search/dialog 内容不变。
- 新增组件：实现 props + View + 注册；不改 host/geometry。

### 22.8 测试分层

- **contract test**：fake component 记录收到的 rect/action；验证 host 协议。
- **layout test**：纯函数，平台/panel/split/overlay placement。
- **component test**：固定 props 的渲染/交互，不启动整窗。
- **composition e2e**：只验证接线，不重复组件细节。

### 22.9 结论

可以先定 framework，再定组件。前提是：

- framework 只给 Rect/Reader/Action；
- 组件只实现 View；
- App 只做接线；
- 每个组件迁移完就删旧路径；
- 不用 feature 类型污染 framework。

这样 framework 和组件是编译期隔离的，不靠约定。

## 23. 这套做法成熟吗

### 23.1 成熟的部分

| 做法 | 业界对应 | 成熟度 |
| --- | --- | --- |
| 布局引擎与组件分离 | VS Code Workbench Parts/Grid、Qt `centralWidget`、GTK `NavigationSplitView` | 成熟 |
| host 管理布局，组件只画内容 | Dockview 的 Panels/Groups、Golden Layout | 成熟 |
| slot / asChild 组合 | Radix `Slot`、Vue slots、React children | 成熟 |
| headless 逻辑与样式分离 | Headless UI、KendoReact unstyled | 成熟 |
| 依赖倒置 / ports & adapters | 六边形架构 | 成熟 |
| 逐步替换旧实现 | Strangler Fig | 成熟 |

所以“framework 给 Rect/Reader/Action，组件只实现 View”本身不是新发明，是成熟模式的组合。

### 23.2 不成熟/有风险的部分

**“先冻结完整 framework，再逐个填组件”** 有瀑布风险：

- 没有真实组件压力时，contract 容易抽象过度；
- fake component 会偏离真实行为；
- 五个 host 一起冻结，返工成本高；
- 容易出现新旧两套长期并存；
- overlay 的 focus/dismiss/placement 细节，只有接真实 search/dialog 才会暴露。

成熟团队更常用：

1. **thin kernel**：只冻结最小 contract；
2. **vertical slice**：一个 host + 一个真实组件 + 一个 e2e；
3. **strangler**：旧路径逐步删除；
4. **contract test**：fake 只用于协议，不替代真实组件；
5. **ADR**：记录为什么这样分层。

### 23.3 对本项目的建议

不要一次冻结五个 host。改成：

#### Phase 0：最小 contract

只定：

- `Frame { Rect, Width reader }`
- `TitleSlot { ID, Size, View(rect) }`
- `OverlayRequest { Placement, Modal, Focus, Dismiss, Content }`
- `Dispatch(Action)`

不写 `ChromeHost/SidebarHost/PaneHost/OverlayHost` 的完整实现。

#### Phase 1：ChromeHost 垂直切片

- 只做 title band + brand + panel toggle；
- tabs/sidebar/pane 用 fake；
- 一条 e2e：panel open/closed 时 brand/toggle 不压 traffic lights；
- 一条截图。

#### Phase 2：SidebarHost

- 接真实 sidebar tree；
- 几何断言：展开不重叠、宽度跟随；
- 旧 `renderSidebar` 删除。

#### Phase 3：PaneHost

- 单 pane 先接 note；
- 再 image/overview；
- 最后 split；
- 旧 `renderEditorCanvas` 删除。

#### Phase 4：OverlayHost

- 先 menu/popover；
- 再 search/command palette；
- 再 dialog/sheet；
- 旧 per-feature 绝对定位删除。

#### Phase 5：Tabs

- tab strip 接 ChromeHost；
- drag signal 化；
- 旧 tabs 路径删除。

每个 phase 都有：

- contract test；
- layout test；
- component test；
- e2e；
- 删除旧路径。

### 23.4 判断标准

一个 phase 算完成，必须满足：

- framework 没 import 任何 feature；
- feature 没 import layout/host；
- 旧路径已删除；
- build/vet/e2e 绿；
- 有几何断言，不只是 label 存在；
- 截图对比通过。

### 23.5 结论

- **架构方向是成熟的**：layout/host/component/slot/overlay 分离有大量先例。
- **一次性冻结全部 framework 不是成熟做法**，容易过度设计。
- 应采用 **thin kernel + vertical slice + strangler**：先冻结最小契约，用一个 host 和真实组件验证，再推广。

这比“先写完五个 host 再填组件”风险低，也更容易在中途调整命名和 contract。

## 24. framework 如何封装细节

framework 不是“工具函数集合”，而是**若干 host 状态机**。组件只声明意图，host 负责不变量。

### 24.1 总原则

| 细节 | 拥有者 | 组件能做 | 组件不能做 |
| --- | --- | --- | --- |
| z-index | `LayerHost` | 声明 `Layer` | 写 `.ZIndex()` |
| 主题/状态样式 | `StyleHost` | 声明 `Surface/Control/State` | 写原始颜色、radius、hover |
| 焦点 | `FocusHost` | 声明 `Focusable/Role/Label/Order` | 自己 `Focus()`、自己 trap |
| 分屏 | `SplitHost` | 接收 rect | 自己算 ratio/divider |
| overlay dismiss | `OverlayHost` | 声明 `DismissPolicy` | 自己挂 backdrop/点外关闭 |
| signal 生命周期 | `ScopeHost` | 读 reader、发 action | 在 View/Draw 里写 signal |
| 动画 | `MotionHost` | 声明过渡意图 | 自己写 duration/z |

### 24.2 z-index：只有 LayerHost 能写

```go
type Layer uint8

const (
    LayerContent Layer = iota
    LayerBlockChrome
    LayerPageChrome
    LayerPopover
    LayerFloatingPanel
    LayerModal
    LayerToast
    LayerDrag
)
```

- `LayerHost` 为每层建一个 root，按注册顺序 append；
- 组件只声明 `Layer`，不拿 z-index；
- 同一层内用文档顺序，不用数字；
- overlay 永远渲染到对应 layer root，不留在原 DOM 位置；
- CI 禁止 feature 出现 `.ZIndex(` / `zlayers.`。

### 24.3 全局样式：StyleHost + tokens

```go
type Surface uint8
const (
    SurfaceCanvas Surface = iota
    SurfaceSidebar
    SurfaceCard
    SurfacePopover
    SurfaceModal
)

type ControlState uint8
const (
    StateRest ControlState = iota
    StateHover
    StatePressed
    StateFocus
    StateDisabled
)
```

- 组件只声明 `SurfaceCard` / `Control`；
- `StyleHost` 统一给背景、边框、radius、shadow、hover/pressed/focus/disabled；
- 原始颜色只在 `ui/theme`；
- 组件不写 `Background/Rounded/BorderColor`；
- 全局 density/scale 由 StyleHost 应用。

### 24.4 焦点：FocusHost + scope

```go
type FocusScope struct {
    Trap     bool
    Initial  FocusID
    Restore  FocusID
    OnEscape func()
}
```

- 每个 overlay/dialog 打开时 push scope，关闭 pop + restore；
- 组件声明 `Focusable`、`FocusOrder`、`Role`、`Label`；
- Tab/Shift-Tab、方向键、Home/End、typeahead 由 FocusHost/roving helper 处理；
- 组件不能自己 `Focus()`（除非显式 `FocusRequest` action）；
- focus ring 由 StyleHost 统一；
- Escape 由 FocusHost 交给最上层 scope。

### 24.5 分屏：SplitHost

```go
type SplitTree struct {
    Root SplitNode
}
type SplitNode struct {
    Pane   *PaneNode
    Row    []SplitNode
    Column []SplitNode
    Ratio  float32
}
```

SplitHost 拥有：

- tree、ratio、min size；
- divider 元素、hit slop、cursor；
- pointer capture、drag preview；
- `Resize(divider, delta)`、`Collapse(pane)`、`Equalize()`；
- 键盘 resize（divider 聚焦 + arrows）；
- pane 导航（Ctrl+Tab / Alt+Arrow）；
- 持久化/恢复时 clamp。

组件只接收最终 `PaneFrame`；不能自己算 ratio。

### 24.6 overlay dismiss：OverlayHost

```go
type DismissPolicy struct {
    Outside    bool
    Escape     bool
    AnchorLost bool
}
```

- OverlayHost 统一挂 backdrop/透明 hit layer；
- 点外只关闭**最上层非模态**；
- Modal backdrop 阻止下层点击；
- Escape 只关最上层；
- anchor 元素消失自动关闭；
- 关闭后焦点返回 anchor；
- 组件只声明 policy，不自己监听 outside click。

### 24.7 signal：ScopeHost

- 每个组件实例有 `Scope`，signal/effect 在 scope 内创建，卸载时 dispose；
- 组件读 `ui.Reader`，写通过 action；
- 禁止在 View/Draw 构建中写 signal；
- 派生状态用 `ui.NewMemo`，不复制第二份 signal；
- framework 提供 `Scope.Signal`、`Scope.Effect`、`Scope.Watch`；
- 测试用 Tester 的 `OwnedWrites/Untracked` 检查违规。

### 24.8 动画：MotionHost

- 组件声明 `Transition` 意图；
- MotionHost 统一 duration/ease/reduced-motion；
- 组件不写毫秒数；
- 动画只影响 paint/transform，不影响 layout rect。

### 24.9 怎么保证不漏

1. **host 是唯一 import 低层 API 的地方**：z-index、backdrop、pointer capture、focus trap。
2. **组件 props 只有 Rect/Reader/Action**，没有 `*App`、`*WorkspaceLayout`。
3. **CI 规则**：
   - feature 禁止 `.ZIndex(`、`zlayers.`、`Backdrop(`、`FocusTrap(`；
   - feature 禁止 `ui.Current()` 读全局窗口；
   - feature 禁止 raw color/radius/duration。
4. **契约测试**：fake component 记录 host 给的 rect、focus、dismiss 回调。
5. **几何测试**：layer 顺序、split ratio、overlay placement、focus restore。
6. **e2e**：真实点击空白、Escape、resize、split、overlay 嵌套。

### 24.10 结论

framework 封装细节的方式不是“提供 helper”，而是：

- 每个细节有一个 host 状态机；
- 组件只声明意图；
- host 独占低层 API；
- CI 阻止组件越权；
- 契约/几何/e2e 三层测试。

这样 z-index、样式、焦点、分屏、dismiss、signal 生命周期都由 framework 保证，组件不会各写一套。

## 25. `*Host` 这个命名成熟吗

### 25.1 Host 的常见含义

`Host` 在软件里很常见，但语义是“**承载/运行别的东西的环境**”：

- .NET Generic Host / `IHost`：应用生命周期、依赖注入、服务的宿主；
- WPF `HwndHost`：在 WPF 里承载一个 Win32 窗口；
- WinUI `DesktopWindowXamlSource`：承载 XAML 内容的宿主；
- 浏览器/Electron：host window、host process、web contents host；
- UI 组合里常见 `PortalHost`、`ToastHost`、`DialogHost`、`OverlayHost`：承载任意子内容并管理挂载点；
- 插件系统：plugin host。

所以 `Host` 不冷门，但它是**容器/环境**语义，不是“状态机/控制器”语义。

### 25.2 我们命名的问题

`ChromeHost`、`SidebarHost`、`PaneHost` 实际做的是：

- 拥有布局状态；
- 处理交互；
- 协调子组件；
- 发 action。

这不是“host 任意内容”，更像 controller/coordinator。叫 Host 会让人以为是挂载容器，和 `OverlayHost` 这种真正 host 混淆。

### 25.3 更准确的命名规则

| 角色 | 建议后缀 | 例子 |
| --- | --- | --- |
| 承载任意内容、提供挂载点 | `Host` | `OverlayHost`、`WindowHost` |
| 拥有交互状态机、协调子组件 | `Controller` | `ChromeController`、`SidebarController`、`SplitController` |
| 跨组件策略 | `Manager` | `FocusManager` |
| 有序集合 | `Stack` | `OverlayStack`、`LayerStack` |
| 上下文/主题 | `Provider` | `ThemeProvider` |
| 生命周期/所有权 | `Scope` / `Owner` | `Scope`、`Owner` |

### 25.4 对本项目命名的修正

| 之前 | 建议 | 理由 |
| --- | --- | --- |
| `ChromeHost` | `ChromeController` | 拥有 title/tab strip 交互 |
| `SidebarHost` | `SidebarController` | 拥有 open/width/surface 状态 |
| `PaneHost` | `SplitController` | 拥有 split tree/ratio/resize |
| `OverlayHost` | `OverlayStack` 或保留 `OverlayHost` | 它确实 host 任意 overlay 内容；`OverlayStack` 更强调层级 |
| `FocusHost` | `FocusManager` | 标准叫法 |
| `StyleHost` | `ThemeProvider` | 标准叫法 |
| `LayerHost` | `LayerStack` | 它是有序层集合 |
| `ScopeHost` | `Scope` / `Owner` | reactive 生命周期 |

### 25.5 什么时候保留 Host

保留 `Host` 当且仅当：

- 它承载任意子内容；
- 它提供挂载点/生命周期；
- 它不决定子内容的业务；
- 它可能承载多种实现。

`OverlayHost` 满足；`ChromeHost` 不满足（它知道 title/tab strip 的交互），所以改 `Controller`。

### 25.6 结论

- `Host` 是成熟命名，但语义偏“容器/环境”；
- 我们之前把 controller 叫 Host，不够准确；
- 建议只保留 `OverlayHost`/`WindowHost` 这类真正的宿主；
- 其余改为 `ChromeController`、`SidebarController`、`SplitController`、`FocusManager`、`ThemeProvider`、`LayerStack`、`Scope`。

## 26. Workbench 的定位，以及和 framework 的冲突

### 26.1 Workbench 应该是什么

`workbench` 是**窗口级 composition host**：

- 知道这个窗口有哪些 feature surface；
- 把 App 的状态翻译成 `Frame`/readers；
- 把 feature 的 action 翻译回 App；
- 组装 Chrome / Sidebar / Panes / Overlays 四个 host；
- 不决定几何公式、不画 band、不拥有 overlay 层级。

一句话：**workbench 是接线层，不是 layout 引擎。**

### 26.2 它现在实际是什么

当前 `internal/shell/workbench` 同时做了：

| 职责 | 现在 | 目标 |
| --- | --- | --- |
| 窗口 frame 快照 | `Frame` | 保留，作为 layout 输入 |
| panel/sheet 动画 | `layoutMotion` | 移到 SidebarController |
| title band 几何 | `renderCanvas`/`renderPanelToggle` 里算 | 移到 `layout.Compute` |
| tab strip 位置 | `stripSpec`/`renderCanvas` | 移到 `layout.Output.Tabs` |
| canvas inset | `rightInset`/`trafficInset` | 移到 layout |
| overlay 层级 | 直接 `renderOverlays` | 移到 OverlayStack |
| feature surface 注册 | `Surfaces` map | 保留 |
| action 翻译 | `dispatch` | 保留 |

所以它现在确实是**第二套 layout 引擎**，和 framework 冲突。

### 26.3 冲突点

1. **两套 title band 几何**
   - workbench 的 `band.Row`/`stripSpec`/`renderPanelToggle`；
   - framework 的 `layout.Compute`/`titlebar`。
2. **两套 z-index / overlay**
   - workbench 直接调 `renderOverlays`；
   - framework 的 `overlay.Stack`。
3. **两套 tabs 位置**
   - workbench 的 `TabsOutside`/`trafficInset`；
   - `layout.Output.Tabs`。
4. **两套 panel 动画**
   - workbench `layoutMotion.panel`；
   - SidebarController 应拥有。
5. **两套 split**
   - workbench 的 canvas pane；
   - `split.Tree`。

### 26.4 解决方向

Workbench 保留：

- `Frame` 快照（改名 `ShellState`/`WorkbenchState`）；
- feature surface registry；
- action dispatch；
- host 组装。

Workbench 移出：

- `layout.Compute` 能算的几何；
- `titlebar.Render` 能画的 band；
- `overlay.Stack` 能管的 overlay；
- `split.Tree` 能算的 pane；
- `SidebarController` 能管的 panel 动画。

最终：

```go
type Workbench struct {
    Chrome   *chrome.Controller
    Sidebars *SidebarController
    Panes    *SplitController
    Overlays *OverlayHost
    Surfaces map[Surface]SurfaceRenderer
    Dispatch func(Action)
}
```

`workbench.Layout` 这个名字要消失或降级为 `Composer`，避免和 `internal/shell/layout` 包冲突。

### 26.5 迁移顺序

- Phase 1：ChromeController 接管 title band；workbench 删除 band 几何；
- Phase 2：SidebarController 接管 panel 宽度/动画；workbench 删除 `layoutMotion.panel`；
- Phase 3：OverlayHost 接管 overlay；workbench 删除 `renderOverlays` 的 z-order；
- Phase 4：SplitController 接管 canvas pane；workbench 删除 `contentPane` 公式；
- Phase 5：tabs 接 `layout.Output.Tabs`；workbench 删除 `stripSpec`。

每个 phase 后，workbench 只剩“拿 state → 调 host → 接 action”。

### 26.6 结论

- **workbench 本身不冲突**，它是 composition host；
- **冲突的是 workbench 里的 `Layout` 实现**，它现在兼任几何引擎；
- 解决方式不是再建一套 framework，而是把 workbench 的几何、动画、overlay、split 逐步搬走；
- 最终 workbench 是薄接线层，framework 是唯一的布局/层级/焦点来源。

## 27. session/state 同步应该放在哪

### 27.1 不属于 framework，也不属于组件

三层职责：

| 层 | 拥有 |
| --- | --- |
| `workspace.Session`（domain） | tabs、panes、documents、active tab 的唯一真相 |
| App / `TabsController`（projection） | 把 session snapshot 投影成 UI signal；接收 action 后调用 session 并刷新投影 |
| framework / components | 只读投影、发 action；不知道 session 存在 |

所以：

- framework 不 import `workspace`；
- tabs 组件不读 `a.workspace.state`；
- 没有任何组件负责“同步 session 和 state”。

### 27.2 当时的问题（2026-12-14 已修复）

> 下面是修复前的状态记录，保留作根因说明；修复结果见 §27.6 末尾。

当时有两份状态：

```go
a.workspace.session  // 真相
a.workspace.state    // 另一份可写副本
```

不同路径分别更新其中一份：

- `openInFocusedPane` 更新 `a.workspace.state = plan.State`；
- `createTabForPath` 更新 session 后 snapshot；
- `closeTab` 又从 session snapshot 读；
- 组件从 `a.workspace.state` 渲染。

于是 close 时：

- UI 显示两份合并后的 tabs；
- session 里可能只有一份；
- `CloseTab` 的 fallback/restore 基于 session；
- 结果 `TabCount` 变 0。

这不是 tabs 组件的问题，是 **没有唯一 projection**。

### 27.3 正确结构

```go
type TabsProjection struct {
    Tabs   *ui.Signal[[]workspace.Tab]
    Active *ui.Signal[workspace.TabID]
}

type TabsController struct {
    session *workspace.WorkspaceSession
    view    TabsProjection
}

func (c *TabsController) Refresh() {
    state := c.session.Snapshot()
    c.view.Tabs.Set(state.Tabs)
    c.view.Active.Set(state.ActiveTab)
}

func (c *TabsController) Close(id workspace.TabID) error {
    _, err := c.session.CloseTab(id)
    c.Refresh()
    return err
}

func (c *TabsController) Open(path string) error { ...; c.Refresh(); return nil }
func (c *TabsController) Move(id, index) error { ...; c.Refresh(); return nil }
```

- `workspace.state` 删除，或只作为 `Snapshot()` 的缓存；
- 所有 mutation 都经过 controller；
- controller 在每次 mutation 后 `Refresh` 一次；
- workbench 只拿 `c.view.Tabs.Get()` / reader；
- tabs.Render 只接收 `TabsModel`，不接收 App/session。

### 27.4 组件契约

```go
type TabsModel struct {
    Tabs   ui.Reader[[]Tab]
    Active ui.Reader[TabID]
    Dispatch contract.Dispatch
}
```

- 组件不知道 `workspace.Session`；
- 组件不知道 `a.workspace.state`；
- 组件只发 `Activate/Close/Move` action；
- controller 处理后刷新 projection。

### 27.5 为什么不能每个组件自己同步

- 每个组件都订阅 session 会导致 N 份缓存、N 个刷新时机；
- close/open/move 的顺序无法统一；
- 测试要 mock 多份状态；
- framework 会被迫知道 workspace 类型，违反分层。

同步是 **一次性的 projection 职责**，不是组件职责。

### 27.6 修复顺序

1. 引入 `TabsController` + `TabsProjection`；
2. `openInFocusedPane` / `createTabForPath` / `closeTab` / `MoveTab` 全部走 controller；
3. 删除 `a.workspace.state` 的独立写入，改为 projection 缓存；
4. tabs.Render 只读 projection；
5. e2e close/drag 才能稳定。

**2026-12-14 已落地**：`workspaceState.state` 已删除（`a.workspace.state` 的 20 个赋值点、104 个
引用清零）；`App.tabsSnapshot()` 是唯一读入口（`tabsstate.Projection.Snapshot()`，测试字面量
回退到 session）；所有 session mutation 后统一 `App.refreshTabs()`，持久化仍取同一快照。
`Projection.Close/Move` 暂未替换 shell 的“session 调用 + refresh”，因为 `closeTab` 需要
`CloseTab` 返回的下一 active tab；projection 仍是唯一快照来源。

### 27.7 结论

- session/state 同步**没有**进 framework，也不应该进；
- 它属于 App 的 projection/controller 层；
- 组件只读投影、发 action；
- 当前 close 的 0 是两份可写状态导致的，不是 tabs 视觉问题。

## 28. 动画的系统性迁移

### 28.1 不按组件修，按动画类别修

组件动画看起来很多，其实只有几类：

| 类别 | 例子 | 归属 |
| --- | --- | --- |
| 状态过渡 | hover/press/focus/disabled | `Interactive` + StyleHost |
| 挂载/卸载 | 菜单、dialog、tab pill、panel | `TransitionScope` |
| 尺寸/位置 | panel 宽度、sheet、tab 宽度、gap | `AnimatedValue` + style 绑定 |
| 列表重排 | tabs、sidebar rows、tree | `LayoutAnimator`（FLIP/gap） |
| 内容切换 | tab/page/router | `ContentTransition` |
| 拖拽 | ghost、lift、drop settle | `DragLayer` + `DragMotion` |
| 滚动 | 惯性、reveal、scrollbar | `ScrollState` / `MotionHost` |
| 光标/闪烁 | caret、yank flash | `FeedbackMotion` |

只要每类有一个 framework 实现，组件就不用各写 `time.Now`、`Tween`、`After`。

### 28.2 MotionHost

```go
type MotionHost struct {
    Now       func() time.Time
    Reduced   bool
    Scale     float32 // global time scale
}

type Motion struct {
    Duration time.Duration
    Delay    time.Duration
    Ease     Ease
    Reduced  ReducedPolicy // Keep | Instant | Shorter
}
```

MotionHost 负责：

- 时钟；
- 插值；
- 中断/重定向（从当前值继续，不跳回起点）；
- reduced motion；
- 动画结束清理；
- 统一测试时钟。

组件不持有 `time.Time`，只声明 `Motion`。

### 28.3 四类基础能力

#### A. AnimatedValue

用于尺寸/位置/透明度：

```go
type AnimatedValue struct { /* signal-backed */ }
func (m *MotionHost) Animate(v *AnimatedValue, to float32, motion Motion)
```

- 组件把 `v.Get()` 绑定到 `s.Width(func() float32 { return v.Get() })`；
- 不重建 view；
- panel/sheet/tab width 都用它。

#### B. TransitionScope

用于挂载/卸载：

```go
func (m *MotionHost) Show(cond ui.Reader[bool], content func(), motion Motion)
```

- 内部用 v1 的 `ui.Show`/`s.Enter`/`s.Exit` 或 `ui.Transition`；
- 组件只给 content 和 motion；
- 菜单/dialog/tab 的 enter/exit 都用它。

#### C. LayoutAnimator

用于列表重排/gap：

```go
type LayoutAnimator struct {
    Motion Motion
    Items  *ui.Signal[[]LayoutItem]
}
func (a *LayoutAnimator) Place(id string, rect ui.Rect) ui.Rect
func (a *LayoutAnimator) Gap(id string) float32
```

- 输入目标 rect，输出当前动画 rect；
- 支持插入/删除/移动；
- tabs 的 gap/避让、sidebar tree 的 reorder 都用它；
- 不需要重建 strip。

#### D. DragLayer

用于 ghost/lift/drop：

```go
type DragMotion struct {
    Lift    Motion
    Ghost   Motion
    Settle  Motion
}
func (m *MotionHost) DragGhost(content func(), from, to ui.Rect, motion DragMotion)
```

- ghost 渲染在 OverlayStack 的 drag layer；
- 源元素只变 opacity；
- drop 后 ghost 动画到目标 rect，再移除；
- tabs 的 ghost/避让属于这一类，不需要每个 tab 自己画。

### 28.4 组件只声明意图

```go
type Slot struct {
    ID     SlotID
    Motion contract.Motion
    View   func(ui.Rect)
}
```

```go
type TabView struct {
    Motion Motion // enter/exit/reorder
    // ...
}
```

组件不写：

- `time.Since`
- `Tween`
- `After`
- `Translate` 当布局
- 每帧重建

### 28.5 迁移顺序：按类别，不按组件

1. **盘点**：grep `ui.Animate`、`AnimateTo`、`Tween`、`After`、`Animated`、`Transition`、`Translate`、`time.Now`。
2. **分类**：把每个调用点归到 28.1 的类别。
3. **实现 MotionHost 基类**：AnimatedValue、TransitionScope、LayoutAnimator、DragLayer。
4. **按类别迁移**：
   - 所有 hover/press 一次改；
   - 所有 enter/exit 一次改；
   - 所有 size/position 一次改；
   - 所有 list reorder 一次改；
   - 所有 drag 一次改。
5. **删除旧状态**：`layoutMotion`、`tabs.Motion`、`motion.Frame`、手写 tween。
6. **测试**：MotionHost 单测 + 固定时间截图。

### 28.6 为什么这样不会“一个个修”

- 组件的动画意图只有几类；
- 每类只有一个实现；
- 组件只传 Motion 参数；
- 新增组件默认复用 MotionHost，不需要新动画代码；
- 旧动画调用点按类别批量删除，而不是逐个重写。

### 28.7 当前项目具体映射

| 现有 | 目标 |
| --- | --- |
| `workbench.layoutMotion.panel/sheet` | `MotionHost.AnimatedValue` |
| `tabs.Motion.settle` | `LayoutAnimator` |
| `tabs.Drag` lifted/gap | `DragLayer` + `LayoutAnimator` |
| `motion.Frame` | 删除，改 `AnimatedValue`/`TransitionScope` |
| `ui.AnimateTo` 调用点 | 统一 `MotionHost.Animate` |
| hover/press 手写信号 | `Interactive` + StyleHost |
| `c.After` 定时动画 | `MotionHost`/TransitionScope |

### 28.8 测试

- MotionHost：duration/ease/reduced/interruption；
- AnimatedValue：t=0/50/100% 的值；
- LayoutAnimator：插入/删除/移动/gap 不重叠；
- DragLayer：ghost rect、settle、取消；
- e2e：固定 Tester 时钟截图；
- 性能：动画期间不重建 view（Tester `Remakes`/`Stats`）。

### 28.9 结论

动画迁移不是“每个组件修一次”，而是：

1. 建 MotionHost 四类原语；
2. 组件只声明 Motion；
3. 按类别批量替换旧调用；
4. 删除旧动画状态。

tabs 的 ghost/gap 是 `DragLayer + LayoutAnimator` 的第一个用例，不是每个 tab 的私有逻辑。

## 29. 修正：mygo v1 已有动画 API，不要重复造

### 29.1 mygo v1 已经提供

| API | 用途 |
| --- | --- |
| `ui.Animation` / `ui.EaseOut` / `ui.Smooth/Snappy/Bouncy` | 曲线或 spring |
| `ui.Animated` / `ui.AnimateTo` | 值过渡，支持 velocity、延迟、中断 |
| `ui.Transition` + `ui.Animate(&ui.Transition{...})` | 样式/状态过渡 |
| `Transition.Position` / `Size` / `Width` / `Height` | 布局移动、尺寸变化 |
| `Transition.Enter` / `Exit` | 挂载/卸载 |
| `Transition.Match` / `Fly` | 跨父级的 geometry 过渡（ghost 可用） |
| `Transition.Flip` | 锚定 overlay 翻转 |
| `s.Enter(...)` / `s.Exit(...)` | Enter/Exit 的样式 |
| reduced motion | 内置：Pose/Position/Size 直接到位，颜色/透明度仍平滑 |

### 29.2 所以不要再造 tween 引擎

`internal/shell/motion` 重复了：

- `Track` ↔ `ui.Animated`；
- `Spec.Progress` ↔ `ui.Animation`；
- `RectTrack` ↔ `Transition.Position`；
- `InterpolateRects` ↔ `Transition.Match`/`Position`。

已删除，避免两套动画时钟。

### 29.3 framework 只保留薄层

framework 需要的是**策略和组合**，不是插值：

```go
type MotionTokens struct {
    Fast   ui.Animation // 120ms
    Normal ui.Animation // 180ms
    Slow   ui.Animation // 240ms
    Spring ui.Animation // ui.Smooth
}
```

职责：

- 统一 duration/ease/spring 的选择；
- 统一 `ui.Transition` 的字段组合；
- 统一 overlay enter/exit/Flip；
- 统一 drag ghost 的 `Match` identity；
- 测试使用 `Tester.Advance`。

### 29.4 tabs 的 ghost/gap 直接用 mygo

- gap：`Transition.Position` 或 `For` 行的 Position；
- ghost：`Transition.Match` + `Fly`；
- 拖拽 lift：`Transition.Pose`/`Scale`；
- 不需要 `LayoutAnimator` 自己插值。

### 29.5 结论

- mygo v1 **有**开箱即用的动画 API；
- 我们之前的 `motion` 包是重复实现，已删除；
- framework 只做 MotionTokens/Transition 组合；
- 具体组件用 `ui.Animate`/`ui.Transition`，不自己写时钟。
