# 拖拽幽灵的四条不变量

分支 `ui/redesign-20261128`，2026-12-08。编辑器里原来有两套「拖拽幽灵」：整块拖拽的
`blockGhostView` / `blockGhostSnapshot`（`features/editor/block_drag.go`）和表格行/列
把手拖拽的 band ghost（`features/editor/table_ghost.go` + `blocks/table/selection_ui.go`）。
两边各自做「指针减 scroll、按窗口缩放、夹边、从当前帧抠位图」，于是同一类问题
（少扣/多扣一次 scroll、clip 被烘进位图、clamp 塌缩）会在两个地方分别出现。现在它们
共用 `native/nativeui/workbench/framework/dragghost`，规则只剩下面四条。

## 1. 空间：文档坐标只在 `ToWin` 里变成窗口坐标

```go
type DocPoint struct{ X, Y float32 }
type WinPoint struct{ X, Y float32 }
func ToWin(p DocPoint, scroll float32) WinPoint
```

幽灵的指针换算一律是「文档指针 → `ToWin` → `Place`」。`scroll` 的减法只允许出现在
`ToWin` 的函数体里；幽灵路径上再出现 `pointer.Y - scrollY` 就是第二套换算，必须改掉。
参考实现：band ghost 在 `selection_ui.go` 的 `paintHandleDrag` / `paintHeldHandle` 里
调用 `ToWin`；整块幽灵读到的指针本来就是窗口坐标（`page.PointerPosition`），因此
不经过 `ToWin`，也不做任何 scroll 减法。

## 2. 放置：`Carried.Place` 是唯一的落点

```go
type Carried struct {
    Box    ui.Rect   // 文档坐标，完整、未裁剪
    Raster *ui.Canvas
}
type Policy struct {
    Scale, Clamp bool
    Inset        float32
    Overhang     bool
}
func (c Carried) Place(p WinPoint, grab Point, view ui.Rect, pol Policy) ui.Rect
```

只有 `Place` 做四件事：加 `grab`、按窗口份额缩放、按 `Inset` 夹在 `view` 内、按
`Clamp=false` 允许溢出。`Carried.Fit` 只是同一个策略的尺寸结果（`W/H`、`Scale`、
`Cut`），不另立规则；`Overhang` 是给读代码的人看的语义，实际由 `Scale/Clamp` 两个
布尔兑现，策略不能一边说「可溢出」一边又被夹住。

- `grab` 为正是「块幽灵的 +12/+8」；band 幽灵要让 band 留在手下，所以把按压点在 band
  内的偏移取负传进去，`grab` 为负。
- `Cut` 表示窗口连缩放后的幽灵都放不下：此时位图按显示尺寸从 box 的角上取，末段
  24 DIP / 8 步淡出；这是既有的 `cutH` 行为，没有变。

## 3. 栅格化：位图不带 clip

```go
func Snap(p *ui.Painter, frame render.Frame, resources render.Resources,
         box ui.Rect, rasterW, rasterH float32) *ui.Canvas
```

`Snap` 是唯一的位图工厂：按 `box` 过滤当前帧的 blocks / overlays，平移到 box 原点，
**清掉每一项的 `Clip`/`ClipRadius`（子 block 递归清）**，再按 `rasterW×rasterH` 重画。
表格的网格和 band 都在滚动槽里绘制，帧上的 clip 正是槽位裁切；幽灵要的是整张表 /
整段 band，所以 clip 不能随帧进入位图。`raster` 小于 `box` 时是把整个 box 缩放到
该尺寸，不是裁出左上角。原来的 `unclipBlockGhost` 补丁已删除，清 clip 由工厂统一做。

位图长边上限仍是 1600 px（`dragghost.RasterCap`），它只是内存护栏：超过时整块按比例
栅格化，再由 `paintBlockGhost` 拉伸到显示盒子，显示的始终是整块。

## 4. 策略：`PolicyFor` 是唯一的表

```go
func PolicyFor(kind BlockKind) Policy
```

| kind | Scale | Clamp | Inset | Overhang |
|---|---|---|---|---|
| `TableBlock` | false | false | 0 | true |
| `TableBand` | false | false | 0 | true |
| `ParagraphBlock` / `ImageBlock` / `CodeBlock` | true | true | 8 | false |

表格块与表格 band 同规则：整表尺寸（表格块为内容原点 + `geom.w` + `l.h`）、不缩放、
不夹、可溢出。其余块按窗口份额 `0.9W / 0.85H` 等比缩小、夹在窗口内缩进 8 DIP，
窗口过小时走 `Cut`。编辑器只把 leaf kind 映射成 `BlockKind`（`blockGhostKind`），
不再在绘制函数里写 `if kind == kTable` 的特判；新块类型若要有不同待遇，只改这张表。

## 矩阵测试

`native/nativeui/workbench/framework/dragghost/matrix_test.go`：

- `TestTheGhostMatrix`：`kind ∈ {tableBlock, tableBand, paragraph, image} ×
  scroll ∈ {0, 200} × size ∈ {fits, wider, taller}`，共 **24** 条。每条断言：
  1. 窗口矩形 = 指针 + grab（或策略允许的 clamp 结果），表格 kind 可越出窗口；
  2. 位图远端角仍有内容（帧上的 clip 只覆盖近端四分之一，工厂若保留 clip 或裁切就会失败）；
  3. 同一 kind/size 在 scroll 0 与 200 下矩形完全相同（指针的文档 y 加 200 再经
     `ToWin` 回到同一窗口点），不出现二次漂移。
- `TestToWinTakesTheScrollOffOnce`：`ToWin` 只减一次 scroll。
- `TestSnapScalesTheWholeBoxNotACrop`：位图小于 box 时四角都在，证明是缩放不是裁切。

运行：

```
cd native
SDKROOT=$(xcrun --show-sdk-path) go test ./nativeui/workbench/framework/dragghost/ -count=1
```

变异验证：把 `Snap` 里清 overlay clip 的一行临时去掉，`TestTheGhostMatrix` 的每条
都会在「位图远端被裁空」处失败；恢复后 24 条全过。这说明矩阵确实钉住了第 3 条不变量，
而不只是复述实现。

## 与其它文档

- [`block-drag-confinement.md`](block-drag-confinement.md)：表格为什么是例外、clamp 与
  缩放规则的历史。它的行号和 `unclipBlockGhost` 引用是框架化之前的快照，行为结论不变。
- [`visual-language.md`](visual-language.md) §7：幽灵的观感（0.6、+12/+8、24 DIP 淡出等）。
