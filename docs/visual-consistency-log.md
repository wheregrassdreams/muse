## 2026-12-06 · 拖拽落区 overlay:虚线框 named the zone,盒 = zone 整盒(`lab/inset-scale`,dnd + tabs + sidebar)

- **发现(实验轮,用户过目后转正)**:note 拖拽时落区只有局部提示(strip 的空隙、树行的插入线),读者看不到"整个可落的区域";文件夹行旧有的实线 1px 内落边框与任何新反馈都会叠成双框。
- **改**:新 `dnd.DropOverlay`(唯一 body):7% 单色填充 + 40% 虚线描边(1.5,`Painter.StrokeDashed`),明暗自适应、不占 accent。规则入设计文档(`docs/drag-and-drop.md` "The zone paints its own shape"):**overlay 盒 = zone 整盒含 padding**——zone 的 padding 是 overlay 的内气,描边落在留白,永不压内容(初版画在内容盒边缘、描边压着第一颗药丸的边,被用户指出"吃 tab 栏的内边距"后定为这条)。应用:tab 栏(bar 整盒、r16;重排序拖拽不受影响)、侧栏文件夹行(行 wash 形状、r12,**替换**实线边框;行缘 2px 插入线保留)。数字升为 token:`theme.DropZoneFillAlpha/LineAlpha/LineWidth`。
- **证据**:`go build ./...` + stylelab + vet 干净;用户实测两处效果后拍板保留(按新规则未跑测试)。
- **留下**:strip 处 overlay 的 7% 填充被 50% hover 洗色基本吃掉,虚线是主体——若定稿嫌重复,洗色应让位(待用户判断);文件夹行 overlay 出现在一切 inside 落点上(folder-into-folder 同款),未区分 kind。
- **下一轮**:trash 等新落区直接套 `DropOverlay`;若洗色让位,归入同一轮调参。

## 2026-12-06 · 收藏首页头部:删掉重复的「+」,标题归入文档 H1,卡片圆角归队(`lab/inset-scale`,vaulthome + previewcard)

- **发现(用户圈点,对照全家族取证)**:① 标题旁的「+」是全 app 页面 chrome 里唯一 accent 填充的常驻按钮——accent 填充的合法角色只有模态决策 CTA(agent 批准钮)与语义选中态(任务勾选框);且 brand 行**已经**钉着一个加号(`sidebar/view.go`,行尾、带菜单角、发同一个 `NewNote`),同一个动词在同一个视口出现两次。② 标题 `30/650` 手打:数值≈文档 H1(16×1.85=29.6)但权重低一档,与卡片里真正的 H1 构成两套标题系统——而本 app 的教义是"笔记从自己的 H1 开始"。③ 卡片 = `previewcard.GridSurface` r14(手调),比家族的 `theme.CardRadius` 12 大一号;ghost 网格还私有一份 `cardRadius=14`。
- **改(用户三项拍板)**:头部「+」**删除**,新建入口收敛到 brand 行加号 + 空态链接;标题改为 `markdownui.HeadingSize(1,16)/HeadingWeight(1)/HeadingLineHeight(1)`——页面成为"又一份文档",与卡片 H1 同源;`GridSurface.Radius → theme.CardRadius`,ghost 用同一 token,私有 `cardRadius` 退场。
- **留下**:gridGap 16 / 页边 24 / 列表行 Gap 8 仍未具名(Tier 3);previewcard 内图 r6 与内容裁剪尚未对 `ConcentricRadius` 做同心核对(Tier 3);模式切换的选中底色仍是 `SidebarSelected`(家族选中语言,正确),其 hover 场是 `SurfaceHover`。
- **下一轮**:Tier 3 审计把间距/页边距具名;previewcard 卡内图圆角做同心核对;`TestGridCardAndLinkPreviewShareTheirCard` 的 parity 红与本次无关(HEAD 同红)。

## 2026-12-06 · 补全面板第三轮：不遮输入行、左沿对齐、指针与键盘归属（`lab/picker-anchor`，基于 `c5d6b690`）

- **发现（用户实测）**：① 截图里底栏压在正在输入的 `[[` 那一行上——上一轮"两侧都放不下就滑到锚点上、只保一半"把例外用在了最常见的场景；② §24l 要求左沿对齐 token，面板却仍以 token 居中；③ 指针停在某行时，键盘 ↑↓ 之后的下一帧会被这一行的悬停抢回选中。
- **改**：放置改成"**先变矮再遮挡**"：`height = min(full, 该侧空间)`，若已低于自然高度再取 `min(height, bare)`，行在面板里滚动；封顶时**丢弃底部提示行**（`hintVisible`，自然高度才保留），面板也缩到只包住行（`bare`），不留提示行的空位。水平 `x = clamp(token.X, 窗口左, 窗口右 − 宽)`：不再居中，靠右时被夹住而不是跳到另一侧。锚点从 token 扩成 **token + line**（line = `lineEdges` 两端 caret 盒的并集），面板永远不会与正在输入的那一行相交；只有连"内距 + 一行"（`minPanelHeight` 54）都放不下时，面板才越过窗口远边、由窗口裁掉。输入侧新增 `pointerClaims`：键按停权、指针移动恢复、静止悬停惰性；`Replace` 保留该状态，`ActionPointerMoved` 由行/面板的 `InputPointerMove` 发出。
- **证据**：`TestBoundsStayOutsideTheLine`（顶/底/页中/下移一行都不与 line 相交）、`TestBoundsAlignTheLeadingEdgeWithTheToken`（左沿 ≤1 DIP，右沿夹到窗口）、`TestShortSpaceShrinksThePanelAndTheListScrolls`（高度被压、列表 MaxY>0、行像素仍是页面）、`TestNeitherSideFitsKeepsTheLineVisible`、`TestKeyboardSelectionSurvivesAStillPointer`。2× 双外观渲染：`short-page`/`tall-page`（触发行可见）、`bottom-edge`（底沿翻转并变矮）、`aligned-right`（左沿对齐且越出页面卡）、`spill`（到窗口右内沿才夹紧）。
- **留下**：line 取的是 caret 盒的并集（文字带），不是排版行框的 leading，所以"整行可见"严格说是"整行文字可见"；最小面板例外会让面板被窗口裁掉一截，可见部分可能只够内距（物理上限，按 §24l 选了保行）；`minPanelHeight`、提示行丢弃仍是 picker 自己的数，未成共享 token；大搜索面板仍未接入输入归属。
- **下一轮**：把"面板最小高度 / 提示行取舍"提成家族 token；line 用排版行框（`TextLine.Rect`）替换 caret 并集；把输入归属接进大搜索面板与菜单。
- **补记（`lab/picker-rows`，接在本条之后）**：封顶高度改为整行吸附（`snappedHeight`：`n = floor((space − fixed) / rowH)`，`height = fixed + n·rowH`），末行不再被切半、余量留给页面；`short-page` 现止于 `Design Notes` 的行边界（`TestCappedHeightEndsOnARowBoundary` / `TestCappedPanelRendersWholeRows` / `TestCappedPanelAboveKeepsTheNearestEdge`），连一行都放不下的退化情形保持原样。


## 2026-12-06 · 光标：动则实，静才眨（`lab/caret-still`）

- **发现**：眨眼只有一个固定时钟 `blinkStart`，只在按键盘、点击、表格/图片进入等十来处重置；**打字、平滑光标滑动、Vim 块滑行、滚动都不算"动"**，光标在旧相位上边动边闪。Vim 块光标只在进入图片的两个入口做了局部重置，输入法则另有一个 `compositionText()` 分支——三套判断，没有一条"静止"定义。
- **改**：一个 `caretStillSince` 时钟（`editor/caret_still.go`）。每帧 `observeCaret` 比较 **offset、文档坐标里的绘制矩形、视口滚动**；三者任一变化，或平滑光标 / Vim 退出滑行 / 输入法正在走，就把时钟拨到 `now`。静默不足 `CaretBlinkPeriod`（530ms）时 alpha 恒为 **1**，不做相位算术，下一帧排到"可能开始眨"的那一点；之后才进入原有 `CaretFadeOpacity`，`CursorFade` 仍只在两个眨边上渐隐。`blinkStart` 字段与全部写入删除；Vim 的两个局部重置随之消失；输入法由 `travelling` 走同一条路；编辑（`commit` 与表格事务）与真实 selection 变更各自复位。点击落在光标原 offset（同一个位置再选一次）**算一次新落点**，实心一个整周期；offset 变而矩形不变、矩形变而 offset 不变，都算动。新增测试按 16ms 采样：连续打字三个周期不透明、按键移动后整周期实心再眨、原地点击、Vim 滑行、平滑光标、滚动、减动效、失焦/回焦。减动效不取消静止时的闪。
- **留下**：表格边界光标与结构性行选择仍画自己的实心线，不经过这条时钟；`virtual_view` 的 `c.After` 与 painter 的 `p.After` 仍各排一次（同一条政策，最多多一帧）。这两个都不影响"动则实"的可见结果，但不是同一个入口。
- **下一轮**：把表格边界/行选择光标也接进 `caretStillSince`（若它们也要眨），或把 `CaretFadeOpacity` 的旧相位接口收成 `CaretOpacity` 之后退掉；再把两处排帧合成一个来源。

## 2026-12-06 · 滚轮属于最上层：一个 `wheelscope`，一个例外

- **发现**：§24k 的规则写下了，实现却散在各处——`previewcard` 自带 `consumeWheel`，只盖 viewport，滚动卡的 padding 与不滚动的浮动卡都会漏；picker 只盖自己的行；属性、搜索、backlinks 各自一份 handler；菜单靠在窗口上铺一层 backdrop 才碰巧吞掉；tooltip 根本收不到滚轮。根因在 toolkit 的滚轮路由：`ui/input.go:906` 的 `engine.scroll` 把滚轮交给指针下最上层的元素链，一条链取不到就继续交给它下面的 hit（`ui/input.go:928`）。
- **改**：新增 `framework/wheelscope`（`Claim` / `Take`）作为唯一策略：指针在表面内就由表面移动自己的 offset，到头即吞掉，绝不下传。`previewcard` 删掉 `consumeWheel` 与 viewport 上的 handler，改为在整张卡上 Claim（`Scroll.Floating` 管浮在页面上的卡，`Scroll.Enabled` 管自身可滚的卡）；inline picker 与既有 pointer handler 组合 `Take`；属性 sheet、搜索 pane、backlinks 弹窗、设置对话框、图标 picker popover、style-lab 面板全部 Claim；rail 的展开 pane 明确不 Claim，并在 `drawPanelList` 就地写下 §24k 的唯一例外（它展示页面自己的大纲，滚轮应继续到页面）。
- **测试**：卡片（内有可滚内容 → 卡片动、页面不动；无内容 → 两者都不动）、inline picker、图标 picker、搜索、backlinks、设置、rail（页面动，例外）。把 `Claim` 临时改成恒等后，卡片的 padding / 无内容两组与图标 picker 分别失败（页面被滚到 300 / 1494），策略是可证伪的。
- **留下**：菜单、popover、dialog 的边界在 toolkit 里（`ui.WheelScope`，fork 的 `83e5ab59`），而 `go.mod` 仍钉在 `v0.10.0-muse.4`：发布版里菜单仍会把滚轮透给页面，app 侧无接口可接管。tooltip 由 toolkit 用 `IgnoreInput(true)` 构建（`ui/tooltip.go:86`），指针穿过它，也不可 Claim。linkpreview 的 1 DIP 外框在卡片之外，未 Claim。
- **下一轮**：把 fork 的 `muse/v0.10.0` 发成 `muse.5` 并提升 `go.mod`，app 的 `Claim` 即可退化为 `WheelScope(true)`；在 toolkit 里给 tooltip 一个只吞滚轮的边界（指针仍穿过）。
## 2026-12-06 · 补全面板第二轮：行解剖、锚点、窗口边界（已合 `be9b56c6`）

- **发现（用户实测）**：① 行内三样东西挤在一起——`rowPadX 9`（不在 4 格上）、图标槽 18 装 14 字形、**没有 Gap**，于是"间距"只是槽居中的 2 DIP 余数；② 图标是裸字形，而全站行的前导标记都坐在**槽**上；③ 面板**盖住了正在输入的 `[[`**（与 link preview card 同一个病）；④ 面板被夹在页面矩形里，而右侧整块侧栏是空的。
- **改**：行内距 8、指示物 **24×24 r6 的 `theme.Slot` 槽**、显式 gap 8（文字起点 = 8+24+8 = 40）、图标 14@2.0 安静墨；图片行在同一个槽里放缩略图；锚点改成 **token 的并集**（`[[` + 已输入），每帧重算；面板**不与锚点相交**（4 DIP 外侧、下方优先、放不下翻上方）；夹紧边界改为**窗口**，允许越出页面、压在侧栏上。
- **留下**：指示物的 24/r6 与块动作的 24/r6 是**两个各自命名的 token**，未共享；`CanvasInset` 未共享；"矮窗口里 8 行同时溢出且不遮挡锚点"在物理上不可能（§24i 的例外）。
- **下一轮**：把"指示物 rank（24/r6/14@2.0）"提升为全站 token，让块动作与 picker 行共用同一个常量。

# 视觉一致性日志 / The optimisation log

## 2026-12-06 · home 网格对称化 + tab 落点带退役旧提亮（用户反馈）

- **发现（用户实测）**：① home 卡片的列规则只优化了上桥——新列在卡片 ≥184 才加入（晚加入让现有带拉伸），但下桥还停在 150：从多列压回少列时，卡片要被压到 150 的瘦宽度才肯放掉一列，拉伸的美感只做了一半；② tab 条带对外来拖拽的"落点带"实验之外，还残留旧的**整条底色提亮**（`SurfaceHover` 半透明），两个指示叠在一个落点上；③ 拖动一个 tab 时落点带**亮一帧就取消**：守卫用的是本地的重排索引（`dragged`），而它依赖会话里已 Track 的搬运值——拖起第一帧 zone 先于 pill 构建，`over` 已真、`dragged` 仍为 -1。
- **改**：① 列规则对称化——列退出也用 join floor（184），只有 1↔2 的整幅边界仍用 150（两个方向同宽）；`gridColsFor` 的方向滞回随之失去存在理由（拖拽中的两次重排本来就由 200 ms 沉降挡住），退化为纯规则；新增 `TestGridWalkKeepsCardsInTheFloorBand` 把整条走查钉住。② 底色提亮退役，落点带是唯一指示。③ 守卫改为读**搬运值的来源**（`Carried.From != "tabs"`，新助手 `dnd.Over`），回家无指示；跨窗口的同族表面仍是搬家、照常欢迎。新纪律 **§24n「回家的拖拽不设欢迎」**。
- **留下**：vaulthome 两个既有失败（`TestCardSheetSizesArePinned` 438.85 vs 446.41、`TestGridCardAndLinkPreviewShareTheirCard` 丢 folder eyebrow）属于本轮在飞的卡片改动自己，未动；tab 包 6 个失败为合并前基线（在 `a7218725` 干净树上同样失败），与两轮改动无关。
- **下一轮**：在飞工作的卡片高度钉值与 eyebrow 回归收尾；§24n 有了实例，可以顺手把交接文档提过的 §24o（跨帧偏移必须带版本）也写掉。

---



追加式记录：每次对某个表面做视觉对齐，就在**上面（最新在上）**追加一条。
格式固定四段：**发现了什么 / 改了什么 / 留下了什么 / 下一轮**。
旧条目不改写。

---

## 2026-12-06 · tab 悬停预览改成页面的真快照（`42c629d4` 计划 → 本分支 `lab/tab-preview-snapshot`）

- **发现**：预览卡一直是**第二份页面**：自己 parse Markdown（`tabPreviewPageOf`）、自己按 700 DIP 列排版、自己定缩放下限（`tabPreviewScale`）、自己算图片目标宽度（`tabPreviewImageTargetWidth`），于是每种块都要为“缩小版”再实现一次，表格边框、图片框、行高、断行只要页面一改就漂移。真正的问题不是比例调不准，而是**卡里根本没有页面**。工具链侧：抓“页面已经画好的层”没有应用层 API（`ui.Cache` 只缓存层不给位图，`internal/gpu` 不可导入），但 `ui.Canvas`（渲染到纹理）+ `Painter.Transform`/`ui/rasterscale.go`（按显示尺寸栅格化文字）是现成的，编辑器自己的块拖拽 ghost 已经在用。
- **改**：走 A′+B——编辑器把 `paint` 里建帧的那段抽成 `buildPageFrame(..., preview)`（隐藏 caret、选区、搜索/vim 标记、折叠箭头、块把手、拖拽条），新增 `Editor.DrawPreview` / `PreviewWidth`，经 `surface.PreviewCommands` 端口暴露给 app；卡片在 `ui.Canvas` 里按 `k = canvasPixels / pageColumn` 把**页面自己的 `render.Frame`** 画一次，然后只画这张位图。快照键 =（tab、路径、revision、scroll、卡内尺寸、显示 scale、明暗、字体、页列宽），命中一张图、未命中重画；缓存上限 4 张（`tabPreviewSnapshots`，LRU），换 tab 再回来是命中；没有 pane 的 tab 用一份同一 editor 的 detached 页面，文件按 stat 变化才重读。删除旧迷你逻辑：`tabs_preview_page.go` 的 140 行（parse + `renderTabPreviewMiniature` + `tabPreviewScale` + `tabPreviewImageTargetWidth` + 固定列常量）、`stripFrontMatter` 及其 `strings` 导入 17 行、`tabs_preview_image_test.go` 22 行。卡的材质/发丝线/取景/弹入弹回/锚点全部不动。
- **留下**：快照是页面的**阅读列**，不是 pane 的外边距——卡宽固定、字号要可读，这是有意取舍。从未建过 pane 的 tab 用标准列的一份 detached 页面，pane 自己的窄宽未知。caret/选区/搜索高亮/滚动条/元数据行不在快照里（它们是编辑器外壳，不是页面内容）；资源还在加载时快照里是编辑器的占位。headless 软件渲染器上，首次快照那一帧 20–36 ms（其中 `DrawPreview` 1.6–6.3 ms，其余是新缩放下字形/纹理的首次栅格化），命中帧约 3–8 µs；真实 Metal 路径没在 CI 里量。`ui.Canvas` 的 `Draw` 在 headless 上是把整帧命令延后栅格化，所以“帧成本”与“capture 调用成本”不是一回事。
- **下一轮**：在真机 Metal 上量首次快照的掉帧；把图片 tab 的卡也收进同一套（现在仍是查看器的独立内容）；若 2× 快照的首帧仍超一帧，考虑开卡当帧先画占位、下一帧再 capture。

---



## 2026-12-06 · backlinks 重建在 picker 外壳上（`lab/picker-shell`，`6b4d8dba`…`27072839`）

- **发现**：backlinks 是独立弹窗——自己的宽高、自己的两栏、accent 填充的 `打开` 药丸、32 DIP 行、Markdown 渲染的摘录；旧 `PressedOutside` 在全窗 scrim 上永远不触发；弹层是"第三种弹窗"，与搜索/补全不是一个家族。
- **改**：抽出 `framework/components/picker`（header 44 / sections / 40 DIP 行 + 24/r6 槽 / keycap footer / 可选 320 预览列），backlinks 整个重建在它上面；一个选中值（键盘与悬停同一个）、60 ms 去抖、首帧即落选区；scrim 改为可点击（卡片 no-op），Escape 走 `OverlayShortcut`；窄窗 <720 丢预览列、行的说明带命中行、`打开` 移到 footer 右端。滚轮两个方向都证了：列表上的滚轮滚列表、预览上的滚轮滚预览，互不传导（§24k）。渲染 8 帧（双外观 × 双区/窄窗/空态/与搜索面板同框）在 `docs/images/backlinks-picker/`。
- **留下**：footer 32、引文字号/行高、预览内距、预览标题字号、动作 28/r6、分区间距、阴影透明度、scrim 0.32 还是局部常量不是 token；搜索面板仍在自己的 `surface.go` 数字上；失去 Markdown 渲染摘录（换成了纯文本引文）与 accent 色；`Row.Context` 窄窗下每帧每行读一次文档，未缓存。
- **下一轮**：搜索面板迁到同一外壳（家族才算成立）；token 统一审计一次定案。

---

## 2026-12-06 · 媒体页（`2c83526a` 计划 → `7842b1ce` / `f52e8e60` / `3b622de4`）

- **发现**：图片页仍是一套自建的“查看器页面”：缩放/平移/适应/全屏在页面上、属性面板选中图片就关闭、图片不是注册类型（`openWorkspacePane` 按路径猜测）；页面的元数据行在后台分栏里会借用当前焦点笔记的投影（截图里笔记页显示“媒体”）。图片页背景用 `t.Background` 而不是 `Paper`，元数据行到内容之间没有笔记的 12 DIP 间距。
- **改**：注册 `Media` 类型（`Surface/Icon/Previewable/Embeddable`；`IsMediaPath`/`TypeOfPath`；图片扩展从 binary 拒绝改为媒体面）。新增 `framework/pageshell`：`Frame`（页顶、在流头部、元数据高度）、`MetadataRow`、`Render`（Paper、chrome、内容、页顶固定的元数据行）。笔记页把元数据行挂到同一 `MetadataRow`，图片页整页挂 `Render`；页面不再有缩放/适应/全屏，图片点击走已有的 `openImagePreview`，右键复制保留。属性面板新增按类型的 `ProjectMediaViewModel`（文件、尺寸、格式、大小、创建、路径 + backlinks；无 tags/aliases/status、无编辑/新增/YAML），头部写“媒体”，选中图片不再关闭面板。overlay 的控制改为 28/r7、16 DIP 注册图标、2 DIP 间距、40 DIP 等宽读数、安静白色墨阶与缩放极限禁用；overlay 图片改为在窗口内居中（原先用 pane 宽度会在分栏/侧栏下偏移）。tab 模型带 `Type`，无缩略图时用 `wiki-image` 媒体标记。新增 2× 双外观渲染：并排、两侧属性、overlay。
- **留下**：overlay 的 0.88 半透明背景仍会透出下面页面自己的图片（第二份、不同缩放位置），读起来像两张图；overlay 还没有 over-media 材质 token。媒体文档没有标题/alt/caption 的模型（页面只有类型+图）。`Media` 的 `Name` 仍是英文，页面用 locale 的“媒体”，两处还没有同一个本地化来源。媒体类型目前只收图片，视频/音频未注册。属性行只读，不能给媒体加自定义字段。
- **下一轮**：给 overlay 背景定一个 token（不透明或模糊），让“仔细看”只有一张图；给媒体文档加 title/alt/caption 的模型与呈现；把类型显示名收进 registry/本地化；视频/音频作为 `Media` 的新扩展与 surface 变体。

---

## 2026-12-06 · 属性面板 + backlinks（已合 `1ed97c21` → `31f6e8fe`）

- **发现**：属性面板挂在窗口框外、卡中卡、`Pin/Hide` 是文字按钮、`Linked Notes` 居中、自造 pill；backlinks 是另一套弹窗。七项里五项与全站不同。
- **改**：右侧 sheet + `DressCard`、eyebrow + 32 DIP 行、24×24 图标动作（`reveal.Control`，hover 或 focus 时出现）、22/r6 chip、`QuietScroll`；backlinks 收成一张卡。
- **留下**：pinned 常显标记（已补）、动作带预留 52/116 DIP、标签裁剪不换行、无开合动画、无 resize、缺 tag/count/scrim/row token。
- **下一轮**：右栏作为"一种表面"正式定义（开关、多 pane 导航、与页面的缝合并为一个值）。

## 2026-12-06 · 图片查看器（已合 `45ea9734`）

- **发现**：属性行自绘（36 高、padding 12、r5 按钮）、页面顶低 54 DIP、控制条是 1 DIP 边框的"筹码"、字号图标、满亮度、无禁用态、`Fit to…` 有假省略号。
- **改**：复用笔记的 `RenderMetadataLine`、`pageTopInset` 共用、28/r7 无边框注册图标、安静墨阶梯、tnum 右对齐读数、缩放极限禁用、右沿对齐到 12 DIP 网格。
- **留下**：属性行缺 `Type` 前缀（已退回补）、图片页仍用 `t.Background` 而非 `Paper`。
- **下一轮**：补 Type 后与笔记页做同帧像素对照。

## 2026-12-06 · 补全面板（已合 `b858fc54`）

- **发现**：通用菜单的几何（r8 / 内距 5 / 行 r5 / 行高 30）、选中 16% accent、两个图标是手写路径且 1.8 描边、按类型着色（图片紫）、副标题是原始路径、`Home` 上挂 `Home.md`、无键位提示、无空状态、点空白会误接受、阴影比它所属的卡片还轻。
- **改**：卡片族 12 + padding 6 + 行 6（同心）、注册 `wiki-note`/`wiki-image`（stroke 2.0）走安静墨、选中改中性 `RowSelected`、副标题仅在同名冲突或标题≠文件名时出现且**中段省略**、抽出 `components/keycap` 并让搜索面板复用、`Create "query"` 空状态（真实创建笔记并插入 `[[stem]]`）、纯淡入 120ms、点空白不动作、`QuietScroll` 改为 `KeepScrollbars`（只有滚动时才出现）。
- **留下**：13/500 标题是家族里唯一的 500（搜索/轨道是 600）；面板边缘没有 overflow fade；`Padding 6`、`行高 40`、`行 r6`、`120ms` 都还没有 token。
- **下一轮（已确认要修）**：搜索面板的行圆角 **10 违反自己的同心规则**（16−10=6，应为 6）；搜索面板 hover 与选中是**两次绘制**，与家族"一个高亮"冲突；搜索面板仍是**两层阴影**而非阶梯里的单层 lift。

---

## 待办（尚未开始，按用户评审排期）

### Block 动作按钮不统一（2026-12-06 提出）

- **现状**：table 与图片用一套；代码块 / math / mermaid 各自另一套，而且**它们内部也不统一**。
- **另**：图片与 table 用**液态玻璃材质**，我们的体系里没有对应物——需要换成符合语言的方案。
- **另**：图片预览 overlay 的按钮（`−` `58%` `+`、适应、关闭）与刚修好的图片页控制条**又不是同一套**（截图里仍是带底片、圆角偏小的按钮）。
- **目标**：三种块类型（table / image / code）用同一套"块动作"语言；玻璃材质退场或成为被定义的材质；overlay 控制条复用图片页那套 28/r7 注册图标。
