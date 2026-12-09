# Picker 家族 / The picker family

补全、搜索、将来的标签补全，都是同一件事：**从一份候选里选一个**。
它们不是各自的面板，而是同一族的两个尺寸。这份文档定义家族成员、共同解剖、以及尺寸变化时**保留什么、放弃什么**。

## 成员

| 成员 | 尺寸 | 触发 | 搜索栏 | 现状 |
| --- | --- | --- | --- | --- |
| 搜索面板（workspace search） | **大 / large** | ⌘O 等快捷键 | 有 | ✅ 已实现 |
| `[[` 链接补全 | **小 / small** | 在正文里输入 `[[` | 无 | ✅ 已实现（2026-12-06） |
| 标签补全 | 小 | `#` 后输入 | 无 | 未开始（标签系统落地时） |
| 命令面板 | 大 | ⌘⇧P | 有 | 未开始 |

## 共同解剖（所有尺寸都成立）

1. **容器**：卡片族 —— `Paper` + `PaperBorder` 发丝边 + 卡片圆角 + 卡片影。**不是**通用菜单（`Background` + `Border`）。
2. **行**：一条候选占一行，**指示物（icon）+ 主标签 + 可选次标签**；主次两级的字号与墨色固定（见下表）。
3. **选中**：中性 `RowSelected` 洗底 + 行圆角；**不用 accent 洗底**，accent 只用于焦点环。
4. **指示物语言**：类型由**图标形状**表达，**不由颜色**表达；墨色走安静图标阶梯。指示物坐在一个 tile 上（见"指示物"节），不是裸字形。
5. **键盘与指针**：↑↓ 移动、↵ 接受、Esc 关闭；选中只有**一个值**，指针（移动时）与键盘写的是同一个值，不画第二套高亮。指针静止时的悬停是**惰性**的——键盘刚移动过选中，它不能把选中抢回去；只有指针真的移动了，才轮到指针导航（见"输入归属"）。
6. **滚动的纪律**：只在滚动时出现（§24a），候选放得下时不占宽。
7. **截断**：主标签尾部省略；**路径/次级信息中段省略**（尾部信息量更大）。
8. **边界留白**：列表的首/末行与容器内沿的距离 = 容器的 padding；**任何一行的洗底不得贴到容器边缘**。

## 尺寸差异

| 元素 | 大（搜索） | 小（补全） |
| --- | --- | --- |
| 搜索栏 | 有 | **无**（未来若有小尺寸需要，可开启） |
| 范围/过滤条 | 有 | 无 |
| 分组表头 / 计数 | 有（`6 条结果`） | 无 |
| 行高 | 56（40 槽 + 两行） | 40（24 指示物 + 两行）或 32（单行） |
| 指示物 | 40×40 槽（可放缩略图） | 24×24 tile（r6，14 图标居中；缩略图同盒） |
| 底部键位提示 | 有 | 有（`↑↓ Move · ↵ Insert · Esc Close`），**更短**（28 高） |
| 动作行（如"在侧栏打开"） | 有 | 无；空结果时例外，只有一行 `Create "query"` |

## 小尺寸的实测值 / The small member's numbers

2026-12-06 落地于 `editor/blocks/inline`，`picker` 结构体是唯一来源；测试
`TestPickerGeometryIsTheFamilyNumbers` 逐项钉住下表。

| 元素 | 值 | 对应的 token |
| --- | --- | --- |
| 面板圆角 | 12 | `theme.CardRadius`（已引用） |
| 面板内边距 | 6 | 无 token |
| 面板边线 | 1 `PaperBorder` | `theme.CardBorderWidth` / `theme.PaperBorder` |
| 行高 | 40 | 无 token（家族值，见上表） |
| 行圆角 | 6（= 12 − 6） | 无 token；`picker.rowRadius` 写作 6，测试断言它等于 `panelRadius − padding` |
| 行左右内边距 | 8 | `picker.rowPadX`，无共享 token |
| 指示物 tile | 24 × 24，r6，`theme.Slot(dark)` | `picker.indicatorSize` / `indicatorRadius`；无共享 rank token |
| 指示物与文字列 | 8 | `picker.indicatorGap`，无 token |
| 标题 | 13 / 500 `Text` | 字号无 token |
| 次标签 | 11 / 400 `TextMuted` | 字号无 token |
| 图标 | 14，stroke 2.0，居中（四周 5） | 图标来自 `wiki-note` / `wiki-image` 注册表；描边值在注册表里 |
| 选中洗底 | `theme.RowSelected(dark)`（中性） | 有 |
| 悬停 | 移动选中，同一洗底 | 无第二套 token |
| 底部提示行 | 28（keycap 20） | `internal/ui/widgets/keycap.Height` 20；行高无 token |
| 锚点间距 | 4（行框下方/上方） | `picker.anchorGap`，无共享 token |
| 面板最小高度 | 54 = 边线 1×2 + 内距 6×2 + 一行 40（提示行可省） | `picker.minPanelHeight`，无共享 token |
| 提示行丢弃 | 面板高度被压到 `固定 + 行数×40` 以下时 | `hintVisible`，无 token |
| 封顶高度 | 吸附到整行：`fixed + n·rowH`，`n = floor((space − fixed) / 40)`，`n ≥ 1`；余量归页面 | `inline.snappedHeight`，无 token |
| 窗口夹紧 | 6（`WindowEdgeInset` 2 + 画布内距 4） | `theme.WindowEdgeInset + 4`；`CanvasInset` 在 shell 包，未共享 |
| 面板影 | `(0,10,28,-5)`，0.40 / 0.12 | 无 token（阶梯仍未代码化） |
| 动效 | 120 ms，0→1，纯淡入 | 无 token |

## 指示物 / The indicator

行的前导标记不是裸字形，而是一个 **tile**：小 picker 的 rank 是 **24 × 24、r6**，填 `theme.Slot(dark)`，注册表里的 14 DIP 标记居中，四周留 5 DIP。行内边距 8，tile 与文字列之间再有一个显式的 **8 DIP gap**；文字起点因此是 `8 + 24 + 8 = 40`。这不是"18 槽里居中 14 字形剩下的 2"——那个 2 是上一版读起来拥挤的原因。

图片候选有缩略图时，`thumbnail.Draw` 用同一个 24/r6 盒替换字形；没有缩略图（加载中、解码失败、矢量）保留字形。图片不会因为缩略图到达而移动或换高。

24/r6 与 block action 的 24/r6/14@2.0 是同一个家族 rank；本分支还没有把 rank 提成共享 token，所以 picker 先在自己的 `pickerMetrics` 里命名它。26 也放得进 40 高的行，但 26 的 tile 会比 13 DIP 的标题更重，读起来像按钮而不是指示物，因此选 24。

## 圆角同心 / Concentric radius

**内层圆角 = 外层圆角 − 内边距。** 否则内层在边角处会"顶出去"或"塌进去"，看起来是两套几何。

```
面板 r = 12, padding = 6  →  行 r = 6
面板 r = 12, padding = 4  →  行 r = 8
```

已落地的实例：补全面板 12 / 6 / 6（`picker.rowRadius` 与 `panelRadius − padding` 由测试钉在一起）。属性面板 12 / 6 / 7 仍差 1。

**实现教到的一件事**：搜索面板的实测值是 16 / 10 / 10，不是本节原先记的 12 / 6 / 6；按同心规则它应当是 16 / 10 / 6，行圆角现在多了 4。小尺寸按 12 / 6 / 6 做是对的，但大尺寸这一项没有落地——这是大尺寸的独立后续，不在小尺寸这轮改动。

**边线在内侧**：卡片的 1 DIP 发丝边占的是盒子内部。面板 12 / 6 的行区高度因此是 `H − 2·border − 2·padding`；漏掉边线会让一个"刚好放下 6 行"的列表多出 2 DIP 溢出并长出滚动条。

## 到窗口边缘的距离 / Edge framing

**一个贴着窗口边或角的表面，它到窗口各边的距离是同一个数。**

当前成立的：页面卡到底/左/右（侧栏收起时）都是 6；窗口外缘的 `WindowEdgeInset` 2 与画布内距 4。

**§24i/§24l 之后，锚点规则优先于等距夹紧，而且"变矮"优先于"遮挡"。** 补全面板不再"越界轴居中"，也不把 token 之外的那一行当作可牺牲的余量。锚点是两个矩形：

- **token**：`[[` 加已输入的 query（可换行时是两端的并集）。面板的**左沿对齐 token 的左沿**，不是水平居中；夹到窗口内是唯一允许的水平修正（§24l）。
- **line**：token 所在那一行的可见文字带（`lineEdges` 两端的 caret 盒并集，再并入 token）。垂直方向放在 **line** 的外侧 4 DIP，所以即使 caret 盒比行矮，面板也不会压到这一行。

实现（`inline.Bounds`）：

```
below = lineBottom + 4        belowSpace = windowBottom − below
above = lineTop − 4           aboveSpace = above − windowTop
natural = 2·border + 2·padding + dividerBlock + hintH + rows·rowH
bare    = 2·border + 2·padding + rows·rowH            （丢弃提示行）
fixed   = 2·border + 2·padding

x = clamp(token.X, windowLeft, windowRight − width)
下方优先：belowSpace ≥ natural 或 belowSpace ≥ aboveSpace → 下方，否则上方
space  = min(该侧空间, windowBottom − windowTop)
height = min(natural, space)
if height < natural:
    n = floor((space − fixed) / rowH)                  （封顶吸附到整行）
    if n ≥ 1: height = fixed + n·rowH
    else:      height = min(height, bare)              （退化：见下）
```

**右侧放不宽时不移到左边、也不居中**：`x` 先取 token 的左沿，只有当 `token.X + width` 越过窗口右内沿时才被夹到 `windowRight − width`。所以左沿一直跟着 caret 走，到窗口边缘为止，中间没有"翻到另一侧"的跳变；面板也不会为了凑齐 340 DIP 去缩窄。

**放不下就先变矮。** `height` 取该侧空间，行在面板里滚动（`QuietScroll`）；不为"放几行"去挪动面板、更不翻到锚点上。面板被压到自然高度以下时**丢弃底部键位提示行**（`hintVisible`：只有 `panelH ≥ 固定高度 + 全部行×40` 才保留），因为封顶后的每一 DIP 都属于候选行；此时面板也缩到 `内距 + 全部行`（不留提示行留下的空档），列表重新放得下时提示行就回来。

**封顶高度必须落在行边界上**（`inline.snappedHeight`，`lab/picker-rows` 修正）。该侧空间不是行高的整数倍，按它照抄会让**最后一个可见行被面板自己的边切一半**——违反家族"滚动时不得切半行"。所以取 `n = floor((space − fixed) / rowH)`、`height = fixed + n·rowH`（`n ≥ 1`，且不超过列表自己的行数），把余量留给页面：**不把面板撑满到窗口内沿**，否则半行只是被挪到远边。近边不动——下方时是面板顶边、上方时是面板底边——所以吸附只把**远边**往里收：翻到上方时，离触发行最近的那条边仍是行边界，窗口只可能裁掉远边，触发行一侧的行是完整的。`n = 0`（连一行都放不下）是下面的退化情形，不吸附。

**唯一的重叠例外是"连最小面板都放不下"**：`minPanelHeight = 2·border + 2·padding + rowH`（内距 + 一行，不含提示行）。两侧空间都小于它时，面板仍把靠近行的边留在行外（下方或上方），只让窗口裁掉远边——**正在输入的那一行始终完整可见**。只有行本身比窗口还高时，这条保证才没有可保护的余量，面板退回窗口内夹紧。

当夹紧与"到越过边等距"冲突时，面板取夹紧，因为居中会把面板从它描述的 token 旁边移开。左沿对齐的实测：`TestBoundsAlignTheLeadingEdgeWithTheToken`；不遮挡行框：`TestBoundsStayOutsideTheLine`；变矮与滚动：`TestShortSpaceShrinksThePanelAndTheListScrolls`；整行吸附（1.2 / 1.9 / 2.5 行空间）：`TestCappedHeightEndsOnARowBoundary`，渲染上的末行完整：`TestCappedPanelRendersWholeRows`，上方翻转的近边：`TestCappedPanelAboveKeepsTheNearestEdge`；最小面板例外：`TestNeitherSideFitsKeepsTheLineVisible`。渲染场景（2×，双外观）：`short-page` 与 `tall-page`（触发行可见、面板开）、`bottom-edge`（页面底沿的翻转 + 变矮）、`aligned-right`（左沿对齐且越出页面卡）、`spill`（到窗口右内沿才夹紧）。

**§24j 之后，夹紧的边界是窗口，不是页面卡。** `inline.Bounds` 收的是窗口矩形（`c.Size()`），不是编辑器 viewport；锚点从内容坐标抬到窗口坐标后传入。靠近页面右沿时面板可以越过页面卡的边、落在画布或侧栏上（`TestBoundsSpillPastThePage`，shot `spill-dark/light`）。面板自己的发丝边和阴影负责在跨缝处保持边界。

**z 顺序的实际情况**：面板走 `ui.Overlay`，是窗口的 overlay root；shell 的侧栏、页面卡、右栏都是窗口内容，overlay 在内容之后绘制，所以面板在它们之上。若侧栏自己再开一个更晚注册的 overlay（例如它的菜单），那个 overlay 会在这个面板之上；本轮没有把侧栏菜单和补全同时打开的场景纳入测试。

**跟随**：`wikiSuggestionsView` 每帧重算锚点并重设 bounds；滚动、换行、光标移动都会带着面板走，而不是只在打开时算一次。token 是 `caretRect(start-2)` 与 `caretRect(end)` 的并集（token 可换行），line 是 `lineEdges(caret)` 两端 caret 盒的并集；布局给不出时退回 caret（此时 token 与 line 相同）。

## 动效菜单 / The motion menu

按场景选**一种**，不要混：

| 动效 | 用于 | 参数 |
| --- | --- | --- |
| **缩放 + 淡入淡出** | 独立的、有重量的表面（搜索面板、弹窗） | 180 ms，0.98→1，0.72→1，cubic ease-out |
| **纯淡入淡出** | 贴在文字旁、出现即所需（补全、tooltip） | 120 ms，0→1 |
| **无动画** | 键盘重复触发的瞬间反馈（已展开时的悬停变化） | — |
| **相邻同类 spring 平移** | 同一列里同类元素之间移动（tab 预览卡、属性洗底） | house spring 180/0.90/4 ms，DIP 轴 |

补全面板：**纯淡入淡出**，已落地：120 ms 线性 0→1，只有 `Opacity`，没有 `Scale`；Reduce Motion 直接到 1。测试 `TestFadeInEndpoints` 钉住两端。

## 滚动 / Scroll

小尺寸用 `scroll.QuietScroll`，列表放得下时它既不画条也不预留通道；只有滚动过（或程序滚动过）的 700 ms 窗口内，条才出现。实现时发现 `Scrollbars(true)` 只是"允许显示"，条的显示仍由悬停决定；因此 `QuietScroll` 改为在 indicator 窗口内同时 `KeepScrollbars(true)`，大尺寸的搜索列表也补了同样的调用。否则"只在滚动时出现"实际上变成了"滚动且悬停时出现"。

## 输入归属 / Input ownership

**选中只有一个值；指针与键盘轮流写它，最后动的那一个赢。**

小 picker 的 `Popup` 带一个 `pointerClaims bool`：

1. 面板打开时 `pointerClaims = true`：指针一移动就能取得选中。
2. **指针真的移动**（`ActionPointerMoved`，由行与面板的 `InputPointerMove` 发出）→ `pointerClaims = true`；随后这一帧里被悬停的行把选中改成自己。移动是鼠标自己的导航，所以"悬停即选中"仍然成立——但它是**移动**的结果，不是悬停本身。
3. **键盘 ↑↓**（含 ⌃N/⌃P）→ 选中移动，同时 `pointerClaims = false`。指针停在原处的那一次悬停从此**惰性**：它既不改选中，也不画第二个高亮（家族只有一个洗底）。
4. 下一次指针移动把 `pointerClaims` 打开，选中回到指针所在行；此后键盘再按，又是键盘赢。

`Replace`（继续打字）会保留旧的 `pointerClaims`：面板没关，打字不该把停着的指针重新变成一次选择。实现见 `view.go` 的 `suggestionRow`（悬停判断）与 `HandleKey`（停权）；测试 `TestKeyboardSelectionSurvivesAStillPointer` 同时钉住"键盘后指针不动"和"指针移动后键盘接手"。

这把共同解剖第 5 条从"悬停与选中是同一个状态"细化为"**同一个选中值，但悬停要先移动才有投票权**"。大尺寸搜索面板仍是 `RowHover` + `RowSelected` 两套，尚未接入本规则。

## 阴影阶梯 / The lift ladder

| 层 | 阴影 |
| --- | --- |
| 卡片（页面、侧栏、属性栏） | `(0, 8, 24, -2)`，`0.40` 深色 / `0.12` 浅色 |
| 悬浮面板（搜索、补全、菜单、预览卡） | `(0, 10, 28, -5)`，同上透明度 |

补全面板已改用 `(0,10,28,-5)` 与 `0.40 / 0.12`。原先的 0.24 让补全比它所属的卡片更轻，与"它浮得更高"矛盾。

## 这轮实现纠正的规则 / Rules this round corrected

- **悬停与选中**：共同解剖第 5 条说两者是同一状态。小补全照此实现：**移动**过的悬停移动选中，只画一条 `RowSelected`；键盘移动后，没动过的悬停是惰性的（`pointerClaims`，见"输入归属"）。但搜索面板实际是两套（`RowHover` 悬停 + `RowSelected` 选中），并在注释里说这样读者能看出下一次 Enter 去哪。两种读法都成立，但必须选一个：若第 5 条是家族规则，搜索面板就是例外，应当写明；若大面板的两套是对的，第 5 条应限定为"小尺寸"。本轮没有改大面板的行为。
- **字的重量**：小补全的标题 13/500 是 brief 指定的；搜索是 14/600，rail 是 13.5/600。500 让候选行比两个邻居轻一档，是有意的"候选"语气，但它也是家族里唯一的 500 —— 如果家族一致性优先，这一项应改成 600，而不是把另外两处降到 500。
- **键位提示的动词**：搜索底栏用"导航 / 打开 / 关闭"，小补全用"Move / Insert / Close"。同一组键在两个尺寸里说不同的动词，读起来像两个功能；`Insert` 是补全的真实动作（`↵` 插入链接），搜索的 `Open` 也是真实动作，所以两个都对，但它们应该被记录成"尺寸动词"而不是"同一句提示"。

## 仍然是隐式的 token（本次记录，未来补为代码 token）

1. **同心圆角**：补全的行圆角已与 `panelRadius − padding` 对齐（测试断言）；搜索、属性面板仍各自写数；
2. **边缘夹紧与放置策略**：左沿对齐、先变矮、最小面板例外都写在 `inline.Bounds` 里，仍是局部实现；其他悬浮面板没有接进来，`minPanelHeight`、提示行丢弃也还只是 picker 的数；
3. **阴影阶梯**：两档值仍写在各面板里，没有 `theme.Lift` / `theme.Shadow`；
4. **picker 行高**（大 56 / 小 40 / 单行 32）：大尺寸在 `search/workspace/surface.go`，小尺寸在 `blocks/inline/suggestions.go`，仍是两份数；
5. ~~键位提示与 keycap 没有组件~~：`internal/ui/widgets/keycap` 已建立（20 高、r4、10.5/600），搜索面板底栏也改用它；但底栏行高（搜索 40 / 补全 28）仍各自写；
6. **动作行高度**（44）与分隔线间距，属性面板、搜索面板、backlinks 各自写数；
7. **指示物 rank**（24 / r6 / 14@2.0）：picker 与 block action 是同一个数，但没有共享 token；picker 先写在自己的 metrics 里；
8. **窗口夹紧内距**：`WindowEdgeInset + 4` 里的画布内距 4 是 shell 的 `CanvasInset`，没有共享；面板各自拼。

## 家族里还有的元素（补全分析时补上的）

1. **动作行 / action row**：44 DIP + 上方一条发丝线。搜索面板（`在侧栏打开`）、backlinks（`打开`）、属性面板（无）各自写数，应成为一个元素。
2. **空状态**：picker 没有候选时**不消失**。消失会让人以为快捷键坏了。小 picker 给一行 `Create "query"`（§24c：这是动作，用文字），大 picker 给一段说明 + 计数为 0。
3. **计数与分组**：大 picker 有 `6 条结果`；小 picker 省略表头，但**末尾应有"还有更多"的暗示**（例如滚动才出现的截断、或末行淡出），不能什么都不说。
4. **首行/末行的端点**：列表首行与容器内沿的距离 = padding；滚动时**首行不得被切半**（要么渐隐，要么吸附）。
5. **锚点关系**：picker 已按 §24i/§24j/§24l 落地（token 左沿、行框外侧 4 DIP、翻转、先变矮再滚动、窗口夹紧、最小面板才越出窗口）；link preview、菜单仍各自手写。
6. **同族互斥**：两个 picker 不应同时可见（`[[` 补全时打开搜索）。需要"谁占这一层"的规则。
