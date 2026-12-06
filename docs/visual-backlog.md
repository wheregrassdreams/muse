# 视觉与结构待办 / The backlog

**所有在做视觉对齐时发现的问题都记在这里，等一次统一审计。**
不在这里的条目不存在——消息会丢，文件不会。每条给出：来源、现状、影响、优先级（P0 违反硬规则 / P1 家族不一致 / P2 打磨）。

## 一、缺失的 token（被多次引用，仍未定义）

| 项 | 现状 | 来源 |
| --- | --- | --- |
| 同心圆角 | 每个面各自写数；应由 `cardRadius − padding` 求出 | 用户提出，`docs/picker-family.md` |
| 边缘等距 | 贴窗口边时各处的 `clamp` 写法不一 | 同上 |
| 阴影阶梯 | 两档（卡片 / 悬浮）隐式存在，面板各写各的 | 图片查看器与补全两轮各自发现 |
| picker 行高 | 大 56 / 小 40 / 单行 32 分散三处 | 同上 |
| picker 内距与行圆角 | backlinks 外壳已具名（`picker/metrics.go` 6/6），仍非 `theme` token | `lab/picker-small` |
| 面板淡入 | `120ms` 无 token | 同上 |
| 键位提示（keycap） | 已抽成 `components/keycap`，但尺寸/墨色无 token | 同上 |
| 动作行高度 | 44 DIP + 分隔线；backlinks 外壳已具名，属性/搜索仍各写 | `docs/inspector-visual.md` §8 |
| 标签 chip | 22/r6 无 token | 同上 |
| 计数（行尾数字） | 11/400 无 token | 同上 |
| scrim（弹窗遮罩） | backlinks 已是 `metrics.go` 的具名常量 0.32，仍非 `theme` token | 同上 |
| **over-media 语义** | 浮在不可预测图像上的控件材质（黑 62% + 白 92% 墨，最差 5.56:1） | 块动作审计 §2 |
| **overlay 背景** | 0.88 黑，半透明会透出下面页面自己的图片（第二份、不同缩放位置） | 媒体页 2026-12-06 |
||||||| 5db0a9cd
| **over-media 语义** | 浮在不可预测图像上的控件材质（黑 62% + 白 92% 墨，最差 5.56:1） | 块动作审计 §2 |
| 类型图标（media/collection/bookmark…） | 参考里有，我们只有 file-text / files / image | 搜索面板审计 |

## 二、家族不一致（P1）

| 项 | 现状 | 来源 |
| --- | --- | --- |
| **搜索面板行圆角 10** | 16 − 10 = 6，应为 6（违反同心） | `lab/picker-small` 自查 |
| **搜索面板两个高亮** | hover 与选中两次绘制，家族规则是一个 | 同上 |
| **搜索面板两层阴影** | 不是阶梯里的单层 lift | 同上 |
| **标题字重 500 vs 600** | 补全 500，搜索/轨道 600 | 同上，待定 |
| **右栏未定义** | 属性栏是右栏，大纲轨道也该属于它；缺开关、缺多 pane 导航 | 用户评审 |
| **类型显示名两处** | `types.Type.Name` 是英文 `Media`，页面用 locale 的“媒体”；同一个事实两个来源 | 媒体页 2026-12-06 |
| **两块卡的缝** | 页面卡与右栏卡的距离是两段相加 | 用户评审，§24e |
| 属性面板动作带 | 预留 52/116 DIP，静止时为空 | `docs/inspector-visual.md` §8.2 |
| 属性面板标签裁剪 | 标签不换行、会裁 | 同上 §8 |
| 属性面板无开合动画 / 无 resize | — | 同上 |
| 补全面板无边缘 overflow fade | ≤8 行时只在刻意压短的窗口出现半行 | `lab/picker-small` |
| ✅ **补全被压高度时切半行** | 已修（`lab/picker-rows`，`snappedHeight`）：封顶高度吸附到整行 `fixed + n·rowH`，最后一个可见行完整、余量归页面；原为按可用空间压到 `min(full, space)`，末行被切一半 | `lab/picker-anchor` 渲染可见 |
| 工具条表面覆盖范围不一 | agent / settings / 收藏首页的条压在自己的内边距上，没有 lane | 滚动纪律 |

## 三、块动作（审计完成，`docs/block-actions-audit.md`，847 行）

**结论：一个"对块做操作"有四套家族，外加两处根本不是控件的东西。**

| 家族 | 用在哪 | 规格 | 关键问题 |
| --- | --- | --- | --- |
| **A 块 chip** | table / image / mermaid 预览 | 30/r10/16@**1.5 描边** + 玻璃或纸 72% | 唯一不在 4 格上的控件；1.5 描边在 14 DIP 会发灰 |
| **B 绘制文字** | code（`go`）/ mermaid（`Source`） | 0.7em 文字，3.29:1 / 3.93:1 | **无元素、无无障碍名、无焦点、代码块无 hover** |
| **C chrome 控件** | 图片页 / 文档头 / tab / 侧栏 | 28/r7/16@2.0，无边框，安静墨 | 这是"正确"的一档 |
| **D 灯箱 chip** | 图片预览 overlay | 30/r10/16@1.5 + 玻璃 | **无禁用态**：10% 缩放下仍显得可用 |

### P0（违反硬规则，先修）— 2026-12-06 全部关闭

1. [x] **mermaid 隐形热区**：右上角可点开全屏，无标记/无标签/无 tooltip/不可聚焦；
2. [x] **两处绘制文字控件**（代码块语言、mermaid Source/Chart）：无元素、无名字、无焦点；
3. [x] **灯箱缩放极限无禁用态**；
4. [x] **table 手绘加行/列按钮**；
5. [x] **图片行在深色下不过墨色地板**：清玻璃 chip 压在亮天空上实测 fill 104 / ink 187 = **2.90:1**（浅色 5.97:1）。现在是 fill 97 / ink 242 = **5.56:1**，两种外观同值（`TestImageActionPlateClearsTheInkFloorOverAWhitePicture`）。

### P1（家族不一致）— 2026-12-06 全部关闭

- [x] 统一为 **24/r6/14@2.0 的行动作档**（属性面板已在用；24 是 WCAG 命中下限；14 DIP 强制 2.0 描边，`icons.Fine` 分叉随之消失）；
- [x] **一个锚点**：块的右上角、inset 8、浮在块面上，用"板"做分隔（页面/面板用纸板，图片用 **over-media 板**）；
- [x] math 补同款行；mermaid 的 source 切换用已死的 `Selected` 态；隐形热区变 `fullscreen` chip；
- [x] 灯箱是**察看器表面**（整窗 0.88 幕 + 44 带 + ChromeInset），复用图片页的 `controlButton` 常量（28-7-16-2-35%-40），只在尾部动作（全屏 vs 关闭）与读数（40@13 vs 46@12）不同。读数已统一到 **40@13**。

### 决定（2026-12-06，用户）— 已执行

- **图片行改用 over-media 板**（黑 62% 底 + 白 92% 墨，最差 5.56:1）；玻璃从全站退场，不再作为材质存在。
- **块动作统一 24 / r6 / 14@2.0**（属性面板已在用这一档；14 DIP 强制 2.0 描边，`icons.Fine` 分叉随之消失）。

### 玻璃材质的结论

`plugins/glass` 是工具包背景着色器，材质取自 macOS 27 的 `NSGlassEffectView`；Muse 只有一处构造、**从不设 `Native`**、**无 macOS 版本依赖**，且已尊重 Reduce Transparency / High Contrast。
- **table 行**：可直接去玻璃（§16 本就规定 `FrostNone`，全 app 无人使用）；
- **image 行**：玻璃在做**功能性**工作（压住任意图像），但深色下仍不过地板 → 需要 **over-media 语义**（黑 62% / 白 92% 墨，最差 5.56:1）；
- **灯箱 / mermaid 预览**：自绘 0.88 幕上玻璃纯装饰，直接去掉。
||||||| db8178cb
| 项 | 现状 |
| --- | --- |
| **四套控件家族** | table/image 一套（30/r10/1.5 描边/玻璃）、code/math/mermaid 各自一套、图片页/文档头/tab/侧栏一套（28/r7/2.0）、灯箱一套（30/r10/1.5/无禁用） |
| **代码块 / mermaid 的标签** | 绘制文字，**无无障碍名、无 Tab、无 tooltip**；对比度 3.29:1 / 3.93:1；代码块连 hover 都没有 |
| **mermaid 隐形热区** | 图表右上角可点开全屏预览，**无标记、无标签、无 tooltip、不可聚焦** |
| **math 无块控件** | `CapSourceView` 是不可达死代码 |
| **table 自己的 chrome** | 12×24 kebab、24 加行/列、六点抓手，全部手绘、仅 hover |
| **液态玻璃** | 只有一处构造、从不设 `Native`、无 macOS 版本依赖；table 可去、image 需要 over-media 语义、灯箱纯装饰 |

## 四、结构性问题（比视觉更深）

| 项 | 现状 | 来源 |
| --- | --- | --- |
| **frontmatter 的 C 方向** | 折叠的 frontmatter 块（复用折叠机制），把 `HideFrontmatter` 布尔换成呈现状态 | `docs/frontmatter-audit.md` §7 |
| 无 vault 的内容仍是空白笔记 | 已成为卡片，但内容未设计（首屏？） | 零状态审计 §5 |
| 无 vault 关闭最后一个 tab | 卡片空着，无 pane、无占位符 | 同上 |
| 移动后导航历史/地点缓存 | 仍持有旧绝对路径（笔记也一样） | 图片 tab 遗留 |
| "活动文档一定是笔记"的残余假设 | 已修大部分，仍有 editor 文本消费者等 | 图片 tab 遗留 |
| 关闭 tab 的药丸残影 | 已修（`6f184dda`） | — |

## 五、用户提出的新提案（待规划）

### 5.1 tab preview 用页面的真 snapshot（2026-12-06 提出）——**已回答，已实现**（`lab/tab-preview-snapshot`）

现在的 tab 悬停预览是**重新组一份迷你看板**（自己的块渲染、自己的排版、自己的比例），于是每一类块都要为它再实现一次"缩小版"，并不断修比例与位置。

提案：**让预览直接是页面的快照画布**——把真实页面按比例缩小呈现，不再重排内容。这样"预览像不像页面"不再是一个需要维护的问题，因为它**就是**页面。

**结论（`docs/tab-preview-snapshot-plan.md`）**：抓"已经画好的层"没有应用层 API（`ui.Cache` 不给位图，`internal/gpu` 不可导入）。可行且已用的是 A′+B：编辑器把 `paint` 的建帧段抽成 `buildPageFrame(..., preview)`，`Editor.DrawPreview` 把**页面自己的 `render.Frame`** 经 `ui.Canvas` + `Scaling(k)` 画一次（文字按显示尺寸栅格化），卡片只画这张位图。`surface.PreviewCommands` 是 app 拿到它的窄端口；编辑器自己的块拖拽 ghost 早就在用同一机制。

**代价（headless `ui.Tester`，80 段长笔记，267×212 卡，2×）**：首次快照当帧 20–36 ms（`DrawPreview` 本身 1.6–6.3 ms，其余是新缩放下字形/纹理的首次栅格化）；同一张卡再滚动的 miss `DrawPreview` 0.3–0.6 ms；命中帧 3–8 µs。画布 267×212×4 = 221 KB（1×），2× 884 KB；缓存上限 4 张 ≈ 3.4 MB（2×）。缓存键 = revision/scroll/卡尺寸/显示 scale/明暗/字体/列宽；文档 revision 变、滚动变、外观变、换屏都重画，换 tab 再回来命中。真实 Metal 路径未在 CI 里量。

**保留的近似**：快照是页面的阅读列（不是 pane 外边距）；从未建过 pane 的 tab 用标准列的一份 detached 页面；caret/选区/搜索高亮/滚动条/元数据行不在快照里；加载中的资源显示编辑器占位。**删除**了 `renderTabPreviewMiniature`、`tabPreviewScale`、`tabPreviewImageTargetWidth`、`tabPreviewPageOf`、`stripFrontMatter` 等约 180 行"缩小版"逻辑，不再有第二套块渲染需要跟随页面。


**图片与笔记共用同一套 page 内容框架**——相当于"只有图片的笔记"：**已实现**（计划 `docs/media-page-plan.md`；代码 `7842b1ce`，overlay `f52e8e60`，tab `3b622de4`）。
- 页面上的万向滚动与右上角按钮已移除；缩放/平移/适应/全屏全部在 image preview overlay；
- **Media** 类型已注册（与 Markdown/Text 同级，`Surface: media`）；
- 图片页的属性复用 properties 面板，只显示媒体字段（文件、尺寸、格式、大小、创建、路径、backlinks）。

剩下的：
- overlay 背景半透明，仍能看见页面自己的图片；over-media 材质/背景还没有 token；
- 媒体文档还没有 title/alt/caption，页面只表达“类型 + 图 + 事实”；
- 类型显示名在 registry 与 locale 各写一次；
- 视频/音频还没有进入 `Media` 的扩展与 surface。
