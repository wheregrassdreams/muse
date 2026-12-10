# 代码健康巡检：重复实现与面条代码（2026-12-09）

只读巡检，HEAD `625abe3d` 附近；范围 `internal/nativeui`（workbench/framework + features + app 根）为主，`internal/workspace`、`document/types` 为辅。方法：定向 grep、AST 函数长度/参数/布尔统计、克隆检测；未逐包通读。

已知清单（`docs/reorg-plan.md` 决策 10、`docs/api-audit-20261209.md`、P5 编辑器收敛）不重复列；下面是与它们不重叠或范围不同的新发现。

## P1：高重复 / 高维护成本，适合先收

### 1. Quick Open 与命令面板是同一张卡的两份拷贝（已修）
- 位置：`features/quickopen/view.go:72`、`features/commandpalette/view.go:144`、`internal/ui/widgets/picker/picker.go:240`。
- 形状：scrim 0.32 → 560 宽卡片 → 输入框 → 固定行高列表 → 计数 footer；↑↓/Enter/Esc 一套选择语义。
- 已漂移：行高 42 vs 30；选择夹取三套（quickopen `max/min`、commandpalette 夹取、workspace search 环绕）；quickopen 直接 dispatch，commandpalette 有 nil 保护；picker 只服务 backlinks，没有 query/highlight 槽。
- 收口：新 `internal/ui/palette`（scrim/card/input/rows/footer 纯壳），两个 feature 只做 row 投影；或给 picker 加 `Query` 与 `Row.Highlight` 后复用。
- 收益/风险：统一键盘/选区/scrim；实际 feature 净 −28 行，新增 `palette` 壳 140 行 + 测试（`b1ed2b7a`）。LOC 不是净减，但重复测量/颜色/卡片结构只剩一份。

### 2. 文件种类判定在 UI 层复制 4 份，扩展名集合已漂移（已修）
- 位置：权威 `document/types/registry.go:270/281`；副本 `features/backlinks/quote.go:59/77`（6 个扩展名）、`features/search/workspace/surface.go:169-202`（11 个，缺 `.ico/.heif`）、`features/properties/view.go:914`（6 个）。
- 已漂移：`.bmp/.tif/.tiff/.ico/.heif` 在 document 层是图片，在 backlinks/properties 落 File 图标；search 的 `IsImagePath` 缺 `.ico/.heif`，这些行永远不请求缩略图；“Markdown” 硬编码，image/file 走 i18n。
- 收口：删本地分类器，统一 `document/types.IsImagePath/IsMarkdownPath/TypeOfPath`；UI 只留一个 `filekind`（glyph + label key）。
- 收益/风险：删 70–90 行，修 7 种格式的错图标/缩略图；低风险。已修（`2a94718f`/`20f7f40d`/`11a9c10b`）：backlinks/properties/search surface/thumbnails/editor drop 统一走 `document/types`；新增 `IsMarkdownDocumentPath` 区分“已存在文件是否 Markdown”与 `IsMarkdownPath` 的“无扩展名可开为笔记”语义。

### 3. 23 处 `c.After(16ms)` 手写帧循环，绕过 `AnimationFrame`（已修）
- 位置：17 处直接 `c.After(16*time.Millisecond)`（`features/sidebar/view.go:540`、`features/tabs/view.go:625`、`features/vaulthome/view.go:378`、`editor/virtual_view.go:620` 等），另有 6 个命名常量（`outline/view.go:73`、`editor/navigationrail/tokens.go:129`、`editor/link_hover.go:14`、`table/selection_ui.go:26`、`tabs_preview.go:27`、`feedback/policy.go:70`）。全仓只有 `framework/shell/app_layout.go:353` 用 `AnimationFrame`。
- 已漂移：一部分是“等布局一帧”，一部分是真动画续帧，`feedback` 需要动态 nextFrame；不能 sed。
- 收口：`ui/motion.Frame(c, moving)` 包装 `c.AnimationFrame()`；动画站点换过去，`After` 只保留给 settle/debounce/时钟。
- 收益/风险：120/144Hz 动画不再被 16ms 截断；低-中风险（逐站点视觉验证）。

### 5. workspace 持久化错误被吞掉 10 处（已修）
- 位置：`tabs_navigation.go:173/253/296/304`、`tabs_ui.go:147`、`tab_relocation.go:30`、`app.go:742/1307` 都是 `_ = Persist(...)`；唯一正确处理在 `app.go:1448`；退出路径 `run.go:94` 是 best-effort。
- 收口：`App.persistWorkspace(state)` 私有方法：过滤 `workspace.ErrUnavailable`，其余 notice 一次；用户操作全走它，退出显式 best-effort。
- 收益/风险：10 处策略收成 1 处，布局保存失败可见；生产净增 0（`25b8c08f`）。

## P2：值得排期，但不要和 P5 抢道

### 4. 图片文档有两个 live owner
- 位置：pane 注册表 `image_panes.go:23/32/66`；旧 controller `app.go:173/2340/2352`；合并器 `app.go:2361/2377`；31 处 `imageDocumentOpen/imagePanePath/imagePanes` 分支。
- 已漂移：pane 版是 tab/window 级、可迁移；legacy 版只在第一窗口给 assistant 的 `OpenImageDocument` 用、不能撕窗。直接删 controller 会丢 assistant 效果。
- 收口：`openImageDocument` 走 tab/pane（临时 pane 或普通 tab），删 controller 与 `focusedPaneImageOpen` 特判；抽 `paneSurface` 注册表（note/image 共用 identity/release）。
- 收益/风险：删约 100 行 + 31 处分支，消除“背景/撕出窗口显示错图片”；中风险（assistant 行为）。

### 6. “路径是否在 root 内 + 相对显示”手写 9 份
- 位置：`view.go:358/904`、`app.go:1368/2590`、`editor/copy_selection.go:245`、`editor/link_drop.go:224`、`editor/virtual_view.go:45`、`imagepreview/native_adapter.go:53`、`explorer/filetree/projection.go:61`。
- 已漂移：`view.go` 未排除 `"."`，`vaultRelativePath` 排除了；`vaultRelativePath` 先 Abs，`workspaceSearchPathLabel` 没有；失败回退有的 Base、有的空、有的 false；ToSlash 只在部分站点。
- 收口：与 API 审计 #1 的 `RelPath` 合并；`platform/pathscope` 或 `vault.RelPath` 提供 `Rel(root,path) (RelPath,bool)` + `DisplayRel`。
- 收益/风险：约 40 行，修 `"."` 标签与相对/绝对 root 混用；低风险。

### 7. 编辑器 inline style 两套 19 布尔结构，字段映射写 3 处
- 位置：`editor/render/html_style.go:13`、`editor/display_projection.go:94`；映射 `production_layout_host.go:135`、`html_render.go:21`（进/出两次）、`render/inline_style.go:18`。
- 已漂移：`istyle` 多 `weight/linkLift`，`render.InlineStyle` 多 `LinkGlow/Tag`；`htmlTagStyle` 的进/出都没带 `LinkExternal`，HTML 标签路径看不到外链状态；加一个 flag 改 5 处。
- 收口：以 `render.InlineStyle` 为唯一值；`istyle` embed + 扩展字段，或唯一 `toRender/fromRender` + 全字段 round-trip 测试。
- 收益/风险：删约 50 行；加字段 5 处→2 处；低风险。

### 8. 属性 kind 三套平行枚举，`KindSelect` 被静默折叠（已修）
- 位置：`document/types/property.go:11`（7 值含 Select）、`metadata_editor.go:22`（6 值）、`features/properties/view.go:21`（6 值无 Select）；映射 `projection.go:229`、`app.go:1931`。
- 已漂移：`fieldKind` 对 `KindSelect` 落到 Text，select 属性被当文本框；新增 `Relation` 要改 3 枚举 + 2 switch + 控件。
- 收口：UI 直接用 `document.PropertyKind`；删/alias `FieldKind`、`PropertyValueKind`；properties 只留一个 `controlFor(kind)`。
- 已修（`7099b5c8`）：删 `properties.FieldKind`/6 常量，UI 直接用 `document.PropertyKind`；`KindSelect` 不再折叠（UI 本轮仍文本编辑，投影保留 kind）；`appPropertyValueKind` 改接 document kind。`PropertyValueKind` 仍作为写 frontmatter 的独立契约。

### 9. 表格列宽 fit 两套，溢出保证不同
- 位置：`framework/markdown/metrics.go:211` + `markdown/view.go:672`；`features/tablepreview/layout.go:160`。
- 已漂移：markdown 先扣 minW 再按 `w-minW` 分配，总和 = avail；tablepreview 直接等比再 `max(minColumn)`，多列触底时总和可能超 `MaxContentWidth`；minColumn 一个 px、一个 em。
- 收口：纯函数 `tablelayout.Fit(natural, avail, minW)`（保留 markdown 保证），两个渲染器共用。
- 收益/风险：约 50 行，一个溢出策略，修表格超宽；低-中风险（宽度 golden）。

### 10. 刻度/滚动指示器弹簧与续帧各写一套，ink 模型分叉
- 位置：`outline/view.go:165`（单通道 alpha）vs `editor/navigationrail/view.go:304`（4 通道 RGB+A）；指示器续帧 7 处（sidebar/search/findreplace/previewcard/agent/editor/quiet_scroll）。
- 已漂移：`Visible` 调用次数、`Remaining` 算法、frame 常量各写；fade/ink 不一致。
- 收口：`ui/motion.Tick`（统一 4 通道）+ `components/scroll.IndicatorFrame(c, ind, x, y) bool`。
- 收益/风险：删约 70 行，减少“指示器不消失/不续帧”；低风险。

## P3：观察 / 大改前先拆小步

### 11. App 179 字段 + 两条装配路径（部分修复：装配共用）
- `app.go:95`（179 字段）、`:436 NewWithDependencies`（317 行）、`:1608 SetDependencies`（84 行，13 个测试文件调用，生产零调用）；测试覆盖“先 New 再 Set”，生产走另一条，可能各自绿。
- 收口：`applyDependencies(deps, replace)` 共用；构造器拆 `coreFields/featureHosts/portAdapters`；最终删或只调共用函数。不要一次搬 179 字段。

### 12. 文档对话框用 4 个 bool 表示互斥 modal（已修）
- `features/dialogs/document/view.go:13`（conflict/recovery/history/migrationOpen）、`:106 ModalOpen`（OR）、`:191 Render` 依次画；Open 不清其它位。
- 收口：`modalKind` enum + `Open(kind)` 清前值，Render switch；payload 保留。

### 13. 横向滚轮接管复制两份（已修）
- `framework/markdown/view.go:564 scrollFence` 与 `features/tabs/view.go:1059 scrollStrip`；只有 tabs 多 `motion.stop(c)`。
- 收口：`components/scroll.HorizontalWheel(ev, state) (handled bool)`，调用方自理 motion.stop。

### 14. 标签页菜单 ID 字符串在 3 个列表维护（已修）
- `tabs_ui.go:180/213/222`；`tabs.MenuItem.ID string`。
- 收口：`tabs.MenuAction` typed enum + 一张 `{ID,Label,NoteOnly,Run}` 表，builder 过滤与 dispatch 都读表。

### 15. 渲染链 10–13 个位置参数，相邻 bool 可静默换序
- `tabs/view.go:910 stripPills`（13 参）、`:1132 tabView`（11 参 3 bool）、`sidebar/view.go:1195 renderTreeRuns`（11）、`linkpreview/overlay.go:243`（12）、`table/selection_ui.go:113`（12）、`vaulthome/view.go:358 gridView`（10）。
- 收口：每条链一个 view struct（`tabPillView/treeRowView/gridView`），字段命名 + 一次填充；保持纯函数。

### 16. `AssistantProvider` / `AssistantStream` 是 dead dependency（已修）
- `Dependencies`、`boot.Runtime`、`cmd` 已删除这两个字段；同时删掉无人构造的 `appAssistantModelProvider`，以及零引用包 `internal/editor/session`。`b7c7297d`。

## 最像面条代码的 5 个函数

| 函数 | 规模 | 问题 | 重构方向 |
|---|---|---|---|
| `tabs.Render` `features/tabs/view.go:310` | 318 行 / ~40 局部 | 宽度、入场/退场、pill、拖拽滞回、scroll reveal、fade、home/plus/history 混在一起 | 抽 `stripGeometry`（纯几何）、`dragPlacement`（指针/落点）、`settleMotion`；Render 只编排 |
| `sidebar.treeRow` `features/sidebar/view.go:1468` | 238 行 / 6 参 | `place/judged/accepted/dropping` 在 `dnd.Takes` 的 Refuse 闭包里改写；拖源/drop 带/绘制/展开混在一起 | `treeDropZone` struct + `Judge`；treeRow 只画 |
| `App.NewWithDependencies` `app.go:436` | 317 行 / 179 字段目标 | 装配面条 + 与 `SetDependencies` 复制 | `newAppCore` / `installFeatureHosts` / `installPorts` 三段，共用 applyDeps |
| `render.ProjectHTMLBlock` `editor/render/html_block.go:48` | 188 行 / 7 闭包 / 10 状态 | 手写 HTML 分词状态机，闭包互相调用，顺序隐含 | `htmlScanner` struct + 方法；表驱动测 malformed/嵌套标签 |
| `Editor.layoutDoc` `editor/production_layout_host.go:1229` | 309 行 / ~30 局部 | 纵向布局所有特例：title/blank/heading/tight/quote/frontmatter/fold/virtual/image/table | 先抽 `verticalPolicy.Gap()` 纯函数并表驱动测；virtual/image 留循环 |

## 如果只做三件

1. **#1 palette 合并**：低风险、独立可合、删 110–140 行，统一 scrim/键盘/选区。
2. **#2 文件种类收口**：低风险、独立可合，修 7 种格式的错图标/缩略图。
3. **#3 动画续帧换 `AnimationFrame`**（偏性能）或 **#5 Persist 错误收口**（偏正确性，更容易 fake 测）。

## 明确不建议做

- 一次性搬 App 的 179 个字段、重写表格布局、把 8 个 feature Host 统一成泛型基类；收益不确定，会挡住上面三个小 PR。
- 与 P5 编辑器收敛重叠的 vim/表格/7 状态机/16 个 `*At`，继续留给 P5。
