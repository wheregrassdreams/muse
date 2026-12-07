# 块拖拽幽灵的「窗口夹取」：调查、历史与表格例外

调查时间：2026-12-08。分支 `ui/redesign-20261128`。调查开始时工作树除 `.archify/` 外干净；写作期间另一位 agent 在 `blocks/table/axis_toolbar.go`、`axis_toolbar_test.go` 与 `selection_test.go` 留下了未提交改动（与本文无关，见 §8）。本文记录的是块拖拽（gutter grip 拖起整块）的幽灵；表格行/列把手拖拽的 band ghost（`table_ghost.go`）是另一条路径，只作对照，未改动。行号是本次快照，若与最新工作树有偏移，以函数名为准。

> **2026-12-08 框架化后记**：本文描述的规则已经收进 `native/nativeui/workbench/framework/dragghost`。整块幽灵与 band 幽灵共用同一套空间换算（`ToWin`）、放置（`Carried.Place`）、栅格工厂（`Snap`）和策略表（`PolicyFor`）；`unclipBlockGhost` 已删除，clip 由 `Snap` 统一清掉。四条不变量与 24 条矩阵测试见 [`ghost-invariants.md`](ghost-invariants.md)。下文的行号/函数名是框架化之前的快照，表格例外的行为本身未变。

## 0. 结论

- 「幽灵被限制在窗口/页面内」不是一条独立特性，而是两件事叠在一起：**尺寸按窗口份额缩小**（`blockGhostSize`，0.9·W / 0.85·H）和**位置夹在窗口边缘 8 DIP 内**（`blockGhostView` 里的 `max(min(...))`）。位置夹边成形于 2026-11-29 的卡片提交（`3353091`），尺寸缩放在 11-30 的 `fc0e50a1a` / `0871f1d` 里成形。
- 位置的 `clamp` 最早来自 **2026-11-29 的拖拽卡片**（`3353091`）：卡片只有一行字，必须完整留在窗口里才读得全。11-30 幽灵从卡片改成「块自己的像素」（`68a1d28`）时，这条 clamp 被原样继承；卡片没了，理由却留了下来。
- 缩小规则来自 `fc0e50a1a`（先固定 560×420 上限）与 `0871f1d`（改成窗口份额）。当时的直接动机是：**一张整表宽的幽灵会像一张纸一样盖住窗口**，而一张 560×420 的固定上限又把每个整栏宽的段落都缩成了缩略图。换成窗口份额解决了段落，但把表格留在了「缩略图」状态。
- 本次决策：**只把表格列为例外**——幽灵保持表格自身的完整结构（`geom.w` × 整表高、从表格内容原点起），不缩放、不裁切、不夹窗口，位置仍按指针 +12/+8 跟手，允许溢出 page column 和窗口；快照也不继承滚动槽的 clip，视口外/滚动外的列与行都进入位图。图片、段落、代码块等一律不动。
- 「溢出」是表格的**例外**，不是新的普遍规则。整个「缩放 + 夹边」特性已列入后续复审，届时在「统一去掉」和「换一套新规则」之间做决定（见 §7）。

## 1. 这条限制在哪里

| 位置 | 作用 | 关键写法 |
|---|---|---|
| `block_drag.go:479` `blockGhostView` | 决定幽灵的尺寸与落点 | 一般路径先 `blockGhostSize(box.W, box.H, winW, winH)`，再 `x = max(min(bounds.X+px+offsetX, winW-w-margin), margin)`，y 同理；表格分支跳过两者（见 §4.1） |
| `block_drag.go:546` `blockGhostSize` | 按窗口份额缩放 | `scale = min(1, min(0.9·winW/w, 0.85·winH/h))`；窗口比缩放后的幽灵还小时再裁成 `winW-16 × winH-16`，`cutH=true` |
| `block_drag.go:569` `blockGhostRaster` | 位图上限 | 位图长边不超过 `blockGhostRasterCap = 1600` px；这是内存护栏，不是显示规则 |
| `block_drag.go:585` `blockGhostBox` | 被拖块在文档里的取景框 | 一般块每个 leaf 取 `vp.X + min(blockContentWidth(l), vp.W)`；**表格例外**：`tableContentX(l)` + `geom.w` × `l.h`，即整个网格及其内容原点（见 §3.2 / §4.1） |
| `block_drag.go:636` `blockGhostSnapshot` + `748` `unclipBlockGhost` | 把当前帧拷成表格位图 | 按 `area` 过滤、平移到位图原点；表格分支再清掉块/overlay 上由滚动槽留下的 clip，否则滚动外的列/行在重画时仍会被裁掉 |
| `block_drag.go:54,65,66,70` | 常量 | `blockGhostMargin=8`、`blockGhostShareW=0.9`、`blockGhostShareH=0.85`、`blockGhostRasterCap=1600` |
| `docs/visual-language.md` §7 | 设计语言的书面记录 | 「size is the block's own, scaled by `min(1, 0.9·W/w, 0.85·H/h)`」「offset ... kept **8 DIP** inside the window」 |

`table_ghost.go` 是表格行/列把手拖拽的 band ghost：`tableBandArea` 取的是 band 自身盒子，`tableGhostSnapshot` 直接按 band 尺寸建位图，既没有窗口份额也没有 clamp，所以它没有这次报告的问题；本次不动它，也不把它当作先例（band 是表格内部的一段行列，尺寸天然被表格自身框住，和「整块对象」不是同一类）。

## 2. 历史：当初为了解决什么（git 证据）

先给检索命令与命中的提交（只列当前分支 HEAD 的祖先；`2ed74b5` / `78f5339` / `8f0805b` 是同一补丁在别的分支上的副本，不是 HEAD 祖先，不引用）：

```
$ git log -S"blockGhostShareW" --oneline -- native/nativeui/workbench/features/editor/block_drag.go
0871f1d fix(editor): cap a drag's ghost by the window, not by a constant

$ git log -S"blockGhostMargin" --oneline -- native/nativeui/workbench/features/editor/block_drag.go
68a1d28 feat(editor): carry the block itself as a drag's ghost
3353091 feat(editor): end a block drag in one place, and make it look like one

$ git blame <改动前的 blockGhostView>   # 只摘录两行 clamp 的结果
335309170 (Zane Lu 2026-11-29)  x := max(min(bounds.X+px+blockGhostOffsetX, winW-w-blockGhostMargin), blockGhostMargin)
335309170 (Zane Lu 2026-11-29)  y := max(min(bounds.Y+py+blockGhostOffsetY, winH-h-blockGhostMargin), blockGhostMargin)
```

### 2.1 `3353091`（2026-11-29）— clamp 的来源：一张必须留在窗口里的卡片

> commit: `feat(editor): end a block drag in one place, and make it look like one`
>
> "The drag also reads as a drag: the block fades under the page while it is carried, **a card of its first line follows the pointer in the window's overlay**, and the insertion bar is a real element that fades in, slides between boundaries with the app's easing and glows with an accent shadow."

同提交里的代码注释原话：

> "// The card follows the pointer, down and to the right, and is kept inside
> // the window."

**这就是 clamp 的原始理由**：卡片是一行文字的小纸片，跟着指针走；把它完整留在窗口里，读者才能读全它。与表格、与「整块幽灵」都无关。

### 2.2 `68a1d28`（2026-11-30）— 幽灵变成块自己的像素，clamp 被继承

> commit: `feat(editor): carry the block itself as a drag's ghost`
>
> "The ghost is the block now: at the drag's start the paint pass the document just drew is filtered to the block's own box and taken into a canvas once, then shown in the window's overlay at the pointer at 60%, with no card — no paper, no border, no radius — because the block's own pixels are what say it is lifted."

> "**Its size is the block's own — not the column's — cut, never scaled, to the window**; a block taller than the window ends in a fade rather than on a line."

这一提交把「卡片」换成了「块的位图」，尺寸取块自身、按窗口裁切、不缩放；**clamp 没有改**，仍然留在 `blockGhostView` 里。提交说明只解释了「为什么不再画卡片」「为什么按窗口裁」，没有为「幽灵必须留在窗口内」给出任何新理由——它是从卡片时代继承下来的。

### 2.3 `fc0e50a1a`（2026-11-30）— 缩小规则的来源：大表格不能像一张纸

> commit: `feat(editor): cap a drag's ghost and scale it down`
>
> 常量注释原文："blockGhostMaxW and blockGhostMaxH cap what a drag carries: a block larger than either shrinks to fit, **so a big table follows the hand as a thumbnail instead of a sheet as wide as the window**. blockGhostShare is how much of the window the cap may take, so a small window keeps its margin even under the constant."（当时 `blockGhostMaxW=560`、`blockGhostMaxH=420`、`blockGhostShare=0.7`）
>
> 函数注释原文："A block over the cap is scaled down to it, keeping its shape: **a table too big to carry follows the hand as a thumbnail**."

动机是明确的：整表宽的幽灵会像一张纸盖住窗口；把大表格缩成「整张表的缩略图」，至少能看见全貌。代价也在同一句里写着——它不再是表格本身，而是一张关于表格的缩略图。

### 2.4 `0871f1d`（2026-11-30）— 换成窗口份额，段落修好了，表格仍被缩

> commit: `fix(editor): cap a drag's ghost by the window, not by a constant`
>
> 常量注释原文："A ghost is capped by what the window can show, not by a fixed size: **a paragraph is as wide as the column and must drag at its own size**, while **a table taller than the window has to shrink to stay legible as a whole**."

固定 560×420 把整栏宽的段落都缩成了缩略图，这次改成窗口的 0.9×0.85；段落的尺寸问题解决了，但同一句也把表格钉在「必须缩小才可读」的判断上。`0871f1d` 之后就是今天工作树里的规则（直到本次改动）。

### 2.5 从历史能得到什么

1. **clamp 的原始问题是「小卡片要读全」**（`3353091`），不是「大块不能出窗口」。
2. **clip/裁切**的原始问题是「块比窗口高时别把结尾切在一条线上」(`68a1d28`)。
3. **缩小的原始问题是「整表宽的幽灵像一张纸盖住窗口」**（`fc0e50a1a`），以及「固定上限误伤段落」（`0871f1d`）。
4. 没有任何提交说明要求「表格幽灵必须留在窗口内」；表格是在两次重写里被 clamp 和 share 一起顺带管住的。

## 3. 现在暴露的交互问题

### 3.1 表格：抓起来先变「缩略图」，再被窗口边缘钉住

以现有测试夹具（`tableDoc`，900×600 窗口、页列 820 DIP）实测：

| 量 | 旧规则（本次改动前） | 新规则（表格例外） |
|---|---|---|
| 表格自身盒子 | 820 × 68.48 | 820 × 68.48 |
| 幽灵尺寸 | 810 × 67.64（`scale=0.9878`） | 820 × 68.48（`scale=1`） |
| 指针在 (100, 404) 时的落点 | x=82（被夹），本应 112 | x=112，跟手 |
| 差 | 幽灵比手落后 **30 DIP**，且指针再往右它不再动 | 无 |

高表格更明显：一张 36 行、820 × 1266.88 的表格放进 900×700 窗口，旧规则把它压成 **385 × 595（`scale=0.4697`）**——抓住的一瞬间，整张网格变成一张缩略图；新规则保持 820 × 1266.88，允许它伸出窗口下缘（测试为了能读到幽灵末行，改用 900×1400 窗口，尺寸断言不变）。

触发条件（都不是极端场景）：

- **高度超过 `0.85·winH`**：几行以上的表格在 700 高的窗口里就可能超过 595 DIP；抓住时先被缩小。
- **宽度超过 `0.9·winW`**：常规 900 宽窗口的页列约 820，已经超过 810 的份额，所以**每个整栏宽的表格都会被缩一点点**（约 1.2%）；窗口更宽时页列与份额的差更大（1200 宽时约 3.7%），窗口窄于约 800 时页列落在份额内，横向不再缩，只剩高度规则。
- **位置夹边**：`x` 的上限是 `winW-w-8`。一个几乎和窗口同宽的幽灵，只要指针离 gutter 约 70 DIP，`x` 就顶到上限（上表 82）；`y` 的上限是 `winH-h-8`，高表格只有约 97 DIP 的活动范围。**手继续走、幽灵停在窗口左上区域的固定位置**，两者的间距越拉越大，看起来就是幽灵「一下跳起来」、被关在窗口里。
- 宽表/横向滚动的第二层问题见 §3.2：取景框与快照 clip 都会把幽灵切回视口；本次已一并修掉，不再是已知限制。

### 3.2 第二次复现：宽表仍被视口切片（已修）

第一次把「缩放 + 夹边」绕开之后，用户仍能复现：一张 12 列、`geom.w = 1152` 的表格放进 900×700 窗口、820 宽的页列，幽灵宽度仍是 **820**，看起来仍被塞在视口里。原因有两层，都在同一条链上：

1. **取景框**：`blockGhostBox` 对表格仍走通用分支，`vp := blockViewport(l)` 对表格返回 `tableViewportWidth(l) = min(t.w, t.geom.w)`（820），随后 `right := vp.X + min(blockContentWidth(l), vp.W)` 又把 `blockContentWidth` 返回的完整 `geom.w`（1152）夹回 `vp.W`（820）。幽灵的 `w` 因此是「视口切片」，不是表格。
2. **快照 clip**：即使把框放宽，表格的网格与单元格是在「横向滚动槽」里画的，重画帧里的每个 block/overlay 都带着槽位 clip（实测 `Clip={X:41, W:818}`）。`blockGhostSnapshot` 原样复制这些 clip，右侧列在 820 处仍会被裁掉，结果是一张宽 1152、右边大片空白的位图。

修法（见 §4.1）：表格的 box 直接取 `tableContentX(l)`（`l.x - l.horizontal.Offset`，横向滚动时还原到内容原点）、`l.geom.w`、`l.h`；快照复制后对表格调用 `unclipBlockGhost`，丢掉滚动槽的 clip。实测 12 列表格：box/幽灵 `1152 × 68.48`，位图 `1152×69`（高度向上取整）；9 列表格（`geom.w=864`、槽 820）在幽灵最右 40 DIP 能读到最后一列的 `endmarker`，而未清 clip 时该处全白（测试 `TestAWideTablesGhostCarriesTheColumnsItsSlotHides` 在去掉 `unclipBlockGhost` 后会失败）。

纵向同理：表格顶部被滚出视口后，box 仍从 `l.y` 起、取 `l.h`，快照也保留视口上方那些行。注意此时无法再从 gutter 抓住表格第一行（grip 锚在 `l.start`），所以测试是在拖动已开始后滚动，再强制重建快照，验证幽灵没有改成「只剩可见行」的裁切。

### 3.3 大图：同一套份额规则把编辑区让给了幽灵

图片块走的是完全相同的 `blockGhostSize` + clamp：

- 900×600 窗口下，图片幽灵的宽高被压在 **810 / 510** 以内（窗口份额），并且被 8 DIP 边距推回窗口内；
- 一张 4:3、按页列 820 宽排版的图片，块高约 615 DIP，旧规则会把它压到 510 高（`scale≈0.83`），再夹进窗口；
- 于是图片幽灵「占掉编辑区大部分位置」，既挡住落点，也无法被推到窗口外腾出视线。`blockGhostRasterCap=1600` 只限制位图内存，不改变这个显示尺寸；
- 触发条件：图片块任一轴超过 `0.9·winW` / `0.85·winH`，即大图、竖图、窄窗口。

### 3.4 为什么以前没暴露

卡片时代幽灵只有一行字，clamp 是合理的；变成整块像素后，表格和大图的幽灵第一次和窗口同量级，原来为卡片写的两条规则才变成可见的交互缺陷。`fc0e50a1a` 的缩小是为了避免「像一张纸盖住窗口」，但它把「看见整张表」换成了「看见一张表的缩略图」——对表格来说，后者恰恰丢掉了判断落点最需要的行列结构。

## 4. 本次决策

### 4.1 表格例外（已实现）

被拖块是表格（`kind == kTable`）时：

- **不缩放**：幽灵 `w/h` 直接取 `blockGhostBox` 的表格自身结构尺寸，`scale=1`；
- **整个网格**：box 的 `W = l.geom.w`、`H = l.h`、`X = tableContentX(l)`；横向滚动时用 `l.horizontal.Offset` 还原内容原点，不跟着视口走，滚动到左边的列也回到幽灵里；
- **快照不带槽位 clip**：`blockGhostSnapshot` 复制当前帧后，表格分支调用 `unclipBlockGhost` 清掉 block/overlay 上由滚动槽留下的裁切，右侧列和顶部行都能进入位图（框架化后该补丁删除，改由 `dragghost.Snap` 在工厂内部清 clip；行为见 [`ghost-invariants.md`](ghost-invariants.md)）；
- **不裁切**：不设 `cutH`，不再用窗口高度截断后淡出；
- **不夹边界**：`x = bounds.X + px + 12`、`y = bounds.Y + py + 8`，只保留指针偏移手感；允许幽灵溢出 page column 与窗口边缘（指针本身仍须在窗口内，拖拽才成立）；
- **位图上限保留**：`blockGhostRasterCap=1600` 仍是内存护栏，超大表格的位图按比例缩到 1600 px 长边，再由 `paintBlockGhost` 拉伸到显示盒子——**显示的是整张表，不是裁切**；
- 源块的淡化（0.55）、落点 bar、z 序、不接收输入等行为都不变。

代码入口是 `blockGhostView` 里的 `free := e.blockGhostOverflows()`；`blockGhostTable`（`block_drag.go:533`）用 `blockLeafAt` 找到被拖的表格，`blockGhostOverflows`（`block_drag.go:525`）只对它返回 true。没有把 `free` 做成通用开关，也没有让表格影响 `blockGhostSize` 的默认行为。

### 4.2 图片与其他块：不动

图片、段落、代码块、引用等继续走 `blockGhostSize` + clamp + `cutH`：

- 超过窗口份额就等比缩小；
- 始终留在窗口 8 DIP 边距内；
- 窗口小到连缩放后的幽灵都放不下时才裁切并淡出。

这是有意保留的现状，不是遗漏；原因见 §7 的 D1：先只解决用户报告的表格，避免一次改动同时改掉所有块的拖拽手感。

### 4.3 整个特性列入复审（待决策）

「幽灵按窗口份额缩放 + 夹在窗口内」整体进入后续排期复审。复审时要回答两个问题，本次**不预设答案**：

- **D1**：统一去掉（所有块都跟手、允许溢出），还是保留但换一套新规则（例如只对超过窗口的块缩、夹边只保底露出一角、拖到窗口外时淡出等）？
- **D2**：如果统一去掉，大图和长代码块遮挡编辑区的问题怎么解（幽灵降低不透明度、只在指针附近显示、离开窗口时淡出、或按块类型分别处理）？

在复审有结论前，表格是**唯一**允许溢出的块类型；不要把「表格可以出窗口」推广成「所有块都可以」。

## 5. 改动清单

| 文件 | 改动 |
|---|---|
| `native/nativeui/workbench/features/editor/block_drag.go` | `blockGhostView` 增加表格分支：尺寸取块自身、`scale=1`、`cutH=false`、跳过 clamp；`blockGhostBox` 对表格返回 `tableContentX` / `geom.w` / 整表高；`blockGhostSnapshot` 对表格清除滚动槽 clip（新增 `unclipBlockGhost`）；新增 `blockGhostTable` / `blockGhostOverflows`；更新注释 |
| `native/nativeui/workbench/features/editor/block_drag_test.go` | `TestTheGhostOfATableIsTheGrid` 改为钉住「表格自身尺寸、`scale=1`、不裁切」；`TestATallTablesGhostShrinksToTheWindow` 重写为 `TestATallTablesGhostKeepsItsOwnSizeAndLeavesTheWindow`；新增 `TestANonTableGhostStillKeepsToTheWindow`（段落/图片仍缩放并夹在窗口内）、`TestAWideTablesGhostIsTheWholeGrid`（12 列、`geom.w`、整表位图、越出窗口）、`TestAWideTablesGhostCarriesTheColumnsItsSlotHides`（9 列、槽外最后一列的文字可见，钉住 clip 修复）、`TestATablesGhostStartsAtItsContentOrigin`（横向滚动 160 后 box.X 仍是内容原点）、`TestATablesGhostStaysWholeWhenItsTopIsScrolledOut`（纵向滚动后整表、顶部行仍有像素） |
| `docs/block-drag-confinement.md` | 本文 |

代码改动集中在 `blockGhostView` / `blockGhostBox` 的表格分支和快照的 clip 清理；`paintBlockGhost` 不需要改：它本来就以 `box.W/box.H` 为准，`cutH=false` 时按 1600 上限栅格化，再拉伸到显示盒子。

## 6. 测试

命令：

```
cd native
SDKROOT=$(xcrun --show-sdk-path) go build ./...
SDKROOT=$(xcrun --show-sdk-path) go test ./nativeui/workbench/features/editor/ -run 'Ghost|Drag' -count=1
```

结果：

- `go build ./...` 通过。
- 新增/改写的 7 个 ghost 测试全部通过（含宽表、横向滚动、纵向滚动四条）；`-run 'Ghost|Drag'` 下除下面两条历史失败外，其余 ghost/drag 测试通过。
- 仍有 **2 个与本次无关的历史失败**（改动前在同一 HEAD、同一命令下就失败，工作树当时除 `.archify/` 外干净）：
  - `TestATableIsDraggedByItsGutterGrip`：`a press on the table's row handle took table=false block=-1`
  - `TestTableBoundaryTextDragStaysSeparateFromHandleReorder`：`the border caret strip was intercepted by the separate handle gesture`
- 附带发现：`TestTheGhostOfATableIsTheGrid` 在改动前也失败（`the table's ghost shows 2 lines across it`），改动后通过。同期只改了幽灵的尺寸/落点，最合理的解释是旧规则把 820 宽的位图重采样到 810 显示、网格 1 px 细线被插值糊掉；没有单独做「只改采样、不改尺寸」的对照实验，因此这是推断而非定论。这条可作为「旧缩放规则本身有画质代价」的旁证。

## 7. 待办 / 待决策

- [ ] **D1（待决策）**：复审整个块拖拽幽灵的「窗口份额缩放 + 夹边」。选项 A：所有块统一去掉，跟手并允许溢出；选项 B：保留约束但换新规则（按块类型/只在超过窗口时缩/夹边只保底等）。需要产品与交互一起定。
- [ ] **D2（待决策）**：若 D1 选 A，大图、长代码块遮挡编辑区如何补偿（降低不透明度、指针附近局部显示、离开窗口淡出等）。
- [x] **O1（已修）**：横向滚动/宽表的幽灵不再取视口宽度切片；box 用整个 `geom.w` 与内容原点，快照清掉滚动槽 clip（见 §3.2）。
- [ ] **O2（明确不做）**：图片路径本次不动；等 D1/D2 有结论再统一处理。

## 8. 证据等级

- **已验证（读码 + git）**：clamp 两行的 blame 指向 `3353091`；`blockGhostMargin` 命中 `3353091`/`68a1d28`；`blockGhostShareW` 命中 `0871f1d`；`fc0e50a1a` 引入固定上限与缩放；各提交原话见 §2。`blockContentWidth` 对表格返回 `geom.w`（`horizontal_scroll_adapter.go:71`）。
- **已验证（实测）**：§3.1 表格尺寸/落点、§3.3 图片份额、§3.2 宽表/滚动数字来自本次测试夹具（900×600 / 900×700 / 900×1400，页列 820；12 列表格 `geom.w=1152`）；`TestAWideTablesGhostCarriesTheColumnsItsSlotHides` 在临时去掉 `unclipBlockGhost` 后确实失败，恢复后通过；`-run 'Ghost|Drag'` 的通过与两条历史失败见 §6。
- **推断**：用户说的「一下跳起来」对应「缩放瞬间变小」+「clamp 后手继续走、幽灵停在窗口左上区域」两种观感；具体是哪一种取决于窗口大小、表格高宽和指针起点。没有拿到用户录屏，未逐帧复现。
- **不确定**：另一个 agent 正在改 `nativeui/workbench/features/editor/blocks/table/axis_toolbar.go`、`axis_toolbar_test.go` 与 `selection_test.go`，表格的把手/边框绘制可能在本文件写作后变化；`blockGhostView` 之外若还有表格特判，以最新工作树为准。
