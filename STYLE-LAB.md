# Style lab（临时，不入库）

- 分支 `ui/style-lab`，基于 `ui/redesign-20261128` @ `045b66d`（父仓库 2026-12-04 时点）。
- `go.work` 已指向 `muse-redesign/native/.mygo/deps` 的绝对路径，构建依赖与父仓库共享，不重复下载。
- 规则：**只改样式，不跑测试、不做视觉验收**。视觉由作者本人看。改完就汇报“改了什么、在哪个文件”。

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

### 实验 10（分叉 lab/tab-close）— 关闭键只在 hover 出现（2026-12-04）

- 常驻 × 取消：`allocateTabs` 不再加 `tabClose`，药丸宽度只算 icon + 一个
  inner gap + 标题 + 两端内边距；选中 tab 静止时也没有 ×。
- hover 时 × **绝对定位覆盖**在标题尾部（Right 8，垂直居中，ZIndex 2），不占
  流内宽度：标题一个字都不少，药丸宽度不变，邻居不移动。
- 真正的"隐入"是 scroll edge 那套：hover（或 dirty）时给标题套
  `overflowfade.ScrollEdge{Edges:Right, Treatment:Dissolve, Reach:20}`，
  标题尾部 20 DIP 渐隐进药丸底色，× 落在这块溶开的区域上。
- 脏标记同样是绝对定位，未 hover 时 4px 点在标题尾部；hover 时让位给 ×。
- × 自身 hover 才加 `SurfaceHover` 圆形底。

短标题（Home）此前药丸被内容挤到 ~82，且右侧只剩 8 DIP：
- `tabMinWidth` 64 → 96；`tabPadEnd` 改为固定 14（不再从 close 盒推导，因为
  它已经不进流了）。× 和脏点都跟着移到 Right(14)。

收一档：`tabMinWidth` 96 → 84，`tabPadEnd` 14 → 12；× 改为
`Right/Top = (height-tabClose)/2 = 8`，右侧与上下完全等距，并因此压在标题尾部
（标题盒到 12），正好落在溶解区上。脏点取同一圆心：`(height-tabDot)/2 = 14`。
