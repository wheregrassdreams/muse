# mygo v1 UI 结构设计

> 目的：停止“逐症状打补丁”，先把 retained UI 的布局、状态和组件边界设计清楚，再按阶段实现。
> 当前 `feat/mygo-v1` 的 editor/render 迁移可保留；本文针对 shell / workbench / sidebar / tabs / page 布局层。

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
    TabsOutside  *ui.Signal[bool]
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
