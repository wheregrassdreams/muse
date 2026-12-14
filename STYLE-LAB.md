# Style lab（历史实验记录，已过时）

> **历史记录，已过时（2026-12-04 ~ 2026-12-07）。** 文中 `native/...` 路径、`ui/style-lab`
> 与 `lab/*` 分支是当时的工作树；代码已迁到 `internal/...`，可交互的样式实验工具现在是
> `tools/stylelab`。保留本记录是因为“被否掉的尝试与原因”仍有参考价值；当前视觉语义以
> `docs/visual-language.md` 为准，不要按文中的目录继续加代码。

- 分支 `ui/style-lab`，基于 `ui/redesign-20261128` @ `045b66d`（父仓库 2026-12-04 时点）。
- `go.work` 已指向 `muse-redesign/native/.mygo/deps` 的绝对路径，构建依赖与父仓库共享，不重复下载。
- 规则：**只改样式，不跑测试、不做视觉验收**。视觉由作者本人看。改完就汇报“改了什么、在哪个文件”。
- 规则：**每个视觉改动都要在下面记「意图」**——不是记改了什么，是记想达成什么看感。被 revert 的
  实验也要留在记录里，写清为什么退：同样的坑第二次踩到时，这段就是省钱的地方。

## 样式旋钮大概住哪

| 想调的东西 | 位置 |
| --- | --- |
| 重点色 / 明暗调色板 / 语义色（链接、选区、行内代码） | `native/theme/palette.go` |
| 界面底色、边框、悬浮、rail / sidebar / 面板的观感 | `native/theme/chrome.go` |
| 编辑器纸面与正文墨色 | `native/theme/editor.go` |
| Markdown 块级样式（标题、引用、代码块、表格…） | `native/theme/markdown.go` |
| 标题阶数 / 行高 / 字重 | `native/typography/typography.go` |
| 各表面的具体绘制常量（间距、圆角、透明度） | `native/app`、`native/nativeui` 里各 surface 的 `Render` |
| 已定的视觉语义与数字（先读再改，别推翻约定） | `docs/visual-language.md`、`docs/appearance.md`、`docs/markdown-style.md` |

## 实验记录

（每次探索往下追加：想法 → 改了哪些文件 → 想验证的视觉点 → 结论）

### 实验 1 — tabs（2026-12-04）

想法：tab strip 只留标签，不再有固定 Home 药丸；图标和关闭键退成"提示"而不是"标题"；关闭键的 hover 底色放大。

- `native/nativeui/tabs_ui.go`：`ShowHome: false`（Home 仍是 rail 目的地，只是不占 strip 首位）。
- `native/nativeui/workbench/features/tabs/view.go`
  - 笔记图标：未选中 `SidebarIconQuiet`，选中 `SidebarIcon`（原来选中是 `SidebarText`，和标题同亮）。
  - 关闭键：盒子 12 → 16（= hover 底色的尺寸，每 tab 因此宽 4px），`×` 10 → 11，圆角 4 → 6。
  - 关闭键墨色：静止 `SidebarIconQuiet`（原来是 `SidebarText`），自身 hover 时升到 `SidebarIcon`。
- `scripts/play.sh`：新增 `--windows` / `MUSE_PLAY_TARGET=windows`，bleve 交叉编译 `out/Muse.exe` 后 `open -n`；watch 循环照旧重启。

### 实验 2 — 关闭键靠右（2026-12-04）

图片里 × 离右缘明显比离上下远：上下是 `(32-16)/2=8`，右边是标签的 12。
新增 `tabPadEnd = (tabHeight-tabClose)/2`，只作用于 trailing 侧；`allocateTabs`
的宽度公式同步换成 `tabPadX + tabPadEnd`，药丸不会多出 4px 空档。

### 实验 3 — header 常驻浮条（2026-12-04）

原来的 `renderEditorHeaderOverlay` 只在悬停时出现，底下垫 paper + 1px 分割线，
正好把 graded blur 盖住；头部本身是"占位工具栏"：所有图标同一墨色，路径是一整串
被宽度硬截断的灰字，`vim Normal` 当普通文本排在旁边。

- `nativeui/view.go`：overlay 常驻、去掉填充与分割线、去掉 hover probe 与
  `editorHeaderHovered`；blur 成为唯一分隔。
- `nativeui/workbench/features/editor/surface/header.go`
  - `chromeInk`：控件静止墨色 0.58/0.55（原来是深色下 0.92 的近白）。
  - 路径改两段式：目录 `routeInk` 0.40/0.42，文件名 `nameInk` 0.76/0.70。
  - 键位标签收成 20px 胶囊（11px 字、radius 10、SurfaceHover 0.55）。
  - 操作组前加 4px 呼吸，禁用态降到 0.30。

### 实验 4 — header 只剩四个按钮（2026-12-04）

从最简形式重来：只保留 back/forward/info/more 与路径。键位胶囊、字数/状态、
未保存图标、图片预览图标全部撤掉 —— 那些是页面的信息，不是 chrome。

- 内边距改成与 tab strip 同一节奏：左右各 10，右侧再加 `TitleBar.Right`
  （Windows 标题栏按钮的预留，不是 margin）；删掉原来 `max(30, bar.Left+38-panelW)`
  魔法 spacer。

### 实验 5 — 去掉中间标题、右缘收紧（2026-12-04）

右侧空隙不是盒子模型问题：行确实撑满了，路径中心落在 285 = (10 + (708-148))/2，
说明空隙正好是 padding-right 148 = 10 + `TitleBar.Right`(138)。138 是 Windows
标题栏按钮的预留（DWM 绘制，客户端截图里看不到）。按作者要求先去掉，只留 10。
中间路径一并撤掉，两簇按钮各占一端。

### 实验 6 — chrome 网格统一到 12（2026-12-04）

量下来三套数：tab 药丸离卡片 ≈6、header 控件 ≈9、正文 ≈41。正文是居中阅读栏的
边距，不该拿来对；真正对不上的是 tab 行和 header 行。
- `tabs/view.go`：`barPadding` 8 → 12。
- `header.go`：新增 `chromeInset = 12`，左右一致（左侧另加 `bar.Left`）。
选 12 而不是 8，是因为卡片圆角 14：8 会让控件的 hover 底色切进圆弧。

### 实验 7 — 右侧按钮降墨（2026-12-04）

info/more 用 `actionInk`：深色 0.46 / 浅色 0.44，比导航的 0.58 低一档 —— 圆环和
三个点比 chevron 的细笔画像素多，同 alpha 下会显得更重。禁用态统一收进
`headerButton`：乘以 0.28（nav 禁用实际落到 ≈0.17，action ≈0.13），形状还在、
亮度掉下去，不额外加第二个提示。
### 实验 12 — sidebar 顶栏去掉铭牌（2026-12-04）

紫色方块 + 首字母 + 14/600 的名字，是 to-B SaaS 的产品标；但 vault 是一个"地方"。
- `logo()` 改成文件夹字形（15px，`SidebarIconQuiet`），名称 13/500。
- 右侧三个按钮收成两个：搜索 + **加号**（原来是"新建"分体按钮 + 下拉）。
  新建文件夹移进 vault 菜单 —— 一个行里只剩一个菜单记号（`chevrons-up-down`，
  12px，安静墨色）。
- 四个图标的墨色统一到 `SidebarIconQuiet`。

### 实验 13 — 三个记号改用 Iconoir（2026-12-04）

vault 行不再借 catalog 的图标，改用 Iconoir（MIT, © 2021 Luca Burgio）：
repository（vault 记号）、search、edit（新建）。同样是 24 viewBox / 1.5 描边，
但笔法不同：repository 是一个带书签的"架子"，比 folder 更像"一个存放记录的地方"。
这四个 id 故意放在 icon set 开关之外 —— 它们是逐行挑的，切 Lucide/Solar 不该动它们。

“看起来小”其实不是尺寸：catalog 的图标是 stroke 2，Iconoir 自带 1.5；16px 下分别
是 1.33px 和 1.0px 的笔画，细一圈就显得小一号。把 Iconoir 这四张改到 2，vault 记号
15→16 和导航图标同尺寸。

### 实验 14 — 固定 chrome band 这条缝（2026-12-04）

sidebar 顶栏和编辑器 header 都在 44 高、且 tabs-outside 时都从标题带下沿开始，
于是缝对齐了 —— 但这是四个独立 `= 44` 碰出来的。
- `theme.ChromeBand = 44`：`titleBand`、`barHeight`、`brandRowHeight`、
  `editorHeaderH` 全部引用它，单边改不会再静默错位。
- `docs/visual-language.md` §14 记录这条语义，并写明：tabs-inside 时缝会断开
  （卡片多一条 tab 行 + inset），sidebar 不跟着下移，这是布局差异不是漂移。

### 实验 15 — dev 间距网格（2026-12-04）

Style Lab 新增 `Guides: Off / On`。打开后在主窗口上叠一层：
- 4 DIP 细线、16 DIP 主线（深色 0.05/0.11，浅色 0.045/0.10）
- chrome band 的两条边（44 / 88）用更重的线标出

只用于**审计**——看现有数字哪些不在格上（7/10/14 圆角、13px 字号、26/28/30 高度都会
显形），不是拿来把所有值往 4 的倍数上凑。精确到单个元素用 F12 的 inspector 更好。

### 实验 16 — 控件圆角统一到 7（2026-12-04）

tab strip 的 nav/plus/info/more 与文档 header 的按钮原来都是 6，sidebar 的操作按钮和
行是 7 —— 同一"控件"类里差 1px。统一取 7。胶囊 14、面 10、圆 8（关闭键）保持不动：
圆角表达的是物体类别，跨类对齐会毁掉语义。

### 实验 17 — 网格加三条 padding 线（2026-12-04）

只在两条 band 的高度内（y 0..88）画，而且是三条**不同原点**的列：
sidebar `10+8=18`、tab strip `panel+12`、header `panel+8+12=panel+20`。
画出来就能看到三者不重合——这不是错，是三个容器的内边距。

### 实验 18 — 网格坐标修正 + fontlab 面板退休（2026-12-04）

- 三条 padding 线原来用 `a.panelW`（只在开关面板时刷新的缓存），侧栏被拖动后仍是默认
  156，于是线画到 168/176 去了。改用 `a.panelWidth`（拖动会更新），真值 228 → 240/248。
- fontlab 的独立窗口和 `View → Font Lab` 撤掉：它的四行早已注册进 Style Lab 面板，
  两个入口是同一个职责。`build-fontlab.sh` 改为同时挂 `fontlab,stylelab`。


### 实验 19 — 两条内容列并成一条（2026-12-04）

实测（像素扫描）：三条 padding 线在 18 / 228 / 236；`panelWidth=216`，卡片左缘 224。
228 = panel+12（strip 以画布为原点），236 = panel+8+12（header 以卡片为原点）。
差的 8 就是画布内边距：strip 悬在卡片外，却没算卡片那 8。
- `app_layout.go` 的 tabs-outside 分支：`trafficInset+4` → `trafficInset+CanvasInset+4`，
  首药丸移到 236，和 header 首控件同列。
- 指南针的 strip 列同步改成 `panel+8+12`，两条线重合成一条。

### 实验 20 — 内容上下沿也进网格（2026-12-04）

两道 44 的 band 内容高度不同：tab 药丸 32（6/6），vault 药丸与 header 按钮 26（9/9）。
先把内容上下沿画成四根通栏线（6/38/53/79），问题立刻显形：同一道带子里密度不同。

### 实验 21 — 内容线改成边缘刻度（2026-12-04）

6/38/53/79 不在 4px 格点上，用网格的灰阶画出来像"半格线"，眼睛当噪音忽略。
改成两端 18px 的短刻度，用 band 的灰度——格子是格子，被测的东西是被测的东西。

### 实验 22 — 刻度再改回通栏（2026-12-04）

短刻度只回答"内容从哪开始"，不回答"这条线是否横贯窗口"。改回通栏，并给四类线分档：
4px 0.05、16px 0.10、内容 0.17、band 边 0.26（深色数值）。

### 实验 23 — chrome band 内容拉到 28（2026-12-04）

26 比它统辖的列表行（28）矮一档。vault 药丸与 header 按钮 26→28，留白变 8/8，
与行内 8 一致。tab 药丸保持 32：它是"面"，不是一行控件。

### 实验 24 — 标题带统一 44，红绿灯重算（2026-12-04）

意图：macOS 的带子是 `TabsHeight + CanvasInset = 52`，Windows 是 44，同一个窗口两个平台高度不同。
统一成 44，并把红绿灯从 `Y: 18` 改到 `Y: 16`（44 带高、12 DIP 按钮 → 中线 22）。
结论：留下。平台一致，且条带、侧栏顶行、折叠按钮共用一条 22 的中线。

### 实验 25 — 药丸从 32 抬到 36（2026-12-04）

意图：Dia 的 tab 药丸几乎吃掉整条带（≈0.85），我们的 32/44 = 0.73 显得"扁"。先试 38（0.86），
偏胖；回到 36（0.82），上下各留 4。
结论：留下 36。**但代价记在这里**：原设计 32 的 6 留白与卡片 8 的边距接近（6 vs 8，肉眼看等距），
抬到 36 后变成 4 vs 8，这条隐含的光学对齐被打破了（见实验 28）。

### 实验 26 — 条带数值全部落 4 DIP 格（2026-12-04）

意图：条带里同时存在 2（tabGap）、6（tabInnerGap）、12、14、32 这些数，guide 线穿过时半格偏移读不出。
改：`tabGap 2 → 4`、`tabInnerGap 6 → 8`、`tabHeight 38 → 36`（9 格）。`tabRadius 14` 保留，它是形状不是间距。
结论：留下。条带、卡片顶（44+8）现在都在格上。

### 实验 27 — 辅助线改两层：结构线 + 细网格（2026-12-04）

意图：原来只有一张 4/16 的坐标网格铺在内容上，太密、把文字盖住，而且**回答不了"这条边在不在格上"**。
改：
- **结构线**（默认开）：把窗口真实拥有的边注册进表，按分组上色——chrome（白）、page（蓝）、
  tabs（绿）、sidebar（橙）、content（紫）；容器画四角刻度，内容框画整框；共线去重。
- **细网格**（默认关）：原来的 4/16 mesh，只在找"哪个数不在格上"时开。
结论：留下。缺 Content 组：编辑器只暴露块的 `top/bottom`（编辑器坐标系），没有页面原点接口，
硬算等于猜——要接就得在编辑器里加一个 lab-only 的 `GuideBoxes() ([]Box, 原点)`。

### 实验 28 — 卡片四边收到 4：失败，已 revert（2026-12-04）

意图：药丸下沿到页面顶边是 4（药丸 36 在 44 带里），而页面到 canvas 的右/下是 8，想让两处"等距"。
改：`Padding(上 0, 右 8, 下 8, 左 8)` → 全 4，条带左内缩同步跟随。
**结论：revert（`7c0aa65`、`f5a5f6d`）。** 实看反而**没有统一感**，tab 那一格显得更宽。原因是
几何等距不等于光学等距：

1. tab 那一格里塞了两条边（条带下沿 1 + 卡片边框/阴影 1），肉眼把线宽算进间隙 → 看起来 ≈6；
2. tab 下方是**被围住的夹缝**，右/下是**沿窗口边的画框**；夹缝按"间隔"读、画框按"轮廓"读，同一个 4 两种读法；
3. 对比方向相反：上浅下深（高对比，缝跳出来）；卡片 vs 窗口底（低对比，缝沉下去）。

规律：**封闭的间隙要比开放的画框小，才会看起来相等**。原来的 6 vs 8 很可能就是这条规律的产物。
所以真要"统一"，不是把数字对齐，而是减掉内外的第二条线（边框/阴影），或让内外差值本身就是节奏。

### 实验 29 — 正文内缩 40 → 24（对齐 tab 图标）：已 revert（2026-12-04）

意图：`24 = barPadding 12 + tabPadX 12`，让正文第一行字与 tab 图标的左沿落在同一条竖线上（Dia 靠单一内缩达到类似效果）。
**结论：revert。** 行宽 +16、正文整体左移后，阅读栏与卡片的关系变松，且右侧滚动条槽未处理时左右不对称更明显。
要再做，应连带处理滚动条槽与 `MaxWidth 700`（43.75 格 → 696/704）。

### 实验 30 — 全局边距阶梯收敛（2026-12-04，分支 `lab/inset-scale`）

意图：把「边距」从一堆独立数字收成**一套层级**，让窗口、条带、侧栏、卡片、控件读起来是同一个系统，
而不是五处各自微调。规则见下，数字全部落在 4 DIP 格上，且只允许 4 / 8 / 12 / 16 / 24 五级。

| 角色 | 值 | 落在哪 |
| --- | --- | --- |
| Gutter（窗口→表面） | 8 | 卡片四边、面板四边 |
| Pad（表面→内容） | 8–12 | 侧栏内、卡片内 |
| Inset（chrome→首控件） | 12 | 条带首药丸、header 首按钮 |
| Gap（同级之间） | 4 | 药丸之间、侧栏行之间、图标↔文字 8 |
| Stack（区块之间） | 16–24 | 正文区块（**本轮未动**，见下） |

本轮实际改的（都是「半格」值，落在两档之间，读起来像意外）：

| 位置 | 旧 | 新 | 为什么 |
| --- | --- | --- | --- |
| `tabRadius` | 14 | **16** | 36 高的药丸，16 圆角 = 4 直边，接近胶囊又留在格上 |
| `hoverTabMinWidth` | 90 | **88** | 22 格 |
| `tabMaxWidth` | 180 | **176** | 44 格 |
| `hoverTabPadEnd` | 14 | **12** | 3 格 |
| `tabEdgeReach` | 10 | **12** | 3 格 |
| `rowIndent` | 14 | **16** | 树的一级缩进 = 4 格 |
| `rowRadius` | 7 | **8** | 2 格 |
| 侧栏行间距 | 1 | **4** | 1 是「线」，4 才是「间距」 |
| 卡片圆角 | 10 | **12** | 3 格 |
| 阅读栏 | 700 | **696** | 174 格 |

**本轮故意没动**（要单独一轮，影响面大）：
- **Stack（正文区块间距 16/24）**：散在 typography 与编辑器块间距里，改动会重排所有文档的节奏；
- **滚动条槽**：还没查是否预留，先不叠加变量；
- **Air（阅读栏两侧）下限 24**：要加钳制逻辑，等栏宽策略定了再说。

判据：这一轮**不该**改变任何元素的相对顺序或信息密度，只改变「边到边的距离」——如果看下来密度变了，
说明有地方把 Padding 当成了尺寸。

### 实验 31 — 非当前行的文字降一档（2026-12-04）

意图：侧栏每一行的标题都用 `SidebarText`，于是「一行亮、二十行同样亮」，只有底色在区分选中。
新增 `SidebarTextQuiet`（深色：白 80% ≈ `#d2d2d2`；浅色：黑 74% ≈ `#3c3c3c`），未选中的行用它，
选中的行仍用 `SidebarText`。

对比度核对（相对画布 `#1e1e1e` / `#e5e5e5`）：

| | 之前 | 之后 |
| --- | --- | --- |
| 深色未选中 | `#ededed` ≈ 14:1 | `#d2d2d2` ≈ **11:1** |
| 浅色未选中 | `#262626` ≈ 12:1 | `#3c3c3c` ≈ **10:1** |
| 选中行 | 不变 | 不变（仍是 `SidebarText`） |

两档都远高于 4.5:1 的正文下限，所以**降的是层级，不是可读性**。图标仍走 `SidebarIcon` / `Quiet`，
与文字形成「图标略暗、文字略亮」的既有关系。

### 实验 32 — 窗口边缘补偿（2 DIP）推广到上沿（2026-12-04）

意图：四个边里只有上沿还贴着窗口（0），左右下都是 4 + 2 = 6。给条带加同样的 2 DIP 上补偿，
窗口看起来才是「一圈等距的框」，而不是「上贴下浮」。

实现：条带 `top = WindowEdgeInset`，高度 `44 + 2 = 46`，药丸仍在带内居中（相对卡片的 4 不变）。
连带：红绿灯 `Y 16 → 18`（44 带 + 起点 2 → 中线 24，按钮 12 高）；guide 的 band 两条线
`0 / 44` → `2 / 46`。

**待观察**：46 不在 4 网格上（11.5 格）。若观感成立，下一步把条带收到 48（12 格），
药丸 36 仍在中间留 6/6，那时药丸→卡片的 4 会变成… 需要重算——所以这一步先不做，等确认上沿 2 是否对。

### 实验 33 — 侧栏行：32 高、间隙 0（2026-12-04）

意图：hover 底色只有 28 高、间隙 4，读起来是「细条 + 空格」，不是一个容器。改成 **32 高 + 间隙 0**：
容器变成「块」，hover 与选中从「描一条线」变成「点亮一块面」。

| | 之前 | 现在 |
| --- | --- | --- |
| 行高（填充） | 28 | **32**（8 格） |
| 行间距 | 4 | **0** |
| 行节距 | 32 | **32**（不变） |

节距没变，所以**密度不变**；变的是「填充占满节距」——容器之间不再有空气，只有填充的分界。
连带：`rowHeight` 从阶梯外的 28 回到 8 格；与 tab 药丸 36、band 44 连成 32 / 36 / 44。

**待观察**：没有间隙时，选中块与相邻块会直接相接，靠圆角 8 制造分界；若显得糊，可给圆角回到 6
或把相邻块的 hover 底色透明度降低。

### 实验 34 — 侧栏字号整体降一档（2026-12-04）

意图：侧栏的行文本 13 / 12.5 比编辑器正文 12.5 **还大**，导航读起来比内容还重，层级是反的。
整体降一档：品牌行与导航 13 → **12**，树行 12.5 → **12**，计数与分组眉标 10.5 → **10**，字重不变。

判据：**导航必须比正文轻**。正文 12.5，侧栏 12，层级正过来；行高仍 32，文字上下空气 9.5 → 10。
CJK 在 2x 下的实用下限是 12（11 会糊），所以这是能降的最大一步；数字 10 是拉丁字符，仍清晰。

### 实验 35 — 字号收回 12.5，层级改由字重承担（2026-12-04）

实验 34 把行文本降到 12，实看偏小。根因是**字号和亮度同时降**（12 + 80% 灰），两个削弱叠在一起。
改：行文本回 **12.5（= 正文）**，未选中字重 **500 → 450**、选中保持 500，计数/眉标回 10.5。
判据：「导航比正文轻」由**字重与亮度**承担，不再靠字号小一号。

### 实验 36 — 侧栏行圆角 8 → 12（2026-12-04）

行块 32 高、间隙 0 之后，靠圆角分界。12 留 8 DIP 直边：仍读作「块」而不滑向胶囊（16 就是纯胶囊）。

### 实验 37 — 行与动作的墨色阶梯（2026-12-04）

| 角色 | 深色墨色 | 用途 |
| --- | --- | --- |
| 行内图标（未选中） | 白 54% | 收件箱/文件夹/笔记 |
| **头部动作** | 白 **70%**（`SidebarActionIcon`） | 搜索、新建、AI |
| 选中行图标 | 白 74%（`SidebarIconActive`） | 当前行 |
| 静默 | 白 52% | chevron、计数 |
| 选中行文字 | `#ffffff` | 当前行标题 |
| 未选中文字 | 白 80%（`SidebarTextQuiet`） | 其余行 |

判据：**「行内的标记」标的是一个东西，「动作」是能做的事**——两者同重时，头部会读成两条额外的列表行。

### 实验 38 — 图标集：Lucide 与 Solar 双轨（2026-12-04）

做法：侧栏只认 **id**（`icons.Search()` → `search`），`solar.go` 的 `solarIcons` 表把 id 映到 Solar 素材，
面板 `Icons → Lucide/Solar` 切换。**Solar 素材全部在 lab-only 表里**，发布包不携带。

按 id 映射的：`library`(vault) → Solar **library-bold**；`clock`(最近) → **history-linear**；
`search` → **magnifier-linear**（连续手柄，不用断开式）；`square-pen`(新建) → **document-add-linear**；
`inbox` → **inbox-linear**；`files`(全部笔记) → **notes-minimalistic**；`pencil` → pen-new-square。

权重现状（**故意的混搭，待收敛**）：vault 用 bold（唯一该有重量的标记），其余 linear 1.5，Lucide 侧仍是 2.0。
Solar 官方不提供可变线宽；若要更粗，只能换风格（Bold/BoldDuotone）或在解析时重写 `stroke-width`（与 Lucide 的 `Fine()` 同法）。

### 实验 39 — 侧栏行块左沿 4 → 8：已 revert（2026-12-04）

想让行块左沿与卡片左沿重合，实看「整体变散」——行块与窗口边缘的 4 DIP 是侧栏自己的节奏，与卡片无关。
revert 后保留「顶部 2 DIP 补偿」（见实验 32），只回退左边。

### 实验 40 — 卡片四边 4：已 revert（2026-12-04）

见实验 28 的光学分析；随后用**「4 边距 + 2 窗口边缘补偿 = 6」**代替（`CanvasInset 4` + `WindowEdgeInset 2`），
让 6 这个数有解释，而不是半格。侧栏行块左沿吃同一个补偿（`theme.WindowEdgeInset` 共享常量）。

### 实验 41 — tab 标题的溶解：多次尝试后整体撤回（2026-12-04）

目标：标题过长时**逐渐溶解**而不是以「…」结尾；短标题不受影响；hover 关闭键浮在末尾时也要溶解。

失败链（每条都已 revert，最终 `6dfcad2` 回到实验前状态）：
1. 只删 `.Ellipsis("…")` 无效——toolkit 的 `Ellipsis("")` **等于默认的「…」**；
2. 改成零宽空格后，溶解**无条件**套在每个标题上，`Home` 的尾巴被吃掉；
3. 收成「只在不 fit 时溶解」，却漏了 hover 关闭键那条；
4. 之后的宽度调整改的是**遮罩宽度**，真正控制截断的是 content 行的 `Padding(0, tabPadEndFor(), 0, tabPadX)`——改了遮罩看起来「一直没变」。

结论（下次动手前必读）：**截断点、遮罩宽、行内边距三处共同决定「文字到哪结束」**；必须先把这四个数（药丸宽/行内边距/图标+间距/关闭槽/文字测量宽）统一成一个函数，再谈溶解。

### 实验 42 — 红绿灯居中 + SDK 戳（2026-12-05）

发现：AppKit 按**二进制链接的 SDK**决定窗口 chrome。我们用 CommandLineTools（SDK 15.1）构建，
所以拿到的是 Tahoe 之前的平面圆点；系统本身是 **macOS 27.0.1**，Terminal/Finder 是 sdk 27。

两处改动：
1. `scripts/common.sh` 的 `muse_sdk_stamp`：签名前用 `vtool -set-build-version ... <系统版本>` 改戳
   （只在 macOS ≥ 26 生效），于是 dev 构建直接拿到 Liquid Glass chrome，无需装 Xcode；
2. `mygo v0.10.0-muse.4` 新增 `TrafficLightCentreY`：按运行时的**按钮实际高度**居中，不再猜 Y 偏移；
   app 传 `2 + 44/2 = 24`（条带中轴）。

### 实验 43 — 辅助线：结构线与分组色（2026-12-04）

两层：**结构线**（默认开，5 组上色：chrome/page/tabs/sidebar/content，容器画角标、内容框画整框、共线去重）
+ **细网格**（默认关，4/16 mesh）。结构线读的是各表面**注册的真实矩形**（`stylelab.RegisterBox`），
不是按常量猜的线。缺 Content 组：编辑器只暴露块的 `top/bottom`（编辑器坐标系），没有页面原点接口。

### 实验 44 — 侧栏折叠按钮移到面板右沿（2026-12-04）

面板展开时从红绿灯旁（x=68）移到 `panelWidth − 26 − 12`，垂直按条带中轴（`WindowEdgeInset + TabsHeight/2 − 13`）；
收起时回到原固定 x（避开红绿灯）。理由：折叠是**面板自己的**动作，应留在面板上，而不是窗口角落。

## 里程碑 1 — 导航区基线（2026-12-05）

作者判定：**tabs 与 sidebar 的 brand + 导航区已经精致**，仅两个动作按钮的权重仍在调。以下数值视为基线，
后续改动若动到这里，请先读本节再看实验 24–44。

### 已定（不要再随手改）

| 区域 | 值 |
| --- | --- |
| 条带高 | **44** + 上沿 **2**（窗口边缘补偿）→ 内容 2..46 |
| 条带药丸 | 高 **36**、圆角 **16**、间距 **4**、左右内缩 12 |
| 「+」 | 与药丸同块（36、圆角 16），图标 `plus` 14，**不自绘** |
| 条带左内缩 | `trafficInset + CanvasInset`（与卡片左沿同列） |
| 红绿灯 | 以 **24**（条带中轴）居中，由 `mygo v0.10.0-muse.4` 的 `TrafficLightCentreY` 按实际高度计算 |
| 卡片外边距 | **4**（`CanvasInset`）+ **2**（`WindowEdgeInset`）= 6，四边一致 |
| 侧栏行块 | 高 **32**、间隙 **0**、圆角 **12**、左沿吃 2 补偿（= 6） |
| 侧栏文字 | **12.5**（= 正文），未选中字重 **450**、选中 **500** |
| 行内图标 | 白 **54%**；选中行 **74%** |
| 动作按钮 | 白 **70%**（`SidebarActionIcon`）← 仍在调 |
| 选中行文字 | `#ffffff` / 浅色 `#0f0f0f` |
| 未选中文字 | 白 80%（`SidebarTextQuiet`） |
| 行/选中底色 | 选中白 **4.2%**、hover 白 **3.2%**（单一 alpha，直接与通透背景混合） |
| 图标集 | Lucide（默认）与 Solar 双轨，按 id 切换；Solar 在 lab-only 表里 |
| 构建 | mac 上 dev 构建自动把 SDK 戳改成系统版本（`muse_sdk_stamp`） |

### 已知未完成（瑕不掩瑜，按优先级）

1. **两个动作按钮的权重**：现在靠墨色 70% 区分；备选是给 Solar 加 `stroke-width 1.7` 变体，改用**粗细**区分。
2. **tab 标题的溶解**：已全部 revert，长标题仍以「…」结尾。重做前必须先统一五个宽度（见实验 41）。
3. **正文区块间距（Stack 16/24）**：尚未做，是下一个「全局可感」的层级。
4. **Content 组的辅助线**：缺编辑器页面原点接口。
5. **滚动条槽**：是否预留未查；右缝会与它叠加。
6. **图标线宽混搭**：Solar linear 1.5 / Solar bold / Lucide 2.0 三种权重并存，按需收敛。

回退到此基线：`git checkout lab/inset-scale-milestone-1` 或 `git reset --hard milestone-1`。

### 实验 45 — Dia 风格的「玻璃」选中标签（2026-12-05）

作者反馈：「质感一下就上来了」。两套样式并存，面板 `Tab style：Solid | Glass` 切换，持久化。

| | Solid（出厂） | **Glass（Dia 风格）** |
| --- | --- | --- |
| 选中底色 | 不透明 `Paper` | **半透明洗**：深色白 10% / 浅色黑 5% |
| 边界 | 靠「面」的对比，无额外边 | **1 DIP 发丝边** 白 6% / 黑 4% |
| 浮起 | 无 | **柔和投影** `(0,2,10,-2)` 黑 30% / 7% |
| 未选中标题 | `SidebarIcon`（白 54%） | **`SidebarTextQuiet`（白 80%）** |
| 未选中图标 | `SidebarIconQuiet`（白 52%） | **`TabIconQuiet`（白 60%）** |

判据（这一轮学到的）：

1. **玻璃靠自己的边界标记，不靠别人的暗**。实心样式里未选中可以压到 54%，因为选中的是一张「纸」；
   换成玻璃后同样的 54% 会读成「禁用」，所以未选中整体提一档，选中仍靠那块玻璃立出来。
2. **软边界 = 宽而弱的影 + 几乎不着墨的边**。边线从 10% 降到 6% 以下就不再被读成「描边」；
   影从 `blur 3 / 45%` 改成 `blur 10 / 30% + spread -2`，从「一道硬边」变成「一片淡晕」。

**未采用**：给选中标题加粗来拉开差距（会伤害文字节奏）；把玻璃做成模糊材质（lab 里没有 backdrop blur 的接口）。

### 实验 46 — Joined tab 真正接到页面上（2026-12-05）

意图：选中的 tab 不是「bar 上的一张纸」，而是**页面本身长出来的一角**：纸面一直落到 card 的第一颗
像素，接缝处没有 bar 的颜色、没有 card 的 1 DIP 描边、没有投影横线；两侧底角是 Chrome/Dia 那种
4 DIP 的**外扩裙边**：paper 在 page line 向外铺出 r，bar 留下一条凹进来的 cove。tab 的直边仍等于
pill，只有最后 r 的高度外扩。布局一律不动。

**先量原因，再改**。在 2x 下把 strip+card 顶部渲染出来，从药丸下沿逐行取 RGB：

| y (DIP) | HEAD 实际 | 应该 |
| --- | --- | --- |
| 42.0–45.5 | `#e4e4e4`（canvas，带 card 投影） | `#fbfbfb`（paper） |
| 46.0–46.5 | `#eeeeee`（card 的 1 DIP 描边） | `#fbfbfb` |
| 47.0– | `#fbfbfb` | `#fbfbfb` |

原因不是 padding：`ActiveRect` 是 `ViewModel` 里的值字段，而 `Render`/`stripPills`/`tabView` 全都按值
传递，`tabView` 里的 `model.ActiveRect = b.Bounds()` 只写进副本；`stripPills` 读到的永远是零矩形，
`active.W > 0` 不成立，**桥从来没画过**。调试打印证实每一帧都是 `active={X:0 Y:0 W:0 H:0}`。
纵使把它填对，桥画在 bar 里也仍会被后画的 card 描边和阴影盖住——bar 是 card 的前一个兄弟。

第一版把桥画在 window overlay 里；它能盖住描边，但形状画反了：纸面在页面上沿鼓出一个 4 DIP 的圆包，
bar 在它外面，正是用户说的「paper 鼓进 bar」。第二版又把纸铺成 4 DIP 方块，底边整段外扩、有
台阶，成了蘑菇；最终改为**一条闭合 path，只在最后 r 做圆弧外扩**，直边始终等于 pill 宽。

**接缝属于 editor 自己的背景，不属于 overlay。**

- `tabs.Join`（`view.go`）：view 画 strip 时把选中药丸的 `Pill`、裁剪 `Clip`、viewport `Room`、按下
  内缩和 paper/bar 颜色写进 host 的 `Join`。它只交接几何，不画。
- `App` 的 `tabJoin` 每帧清空；`nativeui/view.go` 把 `DrawEditorJoin` 端口接到 `tabJoin.Paint`。
- shell：card 在 `DressCard` 之后、`card.Children` 之前调用端口；`Join.Paint` 把 `draw` 挂到
  surface 的 `Draw`（背景/描边之后、children 之前）。flush strip 的 paper column 同样。
- card 自己不再 `Clip()`：有 border 的 clip 元素会在 children 之后补画描边，正好压在 join 上。
  内层加一个 `.Fill().Clip().Radius(12 - CardBorderWidth)` 的内容盒，保持原来的圆角裁剪；
  card 的描边因此在 join 之前画，join 能盖住 tab 下那一小段，content 被内层裁在里面。

**几何（左边；右边镜像。`L` 是 tab 的左沿，`P` 是页面第一颗像素）：**

- **一整条闭合 path**：tab 的直边仍是 `x = pill.X..X+W`，从 `pillBottom` 一直到 `P-r`；最后 r 的
  高度里，paper 向两侧**外扩**到 `L-r`/`R+r`，在 page line 上底边是 `L-r..R+r`。外沿的弧圆心在
  `(L-r,P-r)`（右边 `(R+r,P-r)`），从 `(L,P-r)` 到 `(L-r,P)`，用四分之一圆控制点
  `k=0.5522847498`。`FillPath` 只填一次 paper；没有 bridge rect、方块或圆片。
- **bar 是凹的**：paper 外扩后，bar 留在 `P` 以上、flare 的外侧；它的边界就是那条弧。bar 不是
  paper 的脚，而是 paper  flare 旁边被切进去的 cove，弧属于 bar。
- **path 从 pill 的底边开始，而不是顶边**：join 画在 pill 之后（editor surface 的背景里），从顶边
  开始会盖住 pill 自己的图标、标题和 1 DIP 描边。tab 的圆顶仍由 pill 自己画；join 的直边与 pill
  的直边同宽对齐。
- **不铺任何 bar 矩形**：cove 在 page line 以上，bar 本来就在那里画；整块 bar 矩形会在半透明的
  strip 上变成更实的两块补丁（用户在整窗里看到了），现在完全删掉。
- **顶部不再画第二段圆角**：Joined 的 pill 自己保留 **top border only**（`BorderWidth(1,0,0,0)`，
  `PaperBorder`、`CardBorderWidth`），它和填充来自同一层、同一个 `joinedTopRadius`，所以顶角是
  填充的 continuous corner，不会再出现 circle vs squircle 的 1.5 DIP 内切。join 的描边从
  `pill.Y+joinedTopRadius` 的**直边**开始，x 在 pill 边框的中心（`L+half`/`R-half`），向下的
  side → flare → page edge；两条 side stroke 和 pill 的顶边框在直边切点以同样的 cap/snapping
  相接，不再画顶角。
- **底部 flare 与 gap 解耦**：`tabJoinRadius=8`，`r=min(tabJoinRadius, tabHeight/2)`，**不再**
  用 `tabGap`/`page-pillBottom` 封顶。join 的填充 path 从 `page-r` 开始，pill 的方底角落在
  path 内；flare 可以高过 pill 的底边，因为 join 画的是 pill 自己的纸。6 DIP 和 8 DIP 并排
  渲染（`radius-6-8.png`，上 6 下 8），选 **8**：6 已经接近旧的 4，8 的弧才读得出裙边；8 只
  进入 pill 底部 3 DIP，标题/图标的字形在 39 DIP 以上，未受影响。上限只剩 `tabHeight/2=18`。
- **page 的描边和 tab 的描边仍是一条线**：card 的顶边在 stroke span 内用 `Paper` 遮 1 DIP；
  editor card 的边改为 `PaperBorder`；join 的 page edge/side 用同色同宽；两条 side stroke 和
  pill 的顶边框相接。
- **第一只 tab 的 flare 被 card 的圆角裁住**：join 的 page-level 部分 clip 到 card 的 rounded
  page；tab 体在上方不受裁。clip path = card rounded rect（`CardRadius`）+ pill 上方到 card 顶
  的矩形。首位 tab 的 flare 不再越过 card 的圆角落在 bar 上；pixel 4×4 只剩 card 边框/arc 的
  单调过渡。`CardRadius` 现在是 theme token，shell 的 card/wrapper/port 都用它。
- **drag 不再关掉 join**：旧条件是 `dragged < 0`；现在只看**被选中的 tab 自己是否被拿起**
  （`model.Tabs[dragged].Active`）。别的 pill 在手里时，join 仍跟随 strip 当前选中的 tab box；
  选中的 tab 自己 lifted 才消失。
- `r = min(tabJoinRadius, tabHeight/2)`；path 高 = `r`；页面的第一颗像素仍是
  `surface.Y+CardBorderWidth`，fill 从 `page-r` 到 `page`。
- 药丸顶边框 `BorderWidth(1,0,0,0)`；两侧由 join side strokes 补；字形掩码 Joined vs Solid 相同。
- **join 的 paper 色来自 card 真正画的那层 surface**：shell 把 `appearance.Paper(theme.Dark)`
  通过 `DrawEditorJoin` 传给 `Join.Paint`（和 `DressCard`、strip paper column 同一个调用，
  包含 stylelab 的 `paperShift`）；join 和 page 不再漂成 #fb vs #d3。

**尺寸 / 半径**：`r=min(tabJoinRadius=8, tabHeight/2)`，与 `tabGap` 和 pill 下方的 gap 无关；
path 从 `page-r` 到 `page`，pill 的方底角在 path 内。band+4 / pill−4 的 page/pillBottom 仍随
token 走，但 r 只由 `tabJoinRadius` 和 `tabHeight/2` 决定；6 DIP 与 8 DIP 的并排渲染见
`/tmp/joined-tab/radius-6-8.png`（上 6、下 8），选 8。

**内容安全**：probe 在 card 内容的第一颗像素放 8 DIP 红块、下面放 64 DIP 蓝块；Joined 与 Solid 的
card 内容区（`x=12..1632, y=94..520` @2x）`compare -metric AE` 为 **0**。path 止于 page，且 `Draw`
在 children 之前；content 不会被盖。

**整窗验证**（这一轮）：
- 6 vs 8：`/tmp/joined-tab/radius6-dark/light.png`、`radius8-dark/light.png`，并排
  `radius-6-8.png`（上 6、下 8）。
- 顶角：`radius8-top8.png` 8x；顶边框与填充同层，join side 从直边起，顶角没有第二段圆弧。
  top side 在 0.5/1 DIP 内的像素是边框/填充，没有多于边框的内切线。
- 底 flare：`radius8-bottom8.png` 8x；第一只 tab 的 lower-left：`attr2-dark.png` 4×4 在
  y=93 是 `27,27,27`（paper），y=94 是 `46,43,40,38`（card 边框/arc 的单调过渡），y=95
  `29,27,27,27`，y=96 全 27；没有比两侧都暗的 stray pixel。bar ground 早已删掉。
- 拖别的 tab：`drag-mid.png`（mid-drag，选中的 Design Notes join 仍在）和
  `drag-released.png`（release 后）。mid/resting/released 的同一列 x=985/977，pill bottom
  → page 的 y=84..96 都是 **27,27,27**（released 的 y=96 被 hover 预览卡覆盖，不改 join）。
- join 与 page 同色：y=88 / y=100 在 dark `27/27`、light `211/211`；mouth 的 1 DIP 是 paper。

**四个缺陷，一个故事**：顶角曲率、flare 半径、底角 burr、drag gating，都是同一件事——
join 不再从别处借几何，也不再看别的状态：

- 顶角不再由 join 重画，交给 pill 自己的 top border（它和填充同层同 `joinedTopRadius`）；
- 底 flare 由 `tabJoinRadius` 自己决定（8），fill 从 `page-r` 起，pill 的方底角落进去；
- first tab 的 page-level flare clip 到 card 的 rounded page（`CardRadius`），不再在 card 角上留 burr；
- join 只跟选中的 tab 走：只有选中的 tab 自己被拿起才消失，别的 pill 在手里时它不动。

这样 join 的几何完全由 join 自己（和它自己的 token）拥有；card、pill、drag 只提供输入，
不再各自决定它的一段。

**仍不同 / 未做**：滚动到 strip 两端时，`overflowfade` 会把药丸溶解，但 join 不跟着淡（只在两端
12 DIP 内可见）；首位 tab 的 flare 现在被 card 的 rounded page clip 住，不再越过 card 圆角；card 的顶边在 stroke 的 x 范围内用 paper 遮住（不是 bar patch），stroke 用 PaperBorder；Home 不是 tab，Joined 下仍是一块独立的 paper 药丸。另外把 `saveLocked`
里漏掉的 `TabStyle` 补进 `stylelab.json`，否则面板选完 Joined 重启就丢。

### 实验 47 — 折叠按钮：墨色、列、双向动画（2026-12-05）

**墨色**：hover 只画 `SurfaceHover` 时，图标仍是静息墨，按钮读成「灰块 + 暗图标」。现在图标从
`SidebarIcon`（dark 54% / light 62%）走到 `SidebarText` 的 **85%**（alpha 138 → 217 dark，
158 → 217 light），用 `grip.InkMotion`（120 ms、EaseOut、NonMotion）淡；字段保留。静息值仍走
侧栏的图标梯，hover 才点亮，不是把 hover 色当静息色。

**展开列**：按钮换成 36 的 block 后，16 的 inset 把 16 的 glyph 推到分隔线内 26 DIP，而侧栏行
内容只收进 14（`WindowEdgeInset 2 + band pad 4 + row pad 8`），两者差 12——箭头指的就是这条缝。
改的是关系：**glyph 的右沿 = 行内容的右沿**。`panelToggleInset = 14 − (36−16)/2 = 4`，
x = `panelWidth − inset − size`（248 → **208**），glyph 右沿 234，净空 **14**。box 或 glyph
尺寸再变，inset 自动跟。

**折叠列**：同理，**glyph 左沿** = 灯箱右沿 + gutter，但 gutter 不能只取 8——`x = 66 + 8 − 10 = 64`
会让 36 的 box 压进灯箱 2 DIP。清除条件是
`lightsRight + gutter − pad ≥ lightsRight`，即 `gutter ≥ pad`，再把 gutter 抬到 4 DIP 格：
`gutter = ceil4(10) = 12`，`x = 66 + 12 − 10 = 68`。box 68..104（离灯箱 **2 DIP**，不重叠），
glyph 78..94，灯箱到 glyph **12**。

strip 里的第一个 pill 按 pill 自己的边缘量：`pill = glyphRight + 12 = 106`。这里的 12 不是另加的
gap，而是 tab bar 本来就在第一个 pill 前留的 `tabsBarLeadingInset`；card 内容又先收进
`cardContentInset = 7`。所以行偏移是 `glyphRight − cardContent = 94 − 7 = 87`，
pill = `7 + 87 + 12 = 106`，12 在公式里正好抵消。`collapsedHeaderInset = 87`
（上一版的 80 让 pill 落到 101，实测几乎贴住按钮；再上一版从 box 右沿量，才有 120 的死带）。

**双向动画**：上一版的 x 跟着可见边后退 40 DIP，再用 `max(dock, …)` 兜住，结果折叠时按钮在
progress 约 0.42 就到达 dock（EaseOut 让它更早），后面停着不动，读成「收起不动画」；展开
则要等边越过按钮才起步。现在改成在 **两个端点之间**按同一个 `panelProgress` 插值：
`dock + (open − dock) × progress`，`panelToggleX` 不读 `PanelOpen`。248 宽时
**68 → 138 → 208**，expand 与 collapse 是同一路径的正反读法。

**验证**：纯函数测试打印 expand `68 / 138 / 208`、collapse `208 / 138 / 68`，以及
`folded: lights right 66, glyph right 94, pill left 106, gap 12, box/lights -2`；hover 墨 alpha
dark `138 / 178 / 217`、light `158 / 188 / 217`。2x 渲染（`ui.NewTester` + 真 `tabs.Render`）：
`/tmp/toggle-place/folded-2x.png`（三个数即上面一行）、`expanded.png`、`hover.png`、
`mid-collapse.png`、`collapsed.png`。真窗口 2x 截图也量到 glyph 78..93、灯箱间隙 13.5，
与渲染差 1 DIP 的取整。

**待看**：直线插值在折叠中段会让按钮短暂跑到内容卡上（progress 0.5 时边在 124、按钮在 138）；
这是为了让整段 180 ms 都有位移而做的取舍。若仍觉得它「离开侧栏」，下一版得接受按钮在折叠前
半段停住，二者不可兼得。

---

## 附录 A — 被否掉的方向 / Rejected directions

这份附录只记「做了什么、为什么不行、提交号」，不记实现细节。它的用途是：**同一个坑不要再踩第二次**，
以及让后来的人知道某个形状/某条规则不是随手的，而是排除掉其他选项之后的结论。

### A1 · Joined tab（被否掉 7 种）

| # | 做法 | 为什么不行 | 提交 |
| --- | --- | --- | --- |
| 1 | 条带 `AlignItems(End)` 下沉，让药丸贴卡片 | 整条 bar 跟着沉，标题栏高度被动 | `ba621738` → revert `cbd743d9` |
| 2 | 药丸填充层 `Bottom(-4)` 向下延伸 | 子元素被药丸自身裁切，永远差 4 DIP | 未单独提交 |
| 3 | 桥 + 肩方块 + 纸色圆盘 | 圆盘是「凸」的，读成小圆包 + 裙摆 | `1675b408` |
| 4 | 桥画在卡片之后的 overlay 里 | 会盖住页面顶部内容；且 `ActiveRect` 写进 ViewModel **副本**，桥从未画过 | `93915114` |
| 5 | 单路径，但底角向内圆 | 方向反了：纸在页面线处**变窄** | `08fe56ba` |
| 6 | 接缝下铺不透明条带底色 | 与半透明窗口材质对不上，露出两块灰斑 | 中间态，无独立提交 |
| 7 | 上角重画一段圆弧描边 | 填充是 macOS **连续圆角**，圆弧曲率不同，线跑进形状里 | `3c067fc7` 前后 |

最终结论见实验 46：**一条闭合路径 + 药丸自己的顶边框 + 两条侧描边**，凹角属于条带、纸在页面线处外扩。

### A2 · 图标（5 条）

| # | 做法 | 为什么不行 | 提交 |
| --- | --- | --- | --- |
| 8 | 把动作图标墨色提到 70% 来「补」细线 | 线宽改到 2.0 后重量由线承担，墨色回落 60% | `9983af48` |
| 9 | Solar `square-top-down` 作外链标 | 21.5 单框把 1.5 描边压到 0.6 DIP，0.58 em 下糊成一团 | 未合入 |
| 10 | Solar `arrow-right-up` 作外链标 | 可用，但不如 Lucide `external-link` 清楚 | 未合入 |
| 11 | 手绘 polyline 画外链 | 相对 moveto 被丢 → 只剩「点 + 勾」；块尾宽度塌到 2.7 DIP | `b41d5c95` |
| 12 | 自绘图标 / 用字体字形、emoji 顶替 | 见 `docs/visual-language.md` §24 | `95279a46` |

### A3 · Tab 样式与交互（4 条）

| # | 做法 | 为什么不行 | 提交 |
| --- | --- | --- | --- |
| 13 | `Tinted` = 强调色洗 | 误解需求：要的是「连成一片」，不是跟随页面主色 | `f1f16190` |
| 14 | Glass 下未选中维持 54% 墨 | 读成「禁用」；标题提到 80%、图标 60% | `5544210a`、`14c20fce` |
| 15 | 预览卡 450 ms 停留 | 扫过条带就弹；改为 700 ms | `cbb72118` |
| 16 | 点击后 mute 用「单帧无 hover」清空 | 切换窗口正好产生一帧空 hover，mute 当场失效；改成 250 ms 宽限 + 重置时保留 mute | `219ceca8`、`c65acbed` |

### A4 · 折叠按钮（2 条）

| # | 做法 | 为什么不行 | 提交 |
| --- | --- | --- | --- |
| 17 | 一并把导航箭头改成 36 / r16 | 那是**卡片内**控件，不在标题栏；越界 | `badefd7c` → `4704f4f2` |
| 18 | 间距 12 → 2 → 30 → 12 → 20 | 前两版各走一个极端；现在按「墨迹 + 一个 gutter」推导 | `b7221ef9`、`183eb7b0`、`83791ed0` |

### A5 · 布局与状态（6 条）

| # | 做法 | 为什么不行 | 提交 |
| --- | --- | --- | --- |
| 19 | brand 名按**固定面板宽** 214 / 246 折叠 | 与名字长度无关，会「有空间就收」或「把按钮挤出面板」 | `87d44b80` |
| 20 | 表格把手离开后**一律**播放收缩 | 落到没有条的位置时读成「熄灭」；改为先算终态再决定 | `09be918c` |
| 21 | 每个块自己写 `ZIndex` | 无阶梯；且引擎**忽略 overlay 根子元素的 ZIndex**，顺序实际由创建顺序决定 | `eaac2187` |
| 22 | 「溢出丢圆角」归因于滚动器矩形裁切 | 实际是**横向渐隐带盖住了角** | `5579c22f` |
| 23 | 每个块自己算把手 gutter（20 / 14） | 表格与列表 x 不一致；改为统一列 30.4 DIP，折叠占内格 | `d0bf4e93` |
| 24 | 字号/行高 16 / 1.62，且「设置不记住」 | 不是没保存，是 `EditorSettings` **根本没有这两个字段**；改 15 / 1.5 并写入 `editor.json` | `13427a75` |

### A6 · 更早的（已记在正文章节）

- tab 标题省略号：四次尝试互相打架（遮罩宽度 ≠ 布局宽度），**全线 revert** → 实验 41
- 侧栏行 4 → 8：「整体变散了」→ 实验 28
- 卡片四边 4/4 边距：「没有统一感，tab 那一格更宽」→ 实验 28

### 读法

「被否掉」不等于「不可能」——多数是因为**当时的其他约束**（例如还没有单路径方案、还没有 z 阶梯）。
如果某个前提变了，这些方向可以重开；重开时请在这张表里补一句，而不是删掉原结论。
