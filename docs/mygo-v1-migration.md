# mygo v1.0.0-beta.12 迁移评估（2026-12-13）

- **分支**：`feat/mygo-v1`
- **当前依赖**：`wheregrassdreams/mygo v0.10.0-muse.5`（基于上游 v0.10.0）
- **目标**：上游 `github.com/egoist/mygo v1.0.0-beta.12`（`72c2188e`），补丁命名不再使用 `muse`
- **结论**：不能直接切换。v1 不是 v0.10 的兼容升级，而是 UI/渲染/文本整层重写；旧 fork 的补丁也无法 cherry-pick。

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
