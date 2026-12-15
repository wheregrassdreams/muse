# 编辑器收敛（P8）：一个概念一个模型

- **状态**：完成（2026-12-12；保留项见 §5「后续可选」）
- **决策**：reorg-plan 决策 19（编辑器长轨）、决策 20（本地优先）
- **范围**：`internal/editor` 的选区、命令、表格、vim、修订号；不改 Markdown 源码为真、字节偏移光标、Session 事务/撤销。

> 独立化（公开 facade / Theme/Text/Assets 注入 / MyGo editor 复用）的调研与方案见
> [editor-independent-design.md](editor-independent-design.md)。

P7 之后，编辑器最大的结构债不是“功能少”，而是同一概念有多份表示：一个选区有 5 种读法、一条命令有 6 条入口、一张表有 7 个状态 + 4 份镜像、一个内容修订有 3 个编辑器戳。P8 的做法是**先抽公共模型，再删旧实现**；每一步编译、定向测试、e2e 绿才合。

## 1. 现状（2026-12-12 审计）

### 选区
- 文本选区归 `Session`（`editormodel.Selection{Anchor,Head,Inclusive,Linewise}`），是唯一权威。
- `(*Editor).selection()` 再做一次规范化（linewise 扩行、inclusive 扩字素、表格包络、block 包络），`SelectionRanges()` 又按 block 行拆一次，`SelectedText()` 再为表格拼寄存器。同一个选区四种读法。
- 并行的选区状态：`tableSelection`（含 canonical Anchor/Focus **和** legacy first/last/anchor/active/activeRow/right）、`tableDocumentRegion`（离开表格时挂起）、`tableBridge`（结构换成文本焦点）、`tableCellDrag`（指针锚点）、`block`（矩形几何 + ranges 缓存）、`selectedObject`（整块选取的出处）。
- `Place` 只存文本 envelope + `Mode string`，表格/矩形/对象选区在恢复时退化。

### 命令
- 入口：桌面快捷键（`ShortcutCommand` 枚举 + 两段 switch）、原生编辑菜单（`command(string)`）、编辑器键 switch、右键菜单（直接方法调用）、vim `helix.Intent`/`textengine.Intent`（两条通道）、表格 `tableui.Action`。
- 同一个逻辑命令最多 6 条生产路径（插入表格行：边缘加号、Cmd+Enter、菜单、边界按钮、表末回车、vim）。
- 快捷键在 `shortcut.go` 与每个 `.Shortcut(...)` 各写一遍，菜单标签和绑定已经漂移（`Alt+T` vs `Cmd+Alt+T`）。

### 表格
- 没有 `table.Model`；行/单元格/对齐只存在于 parser 叶子（`document_projection.go`），宽度每次重算。
- 选区 7 状态（Text / CellRegion / Rows / Columns / Whole / 挂起 Region / ContentBridge），跨 52 个文件；三连重置 7 处、`tableSelection = nil` 18 处。
- 结构写回 5 个入口 + 3 个旁路（`addColumnRight` 手拼源码、`deleteMixedCellSelection` 重画整列、`repairOrphanTable` 合成表头）。
- 4 套行号↔源码行的映射。

### vim
- Vim 已跑在 `Session.VimKeymap()`；Helix 仍在宿主 `helix.Controller`。P8.1 已把两套后端收进一个 `modalKeymap` 接口，删掉 adapter 里 30 处 `if keymapName == "vim"`。
- `dispatchTextVimIntent`（197 行/26 case/28 if）、`DispatchVimIntent`（120 行）、`modalKeyEvent`（177 行）仍是分支热点。

### 修订号
- 引擎 `Session.Revision()` 是唯一内容修订号（commit/undo/redo/reset +1）。
- 编辑器还有 `parsed`、`parserRevision`、`laid.rev` 三个内容戳，`foldRevision`、`foldCacheRevision`、`visibleIndex*`、`unitRev`、`tableEdgeIndexRev`、`rail*`、`wikiRevision`、`searchRev`、`assetGen`、`frame` 等视图戳。它们多数是合法的视图缓存，问题在于命名和类型混用（都叫 revision），以及 `parsed` 用 `^uint64(0)` 哨兵。

## 2. 目标模型

### 2.1 选区：一个值 + 一个出处
```go
type selectionKind uint8 // none, text, blockRect, table, object
type selectionValue struct {
    kind  selectionKind
    text  editormodel.Selection // text kinds
    table *tableSelection       // table kinds (canonical cell endpoints)
    block *blockSelection       // rectangle geometry + derived ranges
    object *objectSelection     // whole-block provenance
}
func (e *Editor) currentSelection() selectionValue
func (v selectionValue) ranges() []Range      // 唯一的 range 拆分
func (v selectionValue) envelope() (int, int) // IME/滚动/揭示
func (v selectionValue) text() (int, int)     // 纯文本 envelope
```
- `selection()`、`SelectionRanges()`、`SelectedText()`、`Place()` 都从 `currentSelection()` 派生；不再各自判断 `tableSelection/block/bridge`。
- 表格的 `first/last/anchor/active/activeRow/right` 逐步改为从 `Anchor/Focus/Axis` 派生，只在写 `tablemodel.Selection` 时填一次。
- `tableDocumentRegion` 与 `tableCellDrag` 合成一个可选的表格目标 + 指针起点；`tableSelectionMode` 由表格快照里的 `Mode` 承担。
- 对象选取用 `*objectSelection`（nil 即无），不再用 `bool + int` 组合。

### 2.2 命令：一张注册表
```go
type commandID string
type command struct {
    id commandID
    // 参数：count/text/axis/first/last/before/alignment/...
}
type commandSpec struct {
    id    commandID
    label func() string
    when  func(*Editor) bool // enablement/checked，菜单与执行同源
    run   func(*Editor, command)
}
```
- 唯一出口 `Editor.Execute(command)`；快捷键、原生菜单、右键菜单、vim intent、表格 toolbar 都只构造 `command`。
- 菜单项从 spec 生成，标签/快捷键/禁用态只有一份；不再手写 label→cmd 字符串表。
- 表格 `tableui.Action` 保留为领域动作；`command` 是编辑器层意图，adapter 只做映射。
- vim 的 motion/操作符仍由引擎解析，`intent → command` 只映射用户可见命令。

### 2.3 表格：Doc / Sel / Cmd，分层落地
- 保留外部 `markdown/table.Controller` 作为结构规划器（它已返回 `Transaction`/`EditMapping`），不另造第二套。
- `table.Doc`（行/单元格 span、分隔行、对齐、ragged）每次修订构建一次，替换 4 套行号映射与线性 cell 扫描。
- `table.Sel`（Kind + Anchor/Focus + Bridge）为唯一选区值；`table.Cmd` 为唯一入口；执行器保证：只改表内 span、一次命令一个 `TextEdit`、应用后重新解析并在失败时原子回滚。
- 分阶段：Doc（纯读）→ Sel（adapter）→ Cmd（入口归一，删 3 个旁路）→ 删镜像字段。每阶段独立可回滚。

### 2.4 修订号：内容 vs 视图
- 内容修订只用 `Session.Revision()`；删除 `^uint64(0)` 哨兵，改成 `contentStamp{rev uint64; valid bool}`。
- 视图缓存统一为 `viewStamp{content uint64; folds uint64; search uint64; assets uint64}`，字段名不再叫 revision。
- `document.Revision`（SHA-256）是持久化指纹，不与引擎 revision 混用；保存门禁用 `(engineRev, hash)` 对。

### 2.5 CRDT 分层（只定边界，不实现）
引擎 `Session` 已是所有编辑的唯一事务出口，`Change{BeforeRevision,Revision,Before,After,Edits}` 是天然更新日志。当前缺口：
1. `Change` 没有 Seq/ID；2. origin 被硬编码为 `muse.user`；3. undo/redo 只发一条合成 diff；4. `SetChangeHook` 单订阅者；5. `ResetSource` 绕过日志。
短期不改进外部模块；编辑器侧只保证**没有旁路写入**（所有修改经 `Session` 事务），并保留 `Change` 消费点单一。等 `editor/core` 的引擎事务补上 Seq/Origin 后，再把 parser/save/CRDT 拆成三个订阅者，按 (c)→(b′)/(b)→(a) 推进。

## 3. P8 清单

- [x] P8.0 审计：选区/命令/表格/vim/修订号（本文件 §1）
- [x] P8.1 keymap 后端接口：`modalKeymap` + `engineKeymap`/`hostKeymap`，删 30 处字符串分支（`d461a252`）
- [x] P8.2a 表格菜单与原生命令表驱动：`tableCommandSpecs` 同时供菜单与执行；`nativeCommands` 映射；删死掉的 Cmd+Enter 分支（`817966b2`）
- [x] P8.2b 对象选区：`selectedObject *objectSelection` 取代 `bool + int`（`18f8494a`）
- [x] P8.2c 编辑器命令注册表：`commandID`/`commandSpec`/`Execute`（`87d19d7b`）；格式/段落/剪贴板菜单由 spec 生成（`8ff5033b`、`be07321b`），带 `enabled`；原生命令表；标题/升降级带参数（`c12c71a8`）；26 个桌面快捷键 handler 表 + 覆盖测试（`5e933b4a`）。shell 原生菜单属平台菜单层，作为后续可选
- [x] P8.2d 表格目标重置收成一个 `clearTableTargets()`（`48f095e1`）
- [x] P8.3 选区值：`selectionValue` + `currentSelection()` 接四个读法（`5e21b0f2`）；`selectedObject` 可空类型（`18f8494a`）；表格选区删四个重复字段（`0ce6de57`）；`tableContentBridge`/`tableVirtualEditState` 改引擎别名（`6a615533`、`05c93f1a`）；指针手势收进 `dragState`（`d16d328b`）；view↔wire codec 测试（`906b29b3`）。`tableDocumentRegion` 是混合选择必需的“挂起部分”，保留为独立值
- [x] P8.4 表格 Doc：cell 查询与行号映射改用 `DocumentView`（`f888021d`），4 套映射删到 1 套；按 leaf 缓存（`e0f00819`）。`DocumentView` 就是表格读模型，不再另造 `Doc` 类型
- [x] P8.5 表格 Sel/Cmd：混合删除的列/单元格由 `tablePlanHost` 捕获控制器事务（`a10f3f97`、`4db08471`），捕获样板收成 `planTable`（`a152b85a`）；无外框加列 fallback 移到 `tableui.PlanAddColumnRight`（`f2d77902`）。整表/整行保留手工边界（控制器整表会多吃换行，与后续文本选区重叠）；`repairOrphanTable` 是 Markdown 修复，不是表格结构命令
- [x] P8.6 vim：`d/c/y` typed `editOperator`（`b9e1612d`）；fold/scroll 12 intent → `vimTextOperations`（`81acc9dd`）；粘贴 → `vimPasteIntents`（`a152b85a`）。剩余 `intent.Name` switch 是引擎名字到宿主效果的映射，不是重复模型
- [x] P8.7 修订号：`parsed`/`unitStamp`/`tableEdgeStamp`/`railStamp` 等用 `contentStamp`，`visibleIndex` 用 `viewStamp`、删哨兵（`7e31ee48`、`aae0512c`、`0a52efdf`）；`wikiRevision`→`wikiStamp`、`searchRev`→`searchGeneration`（`af27842a`）；`assetGen`/`frame` 保持代次语义
- [x] P8.8 CRDT 边界：`Change` 是唯一提交记录（`Revision/BeforeRevision/Edits`），guard 测试钉住“每次编辑一条带修订号的 Change、选中不改内容修订”（`2516e117`）；外部模块仍缺 Seq/Origin，持久化日志明确不实现

## 4. 验收与测试

- 每步：`go build ./...` + `go vet ./...` + 目标包/`-run` 定向 + `sh scripts/e2e.sh`（11 条）。
- 全量重测试只在 owner 指定时跑，避免并发打爆机器。
- 行为保真：现有 900 个编辑器测试是主安全网；表格 7 状态矩阵、vim 40+20+28 条序列、`selection_test.go`、`place_test.go` 不得改断言，只允许改调用形式。
- 视觉：涉及 paint/几何的步骤用 `tools/shots` 对比，基线必须逐像素一致。

## 5. 收敛结果（2026-12-12）

### 删掉的重复模型
- `tableContentBridge`：9 字段镜像 → `tablemodel.ContentBridge` 别名。
- `tableVirtualEditState`/`tableVirtualEdge`：→ `tablemodel.VirtualEdit`/`VirtualEdge` 别名。
- `tableSelection` 的 `first/last/anchor/active`：改为从 `Anchor/Focus/Axis` 派生，字段 13→9。
- `selectedBlockLine + selectedBlockSet`：→ 可空 `*objectSelection`。
- `dragging/dragUnit/dragFrom/tableCellDrag`：→ 一个 `dragState`。
- `parsed` 的 `^uint64(0)` 哨兵：→ `contentStamp{revision,valid}`。
- `visibleIndexRev/Folds/Ready`、`unitRev`、`tableEdgeIndexRev/Indexed`、`rail*`、`foldCacheRevision`、`wikiRevision`：→ `contentStamp`/`viewStamp`。

### 删掉的分派
- `vim_adapter_host.go` 的 `if keymapName == "vim"`：30 处 → 2 处（`modalKeymap` 后端选择）。
- 桌面快捷键 `switch`：26 case → `shortcutHandlers` 表。
- 原生命令 `switch`：12 case → `nativeCommands` 表。
- 表格菜单 label→string→switch：→ `tableCommandSpecs` 一张表。
- 格式/段落/剪贴板菜单：手写 `.Shortcut`/`.Disabled` → `commandSpecs` 生成。
- vim fold/scroll：12 case → `vimTextOperations`；paste：4 case → `vimPasteIntents`。
- vim `d/c/y`：字符串 → `editOperator` 枚举。
- 混合表格删除的列/单元格：手拼 pipes/alignment → `tablePlanHost` 捕获控制器事务。

### 保留为“视图层适配”的东西
- `tableSelection` 仍是可变视图：只存 canonical cell 端点，`First/Last/LegacyAnchor/Active` 在生成不可变引擎值时派生。直接别名会把派生字段变成需要维护的状态，反而更差；用 codec 测试钉住往返。
- `addColumnRight` 旁路：引擎 `AddColumnRight` 对无外框/ragged 表返回 false，宿主保留 line 级 fallback；这是能力缺口，不是重复模型。
- `repairOrphanTable`：输入 `| ` 时补表头，属于 Markdown 修复，不是表格结构命令。
- `text/grapheme/IME/feedback` 的 range 类型：不同坐标系，保留适配。

### 外部模块边界（CRDT）
- 引擎 `text/session.Change` 已经是唯一提交记录：`Kind`、`BeforeRevision/Revision`、`Before/After`、`Edits`。
- 缺 `Seq`/`ID`/`Origin`，undo/redo 仍合成单条 `sourceDiff`，`SetChangeHook` 单订阅者。这些必须在 `editor/core` 的引擎层补上 Seq/Origin 后改，P8 不在本地伪造。
- 编辑器侧已用 `change_journal_test.go` 钉住“一次编辑一条 Change、选中不改内容修订”。

### 后续可选（不属于 P8 验收）
- shell 原生菜单从 `commandSpecs` 生成（需要 surface 暴露命令元数据；当前是平台菜单层，不影响编辑器状态）。
- 整表/整行混合删除的换行边界再抽象（当前手工边界是刻意避免与后续文本选区重叠）。
- 全量测试按 owner 指定时机运行；P8 只按测试强度约定跑 build/vet/定向/e2e。

### 验收快照（2026-12-12）

- `go build ./...`、`go vet ./internal/editor/...` 绿；`sh scripts/e2e.sh` 11/11。
- 定向回归 `Test(Table|Vim|Selection|Command|Copy|Place|Fold|Sync|History|Block|Input|Navigation|Drag|Paste|Cut|Undo|Redo|Heading|List|Quote|Task)`：7 条已知基线失败，新增 0：
  - `TestTableOverlayControlsRouteActualMixedScroll`
  - `TestTableOverlayControlsRouteActualVerticalScroll`
  - `TestHeadingSpacingKeepsDocumentStartAndSeparatesTitleFromSections`
  - `TestVimVisualTextSelectionPromotesAcrossCellsAndStaysStructural`
  - `TestTableBoundaryTextDragStaysSeparateFromHandleReorder`
  - `TestVimVirtualTablePutAfterDeletingOnlyBodyRow`
  - `TestVimMotionAcrossInlineMathKeepsItsDestination/Linewise_Visual`
- 另有 `TestScrollCompensationSurvivesReveal` 也是基线（不在上述 pattern 内）。
- 全量 `go test ./internal/editor`：改动前 `HEAD~3` 与改动后失败集合**逐条一致**（28 条基线），新增 0；合并没有改变测试行为。

## 6. 后续两项（2026-12-12）

- **菜单同源**：新增 `internal/editor/menu` 作为唯一菜单模型（ID/标签/顺序/快捷键/分组）；编辑器右键菜单与 shell 原生菜单都读它，统一走 `Editor.RunCommand(id, level)`。新增命令只需加一行 spec，两个菜单自动出现。
- **删除边界**：混合删除的整表/整行统一用 `tableDeleteSpan`（含尾随换行），并新增 `mergeDeletionEdits` 合并重叠删除；表格与后置文本选区不再重复计算换行。
- **子包收敛**：`internal/editor/render` 13→3（`render.go`/`frame.go`/`html.go`），`blocks/media` 12→2（`image.go`/`math.go`），`blocks/table` 8→2（`table.go`/`operations.go`），`internal/ui/markdown` 17→4（`text.go`/`diagrams.go`/`metrics.go`/`view.go`）；对应测试也各自合并，external test package 保持独立。
- **shell 同步收敛**：`internal/shell` 生产文件 31→13（`states.go`/`session.go`/`document.go`/`sidebar.go`/`types.go`/`tabs.go`/`view.go` 等），测试文件 96→18；shell 全量测试与推送前基线 9 条失败逐条一致。
- **平铺文件合并**：根 `internal/editor` 生产文件从 57 个降到 26 个、测试文件从 188 个降到 33 个（根目录合计 280→59），按域合并为 `table.go` / `table_operations.go` / `input.go` / `input_modal.go` / `input_gestures.go` / `vim.go` / `navigation.go` / `document.go` / `render.go` / `layout.go` / `command.go` / `editor.go` / `block.go` / `paragraph.go` / `media.go` / `image.go` / `inline.go` / `paint.go` / `scroll.go` / `history.go` / `source.go` / `selection.go` / `link.go` / `wiki.go` 等；批量合并用 `tools/refactor/merge-go-files.py`。
