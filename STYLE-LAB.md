# Style lab（临时，不入库）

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
