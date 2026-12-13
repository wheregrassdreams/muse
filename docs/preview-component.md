# 全窗口预览组件（internal/ui/preview/viewer）

`internal/ui/preview/viewer`（包名 `viewer`）是从图片全局预览中拆出的公共全窗口查看器。
它只负责**画一帧**和**发出用户意图**，不持有生命周期、不加载资源、不拥有宿主窗口。

- 宿主、生命周期、加载调度：仍留在各 feature 包（`imagepreview`、`mermaidpreview`、`tablepreview`）。
- 视图状态（缩放、平移、按下位置、文字选区）：由调用方放在自己的 model 里，每帧传进来。
- 组件本身无状态，`Render` 可以被反复重建。

> **2026-12-13 superseded**：上面“宿主/生命周期留在各 feature 包”的分工已废。三个 previewer 现在是
> `internal/shell/features/viewer` 的三个薄 kind 文件（`image.go`/`table.go`/`mermaid.go`）；生命周期、
> 缩放/平移、按压/关闭与 invalidate 收在该包的 `session.go`，窗口句柄装配在 `host.go`。本包仍是
> 纯渲染契约（`Model`/`Policy`/`Content`/`Render`），文中 `features/imagepreview` 等说法同此失效；
> 见 `docs/reorg-plan.md` 决策 25。

## 1. 公共 API

### 1.1 Model

```go
type Model struct {
    Open bool
    Key  string // 元素 key 前缀，图片预览是 "image-preview"

    Title, Subtitle, TitleTooltip string
    Source  string // 没有选中文字时 Copy 的回退值
    Status  string // Content == nil 时显示（加载中/缺失）
    Loading bool   // Status 为空时用它选择默认文案

    Content Content

    Zoom, BaseZoom float32
    X, Y           float32
    Dragging       bool
    DragX, DragY   float32
    PressX, PressY float32
    PressOnContent bool
    Selection      Selection

    Policy     Policy
    Secondary  *SecondaryAction
    Scrim      ui.Color
    CloseLabel string
    Viewport   ui.Rect // 非零时把内容框在这个窗口矩形里
}
```

### 1.2 Policy

零值即图片预览当前被测试钉死的语义：顶部 60 DIP chrome band、4 DIP 点击 slop、背景点击关闭、
适应窗口（fit）、滚轮/触控板按图片规则、无淡出、无键盘缩放、无双击复位。

```go
type Policy struct {
    Band               float32 // 0 => DefaultBand(60)
    DismissSlop        float32 // 0 => DefaultSlop(4)
    KeepOpenOnBackdrop bool
    Wheel              WheelMode // WheelPrecisePans(0) | WheelModifierZooms
    NoFit              bool      // true: 内容按 BaseZoom 原尺寸显示，不 fit
    Keyboard           bool      // + - 0 与方向键
    DoubleClickReset   bool
    Fades              bool
    MinZoom, MaxZoom   float32 // 0 => viewport.MinZoom/MaxZoom
}
```

### 1.3 Action

`Render(c, model, dispatch)` 发回：

```go
Close, Copy, ZoomBy, PanBy, BeginDrag, EndDrag, ResetView, SetBaseZoom,
SelectBegin, SelectTo, SelectEnd
```

前八个与图片预览原有 action 一一对应；后三个是文字选择。`ZoomBy`/`InputZoom` 会携带 `PointerX/PointerY` 与 `AtPointer`，为将来 Mermaid 的
“围绕指针缩放”留出信息，图片适配器可以忽略。

### 1.4 Content

固有尺寸、可选中 run 和 plate 请求都属于 `Content`，`Model` 不重复这些字段；这样表格与
Mermaid 适配器只需实现内容本身，不会把内容元数据散落到两处。

```go
type Content interface {
    Size() (w, h float32)
    Draw(c *ui.Context, frame Frame)
    Selectable() *TextLayer // nil: 不可选择
    Plate(rect ui.Rect) (Plate, bool)
}

type Frame struct {
    Canvas ui.Rect
    Rect   ui.Rect // 内容在窗口 DIP 中的实际矩形
    Scale  float32 // 1 个内容局部 DIP = 多少个窗口 DIP
    Painter *ui.Painter
    Theme   *ui.Theme
}
```

- `Size` 是内容固有尺寸（内容局部 DIP）。
- `Draw` 只在 painter 的 canvas clip 内绘制，可以一帧调用多次，不能持有状态。
- `Frame.ContentPoint` / `WindowRect` / `OverflowEdges` 是给适配器与测试的几何工具。
- `BitmapContent` 是图片适配器；它的 `Draw` 与旧的 `ui.Image` 元素逐像素一致。

### 1.5 TextLayer / Selection

```go
type Run struct {
    Rect      ui.Rect // 内容局部坐标
    Text      string
    Invisible bool    // OCR：只参与命中和复制，内容自己决定画不画字
    // 二者皆 0 的层保持“逐 run 用 Separator 连接”的旧语义。
    Row, Cell int // 表格：从 1 开始的行/列分组
}

type TextLayer struct {
    Runs         []Run
    Separator    string // 空 => "\n"；表格填 "\t"（单元格之间）
    RowSeparator string // 空 => "\n"；表格的行之间
}

type Caret struct{ Run, Offset int }
type Selection struct {
    Active, Dragging bool
    Anchor, Focus    Caret
}
```

- `CaretAt(x, y)`：内容局部坐标 → 最近 run / 字内偏移；离开内容时吸附到最近的 run。
- `HighlightRects(sel)`：按内容顺序返回高亮矩形，首尾 run 按偏移截断。
- `SelectedText(sel)`：普通层按 `Separator` 拼接选中的 run 片段；表格层（run 带 `Row/Cell`）
  同一格内的 run 直接相连（换行续行不插入字符），同行的相邻格用 `Separator`，跨行用
  `RowSeparator`。空白 run 仍保留自己的分隔符，所以表格的空单元格和空行都不会错列。
  重新换行产生的断点空格保留在 run 文本里，复制结果与原单元格文本一致。
- `Copy(c, sel)`：直接 `c.WriteClipboard(text)`。
- 选区由组件画在内容**之上**，不会重排内容。
- 字符内偏移按 run 宽度等分，适合表格与 OCR 的等宽片段；比例字体是近似值。

## 2. 交互优先级

内容**可选中**（`Selectable() != nil` 且至少一个 run）：

| 手势 | 行为 |
| --- | --- |
| 在内容/plate 内按下并拖动 | 选择：`SelectBegin` → `SelectTo` → `SelectEnd` |
| 在 plate 外按下并拖动 | 平移：`BeginDrag` → `PanBy` …（与图片一致） |
| 滚轮/触控板 | 按 `Policy.Wheel` 平移或缩放 |
| 键盘（`Keyboard`） | `+`/`-` 缩放、`0` 复位、方向键平移 |
| 在 plate 内单击 | 清空选区，不关闭预览 |

内容**不可选中**（图片，或没有 run 的 Content）：

| 手势 | 行为 |
| --- | --- |
| 在内容内按下并拖动 | 平移，`OnContent=true`，不关闭 |
| 在背景按下并拖动 | 平移；松开时若位移 ≤ slop 则关闭 |
| 顶部 60 DIP band | 属于 chrome，不触发背景手势 |

关闭判定：`DismissesOnClick(ev, pressX, pressY, pressOnContent, band, slop)`。
按下点/松开点落在 chrome band 或命令簇内都不关闭；`Canceled`、按下在内容上、超出 slop 也不关闭。
拖动本身从不关闭（只有位移 ≤ slop 的“点击”才可能关闭）。

各内容类型的策略（已决定）：

| 内容 | Band | 背景点击 | slop | 缩放 | 淡出 |
| --- | --- | --- | --- | --- | --- |
| 图片（现状，逐像素保持） | 60 | 关闭 | 4 | fit | 否 |
| Mermaid（已迁移） | 48 | 关闭（与图片同规则） | 4 | `NoFit` + 0.25–4× | 是 |
| 表格（已实现 `tablepreview`） | 60 | 关闭 | 4 | fit | 是 |

图片的 Band/slop/命中区与旧 `imageRect`、`dismissesOnClick` 完全一致；顶部空白 band 不会关闭预览。

`NoFit=false`（图片）：内容以 `FitScale(w,h,canvasW-80,canvasH-100)` 适应窗口，
`BaseZoom` 会自动拟合；`NoFit=true`（Mermaid）：内容按 `BaseZoom * Zoom` 原尺寸居中。

## 3. Opaque plate（表格用）

透明内容（表格）在 88% 黑幕上需要一层实底：

```go
func (t *tableContent) Plate(rect ui.Rect) (preview.Plate, bool) {
    return preview.Plate{PadX: 16, PadY: 12, Radius: theme.CardRadius}, true
}
```

- `PadX/PadY` 是内容局部 DIP，会随缩放一起放大；`Radius` 是窗口 DIP，不随缩放。
- plate 使用 `theme.DressCard`（Paper、CardBorder、两级阴影），画在内容下方、被 canvas 裁剪。
- `Plate` 返回的矩形同时是命中区：落在 padding 上也算“在内容上”。
- 组件不包含任何表格特有的尺寸、行列或颜色。

## 4. Overflow fades

`Policy.Fades=true` 且内容超出 canvas 时，组件复用 `edgefade.Show`，按 `Frame.OverflowEdges`
在四条边画与 scrim 同色的淡出。图片默认关闭，保持现有像素。

## 5. Mermaid 适配骨架（下一波，不在本任务实现）

```go
// mermaidpreview/content.go 的迁移草图：只保留 diagram 的装载与 action 映射。
type vectorContent struct {
    diagram markdownui.Diagram
    w, h    float32
}

func (v *vectorContent) Size() (float32, float32) { return v.w, v.h }

func (v *vectorContent) Draw(c *ui.Context, f preview.Frame) {
    // f.Painter 已经在 canvas clip 内；矩形已含 fit/zoom/pan。
    v.diagram.Draw(f.Painter, f.Rect, c.Theme())
}

func (v *vectorContent) Selectable() *preview.TextLayer { return nil }
func (v *vectorContent) Plate(ui.Rect) (preview.Plate, bool) {
    return preview.Plate{}, false
}

func (s *Content) Render(c *ui.Context) {
    w, h := c.Size()
    m := preview.Model{
        Open: true, Key: "mermaid-preview", Title: "Mermaid preview",
        Content: &vectorContent{diagram: s.diagram, w: s.model.Width, h: s.model.Height},
        Zoom: s.view.Zoom, BaseZoom: 1, X: s.view.TX, Y: s.view.TY,
        Dragging: s.view.dragging, DragX: s.view.dragX, DragY: s.view.dragY,
        Viewport: ui.Rect{X: 0, Y: 48, W: w, H: max(h-48, 0)},
        CloseLabel: locales.CommonClose(),
        Policy: preview.Policy{
            NoFit: true, Wheel: preview.WheelModifierZooms,
            Keyboard: true, DoubleClickReset: true, Fades: true,
            KeepOpenOnBackdrop: false, // 与图片一致：点暗色背景关闭，点图/拖动不关闭
            MinZoom: 0.25, MaxZoom: 4, Band: 48,
        },
    }
    preview.Render(c, m, s.applyPreview)
}

func (s *Content) applyPreview(a preview.Action) {
    box := ui.Rect{W: s.winW, H: max(s.winH-48, 0)}
    switch a.Kind {
    case preview.ZoomBy:
        if a.AtPointer {
            s.view.zoomAt(a.PointerX, a.PointerY, box, a.Scale)
        } else {
            s.view.zoomBy(a.Scale, box)
        }
    case preview.PanBy:
        s.view.panBy(a.DX, a.DY)
    case preview.BeginDrag:
        if !s.view.dragging {
            s.view.beginDrag(a.PointerX, a.PointerY)
        }
    case preview.EndDrag:
        s.view.endDrag()
    case preview.ResetView:
        s.view.reset()
    case preview.Close:
        s.controls.CloseSelf()
    }
    s.invalidate()
}
```

Mermaid 原来自己实现、迁移后应删除：toolbar、controlrow、缩放/平移状态、`edgefade`、双击复位、
键盘映射、clip。它们都在共享组件里。

## 6. 表格适配（已实现）

`features/tablepreview` 是共享组件的第一个“透明内容 + 实底 + 可选择文字”适配器。要点：

- **策略**与图片一致：Band 60、背景点击关闭、slop 4、fit 到窗口、内容内拖动选择、plate 内单击
  只清除选区；因为表格常宽于窗口，额外开启 `Fades`。
- **plate**：`Plate` 返回 `{PadX: 16, PadY: 12, Radius: theme.CardRadius}`，
  共享组件用 `theme.DressCard` 画纸面、边框和两级阴影，因此表格的透明底不会漏出黑幕。
  plate 矩形同时是命中区：落在 padding 上也算在内容上，按下去开始选择而不是关闭。
- **文字层**：每格每个换行行一个 run，按行、列排序，带 `Row/Cell` 分组；
  `Separator: "\t"`，行间换行由 `RowSeparator` 决定（默认 `"\n"`）。
  拖过整表复制得到制表符分列、换行分行的矩形文本。
- **绘制**：表格自己包办列宽、换行、行高、对齐、表头字重、网格线和外框；文字按缩放后的字号
  逐行重排绘制，所以放大仍清晰。每格文字画在自己的内容框裁剪内，量字与绘制即使有亚像素差异
  也不会越进邻列。
- **数据**：编辑器通过 `Options.OnTablePreview(editor.TableSnapshot)` 交出整表（含表头、
  对齐、补齐后的 ragged 行）的深拷贝；预览再复制一次，之后的编辑不会改动已打开的预览。

完整的渲染/选择契约、尺寸规则和已知限制见 `docs/table-preview.md`。

## 7. OCR 的隐形 run

OCR 层不需要新的机制：图片内容照样画位图，`Selectable()` 返回一组
`Run{Rect: 识别框, Text: 识别文字, Invisible: true}`。组件只画选区高亮，文字仍由内容层决定是否显示；
复制走同一套 `SelectedText` / `Copy`。

## 8. 有意不通用化的部分

- 窗口宿主、`hosting.Content`、`ModalOverlay`、生命周期：`features/imagepreview` 等 feature 自己持有。
- 资源加载与缓存、`images.CacheStore`、动画帧调度：feature 自己持有。
- 标题/副标题/缺失文案/路径策略：适配器计算后传 `Title/Subtitle/Status`。
- 图片复制（写系统剪贴板之外的业务副作用）：仍通过 `Copy` action 回到 feature。
  文字选区复制例外：它是组件内 `TextLayer.Copy` 的直接行为。
- 缩放围绕指针的“应用”逻辑：组件只把 `PointerX/PointerY` 放进 action，由适配器决定。
- 表格/Mermaid 的绘制细节与选择粒度：由各自的 `Content` 负责。
