# 表格全局预览（features/tablepreview）

表格全局预览把编辑器里的一整张 Markdown 表格放到共享的全窗口查看器
（`internal/ui/preview/viewer`）里只读显示。页面上的表格本身是透明的（只有网格线和文字），
所以预览必须额外画一层**不透明的纸面 plate**，否则 88% 黑幕会从表格的空白格和行间漏出来。

- 入口：编辑器表格 hover chrome 上的“预览表格”按钮（`Options.OnTablePreview`）。
- 宿主：`hosting.ModalOverlay`，由 `tablepreview.Controller` / `NativePorts` 管理生命周期。
- 共享组件负责：遮罩、标题和命令行、缩放/平移/复位、背景点击关闭、选区高亮、plate 绘制、淡出。
- `tablepreview` 负责：数据快照、行内样式解析、表格布局、网格/文字绘制、文字层与 action 映射。

> **2026-12-13 superseded**：`features/tablepreview` 不再是独立包。表格预览是
> `internal/shell/features/viewer/table.go`（薄 kind 文件）；生命周期、缩放/按压与窗口宿主由同包的
> `session.go`/`host.go` 共享，渲染契约仍是 `internal/ui/preview/viewer`。下文的
> `tablepreview.Controller` 即 `viewer.NewTableHost`（`Controller[TableSnapshot]`），
> `tablepreview.NewContent` 即 `viewer.NewTableContent`；见 `docs/reorg-plan.md` 决策 25。

## 1. 数据快照

编辑器侧 API（`nativeui/workbench/features/editor`）：

```go
type TableSnapshot struct {
    Cells      [][]string
    Alignments []tablemodel.Alignment
    HeaderRows int // GFM 表格为 1
}

// Options
OnTablePreview func(snapshot TableSnapshot)
```

- 由 `Editor.previewTable(lineStart)` → `previewTableSnapshot` 生成，走已有的
  `tablemodel.DocumentView` + `Grid.Region` + `CopyRegion`，取**整张表**：表头行、所有正文行、
  每列对齐方式。
- 与光标/选区无关；表格处于“显示源码”状态时也能快照。
- `CopyRegion` 会把 ragged 行按最宽行补空字符串，因此 `Cells` 是矩形但可以含空串。
- 快照是深拷贝：`tablepreview.NewContent` 再拷贝一次（`Snapshot.clone`），所以源文档在预览打开后
  继续编辑不会改变预览内容。单元格文本保留源码形态（例如行内标记与 `\|` 转义仍在），
  行内解析在预览的布局阶段完成。
- 不支持从预览写回：`features/tablepreview` 不引用 `Editor`，没有编辑 action。

预览侧：

```go
type Snapshot struct {
    Cells      [][]string
    Alignments []tablemodel.Alignment
    HeaderRows int
}
type Font struct{ Family string; Size, LineHeight float32 }

func NewContent(snapshot Snapshot, font Font, onClose func()) *Content
func NewController(ControllerOptions) *Controller // 实现 Host
func NewNativeHost(NativePorts) Host
```

`Font` 由 app 在打开时提供（`a.editorBodySize()` / `BodyLineHeight`），所以预览继续使用文档正文的
字号与行距，而不是 UI chrome 的 13 DIP。

## 2. 布局与绘制契约

布局在**内容局部 DIP** 中完成一次（`newTableLayout`），之后只被 `frame.Rect` / `frame.Scale`
缩放平移，因此 `Size()` 在缩放过程中保持稳定。

- 列宽：按每列最宽单元格的自然宽度 + 左右 padding + 2 DIP 边框；每列下限 `6 em`；
  总宽超过 `MaxContentWidth = 900 DIP` 时按比例收缩，不足 900 时保持自然宽度（不强行撑满）。
- 换行：自带的贪心按词换行（不依赖文本库的 wrap 开关），并且**跨样式 span 工作**：
  token 可以横跨加粗/斜体/代码/链接的边界，断行后每个 span 保留自己的样式。
  放不下的单词按 rune 断开，所以 CJK、长 URL 和长代码 span 都能折；断点处的空格留给下一行的
  run 文本（复制不丢字符），但绘制与 run 矩形会 trim 掉首尾空格，保证可见文字不越出列。
  单词自己超过整列时才按 rune 断开；代码 span 不会为了不断词而溢出。
- 行高：`max(单元格所有行 × 行高, 行高) + 2 × cellPadY`；表头与正文用同一套行高。
- padding：与编辑器块表格一致，`padX = 0.6 em`、`padY = 0.32 em`。
- 表头：`HeaderRows` 行使用 600 字重，正文 400；颜色取 `theme.MarkdownColors(dark).Body`。
- 网格：单元格之间的横线/竖线取 `TableRule`，外框 1 DIP（随缩放）、圆角 4 DIP（编辑器块表格的
  `render.TableRadius`），画在内容框裁剪内。
- 文字：每行按 `Font.Size × frame.Scale` 重新 shape 再 `Painter.TextLayout`，所以放大后是重新
  排版而不是拉伸位图。每格的绘制再套一层**单元格内容框裁剪**，量字与绘制之间的亚像素差异不会
  让文字越进邻列。

### 2.1 plate（不透明纸面）

```go
func (s *Content) Plate(ui.Rect) (preview.Plate, bool) {
    return preview.Plate{PadX: 16, PadY: 12, Radius: theme.CardRadius}, true
}
```

共享组件用 `theme.DressCard` 画 plate：`theme.Paper(dark)` 实底 + `CardBorder` + 两级阴影，
画在内容之下、canvas 裁剪内。Pad 是内容局部 DIP（随缩放），Radius 是窗口 DIP。
plate 矩形也是命中区：点 padding 不会关闭预览，按下去开始文字选择。

测试 `TestOpaquePlateCoversTheTableInBothThemes` 在明暗两种主题下遍历 plate 内（圆角半径以内）
的每个像素：必须 `A == 255`、必须不是 scrim、padding 处必须等于 `theme.Paper(dark)`，
并且表格区域至少有一个网格线像素与一个内容像素。

### 2.2 行内格式

单元格源码在布局阶段**每格解析一次**，结果存成 `[]inlineSpan`（`inline.go`），绘制时只 shape
这些 span，不再看源码。解析直接复用编辑器自己的文档解析入口 `muse/markdown.Parse`
（`native/markdown/doc.go`，返回 `syntax.Span`，即页面渲染器消费的同一个行内模型），
`inline.go` 只做“单元格行内化 + span 标志适配”，没有另写 Markdown 解析器。
`muse/markdown.InlineRuns` 是更轻的行内投影，但它保留反斜杠转义、不套用 CommonMark 的分隔符规则
（`snake_case`、`2 * 3 * 4`、多反引号代码），会让复制语义偏离页面，所以没有采用；
`TestInlineSpansMatchTheDocumentRenderer` 用同一份源码对比两边的文本与样式位，锁定这一共享语义。
一格是**行内上下文**：解析前加一个临时前缀，避免 `# heading`、`- item`、`---` 等被当成块语法；
前缀在首个 span 上剥掉。

支持并绘制：

| 语法 | 显示/绘制 |
| --- | --- |
| `**bold**` / `__bold__` | 600 字重（与编辑器 inline bold 一致） |
| `*italic*` / `_italic_` | 请求 italic 字体（MyGo 的 `ui.Font.Italic` / `ui.Span.Italic`；无 italic 字面时后端合成 oblique） |
| `~~strike~~` | 删除线 |
| `` `code` `` | `monospace`、0.875 em、`InlineCodeText` 前景 + `InlineCodeBackground` 极淡背景；**不加 padding**，避免表格里出现厚重色块 |
| `[text](url)` | 只画 `text`，用主题 accent 派生的 link 色 + 下划线；不导航、不做 tooltip |
| `\*` `\|` 等反斜杠转义 | 显示转义后的字面字符 |
| 嵌套强调 | 合并（如 `**a *b* c**` → bold / bold+italic / bold） |
| 代码 span | 内部 `*`、`_`、`~~`、`==` 一律按字面，不再解析 |
| `![alt](src)` | 图片不绘制，只显示 alt 文本（不带源码标记） |
| `$x^2$` | 数学排版延后；用编辑器的 `TeXToUnicode` 回退显示为可读文本（如 `x²`） |
| `==highlight==` | 高亮着色延后；解析后隐藏 `==` 分隔符，只显示内容 |

未闭合/孤立的标记（如单独的 `**`）保持字面文本，不会崩溃也不会吞掉整格内容。
行内 HTML 由编辑器解析器处理：纯文本标签内容保留，无法产生文本的孤立标签回退为源码文本。

## 3. 文字选择与复制

- 每个“单元格 × 换行行”一个 `preview.Run`，顺序为行 → 列 → 行内行；`Run.Row/Cell` 从 1 开始。
  一个换行行可以包含多个 styled span，但选区仍以整行矩形为命中单位。
- `Run.Text` 是该行**显示文本**（已去掉 Markdown 标记，保留行首断行空格）；因此复制永远是
  “所见即所得”的纯文本，不会带 `**`、`~~`、反引号或 `]("url")`。
- `Separator: "\t"`，`RowSeparator` 默认 `"\n"`。同格内换行 run 直接相连：
  拖动整表复制得到矩形 TSV，例如：

  ```
  A	B	C
  D		F
  G	H	I
  ```

  空的中间格保留自己的 tab，ragged 行补出的空单元格也一样。格式只影响绘制，不影响复制：
  复制发生在 span 文本拼接后的 run 上，换行行之间不重复、不丢字符。
- 选区由共享组件画在内容之上；拖动起点在 plate 内即进入选择，plate 外拖动平移，背景点击关闭。
- 字符内偏移按 run 宽度等分：现在一行可能混合不同宽度/字体的 span，这仍是近似命中，
  不是按字形 cluster 的精确定位（比例字体 + 连字会略有偏差，记录为已知限制）。
  `inline_test.go` 用显式 caret 断言“跨 span 的选区复制出正确子串”。
- run 矩形与绘制框同源（`cell.lines[i].rect` 同时用于绘制和 `TextLayer.Runs`），
  缩放/平移只经过 `frame.Scale` 与 `frame.Rect`，所以 1×/2× 设备像素、fit/100%/放大后的命中共用同一套
  内容局部坐标。测试覆盖 1×/2× 设备缩放、zoom 1/2 的拖选与 TSV 结果。

## 4. 预览策略

与图片预览一致：Band 60、背景点击关闭、slop 4、初始 `fit`、内容内拖动选择、
plate 内单击只清选区。因为表格可能比窗口宽，额外开启 `Fades`（`preview.Policy{Fades: true}`）。
Esc、关闭按钮、命令行的缩放/复位与图片预览走同一实现。

## 5. 已知限制

- **行内格式的绘制边界**：数学只做 Unicode 回退、不做 TeX 排版；`==highlight==` 只隐藏标记、
  不做底色；图片只显示 alt、不加载图片；链接不导航，URL 仅保存在内部 span 上，**tooltip 尚未实现**。
- 行内 HTML 不做渲染（编辑器解析器会去掉标签或保留文本）；单元格不处理 `<br>` 等强制换行。
- 字符断行按 rune，不按 grapheme cluster；emoji ZWJ 序列或组合字符可能被拆到两行。
- 选区偏移是 run 内按宽度等分；混合字重/等宽/斜体时，指针落点与实际字符的对应是近似值。
- 极宽表格：先按 900 DIP 收缩列宽再换行；列数很多时列会接近 6 em 下限，仍然可 fit/缩放。
- 大表一次性完整布局，没有虚拟化/分页；几百行以内足够，超大表打开成本线性增长。
- 上述规模限制的量化与解法（按视口窗口化、列窗口、文字 LOD、后台布局）见
  [large-content-rendering-proposal.md](large-content-rendering-proposal.md)：那是提案，尚未排期，
  与超大 Mermaid 性能合并为同一工作包。
- 只读：预览里没有任何编辑入口。

## 6. 性能

- 解析与布局都是 `O(单元格文本长度)`，且**只在打开时发生一次**：每格的 `[]inlineSpan` 存在
  `cellLine` 里，绘制不再解析 Markdown。
- 绘制每帧只对“行 × span”调用一次 `ui.ShapeRichText` / `Painter.TextLayout`，与旧的单 span 绘制
  同阶；span 数量由行内格式决定（通常是 1–5 个），没有逐字符的额外工作。
- 换行测量有 `measurer` 缓存（按字体族/字号/字重/italic/文本），同一 token 重复测量不会重复 shape。
- 真实文本 shaping 成本仍与文本量线性相关；本仓库的无头环境没有文本引擎，布局/run 不变量和
  span 级断言是测试代理，平台上的实际字形宽度由同一套 font/span 参数决定。

## 7. 测试锚点

- `TestTableRunsStayInsideTheirCells`：每个 run 的矩形与量出的文字宽度都在本格内容框内（±1 DIP），
  不跨列边界；首行从单元格 padding 开始。
- `TestEachCellIsDrawnOnce`：渲染器逐行 hook 记录**实际绘制的窗口矩形**，与布局一一配对；
  1×/2× 缩放下每格每行只画一次，同格行不重叠，表头只出现在第一行。
- `TestRenderedGridMatchesSnapshot`：行数 = 快照行数，列数 = 最大列数，表高 = 行高之和，
  ragged 行补空单元格而不是多出行。
- `TestOpaquePlateCoversTheTableInBothThemes`：明暗主题 plate 像素证据（见 2.1）。
- `TestWrappedTextRespectsColumnWidth`：长文本/CJK 折成多行且不越列，行高随之增长。
- `TestSelectionCopyMatchesTheSnapshotGrid`：zoom 1/2 下拖选整表得到精确的矩形 TSV。
- `TestPreviewAtTwiceDeviceScaleKeepsGeometryAndSelection`：2× 设备像素下内容局部几何不变、
  选择仍正确。
- `TestInlineStylesReachTheRuns`：每种支持标记落到带正确 style 的 span，渲染器 shape 的文本
  不含源码标记，复制同样不含。
- `TestNestedAndEscapedEmphasis`：嵌套 bold/italic 合并、反斜杠转义、代码 span 内的 `*`/`_` 不被解释。
- `TestCodeSpanBreaksInsteadOfOverflowing`：超长代码 span 折行，行矩形与 shape 宽度都不超过列，
  换行后拼回的代码与原文逐字节一致。
- `TestLinkRendersTextNotMarkers`：链接只画 label（带链接色/下划线），marker 与 URL 不进入文字。
- `TestSelectionCopyAcrossStyledCellsIsPlainText`：带样式单元格的整表与跨 span 部分选区复制为
  正确 TSV/纯文本。
- `TestWrappedStyledLinesCopyOnce`：加粗长单元格跨多行复制只出现一次，不按换行行重复。
- `TestMixedCJKEmojiAndMarkerOnlyCellsDegradeSafely`：CJK/emoji、孤立标记、转义、图片 alt、
  highlight 分隔符与数学回退都不崩溃且不泄漏源码标记。
- `TestStyledCellsPaintThroughTheRenderer`：真实 draw 路径在明暗主题下逐行发出绘制，painted
  文本逐行去掉标记（含图片 alt、highlight、CJK 加粗）。
- `TestInlineSpansMatchTheDocumentRenderer`：同一单元格源码在预览与文档段落中得到相同的
  span 文本/样式位（共享解析语义）。
- `TestCellIsInlineNotBlockContext`：`# heading`、`- item`、`---`、代码围栏等块语法在单元格里
  保持字面文本。
- 编辑器侧：`TestTablePreviewSnapshotCopiesHeaderRaggedRowsAndAlignments`、
  `TestTablePreviewSnapshotIgnoresTheCaret`、`TestTablePreviewSnapshotIsDetachedFromLaterEdits`、
  `TestTablePreviewActionOpensTheWholeTableFromTheHoverRow`。
