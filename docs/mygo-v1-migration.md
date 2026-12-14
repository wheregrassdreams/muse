# mygo v1.0.0-beta.12 迁移记录（2026-12-13）

> **状态（2026-12-14）**：迁移已经落在 `wip/integration-*` 分支上，`go.mod` 现在使用
> `github.com/egoist/mygo v1.0.0-beta.12`。§1–§5 是最初的可行性评估（当时依赖仍是
> `wheregrassdreams/mygo v0.10.0-muse.5`），保留作为决策过程；§6 起是实际迁移与运行记录。
> 当前构建/运行说明见 [building.md](building.md)，UI 结构见
> [mygo-v1-ui-architecture.md](mygo-v1-ui-architecture.md)。

- **迁移分支**：`wip/integration-*`（由 `feat/mygo-v1` 合入）
- **迁移前依赖**：`wheregrassdreams/mygo v0.10.0-muse.5`（基于上游 v0.10.0）
- **目标/当前依赖**：上游 `github.com/egoist/mygo v1.0.0-beta.12`（`72c2188e`），补丁命名不再使用 `muse`
- **当时代价结论**：不能直接切换。v1 不是 v0.10 的兼容升级，而是 UI/渲染/文本整层重写；旧 fork 的补丁也无法 cherry-pick。

## 1. 实际尝试

把 `go.mod` 切到 `github.com/egoist/mygo v1.0.0-beta.12`、删除 fork replace 后：

- `go mod tidy` 成功
- `go build ./...` 首轮 **17 个包、87 条编译错误**，且随修复会继续暴露下游错误
- 主要断点：
  - `ui.Color` 移除，颜色改用 `style.Color` / `style.RGB`
  - `ui.Scroll` → `ui.ScrollView`；`ScrollState` 的 `X/Y/MaxX/MaxY` 从字段变成函数/信号
  - `ui.InputScroll`、`InputEvent.DX/DY/Precise`、`Element.HandleInput` 移除
  - `Context.AnimationFrame`/`Context.Key`/`Context.After` 签名变化
  - `ui.TextLayout`/`TextLine`/`TextObject` 移除，改为 `ui.TextLines` 与新文本 shaping API
  - `Element` 变为值类型，大量构造器签名变化（`ui.Box(c)`、`ui.Row(c)`、`ui.Text(c, ...)` 等）
  - `Tester.Move/Scroll`、`Split*` 等测试/布局 API 变化
- 仅修到“能编译”就涉及 `internal/ui/{theme,scroll,motion,mathvisual,widgets,edgefade,zlayers,thumbnail}`、`internal/editor/{render,textlayout,blocks/paragraph,inputadapter}`、`internal/shell/{panes/workspace,features/agent}` 等基础层。

## 2. 旧 fork 补丁为何不能重打

`v0.10.0-muse.5` 的补丁（见 mygo fork 的 `MUSE_PATCH.md`）：

| 补丁 | v1 状态 |
| --- | --- |
| `GradedBlur`（元素自身像素沿渐变分级模糊） | v1 无对应实现；只有官方 `Element.Blur(sigma)`，没有渐变 band |
| 轮子穿浮层 | 调度层重写，旧 diff 不适用 |
| `HoverSuppressed` | v1 无此 API，hover/drag 改为新事件模型 |
| `Context.Drag()` | v1 无同签名方法 |
| GPU shader clip mask | v1 渲染器/着色器层重写，旧提交无法 cherry-pick |
| `DropClip` / `DragScale` | v1 移除；官方有 `Element.HitTest`、`Scale`，但语义不同 |

这些补丁依赖 v0.10 的 `ui/effect.go`、`ui/dragdrop.go`、`ui/input.go`、`internal/gpu`；v1 对应文件/架构已经不存在，必须按新 API **重新实现**，不是 rebase。

## 3. 可优先换成官方组件的点

如果决定做完整迁移，先换官方能力，减少补丁面：

- **命中区域**：`DropClip` → 官方 `Element.HitTest(func(x,y float32,r Rect) bool)`
- **元素自身模糊**：`GradedBlur` → 官方 `Element.Blur` + `Element.Mask(LinearGradient)`，需截图对比
- **窗口红绿灯**：`TrafficLightCentreY` → 官方 `WindowOptions.TrafficLightPosition`（左上角语义，按 12 DIP 按钮高度换算）
- **拖拽查询/悬停**：优先用 v1 的 drag/drop 新事件，而不是重打 `Context.Drag`/`HoverSuppressed`
- **滚动**：`ui.Scroll`/自定义 wheel scope → 官方 `ScrollView` + 响应式 `ScrollState`
- **文本排版**：`ui.TextLayout` → 官方 `TextLines`，这是最大的一块

## 4. 建议路线

1. 先单独迁移 UI 基础（color/style、ScrollView、TextLines、Element 值语义），保持 app 能编译；
2. 再逐个替换 GradedBlur / DropClip / DragScale / 交通灯，并做像素对比；
3. 最后评估 wheel/hover/Drag/GPU mask 是否仍需要补丁；
4. 需要 fork 时，用 `tarn/v1.0.0-beta.12` 分支、tag `v1.0.0-beta.12-tarn.1`（不使用 muse 命名）。

当前分支未改依赖，仍保持 `v0.10.0-muse.5`，`go build ./...` 绿。

## 5. 2026-12-13 实际迁移尝试（`feat/mygo-v1`）

官方 v1 自带 `mygo migrate-ui`。执行：

```sh
go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.12 migrate-ui -write internal
```

- **274 个文件**被自动改写（+6076 / −4555），补丁点也随之重写：颜色、样式链、`ui.Box(c)`→`ui.Box()`、`c.After` 等。
- 工具留下 **1391 条 `TODO(mygo 1.0)`**，并给出迁移说明。
- 改写后 `go build ./...` 仍有 18 个包、101 条错误，集中在：
  - `ui/scroll`：`ScrollState` 字段→函数，`InputScroll`/`DX/DY` 事件消失
  - `ui/widgets/{actionbutton,controlrow,palette}`：`Hovered()`/`Pressed()`/`Background()` 等改为 `s.Hover`/`s.Dynamic`
  - `editor/textlayout`：`ui.TextLayout`/`TextLine` 整层移除，需改用 `TextLines`/新的 shaping API
  - `shell/panes/workspace`：`HandleInput`/`Changed`/`SplitPercent` 签名变化
  - `editor/inputadapter`、`ui/palette`：文本输入从 `*string` 改为 `*ui.Signal[string]`
  - `tools/stylelab`：旧 `func(c *ui.Context)` 视图
- 更关键的是**状态模型**：v1 视图只运行一次，状态必须改为 signal/memo/Dynamic；当前 app 的每个 feature 都是即时模式 View，`motion.Frame`、`Hovered()`、每帧读取的 `Selection` 等都要重写成 retained 响应式。这不是编译器能全部指出的，1391 条 TODO 大多是这一类。

### 阶段结论

- 机械部分官方工具已经完成（274 文件）。
- 剩余是**逐 feature 的状态/动画重写**，尤其编辑器文本层，不能靠改 API 完成。
- 分支 `feat/mygo-v1` 保留 WIP 提交（`05e99220`、`18e3f4f4`）；`reorg/tarn` 主线仍是 `v0.10.0-muse.5`，不受影响。
- 2026-12-13 第二轮：已把 `editor/textlayout`（closure 包装 v1 的 `*text.Layout`）、`editor/render`（Span→Style）、`ui/scroll`、`ui/widgets/{actionbutton,controlrow,reveal}`、`palette`、`zlayers`、`edgefade`、`thumbnail`、`motion`、`shell/panes/workspace`、`chrome`、`inputadapter` 迁到 v1 并可单独 build。全量仍余 18 包 / 123 条错误（dnd、navigationrail、floattoolbar、inline、blockactions、picker、ui/markdown、preview/viewer、agent、commandpalette、properties、outline、naviconpicker、search/workspace、quickopen、dialogs/document、workbench、stylelab）。

### 下一步（若继续）

1. 先重写 `editor/textlayout` 到 `TextLines`（最大阻塞）；
2. 把 feature 状态改成 signal，先做 sidebar/tabs/agent 这类纯 UI；
3. 编辑器 `View` 的每帧绘制改成 `Draw`/reactive；
4. 最后接 footer/patch（GradedBlur → `Blur`+`Mask`、DropClip → `HitTest`、DragScale 需自研）。

## 6. 编译迁移完成后的 retained 运行时（2026-12-13）

- `go build ./...`、`go vet ./...` 已全绿（`674d105d`/`825109a0`）。
- e2e 5 条 UI 流程可启动，4 条因 `tree item "周报" missing` 失败：根视图只运行一次，vault 就绪后 sidebar 树没有重建。
- 试过两种修法，均回滚：
  1. 根级 `ui.Dynamic` + `refresh` signal：`a.invalidate()` 在构建路径内触发，v1 报 `effects keep waking each other`。
  2. sidebar-only `ui.Dynamic` + `OnFrame` 轮询 `FilesRevision`：`OnFrame` 在 headless 的 `Tester.Frame()` 下未被调用，树仍为空。
- 结论：不能靠“整体重建”模拟旧每帧视图；需要逐 feature 的 signal 图，并且状态写入必须发生在 effect 之外。
- 下一步：先做 sidebar 树的显式信号源（vault session 就绪/目录 catalog 变更回调直接 bump），再推广到 tabs/home。

### 已验证的真实 bug 修复

- `vault/files/DirectoryCatalog` 不再用 `==` 比较 `CatalogSession` 接口（不可比较的 fixture 会 panic），改为按指针身份缓存、值 session 不缓存。

## 7. e2e 全绿（2026-12-13）

`go build ./...`、`go vet ./...` 全绿；`scripts/e2e.sh` 5/5 通过：

- `TestE2ESaveUntitledViaDialog`
- `TestE2ESwitchFilesKeepsSavedState`
- `TestE2ETableCmdEnterAddsRow`
- `TestE2EWindowsLineEndingsRoundTrip`
- `TestE2EOpenEditSaveRoundTrip`

关键修复：

- vault session `Ready()` 回调 bump `sidebarRev`，只重建 sidebar；
- 初始页面是 Home 时，用 `editorVisible` signal + `ui.Show` 在 Home 画布里挂载 editor，避免整树 Dynamic 的
  `effects keep waking each other`；
- `workspaceRev` 只在打开/切换文档时 bump，不在每一帧 invalidate。

`go test ./...` 仍有失败包，需要区分“v1 迁移回归”和主线既有失败。已确认 `platform` 的
`TestSettingsDefaultsRoundTripAndPrivatePermissions`、`internal/ui/theme` 的
`TestMarkdownColorsExposeSemanticPaletteWithoutToolkitTypes` 在 `reorg/tarn` 上同样失败（测试基线过期），
不属于 v1 回归。其余集中在 editor textlayout 行高/换行、selection 像素、table drag-hover、sidebar/tabs
retained 行为与 markdown 图片/滚动。

## 8. editor 测试收敛（2026-12-13）

- `Editor.SetOptions` 现在会按 `MaxWidth` 重算列宽；`colW` 的兜底从固定 720 改为
  `min(columnMaxWidth(), 720)`。修复 `TestPolishAcceptancePlaygroundGeometry`（430 宽、8 行）。
- editor 测试 harness 改为 `ui.Dynamic` + 每帧 bump：v1 的 tester 只挂载一次，旧测试的
  `h.frame()` 不再重建 View，导致 223 个失败。修复后 `internal/editor` 失败降到 5 个。
- 全量失败包从 34 降到 19；其中 platform/theme 为 `reorg/tarn` 上同样存在的基线失败。
- `go build`/`go vet`/e2e 5 条保持全绿。

## 9. tab/sidebar 点击与长文滚动（2026-12-13）

- 新增 e2e：`TestE2ETabClickSwitchesDocument`、`TestE2ESidebarModuleClickShowsOverview`；
  `scripts/e2e.sh` 7 条全绿。
- tab 标题 `ui.Text` 会吃掉命中，父 pill 的 `OnClick` 收不到：标题也绑 `Activate`。
- retained 下 tab 进场动画没有后续帧，新 tab 宽度恒为 0：先直接 adopt 宽度（可见性优先，
  动画待后续用 signal/animation 恢复）。
- editor `ScrollView` 的内容高度改为响应式 `max(e.docH, e.viewH)`，修复长文档 max scroll
  被初始静态高度卡住的问题。
- 仍失败：tabs 拖放 → gap/motion 22 项；sidebar 滚轮/拖动；editor wheel 首帧 `viewH=0`
  （draw 回调尚未测量）、virtual height index、inline code selection 像素。

## 10. editor 滚动首帧（2026-12-13）

- 轮询首帧 `e.viewH=0`，滚轮在 draw 测量前到达，`ScrollState.MaxY` 停在 90.3。
- 修复：`scrollEvent` 先从 `scrollHandle.Bounds()` 补 `viewH`；内容高度改为 `contentH` signal，
  在 `layoutDoc` 后通过 `c.After(0)` 发布，`ScrollView` 能拿到真实 `docH-viewH`。
- 结果：wheel 测试已能滚到 Wiki embeds 区；剩余失败变为图片位图异步绘制（0 bitmaps），
  以及 virtual height index、inline-code selection。`ui.Current` 在无窗口布局中用
  `currentContext()` 安全包裹，避免 fold 测试 panic。


## 11. retained 收敛切片（2026-12-14）

- **workbench inspector**：`Layout.Render` 把 `InspectorOpen` 当 binding 读（`ui.Watch`），
  不再在视图体里只读一次；打开/关闭的边沿现在能到 `SidebarHost(Trailing)`，sheet 首帧出卡片、
  关闭后 pane seam 回到窗口 inset。`6afdf795`。
- **tabs 单一投影**：删除 `workspaceState.state`，tab 读写统一走
  `tabsstate.Projection` / `App.tabsSnapshot()`；所有 mutation 后 `refreshTabs()`。`f6ca56d6`。
- **editor retained scroll**：`beginPaintPass` 在 draw 后取真实 viewport 高度与内容平移量，
  `contentScroll()` 成为布局 band 的唯一滚动来源；指针位置持久化到 `Editor`，图片资产从 draw
  推进。`b524d425`。
- 验证：`CGO_ENABLED=0 go build ./...`、`go vet ./internal/shell/... ./internal/editor/...` 绿；
  workbench 6 个失败清零；tabs 定向 27 个失败与基线逐项一致（无新增）；editor 失败 177 → 173，
  无新增。
- **workbench 收敛（W1–W6）**：`Layout`→`Composer`、页面几何收进 `layout.ComputePage`、
  workbench 不再依赖 feature、几何别名删除（生产 −41 行）、包名改为 `workbench`；
  `scripts/check-workbench.sh` 锁住边界。见 [workbench-roadmap.md](workbench-roadmap.md)。
- **sidebar retained**：滚动条/边缘渐隐/brand/拖拽 wash 改由 signal 与 layout 后的
  Effect 拥有；sidebar 包 11 个失败转绿，无跨包改动。`fb3a9af3`。
- 仍未收口：Sidebar surface host、tabs 拖放/动画、vaulthome 性能门、
  editor 拖拽 ghost/grip 命中、textlayout fast lane。
