# 超大内容渲染性能提案：表格虚拟化 + Mermaid 大图

> 状态：提案，不排实现。按 owner 决定，**超大表格虚拟化只作为提案，未来与超大 Mermaid 性能一起排期**。
> 范围：只读调查，不改代码；两个预览共用 `framework/preview`，因此合并成一个工作包。
> 基线：`ui/redesign-20261128` 工作树，2026-12-07 16:37。`features/tablepreview`、`framework/preview` 尚未提交
> （untracked），且表格目录当时正在并行做 inline 样式重构，行号可能漂移，函数名是稳定锚点。
> **2026-12-13 superseded（位置）**：`features/tablepreview`/`mermaidpreview` 现为
> `internal/shell/features/viewer` 的 `table.go`/`mermaid.go`（生命周期/缩放共享同包
> `session.go`/`host.go`）；实施本提案时改动落在该包。见 `docs/reorg-plan.md` 决策 25。
> 数字标记：**实测**＝本次在本机跑出的数；**推算**＝由代码/几何直接算出；**估计**＝外推或经验值。

## 1. 问题陈述

### 1.1 什么算“超大”

两个预览今天都是“打开即全量”，没有内容规模概念。建议用下表作为开关（阈值可在 P0 用测量校准）：

| 内容 | 正常 | 大（启用窗口/LOD） | 超大（窗口 + 分块/降级） |
|---|---|---|---|
| 表格 | ≤128 行且 ≤1,000 格 | >128 行或 >1,000 格或 run >2,000 | >2,000 行或 >50,000 格或 >24 列或 run >50,000 |
| 表格几何 | 高 ≤8,000 DIP | 高 >8,000 DIP | 高 >40,000 DIP（fit 后正文 <3 px） |
| Mermaid | ≤300 节点、≤600 边且 ≤400 标签 | 300–1,500 节点或 >600 边，或 SVG >512 KB | >1,500 节点或 >3,000 边，或 SVG >2 MB，或 2× 栅格任一边 >8,192 px，或当前栅格 >64 MiB |

“大”的判据必须来自**已解析的内容**，不能来自文件大小：一张 1 MB 的表格和 1 MB 的流程图，成本模型完全不同。

### 1.2 今天坏在哪

- **打开是同步的**：表格在 `Controller.Open` 里直接 `newTableLayout`（`tablepreview/controller.go:24,62`，
  `tablepreview/content.go:40`），Mermaid 在动作回调里直接 `diagrams.Parse`（`editor/media_diagram_host.go:14-22`）。
  两者都在 UI 线程上跑完整个解析/布局，期间没有首帧。
- **每一帧都重画全部内容**：表格 `draw` 遍历所有行、所有列、所有单元格、所有换行，并逐行重新
  shape（`tablepreview/render.go:30-38,45-72`）；Mermaid `draw` 对每个标签重新 `MeasureText` +
  `RichText`（`internal/ui/markdown/sketch.go:53-71`）。
- **缩放没有缓存层级**：表格在任意缩放下重排全部文字（`tablepreview/render.go:59-67`，设计如此但无窗口）；
  Mermaid 每个新的像素尺寸桶都要重新 `ParseSVG` + 全图栅格化（`sketch.go:50,81,86`）。
- **大图内存没有上限**：栅格字节数是 `16·w·h·zoom²`（2× density，推算）。400 节点链式流程图
  160×38,368 DIP → 320×76,736 px ≈ **94 MiB/桶**（尺寸实测，字节推算）；5,000 节点约 1.2 GiB（估计），
  且任一边超过 Metal 的 16384 上限时 `newTexture` 返回 0，`imageTexture` 直接放弃绘制
  （`mygo/internal/gpu/metal/metal.go:1053,1083-1086`），用户看到的是“图没了”，不是变慢。
- **fit 视图对超大表无意义**：10,000 行表固有高 320,967 DIP（实测），1200×800 画布的 fit 比例约
  0.00218；`MaxZoom = 8`（`components/viewport/transform.go:9-10`）只能到 0.0175，15 DIP 正文
  画出来 0.26 px。整表就是一条灰色带子，且**永远无法放大到可读**。
- **选区是线性扫描**：`CaretAt` 每次指针移动遍历全部 run（`framework/preview/textlayer.go:108-123`，
  `preview/view.go:113-116,128-138`），10k×6 表有 60,000 个 run；全选复制按选中 run 逐个
  `[]rune` 转换并拼接（`textlayer.go:186-250`）。实测（同一台负载较高的机器）
  `CaretAt` 210 µs/次、全选 `SelectedText` 30.6 ms（1.0 MB）、`HighlightRects` 13.0 ms。

用户可见症状：点“预览表格”后窗口先冻结，然后显示一条不可读的灰带；拖动/缩放时每帧几十到几百毫秒；
大 Mermaid 首帧白屏数百毫秒到数秒，放大一次再卡一次，再大就整张消失。

## 2. 现状架构与成本模型

### 2.1 表格预览

`NewContent` 先深拷贝快照（`tablepreview/content.go:41`，`tablepreview/snapshot.go:44-54`），
再一次布局（`tablepreview/layout.go:118-225`）：
第一遍逐格解析 inline span、量自然宽（`:136-154`），第二遍按列宽贪心换行、对齐、生成 `cellLine`
和每个换行一行的 `TextLayer.Run`（`:178-222`）。布局与缩放/主题无关（`layout.go:75-78`），`Size()` 只返回
固有尺寸（`content.go:91-96`）。

成本：列宽是**全表**最大值的函数，因此第一遍必须扫全表；换行高度又依赖列宽，所以第二遍也只能全表。
打开前还有三份整表单元格切片拷贝（字符串本身共享；`editor/table_preview_host.go:33-75`；`content.go:41`）。

绘制：`Content.Draw` 把 `frame.Rect/Scale` 交给 `draw`（`content.go:99-104`）。`draw` 里所有循环都
不按视口裁剪——`p.Clip(rect)`（`render.go:29`）只裁像素，不减少工作：行线、列线、单元格、每行文字
全部走一遍，每个单元格再压一次 clip（`:45`），每行再 shape 一次（`:67`）。所以**平移和首帧同价**，
缩放再乘一次全表重排。fit 视图下文字只有 0.26 px，仍然逐行 shape。

选区：run 数 = 换行行数（≥ 行×列），全量物化在 `layout.layer.Runs`（`layout.go:216-220`）；
选中高亮每帧按选中范围重算（`preview/view.go:223-235`）。复制正确性依赖 `Run.Row/Cell` 分组。

### 2.2 Mermaid 预览

打开时解析一次（`diagrams.Parse`，`editor/blocks/media/diagram_theme.go:25-32`），
`NewContent` 只做模型拷贝和 `DiagramFromResult`（`mermaidpreview/content.go:44-53`），
所以“构建一次”已经成立；问题在**绘制**。

`diagramContent.Draw` 把 `frame.Rect`（NoFit，100% 固有尺寸，`mermaidpreview/content.go:73-107`）交给
`sketchDiagram.draw`（`internal/ui/markdown/sketch.go:38-72`）：先算 `scale=min(r.W/w,r.H/h)`，再以 `scale×2` 的像素尺寸
调用 `shapeBitmap`；后者在**每个新的尺寸桶**上重新 `canvas.ParseSVG` 并全图 `rasterizer.Draw`
（`:81,86`），桶缓存上限约 8 个且满了整表清空（`:91-93`），缓存键只有 `(w,h)`，不含主题
（`:75`，主题切换后可能复用旧色）。标签则每帧重新量、重新画（`:53-71`），平移也不可免。

编辑器内联的 Mermaid 走同一个 `sketchDiagram`，但传的是固有矩形（`markdown/diagram.go:109-114`），
所以 `scale=1`：一张大图在正文里按 2× 固有像素栅格化，哪怕它只显示 20% 大。编辑器只是按模型缓存了
`Diagram`（`editor/production_content.go:58-83`，上限 8），没有按显示尺寸缓存。**修 `sketch.go` 一处，
预览和正文一起受益**，这是把它并进同一工作包的主要理由。

### 2.3 共享预览层

`framework/preview` 是无状态渲染器：每帧重建 model，手势回调 `dispatch`，适配器改状态后
`c.Invalidate()`（`preview/view.go:17-171`）；`Content.Draw` 一帧可能被调用多次且不得持有状态
（`preview/content.go:9-19`）。有缩放/平移、淡出、plate、选区，**没有滚动条**，也没有后台任务、
帧预算或取消的概念；`Frame` 只给 `Canvas/Rect/Scale`（`preview/content.go:37-44`）。

### 2.4 已有测量

`docs/perf-lag-plan.md:22-35`：编辑器滚动 p50 6.3–8.7 ms、present 0.6–0.7 ms，60 fps；
`docs/120fps-report.md:26,54-60` 用 8.3 ms 作为 120 Hz 的越界线，144 Hz 实测间隔 p50 7.0 ms。
`docs/home-layout-scale.md:89-113` 是现成的虚拟化样板：10k 卡片滚动帧 p50 14.79 ms → 0.53 ms，
首布局 36.7 ms → 分 5 帧 9.5–11.5 ms，分配数不随集合增长。**这两个预览没有任何 benchmark 或
frame stats**（`docs/perf/` 只有 tantivy 数据），下表是本次补的。

表格（headless WSL，`CGO_ENABLED=0`，无字形栅格；取自 15:44 版本，即 inline 样式重构落盘前，
当前每行还要构造 span，预计只慢不快，故下表是**下界**；第二次在负载 3.7、重构后复测，绝对值高 2–10×，
两个因素混在一起，只取趋势）：

| 尺寸 | 布局（实测） | 单帧（实测） | run 数 |
|---|---|---|---|
| 200×6 | 12.5 ms | 7.4 ms | 1,200 |
| 1,000×6 | 53.2 ms | 31.4 ms | 6,000 |
| 2,000×6 | 106.4 ms | 62.6 ms | 12,000 |
| 10,000×6 | 608.6 ms | 352–361 ms | 60,000 |
| 2,000×20 | 452.3 ms | 333–357 ms | 118,900 |
| 200×60 | 112.3 ms | 100.5 ms | 34,500 |

Mermaid（同一环境，CPU 栅格；链式 `graph TD`）：

| 节点 | 固有尺寸 | 标签 | 首帧（实测，含 1–2 帧 settle） | 缓存帧 | 2× 缩放重绘 | 直接栅格 |
|---|---|---|---|---|---|---|
| 100 | 151×9,568 | 100 | 67 ms | 0.32 ms | 194 ms | 30 ms |
| 200 | 160×19,168 | 200 | 138 ms | 0.79 ms | 450 ms | 93 ms |
| 400 | 160×38,368 | 400 | 292 ms | 0.54 ms | 1.13 s | 240 ms |

结论：表格成本随 run 数线性增长，200 行已接近 8 ms 预算（且还不含字形栅格）；Mermaid 的稳态帧很便宜，
**贵在首帧和每个新的缩放桶**（一次几百毫秒到秒级），且没有上界。

## 3. 提案 A：表格虚拟化

原则：布局一次仍然保留为“小表路径”（像素不变）；大表改为**按视口窗口**物化，总高先用估算，
滚动时增量测量并锚定修正；复制结果必须与全量布局逐字符一致。

### 3.1 行索引与增量测量

```go
// rowIndex: measured prefix + estimate for the rest. Rows are sequential, so
// the prefix is enough for O(log n) lookup and O(1) scrollbar math.
type rowIndex struct {
    y        []float32 // y[0]=0; y[i] = top of row i (measured prefix)
    heights  []float32
    measured int
    estimate float32
    total    float32
}
func (r *rowIndex) Visible(top, bottom float32) (first, last int) // sort.Search
func (r *rowIndex) Offset(row int) float32
func (r *rowIndex) SetHeight(row int, h float32) // grows the measured prefix
func (r *rowIndex) EnsureRows(n int)             // measure a window ahead
```

第一遍列宽仍然扫全表会吃掉一半收益，所以列宽改为**采样**：表头 + 前 256 行 + 每列已见最大宽，
命中上限后冻结（`planColumns(cells, font, 256)`）。代价是更靠下的宽单元格会多折一行；文字不丢，
复制不变。这个取舍需要 owner 拍板（见开放问题 3）。

每行的 `[]cellLine` 是第二层缓存：`cache.LRU[int, []cellLine]` 只保留视口 ± overscan 的行，
滚回旧位置时重算一行（O(cols)）而不是全表。

行高按需测量：视口上下各留一屏 overscan，在后台量完一行就 `SetHeight`；未测量的行用
`estimate = lineHeight + 2·padY`。修正高度时按滚动锚点平移 `Y`，避免“越滚越跳”
（编辑器已有同类修正：`virtual_view.go:340-410`、`render/visibility.go:11` 的 `VisibleRange`）。

### 3.2 列窗口

```go
type columnPlan struct { widths, x []float32; sampled int; capped bool }
func (p columnPlan) Visible(x0, x1 float32) (first, last int)
```

列数 >24 时只画可见列 +1 列 overscan；网格线只画可见区间；表头行可 pin 在视口顶部（P2）。
200×60 的 34,500 run 主要来自 60 列，列窗口是必要的。

### 3.3 选区 run 窗口

不物化 60,000 个 run，而是给 `TextLayer` 加一个可选窗口源，保持现有 API 与测试不动：

```go
// framework/preview
type RunWindow interface {
    RunsIn(rect ui.Rect) []Run         // content-local, clipped + overscan
    CaretAt(x, y float32) Caret        // rowIndex lookup, then row-local scan
    SelectedText(sel Selection) string // iterate selected rows only
}
type TextLayer struct {
    Runs []Run
    Separator, RowSeparator string
    Window RunWindow // nil: use Runs (today's behavior)
}
```

`CaretAt` 先用 `rowIndex` 从 y 找到行，再只扫该行 ≤ 列数个 run；`HighlightRects` 只产出视口内的矩形
（视口外的高亮本来就被 canvas clip 掉）；`SelectedText` 仍按 `Row/Cell` 分组，但数据源改为按行合成，
不依赖全量 run 切片；`Clamp`/`HighlightRects` 等其余方法在 `Window != nil` 时委托给窗口源。
正确性由“窗口化 == 全量”的不变量测试兜底（§5）。

### 3.4 缩放、LOD、初始视图与滚动条

- **文字 LOD**：`font.Size×scale < 3 px` 时不 shape、不画字，只画网格和一条浅色文字带；放大到阈值
  以上再逐行 shape。这是 fit 视图从“全表重排”变成“只画网格”的关键，也是唯一可见变化。
- **初始视图**：新增可选 `Content.InitialView() (zoom float32, topLeft ui.Point, ok bool)`；
  超大表返回 `zoom=1 + 表头左上角`，小表仍走 fit。否则上面的 0.00218 问题无解。
- **滚动条**：`preview.Policy` 增加 `Scrollbar bool`，`Action` 增加 `ScrollTo`；`Model` 用
  `contentH×scale` 与 canvas 算 thumb，拖动只改 `Y`。表格用它，Mermaid 后续可复用。
- 平移/缩放本身不改布局，只改窗口；缩放跨过 LOD 阈值时丢弃/重建可视窗口的文字缓存。

### 3.5 阈值、回退、内存

| 条件 | 行为 |
|---|---|
| ≤128 行且 ≤1,000 格 | 走现有全量路径（像素与今天一致） |
| 其余 | 行窗口 + 列窗口（>24 列）+ run 窗口 |
| `scale < 0.2` | 文字 LOD：不 shape，只画网格/文字带 |
| 单次窗口布局 >8 ms | 把窗口缩小到 1 屏 + 半屏 overscan，其余丢给后台 |

内存预算：快照字符串之外，行布局缓存 ≤16 MiB（约 10 万个可视 line/span），可视 run 缓存 ≤4 MiB；
按视口滑出的行淘汰（复用 `internal/cache/lru.go` 的 `LRU[K,V]`，但需要按字节计重的包装，
因为现在只按 key 数量淘汰）。上限写进 P0 的配置，超了降级而不是 OOM。

### 3.6 接入点

`Size()` 返回 `rowIndex.total × 列宽和`；`Draw` 先算 `frame.Canvas ∩ frame.Rect` 得到内容局部可视矩形，
再取行/列窗口；`Selectable()` 返回带 `Window` 的 `TextLayer`；`Plate` 不变；`apply` 增加 `ScrollTo`。
改动集中在 `tablepreview/{content,layout,render}.go` + `framework/preview/{model,view,textlayer}.go`。

## 4. 提案 B：Mermaid 性能

### 4.1 构建一次、按 key 缓存

解析已经一次，但仍在 UI 线程。改为打开时提交到后台队列（复用图片的 2 并发上限思路，
`markdown/images/scheduler.go:5-12`），主线程先画“正在解析”，完成后 `RunOnMain` 发布
（`imagepreview/view.go:107-140` 的 `onMain` 模式）。缓存键必须是
`(sha256(source), themeHash, measurePolicy, widthBucket)`；解析结果 `diagrams.Result` 只读，可安全复用。

### 4.2 栅格缓存与 LOD 分块

```go
type rasterKey struct {
    source   [32]byte // sha256 of source
    theme    uint64   // palette hash
    level    int      // 2^level device px per DIP
    tileX, tileY int
    tile     int      // 512 px
}
type rasterCache struct {
    lru    cache.LRU[rasterKey, *ui.Bitmap]
    bytes  int64
    budget int64 // 64 MiB
}
```

- **矢量模式**（≤300 节点）：保留矢量重绘，但缓存“已 shape 的标签”和“当前缩放桶的整图”，
  缩放只在跨桶时重栅格；这是今天 200 节点 138 ms → 目标 ≤100 ms 的主要来源。
- **混合模式**（300–1,500）：整图低分辨率栅格当底，标签按可见节点矢量画（文字永远清晰）。
- **分块模式**（>1,500 或超预算）：只栅格化与视口相交的 512 px tile，按
  `level = floor(log2(scale))` 取整；当前 level 缺 tile 时用父 level 放大顶替，不闪白。
- **标签缓存**：`map[labelKey]*ui.TextLayout`，键 `(text, size 量化到 0.5 px, bold, theme)`；
  一次 `ShapeRichText`，之后 `Painter.TextLayout` 复用，不再每帧量。今天每帧每个标签都
  `MeasureText` + `RichText`（`sketch.go:63,70`）。

### 4.3 后台细化与交互预算

首帧：用最低可用 level 或纯色块在 **1 帧内**出图；随后 2 个 worker 依次细化当前视口，空闲 120–150 ms
后补全（对齐图片预览的 140 ms settle 语义，`imagepreview/view.go:102-104`）。平移/缩放期间只做
tile 合成与标签定位，目标 p95 ≤8 ms；缩放用父 level 撑住，细化完成后替换。generation 计数器 +
`context.Cancel`：关闭预览或缩放变化时取消旧任务，回调里先比对 generation 再发布。

`mygo` 的纹理上限要显式处理：单张 bitmap 任一边 >8,192 px 就切 tile，而不是等 16,384 上限静默失败
（`metal.go:1053,1083-1086`）。

### 4.4 阈值与回退

| 条件 | 模式 |
|---|---|
| ≤300 节点、≤600 边、≤400 标签、2× 栅格 ≤16 MP | 矢量（现状 + label cache） |
| 300–1,500 节点或 >600 边，或 SVG >512 KB | 混合（低分辨率底 + 矢量标签） |
| >1,500 节点或 >3,000 边，或 2× 栅格任一边 >8,192 px，或当前桶 >64 MiB | 分块栅格 |
| 解析失败/超时（>2 s） | 保留源码块，预览显示错误态，不阻塞 |

内存：tile 512×512×4 = 1 MiB；64 MiB ≈ 64 块，只保留当前 level + 父 level + 视口邻域；关闭预览即释放。

## 5. 共享能力（两个提案都要）

| 能力 | 做法 | 落点 |
|---|---|---|
| 内容规模阈值 | 解析后算 `rows×cols` / `nodes` / `labels` / 固有像素，产出 `PreviewBudget` | 两个 feature 各自，阈值共用常量 |
| 后台 worker + 主线程发布 | 2 并发有界队列，`RunOnMain` 发布，generation/取消 | 复用 `images` 队列模式，新 `preview/work` 小包 |
| 帧预算/截止 | 8 ms 软预算（60 Hz 16.7 ms 的一半）；超预算先降 LOD 再缩窗口 | `preview` 新增 `Policy.FrameBudget` |
| 取消 | 关闭、缩放跨桶、内容替换都 bump generation | adapters |
| 缓存键 | `(source, mtime/hash, 内容尺寸, theme, scale bucket, tile)` | 表格：快照 hash；Mermaid：source hash |
| 内存淘汰 | 字节计重 LRU，硬预算（表 32 MiB / 图 64 MiB） | `internal/cache` 加 `Weighted` 包装 |
| 测试 | 不变量（窗口化 == 全量）、合成大 fixture（测试内生成，不存大文件）、benchmark、截图 diff | 两个包 + `framework/preview` |
| 观测 | 每个 preview session 打 `open_layout_ms / first_paint_ms / frame_p50/p95 / zoom_repaint_ms / peak_bytes / runs`，`MUSE_PREVIEW_STATS=1` | 与 `MYGO_FRAME_STATS` 并存 |

测试策略要点：

- `TestWindowedCopyEqualsFull`：随机 0–2,000 行、含空串/ragged/宽字符，窗口化选区复制必须逐字节等于全量。
- `TestWindowedPixelsMatchFull`：在 ≤128 行（走全量）与强制窗口化两种模式下渲染同一张表，逐像素比较
  （沿用 `TestEachCellIsDrawnOnce` 的 paint hook 思路）。
- `TestHugeTableOpenHasNoFrameOverBudget`：10k×6 fixture，打开后 300 ms 内不得有 >16 ms 的帧。
- `BenchmarkTableLayout10k`、`BenchmarkTableFrame10k`、`BenchmarkMermaidRaster5k`、
  `BenchmarkCaretAt60k`（今天一个都没有）。
- 截图：小内容像素一致；大内容只比对窗口/全量在 100% 下的可视区域。

## 6. 联合排期

| 阶段 | 内容 | 工作量 | 依赖 | 出口 |
|---|---|---|---|---|
| P0 | 观测与低成本收益：preview stats、帧预算、文字 LOD、表格只画可视行列（不是完整虚拟化）、Mermaid 标签缓存 + 主题入缓存键、表格/图表布局移出首帧（后台解析/布局）、`ScrollTo`/滚动条、`InitialView` | S–M（约 1–1.5 周） | 无 | 打开先出网格/占位，不再整窗冻结；Mermaid 平移不再逐标签重排；有 baseline 数字 |
| P1 | 表格：`rowIndex` + 采样列宽 + 增量测量 + run 窗口 + 锚定修正。Mermaid：tile/LOD 缓存 + 混合/分块模式 + 取消 + 细化 | L（约 2–3 周） | P0 | 10k×6 pan p95 ≤8 ms；5k 节点 Mermaid 首屏 ≤300 ms、可交互 |
| P2 | 列窗口/pin 表头、内存预算与淘汰、平台纹理切分、验收测量（安静机器 A/B 3 次）、文档与回归测试 | M（约 1–2 周） | P1 | 验收表全绿；无像素回归 |

风险登记：

| 风险 | 影响 | 缓解 |
|---|---|---|
| 选区正确性（跨行/跨格/换行边界） | 复制错列 | 不变量测试；窗口化与全量双跑 |
| 测量与绘制字形差异 | 字溢出/裁切 | 沿用现有 cell clip；shape 用同一 span 源 |
| 估算行高导致滚动跳动 | 体验退化 | 锚定修正；overscan 预量；实测行优先 |
| 内存/纹理未及时释放 | 峰值翻倍 | 字节预算 + LRU + 关闭即释放；tile 上限 |
| 平台差异（Metal 16384、2× DPI、WSL 无字形） | 验收数不可比 | 只在真机 macOS 验收；headless 只作趋势 |
| GPU 上传/批次 | 平移掉帧 | tile 数上限；父级 LOD 顶替；复用图片上传路径 |
| 并发取消不彻底 | 关闭后仍占 CPU | generation + cancel；关闭路径测试 |
| 默认视图改变（fit → 100%） | 交互习惯变化 | 仅超大表启用，需 owner 确认 |

验收指标（目标值待安静机器确认；当前列来自本次实测）：

| 场景 | 指标 | 目标 | 现状 |
|---|---|---|---|
| 10k×6 表打开 | 首帧可见 | ≤120 ms | 布局 0.6–1.2 s；帧 0.35 s（低负载下界） |
| 10k×6 表平移/缩放 | 帧 p95 | ≤8 ms（60 fps） | 352 ms+ |
| 2k×20 表平移 | 帧 p95 | ≤8 ms | 333 ms |
| 10k 表全选复制 | 耗时/正确性 | ≤100 ms，TSV 逐字节正确 | 30.6 ms（负载下），正确性已有测试 |
| 表格预览内存 | 峰值 | ≤32 MiB（不含快照） | 未测，估算 12–20 MiB 布局对象 |
| 5k 节点 Mermaid | 首帧粗绘 | ≤300 ms | 400 节点已 292 ms，5k 估计 3–10 s 或失败 |
| 5k 节点 Mermaid 缩放 | 重绘 | ≤300 ms 出粗图，≤3 s 细化 | 400 节点 2× 已 1.13 s |
| Mermaid 平移 | 帧 p95 | ≤8 ms | 稳态 0.3–0.8 ms（标签少时），大图未测 |
| 两预览 | 缓存/峰值内存 | 表 32 / 图 64 MiB | 无上限 |

暂不做（not doing now）：

- 编辑器**内部**表格的行窗口化（先抽出 `rowIndex`，正文表格后续复用；本轮只做预览）。
- 编辑态 Mermaid 的实时增量重排（只做预览；共享渲染器修好后正文顺带受益）。
- 更换 Mermaid 布局算法或渲染后端（tile/LOD 已足够覆盖 5k 节点）。
- 表格预览的编辑/写回、导出。
- 图片/表格/Mermaid 统一的 GPU 纹理池与跨预览缓存。
- 120 fps 目标；本轮以 60 fps / 8 ms 为预算。

## 7. 开放问题（≤5）

1. 超大表打开时的默认视图：接受“100% + 表头左上 + 滚动条”，还是坚持整表 fit？（fit 在 10k 行下不可读）
2. fit 视图（有效正文 <3 px）是否允许不画文字、只画网格与文字带？这是唯一明显的可见变化。
3. 列宽采样（表头 + 前 256 行）是否可接受？否则列宽必须全表扫描，打开成本至少再翻倍。
4. 5k 节点 Mermaid 的目标是“能粗看 + 150 ms 后细化”，还是必须一次就完全清晰？
5. 内存硬预算 表 32 MiB / 图 64 MiB 是否可以作为降级红线？

不需要回答就能定的：P0 的观测、标签缓存、主题入缓存键、可见行列裁剪、后台解析、取消、
8 ms 预算、tile 512 px、LRU 淘汰、测试与 benchmark 清单。

## 附录：测量方法

`CGO_ENABLED=0 go test` + 临时 overlay 探针（不落盘到仓库），1200×800 headless window，
`ui.NewTester` 驱动 `Content.Render`；表格用 6 列表、单元格文本 `cell r-c text`；
Mermaid 用链式 `graph TD`，`diagrams.Parse` 后 `NewContent`，`Frame()` 计时。
环境缺陷：WSL 缺 `libgobject-2.0.so.0`，无字形栅格，故表格帧时间是**下界**；两次测量相隔 8 分钟，
第二次在 inline 重构落盘后、负载 3.7，绝对值差 2–10 倍，两个因素混在一起，只取趋势。正式验收必须在安静的真机 macOS 上、同一窗口、3 次重复，
比较 frame p50/p95 与峰值内存。
