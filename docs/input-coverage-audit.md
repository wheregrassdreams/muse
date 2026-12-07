---
date created: Monday, December 7th 2026, 5:43:02 am
date modified: Monday, December 7th 2026, 11:54:08 am
---
# 输入覆盖审计：快捷键与鼠标手势

状态：审计（2026-12-07，分支 `ui/redesign-20261128`）。只调查、不修改产品代码。所有行号对应当前工作树。

审计对象是 **输入路由**：键从哪条路径进入应用、落在哪个元素上、最终执行什么；不是功能清单。判断标准来自应用自己的定位——Typora 式 WYSIWYG 正文、Obsidian/VS Code 式标签与文件树、macOS/Windows/Linux 原生菜单加速键。

## 0. 摘要

- 默认键位共 **64 条**已接线条目（一条可含多个键位组合，如 `⌘C/⌘X/⌘V/⌘⇧V`）：编辑器正文 43、应用/原生菜单 11、浮层与面板 8、预览 2；另有 Vim/Helix 模态键位（见 `docs/vim-support.md`）不计入。
- 鼠标/触控交互共 **24 组**已实现（编辑器 13、标签栏 3、文件树 4、侧栏 1、浮层 1、预览 2）。
- 找到 **25 个缺口**：12 个纯键盘、11 个纯鼠标/滚轮、2 个键鼠混合。其中 7 个 P0，见 §5、§8。
- 最大的结构性问题不是"少几个键"，而是 **一整套按键路由层没有接线**：`framework/interactions/{keybindings,focus,commands,context}` 与文件树的键位解析器都已实现并被单元测试覆盖，但生产路径从未把键盘事件交给它们（§5 G2）。
- 第二个结构性问题：**右键菜单的目标取自光标，而不是点击位置**（`virtual_view.go:1607/1632/1647`），导致在别处右键时菜单作用于旧选区，链接/表格子菜单甚至不出现（§5 G3）。
- 用户点名的三个手势中，**Shift+click 在文本和文件树里都已实现**；**Ctrl/Cmd+click 只在"打开链接"和"树多选"两处生效**，标签、侧栏、首页卡片都没有；**鼠标中键完全没有被使用**（全仓 0 处 `Button == 2`）。
- 平台差异只做了一半：菜单加速键用 `CmdOrCtrl+` 正确映射，但命令面板把 `⌘` 硬编码进字符串，Windows/Linux 上也显示 `⌘N`（§7）。
- 可发现性弱：11 个原生菜单项带加速键，段落/格式子菜单完全不带；没有快捷键速查表；36 处 tooltip 都不含按键。

## 1. 输入从哪里进来

理解覆盖情况的前提是三条互不相通的路径：

1. **编辑器自己的 `HandleInput`**（`native/nativeui/workbench/features/editor/virtual_view.go:744`，处理函数 `input_production.go:28`）。点击、拖动、滚轮、按键、文本、IME、菜单命令全在这里，是全应用最深的一条输入路径。
2. **MyGo 元素的构建期查询**：`Clicked()`、`DoubleClicked()`、`RightClicked()`、`ClickModifiers()`、`Shortcut()`、`OnShortcut`、`ContextMenu`、`dnd`、`wheelscope`。标签、树、浮层、预览全走这条。
3. **原生菜单加速键**（`nativeui/run.go:261-314`，`mygo.App.SetMenu`）。这里只注册了 11 个快捷键；`RoleEditMenu` / `RoleClose` / `RoleWindowMenu` 由平台提供撤销/剪切/关闭窗口等角色。

关键事实：**除编辑器外，没有任何窗口级键盘路由**。没有 `OnKey`/`SetKeyHandler`，没有面板焦点分发，`nativeui/view.go` 只在根节点上观察输入用于隐藏鼠标指针（`view.go:459-478`），不解释按键。

分裂（split）在 workspace 层有模型与投影（`workbench/framework/workspace/presenter.go:75-92`、`application/workspace/session.go:462`），但**没有任何创建入口**：拖出标签只会开新窗口（`tabs/view.go:1177-1181`）。因此"拖标签到边缘分栏"与 split 相关快捷键不是"缺绑定"，而是功能尚未对外（本审计按 P3 前置处理，不计入缺口数）。

MyGo 事件本身是够用的：`ui.InputEvent` 提供 `Button`（0 主键、1 次键、2 中键）、`Clicks`、`Mods`、`DX/DY`、`Precise`、`InputZoom`、`Pointer`/`Pressure`（`native/.mygo/deps/mygo-src/ui/handler.go:73-150`；平台层同义，`internal/platform/surface.go:587-640`）。缺的是应用侧的消费。

## 2. 覆盖总表

计数口径：键盘按 §3 的表格条目计（一条可含多个键位组合，如 `⌘C/⌘X/⌘V/⌘⇧V`），鼠标按 §4 的交互组计。缺口编号与 §5 一致。

| 表面 | 键盘已实现 | 键盘缺口 | 鼠标已实现 | 鼠标缺口 | 备注 |
|---|---|---|---|---|---|
| 编辑器正文 | 43 | 5 | 13 | 4 | 按键覆盖最深；缺行级操作、文档缩放、拖拽移动文本 |
| 标签栏 | 0 | 4 | 3 | 3 | 无任何键盘语义；中键/双击缺；分栏本身尚未开放 |
| 文件树 | 0（36 条 resolver 已写、未接线：桌面 15 + Vim 21） | 1 | 4 | 1 | 键位、焦点、动作分发三层都停在测试里 |
| 侧栏 / 首页列表 | 0 | 0 | 1 | 2 | 只有单击与右键；无修饰键、无范围选择 |
| 浮层（palette / quick open / 搜索 / 查找 / AI / 设置 / backlinks） | 8 | 3 | 1 | 0 | quick open 的 `↑↓` 文案与实现不符 |
| 预览（图片 / Mermaid） | 2 | 0 | 2 | 1 | 两套滚轮语义互不一致 |
| 应用 / 窗口（原生菜单） | 11 | 1 | 0 | 0 | 无标签、面板、缩放的命令 |
| **合计** | **64** | **14** | **24** | **11** | 缺口去重后 25 项 |

> 键盘缺口（含混合）14 条里，标签栏 4 条、编辑器 5 条、浮层 3 条、文件树 1 条、应用 1 条；其中 2 条需要先动模型（G17 关闭历史、G10 缩放），其余可在输入层完成。鼠标缺口 11 条里，1 条受工具包限制（G13 Linux 中键粘贴），1 条为 L 成本（G14 拖拽文本）。

## 3. 已实现的键盘快捷键

### 3.1 编辑器：光标、选择、历史、剪贴板

| 键 | 动作 | 位置 |
|---|---|---|
| `←` / `→` | 按字形移动；有选区时先收到选区边缘 | `input_production.go:743-780` |
| `Shift+←/→` | 扩展/收缩选区（含表格选区） | `input_production.go:745-747` |
| `⌘←/→`（macOS） | 行首/行尾 | `input_production.go:756-766` |
| `⌥←/→`（macOS）；`Ctrl+←/→`（Win/Linux） | 按词移动（`word` 定义在 `:735`） | `input_production.go:767` |
| `↑` / `↓` | 按显示行移动，跨块、保留目标列 | `input_production.go:781-802` |
| `Shift+↑/↓` | 按行扩展选区 | `input_production.go:818` |
| `⌘↑/↓`（macOS） | 文档首/尾 | `input_production.go:789-798` |
| `Home` / `End` | 行首/行尾（表格内为单元格） | `input_production.go:803-822` |
| `Shift+Home/End` | 扩选到行首/行尾 | `input_production.go:810-819` |
| `⌘Home/End`（Win/Linux 为 `Ctrl`） | 文档首/尾 | `input_production.go:805-811` |
| `PageUp` / `PageDown` | 翻页 | `input_production.go:823` |
| `Shift+PageUp/PageDown` | 翻页并扩选 | `input_production.go:823-825` |
| `⌘Backspace`（macOS） | 删除到行首 | `input_production.go:826-834` |
| `Backspace` | 删字符/选区；`⌥`（mac）或 `Ctrl` 按词 | `input_production.go:835` |
| `Delete` | 向前删；`⌥`/`Ctrl` 按词 | `input_production.go:837` |
| `⌘Z` / `⌘⇧Z` / `Ctrl+Y` | 撤销 / 重做（含 agent 的编辑） | `inputadapter/shortcut.go:66-69` |
| `⌘A` | 全选 | `inputadapter/shortcut.go:70` |
| `⌘C` / `⌘X` / `⌘V` / `⌘⇧V` | 复制 / 剪切 / 粘贴 / 纯文本粘贴 | `inputadapter/shortcut.go:72-77`；`input_production.go:902` |
| `⌘D` | 选中当前词（不是"选择下一个相同词"） | `inputadapter/shortcut.go:92` |
| `⌘Enter`（表格内） | 插入行 | `inputadapter/shortcut.go:110`；`input_production.go:840-848` |
| `Esc` | 关闭公式预览 / 取消图片拖拽 / 收起选区 | `input_production.go:858-877` |

### 3.2 编辑器：格式（Typora 键位）

| 键 | 动作 | 位置 |
|---|---|---|
| `⌘B` | 粗体 | `shortcut.go:78` |
| `⌘I` | 斜体 | `shortcut.go:80` |
| `⌘U` | 下划线（`<u>`） | `shortcut.go:82` |
| `⌘E` / `⌘⇧`（加反引号） | 行内代码 | `shortcut.go:84` |
| `⌘⇧X` | 删除线 | `shortcut.go:86` |
| `⌘⇧H` | 高亮 | `shortcut.go:88` |
| `⌘K` | 插入链接并选中 URL | `shortcut.go:90` |
| `⌘0` | 正文 | `shortcut.go:94` |
| `⌘1–⌘6` | 一至六级标题 | `shortcut.go:94` |
| `⌘=` / `⌘-` | 提升/降低标题级别 | `shortcut.go:96-99` |
| `⌘⇧Q` | 引用 | `shortcut.go:100` |
| `⌘⇧[` / `⌘⇧]` | 有序/无序列表 | `shortcut.go:102-105` |
| `⌘⇧K` | 代码块 | `shortcut.go:106` |
| `⌘⇧M` | 公式块 | `shortcut.go:108` |
| `⌘⌥T` | 表格（3×3） | `shortcut.go:54` |
| `⌥X` | 任务列表 | `shortcut.go:50` |
| `⌥C` | 代码块（备用） | `shortcut.go:52` |
| `⌥⇧5` | 删除线（备用） | `shortcut.go:56` |

分发：`input_production.go:884-946`。菜单里同一批动作也出现在右键菜单（`virtual_view.go:1666-1730`）。

### 3.3 编辑器：块与段落（Typora 语义）

| 键 | 动作 | 位置 |
|---|---|---|
| `Enter` | 拆段；列表续项、空项退出列表、引用续行、表格换行 | `input_production.go:840-852` |
| `Shift+Enter` | 段内软换行 | 同上（`e.enter(shift)`） |
| `Tab` / `Shift+Tab` | 列表缩进/反缩进；表格单元格间移动 | `input_production.go:853-857` |
| `Backspace`（块首） | 标题降为正文、列表项出列表 | `input_production.go:835`（语义在 `paragraph_heading_backspace` 测试中固定） |

### 3.4 应用与原生菜单加速键

| 键 | 动作 | 位置 |
|---|---|---|
| `⌘N` | 新建文档 | `run.go:301` |
| `⌘P` | 命令面板 | `run.go:302` |
| `⌘O` | 工作区搜索（**不是**打开文件） | `run.go:303`；`view.go:452`；`app_test.go:146` |
| `⇧⌘O` | 打开文件夹 | `run.go:305` |
| `⌘S` / `⇧⌘S` | 保存 / 另存为 | `run.go:291-292` |
| `⇧⌘L` | 文件面板开关 | `run.go:269` |
| `⌘F` | 文档查找与替换面板 | `run.go:271` |
| `⇧⌘F` | 工作区搜索 | `run.go:272` |
| `⌘,` | 设置 | `run.go:287` |
| `⌘⌥S` | Style Lab（开发构建） | `run.go:284` |
| `Esc` | 关闭模态/对话框/弹层（框架 `DialogBase`） | `native/.mygo/deps/mygo-src/ui/base.go:700` |

系统角色（非应用定义，但用户可见）：`RoleEditMenu` 的撤销/重做/剪切/复制/粘贴/全选、`RoleClose`（关闭窗口）、`RoleWindowMenu`（`run.go:310-316`）。

### 3.5 浮层与面板

| 表面 | 键 | 动作 | 位置 |
|---|---|---|---|
| 命令面板 | `Esc` / `↑` / `↓` / `Enter` | 关闭 / 上移 / 下移 / 执行 | `commandpalette/view.go:128-141`、`:157` |
| Quick Open | `Esc` / `Ctrl+N` / `Ctrl+P` / `Enter` | 关闭 / 下移 / 上移 / 打开 | `quickopen/view.go:67-92`、`:80` |
| 工作区搜索 | `Esc` / `↑` / `↓` / `Enter` / `Ctrl+N` / `Ctrl+P` | 关闭 / 导航 / 打开 | `search/workspace/view.go:117-130`、`:230-260` |
| 文档查找替换 | 无 | 只能点按钮与结果行 | `search/findreplace/view.go:18-45`、`:73` |
| AI 面板 | `⌘Enter` | 发送 | `agent/view.go:441` |
| 设置 | `Esc` | 关闭（`DialogBase` 默认） | `settings/view.go:184`；框架同上 |
| Backlinks | `Esc` | 关闭 | `backlinks/view.go:30` |
| 预览卡（tab hover 卡） | `Esc` / `↑` / `↓` / `PageUp` / `PageDown` | 关闭 / 上一个 / 下一个 / 翻页 | `framework/previewcard/view.go:706-712` |

### 3.6 预览

| 表面 | 键 | 动作 | 位置 |
|---|---|---|---|
| 图片预览 | `Esc` | 关闭 | `imagepreview/view.go:190` |
| Mermaid 预览 | `Esc` / `⌘0` / `=` / `-` | 关闭 / 适合窗口 / 放大 / 缩小 | `mermaidpreview/content.go:168-180` |

### 3.7 模态键位（Vim / Helix）

不属于默认键位，单独计。入口在设置 → 按键模式（`settings/view.go:319-330`）。实现分布在 `native/.mygo/deps/muse-editor-src/text/vim/vim.go`（约 60 个键名分支）与 `input_modal_text.go`；行为清单以 `docs/vim-support.md` 为准（移动、`f/F/t/T`、`/ ?`、`n/N`、`zt/zz/zb`、折叠 `z` 系列、`V`/`Ctrl+v`、算子、`r`、`p/P`、`u`/`Ctrl+r`）。文件树在 Vim 模式下另有一套键位（`filetree/keybindings.go:140-192`），但同样未接线（见 G2）。

## 4. 已实现的鼠标与触控交互

| # | 表面 | 交互 | 行为 | 位置 |
|---|---|---|---|---|
| 1 | 编辑器 | 单击 | 放置光标；行内对象按整对象选中 | `input_production.go:339-377` |
| 2 | 编辑器 | 双击 | 选词（`Clicks==2`） | `input_production.go:358-362` |
| 3 | 编辑器 | 三击 | 选整段/整块（`Clicks>=3`） | `input_production.go:353-357` |
| 4 | 编辑器 | `Shift+`单击 | 从锚点扩选到点击处（跨块） | `input_production.go:359-377` |
| 5 | 编辑器 | `⌘`/`Ctrl+`单击链接、wiki link | 打开链接（wiki link 的普通单击按 `LinkNavigates` 策略） | `input_production.go:291-312` |
| 6 | 编辑器 | 图片块单击 / 双击 / 拖角 | 选块 / 打开预览 / 缩放（`media.GripRect`） | `input_production.go:230-260`；`:239` |
| 7 | 编辑器 | 按住拖动 | 字符/行/块选区；表格区域拖选 | `input_production.go:385-470` |
| 8 | 编辑器 | 滚轮 / `Shift+`滚轮 | 垂直滚动；代码块/表格/图表内横向滚动 | `horizontal_scroll_adapter.go:125-147` |
| 9 | 编辑器 | 右键 | 上下文菜单（图片与图表按点击目标，其余按光标） | `virtual_view.go:744`、`:1575-1750` |
| 10 | 编辑器 | 块 gutter 把手 | 悬停显形；单击选整块；拖动移动块并显示落点 | `block_drag.go:271-320` |
| 11 | 编辑器 | 表格把手与边缘控件 | 点击/拖拽选行列；`Shift+`点击扩展；hover 增加行/列条 | `blocks/table/selection_ui.go:93-115`；`page-and-table-appearance.md:32` |
| 12 | 编辑器 | 滚动条 | 拖 thumb；点轨道跳转；空闲淡出 | `scrollbar_thumb.go:101-130` |
| 13 | 编辑器 | 拖入文件 / 树项目 | 插入图片/附件；树项目插入 wiki 链接并显示插入条 | `virtual_view.go:758-780`；`link_drop.go:120-150` |
| 14 | 标签栏 | 单击 / 悬停 / 右键 | 激活 / 页面预览卡 / 菜单（关闭、关闭其他、显示、复制链接、复制路径） | `tabs/view.go:1256-1274` |
| 15 | 标签栏 | 拖动 | 条内重排；拖出窗口开新窗口；拖到侧栏目录行移动笔记 | `tabs/view.go:1169-1181`；`sidebar/view.go:1296-1310` |
| 16 | 标签栏 | 滚轮 | 横向滚动条带（触控板竖滑留给页面） | `tabs/view.go:1081-1105` |
| 17 | 文件树 | 单击 / `⌘`或`Ctrl`+单击 / `Shift+`单击 | 打开 / 切换单项多选 / 范围选择（修饰键不触发打开） | `filetree/view.go:443-455`；`filetree/state.go:1028-1060` |
| 18 | 文件树 | 右键 | 行菜单与根菜单（Copy/Cut/Paste 作用于选区） | `filetree/view.go:560-590` |
| 19 | 文件树 | 拖动 / 拖入 / 导入 | 移动、根目录投放、废纸篓区、Finder 导入、拖入编辑器 | `filetree/view.go:380-430`；`drag-and-drop.md` |
| 20 | 文件树 | 悬停图片行 | 就近缩略图预览，指针可移入 | `docs/directory-tree-interactions.md:23` |
| 21 | 侧栏列表 | 单击 / 右键 / 拖放 | 打开、菜单、把笔记拖到集合 | `sidebar/view.go:1086`、`:1108`、`:1659` |
| 22 | 浮层 | 单击结果行 / 点击遮罩 | 执行、选择；`DialogBase` 点背景关闭 | `commandpalette/view.go:180`；`base.go:698-703` |
| 23 | 图片预览 | 滚轮 / 触控板 / 捏合 / 拖动 / 右键 | 滚轮缩放、触控板平移、pinch 缩放、拖动平移、复制 | `imagepreview/view.go:180-230` |
| 24 | Mermaid 预览 | 拖动 / `Ctrl`+滚轮 / 双击 | 平移 / 以指针为中心缩放 / 复位 | `mermaidpreview/content.go:60-85`、`:150-166` |

## 5. 缺口表（按 影响×频率÷成本 排序）

评分：影响 1–5，频率 1–5，成本 S=1 / M=2 / L=3，分数 = 影响×频率÷成本。置信度分"已证实"（代码可证）与"很可能"（行为推断，需运行时验证）。25 条缺口：纯键盘 12、纯鼠标 11、键鼠混合 2（G10、G20）。

| # | 类型 | 缺口 | 期望行为（用户预期来自哪里） | 接线点 | 今天坏在哪 | 影/频/本 | 分 | 置信度 |
|---|---|---|---|---|---|---|---|---|
| G1 | 键 | `⌘W`/`Ctrl+W` 关闭标签 | 浏览器/VS Code/Obsidian：关当前标签，最后一个才关窗口 | `run.go:310` 换成自定义项 + `tabs_navigation.go:258` `closeTab` | 菜单只有 `RoleClose`，`⌘W` 关整个窗口；未保存提示只看活动文档（`run.go:62-68`），其余标签靠 debounce 自动保存（`document_tick.go:36`） | 5/5/S | **25** | 已证实 |
| G4 | 键 | 标签循环与键盘移动：`Ctrl+Tab` / `Ctrl+Shift+Tab`；移动用 `⌘⌥←/→` 之类 | 浏览器/VS Code：在标签间前后移动；VS Code 还能用键盘移动标签 | `tabs_ui.go:119` 动作表 + 新快捷键 | 没有下一条/上一条标签命令，模型层也没有"下一个标签"入口；`MoveTab` 只有拖拽入口（`tabs_ui.go:138`），没有键盘移动 | 4/4/S | **16** | 已证实 |
| G5 | 键 | 查找下一个/上一个：`Enter`/`Shift+Enter`、`⌘G`/`⇧⌘G` | Typora/Obsidian/VS Code：输入后回车逐个跳转 | `search/findreplace/view.go:18`（`OnSubmit`）+ `host.go` 的 `OpenMatch` | 查找面板只有 4 个按钮与结果行点击；回车无动作，`⌘G` 无绑定，只能鼠标点行 | 4/4/S | **16** | 已证实 |
| G3 | 鼠 | 右键先把光标/选区移到点击处 | macOS/VS Code：在选区外右键移动光标，在选区内右键保留选区 | `input_production.go:74-88`（Button==1 分支）+ `press:216` | 非主键在 `press` 立即返回，菜单目标仍取 `e.Caret()`（`virtual_view.go:1607/1632/1647`）；链接/表格子菜单因此可能不出现 | 3/4/S | **12** | 已证实 |
| G12 | 键 | Quick Open 的 `↑`/`↓` | 提示文案自己承诺"↑↓ / Ctrl+N/P 选择"（`locales/catalog_gen.go:1636`） | `quickopen/view.go:67-100` | 只处理 `Ctrl+N/P`；`ui.TextInput` 不消费方向键（`textinput.go` 无 `KeyUp/KeyDown`），所以 `↑↓` 无反应 | 3/4/S | **12** | 已证实 |
| G15 | 键 | `Esc` 关闭侧栏面板 / 从面板回到正文 | VS Code/Obsidian：`Esc` 退出当前焦点层 | `nativeui/view.go:430-450` 已有的 Esc 分支链 + shell 面板状态 | 只有模态、palette、属性面板处理后 Esc；查找/搜索/大纲/AI 面板吞不下 `Esc`，焦点也不回编辑器 | 3/4/S | **12** | 已证实 |
| G2 | 键 | 文件树键盘与 `⌘⇧E` 聚焦 | `docs/directory-tree-interactions.md:50` 明确承诺（`⌘⇧E`、`↑↓`、`Shift+↑↓`、`F2`、`⌘A/C/X/V`、`Delete`、`Esc`） | `explorer/catalog_panel.go:106-108`（缺 `KeyInput`）+ `view.go:1082` | resolver（`filetree/keybindings.go:84-192`）、状态机（`state.go:489`）、序列匹配器（`api.go:394-460`）都在，但生产端从不传入键事件；`Controller.HandleKey` 仅测试调用；`StandardPanelBindings`/`VimPanelBindings`（`keybindings/workbench.go:18-37`）与 `focus.FocusRouter` 无任何生产引用；`app.go:365` `focusedPanel`、`:367` `treeFocusRequested` 只声明不读写；菜单里的 `⇧⌘L` 只是开关文件面板（`run.go:269`），与文档承诺的 `⌘⇧E` 聚焦也不是一回事 | 5/4/M | 10 | 已证实 |
| G6 | 鼠 | 中键关闭标签 | 浏览器/VS Code/Obsidian：中键点在标签上即关闭 | `tabs/view.go:1151-1260` 的 pill（需读 `PressedButton` 或 `HandleInput` 的 `Button==2`） | 全仓 0 处 `Button == 2`；`Clicked()` 只认主键（`ui/input.go:1668`） | 3/3/S | **9** | 已证实 |
| G11 | 鼠 | 双击标签条空白处新建标签 | Chrome/VS Code：双击空白条开新标签 | `tabs/view.go:424` 的 `bar.DragWindow()` 之后 | 空白条是窗口拖动区，双击交给系统（最大化/缩放）；MyGo 已提供 `WindowDoubleClicked()`（`ui/element.go:2162`）专门给视图接管这个手势，Muse 未用 | 3/3/S | **9** | 已证实 |
| G22 | 键 | `⌘T` 新建标签 | 浏览器/VS Code/Obsidian | `run.go:299-310`（File 菜单）+ `tabs.New`（`tabs_ui.go:158`） | 新建标签只有"+"按钮（`tabs/view.go:1511`）与 `⌘N`（新建文档，语义不同） | 3/3/S | **9** | 已证实 |
| G8 | 鼠 | `⌘`/`Ctrl`+单击 笔记 → 新标签 | Obsidian：文件列表/搜索结果 `⌘` 单击在新标签打开 | 首页卡片 `vaulthome/view.go:592`、`:716`；树已在 `⌘` 上（见下） | 首页卡片与侧栏行只 `OnClick`，修饰键被忽略；树里 `⌘` 已被多选占用（`filetree/view.go:451`，`directory-tree-interactions.md:26`），不能简单复用 | 4/4/M | 8 | 已证实（树冲突）/ 很可能（卡片） |
| G7 | 鼠 | `⌘`+单击链接 → 新标签/新窗 | 浏览器、Obsidian 内部链接 | `production_editor.go:178-185` 的 `OnLink func(url string)` 需扩参 | 回调签名只有 URL，`openLink`（`app.go:3029`）只能路由到当前 pane；编辑器无法表达"新标签" | 4/3/M | 6 | 已证实 |
| G10 | 键/鼠 | 文档缩放：`⌘=`/`⌘-`/`⌘0`、`Ctrl`+滚轮、触控板捏合 | macOS 应用、VS Code、浏览器：缩放正文；捏合在所有触控板应用里都该有反馈 | `view.go:430-455`（应用级）+ `horizontal_scroll_adapter.go:125`（滚轮 Mods）+ `InputZoom` | 全仓没有文档缩放功能；`InputZoom` 只在图片预览（`imagepreview/view.go:197`）与 Mermaid（`mermaidpreview/content.go:63`）被处理，编辑器收到捏合直接忽略。注意 `⌘=` 已被"提升标题级别"（`shortcut.go:96`）占用 | 4/3/M | 6 | 已证实 |
| G20 | 键/鼠 | 平台正确的快捷键提示 | 菜单在 Win/Linux 显示 `Ctrl`，mac 显示 `⌘` | `commandpalette/catalog.go:31-43` | `Hint` 硬编码 `⌘N`/`⇧⌘S` 等，Windows/Linux 同样显示；且 13 条命令只有 6 条有提示。对照：右键菜单用 `ui.Cmd` + `accelerator()`/`shortcutText()`（`popovermenu.go:1431-1478`）映射正确 | 2/3/S | 6 | 已证实 |
| G9 | 鼠 | 中键在后台标签打开笔记 | 浏览器、Obsidian：中键点链接/文件不抢焦点 | `vaulthome/view.go:592`、`filetree/view.go:442` | 中键无处理；且"后台标签"需要会话支持（`openNoteInTab` 会切走，`tabs_navigation.go:17`） | 3/3/M | 4.5 | 已证实 |
| G18 | 键 | 行级操作：移动行、复制行、删除行、选行 | VS Code/Notion 用户的肌肉记忆；Typora 无默认绑定，属期望而非既有约定 | `input_production.go:732-880` 的 `key()` 与 `vim_native_commands.go:156-190` 已有的行选区原语 | 默认键位没有行操作；Vim 模式里才可用（`dd`/`yy`/`V`） | 3/3/M | 4.5 | 已证实 |
| G19 | 键 | `⌘⇧C` 复制为 Markdown | Typora 的 Copy as Markdown | `inputadapter/shortcut.go` + 已有的 `e.CopyAs(blockcopy.Markdown)`（`virtual_view.go:1616`） | 只能从右键菜单调用，没有快捷键 | 2/2/S | 4 | 已证实 |
| G21 | 鼠 | 图片预览：单击/双击关闭或复位，滚轮语义与 Mermaid 一致 | 所有看图和 Mermaid 自己：滚轮平移、`⌘`+滚轮缩放 | `imagepreview/view.go:180-230` | 图片预览滚轮直接缩放、触控板才平移（与 `mermaidpreview` 的 `Ctrl`+滚轮缩放相反）；只能 `Esc` 或工具条关闭 | 2/2/S | 4 | 已证实 |
| G25 | 键 | `⌥` 组合不吞字符输入（macOS） | macOS：`⌥X`=≈、`⌥C`=ç、`⌥⇧5`=∞ | `inputadapter/shortcut.go:48-61`（`if alt` 分支不校验 Command 且优先返回） | 这些组合被当成命令消费（`input_production.go:36` 返回 true）；若系统随后仍发 `InputText`，字符会与命令叠加。需真实按键验证 | 2/2/S | 4 | 很可能 |
| G17 | 键 | `⇧⌘T` 重开已关闭标签 | 浏览器/VS Code | `application/workspace/session.go` 需记录关闭历史；`tabs_navigation.go:258` | 全仓没有关闭历史或 reopen 入口；关掉的 tab 只能从树/最近列表重新打开——光标由 places 恢复，但标签位置与撤销栈不会（surface 在关闭时已被 dispose） | 3/2/M | 3 | 已证实 |
| G23 | 键 | `Tab` 从正文移出焦点 | 可访问性基线：键盘用户必须能离开文本框 | `input_production.go:853`（Tab 被缩进占用） | `Tab` 在编辑器内永久是缩进；没有 `Ctrl+Tab`/`Esc` 出口，键盘用户必须用鼠标离开正文 | 3/2/M | 3 | 已证实 |
| G16 | 鼠 | 侧栏列表 `Shift+`单击范围选择、`⌘+`单击切换 | Finder/VS Code 列表 | `sidebar/view.go:1086-1110` | 行只有 `OnClick`，没有 `ClickModifiers()`；集合/最近/标签都只能一次选一个 | 2/2/M | 2 | 已证实 |
| G24 | 鼠 | 双击标签固定/重命名 | Obsidian 双击标签页固定；Chrome 中键关闭、双击无动作（约定弱） | `tabs/view.go:1256` 加 `DoubleClicked` | 只有单击激活；没有"固定"概念，双击无反应 | 2/2/M | 2 | 已证实 |
| G14 | 鼠 | 拖动选中文本移动/拖出 | VS Code、Typora 的文本拖放 | `input_production.go:385-421`（`drag` 只做扩选） | 编辑器从未给文本挂 `Drag`，拖动只会改选区 | 3/2/L | 2 | 已证实 |
| G13 | 鼠 | Linux 中键粘贴（primary selection） | Linux 桌面惯例（X11/Wayland primary selection） | `input_production.go` 的 `Button==2` 分支 | 工具包没有 primary-selection API（只有 `ReadClipboard/WriteClipboard`，`ui/services.go:29-70`），本仓无法单独实现 | 2/2/L | 1.3 | 已证实（受工具包限制） |

## 6. 三个点名手势的逐面结论

### 6.1 Ctrl+click / Cmd+click

| 表面 | 今天的行为 | 证据 | 应该是什么 |
|---|---|---|---|
| 正文普通链接 | macOS `⌘`+单击打开；Win/Linux `Ctrl`+单击打开（`ui.Cmd` 即 `Ctrl`）；macOS 的物理 `Ctrl`+单击不打开，由系统转成右键 | `input_production.go:309-312`；`ui/keys.go:257-262` | 保留；并支持"新标签打开"的修饰组合（`⌘⌥`+单击或 `⌘`+单击 + 设置） |
| 正文 wiki link | 普通单击即打开（受 `LinkNavigates` 策略约束），`⌘`+单击也打开；`Shift`+单击改为扩选 | `input_production.go:291-307` | 与普通链接统一：单击给光标，修饰键打开；至少提供"新标签打开" |
| 正文图片 | 无修饰键语义：`⌘`+单击与普通单击相同 | `input_production.go:230-260` | `⌘`+单击在系统查看器/新标签打开；至少与链接一致 |
| 标签 | 无修饰键语义，`⌘`+单击 = 普通单击（激活） | `tabs/view.go:1256` | `⌘`+单击可"在新窗口打开"（现在只能拖出窗口） |
| 文件树 | `⌘`/`Ctrl`+单击 = 切换多选，不打开 | `filetree/view.go:451`；`state.go:1057`；`directory-tree-interactions.md:26` | 已符合文件管理器约定；"新标签打开"应另给 `⌘⌥`+单击或 `⌘Enter`，不要抢多选 |
| 侧栏列表 / 首页卡片 | 无修饰键语义，修饰键被忽略 | `sidebar/view.go:1108`；`vaulthome/view.go:592`、`:716` | `⌘`/`Ctrl`+单击在新标签打开（Obsidian 行为） |

结论：Ctrl/Cmd+click **不是完全缺失，而是只在链接与树多选两处存在**；标签、侧栏、首页、图片都把它当普通单击。

### 6.2 Shift+click

| 表面 | 今天的行为 | 证据 | 应该是什么 |
|---|---|---|---|
| 正文 | 从锚点扩选到点击处，可跨块；`Shift`+单击 wiki link 不会打开（让位给扩选） | `input_production.go:359-362`、`:291` | 保持 |
| 表格把手 | 扩展行/列选区 | `blocks/table/selection_ui.go:105` | 保持 |
| 文件树 | 从锚点到当前可见行范围选择；不打开、不折叠 | `filetree/state.go:1035-1050` | 保持 |
| 侧栏列表（集合/最近/标签） | 无效果（没有多选模型） | `sidebar/view.go:1086-1110` | `Shift`+单击范围选择；需要先有列表级选择状态 |
| 标签 | 无效果 | `tabs/view.go:1256` | 标签没有范围语义，可不做 |
| 首页卡片 | 无效果 | `vaulthome/view.go:592` | 卡片是导航而非列表，可不做 |

结论：**Shift+click 在真正需要它的两个地方（正文、文件树）已经实现**，缺的是侧栏列表。

### 6.3 鼠标中键

| 表面 | 今天的行为 | 证据 | 应该是什么 |
|---|---|---|---|
| 标签 | 无动作 | 全仓无 `Button == 2`；`Clicked()` 只认主键（`ui/input.go:1668`） | 关闭该标签 |
| 正文链接 | 无动作 | 同上 | 后台标签打开 |
| 文件树 / 首页 / 搜索行 | 无动作 | 同上 | 后台标签打开 |
| 正文 | 无动作（Linux 上也不会粘贴） | 同上；工具包无 primary selection | Linux：粘贴选中内容；其他平台：无（或中键平移） |
| 图片预览 / Mermaid | 无动作 | 同上 | 中键拖动平移（画布惯例，`ui/input.go:1852-1856` 明确支持） |

结论：**中键是唯一一个"完全没接"的指针按钮**。工具包给足了原料（`InputEvent.Button==2`、`PressedButton()`），缺的是应用侧的分支；唯一受平台能力限制的是 Linux 中键粘贴。

## 7. 平台与可发现性

**修饰键映射。** 应用统一用 `ui.Cmd`：macOS 是 `Super`，其他平台是 `Ctrl`（`ui/keys.go:257-262`）。编辑器内再区分 `ModCommand` 与物理 `ModControl`（`inputadapter/key_event.go:33-48`），所以 macOS 上 `Ctrl` 与 `⌘` 是两条不同的路：`⌘`+单击开链接；物理 `Ctrl`+单击被系统转换成次键点击（右键菜单），根本到不了编辑器的 `⌘` 分支。按词移动是 `⌥`（mac）/`Ctrl`（Win/Linux），由 `input_production.go:735` 一处定义，行为正确。

**菜单加速键。** 只用 `mygo.MenuItem.Accelerator`（`"CmdOrCtrl+S"` 这类字符串，`run.go:291-305`），平台层自己翻译，没有硬编码 `⌘`。但同一批动作没有在两个入口保持一致：
- 段落/格式子菜单（`run.go:235-262`）完全不带 `Accelerator`，而右键菜单里同样的动作带（`virtual_view.go:1666-1730`）——用户从系统菜单学不到 `⌘B`。
- 命令面板把 `⌘` 写死（`commandpalette/catalog.go:31-43`），Windows/Linux 上错误；同一份 `Hint` 也是唯一的学习入口，却只覆盖 13 条命令中的 6 条。
- 官网首页写 `⌘O` = "快速打开"（`website/index.html:291-296`），应用里 `⌘O` = 工作区搜索（`run.go:303`，`app_test.go:146` 断言），而真正的 Quick Open 没有快捷键（只能从命令面板里选，`app.go:1869`）。同一张卡片上 `⌘↩` 也确实存在（`agent/view.go:441`）。

**可发现性现状。** 11 个菜单项有加速键；36 处 tooltip 只写名字（`tabs/view.go:1164` 的 pill tooltip 甚至只写标题与路径）；没有快捷键速查表或帮助面板；`?` 只在 Vim 文件树里映射为帮助（`filetree/keybindings.go:146-147`），且未接线。用户学键位的三个入口（菜单、tooltip、命令面板）里，只有一个部分可用。

**触控与笔。** 框架提供 `Pointer`（鼠标/笔/触摸）、`Pressure`、`TouchDown/Move/Up`、`InputZoom`（`handler.go:73-150`、`internal/platform/surface.go:587-640`）；Muse 没有任何 `PointerKind`/`Pressure` 引用，`InputZoom` 仅两处（预览）。结论：Windows 触屏可点、可滚，捏合与笔压无反馈；Markdown 编辑器里笔压本来也不需要，捏合缩放则是真实缺口（G10）。

**可访问性输入。** 显式 `Role()` 只有 7 处、`Focusable()` 8 处（其余依赖 `ButtonBase` 默认角色）；对话框与菜单都有键盘路径（`Esc`、`Shift+F10`/菜单键，`ui/input.go:1210`）。主要问题是正文的 `Tab` 陷阱（G23）与面板没有焦点模型（G2）。

## 8. 建议（P0 → P3）

成本：S ≤ 半天，M 1–2 天，L 需要模型/工具包改动。每条给出建议测试（测试文件按现有包就近放置）。

### P0 — 坏掉或必备

1. **G1 `⌘W` 关标签**（S）。`run.go:310` 用自定义 `MenuItem` 替换 `RoleClose`，转发到 `closeTab(activeTab)`；最后一个标签或无标签时再关窗口。测试：`nativeui/tabs_keyboard_test.go` `TestCmdWClosesActiveTabThenWindow`。
2. **G4 标签循环**（S）。`tabs_ui.go:119` 增加 `NextTab`/`PrevTab` 动作，`application/workspace/session.go` 按 `workspaceState.Tabs` 顺序取下一个；只绑 `Ctrl+Tab`/`Ctrl+Shift+Tab`（浏览器约定；macOS 用 `⌃Tab`，不占 `⌘`）。不要选 `⌘⇧[`/`⌘⇧]`（已被列表占用，`shortcut.go:102-105`）、`⌘1–6`（标题）、`Ctrl+PageUp/Down`（编辑器在 `input_production.go:823` 无条件翻页，甚至不看修饰键）。测试：`TestCtrlTabCyclesTabs`。
3. **G5 查找导航**（S）。findreplace 的输入框加 `OnSubmit`，`Shift+Enter` 反向；在 `nativeui/view.go` 的快捷链里加 `⌘G`/`⇧⌘G`（仅当查找面板打开时），复用 `Action{Kind: OpenMatch, Index}`。测试：`search/findreplace/view_test.go` `TestEnterOpensNextMatch`。
4. **G3 右键定位**（S）。在 `input_production.go:74` 的 `Button==1` 分支里，若右键落在选区外则 `setCaretAtPoint`（落在选区内保留选区），再记录图片/图表目标；`virtual_view.go` 的链接/表格判断改为读右键落点。测试：`editor/context_menu_test.go` `TestRightClickMovesCaretOutsideSelection`、`TestRightClickInTableCellShowsTableMenu`。
5. **G2 文件树接线 + `⌘⇧E`**（M）。`explorer/catalog_panel.go:106` 传入 `KeyInput`，由 `Controller.HandleKey` 解析；点击树行时用 `a.treeFocusHandle.Focus(c)`（`filetree/panel.go:114-120` 已有同一路径）把焦点交给树，并读写 `app.go:365` 的 `focusedPanel`；`keybindings/workbench.go:18` 的 `⌘⇧E` 接到根 shortcut 链。测试：`explorer_integration_test.go` `TestTreeTakesFocusAndArrowsMoveSelection`、`TestF2RenamesSelected`, `TestDeleteTrashesSelection`。
6. **G12 Quick Open `↑↓`**（S）。照抄 `search/workspace/view.go:230-260` 的 `OnTextKey` 处理，或补 `c.Shortcut(0, KeyUp/Down)`。测试：`quickopen/view_test.go` `TestArrowKeysMoveSelection`。当前文案已在承诺，属"文案与实现不符"。
7. **G15 `Esc` 退出面板**（S）。在 `nativeui/view.go:430` 的 Esc 链加"当前面板打开 → 关闭/回正文焦点"，与 Vim 序列取消（`api.go:394` 的 `Cancel`）保持一致。测试：`nativeui/panel_escape_test.go`。

### P1 — 高价值

8. **G6/G11/G24 标签栏指针三件套**（S）。中键关闭（读 `PressedButton()==2` 或 `HandleInput` 的 `Button==2`）；空白条用 `WindowDoubleClicked()` 新建标签（`ui/element.go:2162` 专为此设计，保留拖动窗口）；双击 pill 固定（需要 tab 模型的 pinned 字段，可后置）。测试：`tabs/view_test.go` `TestMiddleClickClosesPill`、`TestDoubleClickEmptyStripOpensTab`（需先给 MyGo `Tester` 补 `MiddleClickAt`，`headless.go:754-810` 目前只有主键与次键）。
9. **G22 `⌘T` / G8 卡片 `⌘`+单击开新标签**（S/M）。`run.go` File 菜单加 `New Tab` → `tabs.New`；`vaulthome/view.go:592`、`:716` 读 `ClickModifiers()`，`⌘`/`Ctrl` 时走 `openNoteInTab`（本来就会新建 tab）。树不要动 `⌘`（已用于多选），改用 `⌘⌥`+单击或右键"在新标签打开"。测试：`vaulthome/view_test.go` `TestCmdClickOpensNoteInNewTab`。
10. **G10 文档缩放**（M）。`view.go` 根级维护 zoom 因子，`InputZoom` 与 `Ctrl`+滚轮改它；键盘用 `⌘⇧=`/`⌘⇧-`/`⌘⇧0`（避开 `⌘=` 的标题键），或提供设置项。测试：`editor/zoom_test.go` `TestCtrlWheelZoomsDocument`、`TestPinchZoomsDocument`（`InputZoom` 事件可直接构造）。
11. **G7 链接新标签**（M）。`production_editor.go:178` 的 `OnLink` 增加修饰位（或新增 `OnLinkInNewTab`），`input_production.go:309` 传入 `ev.Mods`；`app.go:3029` 按修饰位选 `openNoteInTab`/当前 pane。测试：`editor/link_click_test.go`。
12. **G9 中键后台标签**（M）。先让会话支持"打开但不激活"（`openNoteInTab` 的 activate 参数），再在树/卡片接中键。
13. **G18 行操作**（M）。`key()` 里加 `Alt+↑/↓`（移动行）、`Shift+Alt+↓`（复制行）、`⌘⇧K`（删除行，需先与"代码块"冲突取舍）、`⌘L`（选行）；原语已存在（`vim_native_commands.go:156` `nativeSelectLine`、`:173` 行选区扩展）。测试：`editor/line_ops_test.go`。
14. **G23 焦点出口**（S/M）。`Esc` 在无选区时把焦点交给面板/标签栏（与 G15 同一条链），或在设置里提供"Tab 不缩进"。测试：`editor/focus_exit_test.go`。

### P2 — 有价值但不紧急

15. **G20 提示平台化**（S）。`commandpalette/catalog.go` 的 `Hint` 改为按 `runtime.GOOS` 生成（`ui` 的 `shortcutText()` 未导出，不能在 app 侧直接复用；可在 `locales` 里按平台出文案）；补齐其余命令的提示；段落/格式菜单项补 `Accelerator`。测试：`commandpalette/catalog_test.go` 断言 Windows 下不含 `⌘`。
16. **G21 图片预览一致性**（S）。`Ctrl`/`⌘`+滚轮缩放、普通滚轮平移（对齐 `mermaidpreview/content.go:150`）、双击复位；单击不关闭（避免误触）。
17. **G19 `⌘⇧C` 复制为 Markdown**（S）。挂在已有的 `CopyAs(blockcopy.Markdown)` 上。
18. **G17 关闭历史**（M）。`application/workspace` 记录最近关闭的 tab 快照，`⇧⌘T` 恢复。
19. **G16 侧栏列表多选**（M）。给侧栏列表引入与文件树相同的 `selectionAnchor` + `ClickModifiers` 语义，再补 `Shift+`单击。
20. **G14 拖拽文本**（L）。在选区上挂 `Drag`，drop 时把源范围移动到落点（走已有事务以保证一次撤销）；同时支持拖到其他应用。测试：`editor/text_drag_test.go` `TestDragSelectionMovesSource`。
21. **G25 `⌥` 吞字符**（S）。`shortcut.go:48` 的 `alt` 分支加上 `!command` 条件，或在 macOS 上改用 `⌃⌥` 前缀；补一条真实按键测试（`syntax_test.go` 已有 `h.key(ui.Cmd, ui.KeyB)` 的写法可参考）。
22. **G13 Linux 中键粘贴**（L）。需要 MyGo 先提供 primary-selection 剪贴板；在此之前不做，避免半成品。

### P3 — 明确不做（有文档依据）

- **多光标 / `Alt+click` 加光标**：`docs/editor-interaction-plan.md:50` 明确"尚未实现多光标"，且 `docs/vim-support.md:37-39` 把多选区列为后续。不要用 `Alt+click` 做半套。
- **Vim 文本对象、宏、寄存器、Ex 命令、dot-repeat**：`docs/vim-support.md:37-39`。
- **文件树同级排序**：`docs/directory-tree-interactions.md:12`，拖动只用于移动，不产生排序。
- **文件项写入系统剪贴板**：`docs/directory-tree-interactions.md:53`，第一阶段不承诺 Finder 剪贴板。
- **手动刷新树（`R`）**：`docs/directory-tree-interactions.md:51`，watcher 自动更新。
- **参考产品的额外快捷键**（Tab/→ 精炼、`⇧⌥` 过滤、`⌘L` 复制链接）：`search/workspace/surface.go:136-140` 明说"本应用没有，故意不画"。
- **触控板竖滑滚标签栏**：`tabs/view.go:1085`，竖滑留给页面；不要"修"。
- **滚轮穿透浮层**：`wheelscope` 的 §24k 规则（`docs/visual-consistency-log.md:33-39`），浮层吃掉自己的滚轮是设计。

## 附录 A：验证方式

- **代码检索**（均为 `native/` 下、排除 `.mygo` 依赖）：
  - `KeyDown|KeyPress|keymap|Shortcut`、`ui\.Cmd`、`ui\.Ctrl`、`ui\.Shift`、`ui\.Alt` 全量列点；
  - `Shortcut(` 40 处逐条读参数（含菜单项）；`OnShortcut|OnWindowShortcut` 5 处；
  - `Clicked()|DoubleClicked|RightClicked|ClickModifiers|Clicks|ContextMenu|DragWindow|WindowDoubleClicked`；
  - `Button == 2`、`Button == 1`、`InputZoom|InputScroll|HandleInput|ObserveInput|DroppedFiles|DropData|DragEnded`；
  - `HandleKey|StandardPanelBindings|VimPanelBindings|FocusRouter|focusedPanel|KeyInput` 追踪生产调用者——这是 G2 的判定依据；
  - `focusedPanel`、`treeFocusRequested`、`focus.FocusRouter`、`keybindings.NewKeySequenceMatcher` 的引用点。
- **读过的关键文件**（除本文引用行外）：`nativeui/app.go`、`view.go`、`run.go`、`tabs_ui.go`、`tabs_navigation.go`；`editor/{input_production,editor_edit_host,virtual_view,block_drag,link_drop,scrollbar_thumb,horizontal_scroll_adapter,table_host,vim_native_commands}.go`；`tabs/view.go`；`explorer/{catalog_panel,api}.go`；`filetree/{view,state,keybindings,panel}.go`；`commandpalette/{view,catalog}.go`；`quickopen/view.go`；`search/workspace/{view,surface}.go`；`search/findreplace/view.go`；`agent/view.go`；`imagepreview/view.go`；`mermaidpreview/content.go`；`settings/view.go`；`sidebar/view.go`；`vaulthome/view.go`；`previewcard/view.go`；`shell/app_layout.go`。
- **框架侧**（判断"有没有原料"）：`ui/{handler,input,element,keys,list,menu,popovermenu,base}.go`、`ui/headless.go`（Tester 能力）、`internal/platform/surface.go`；`muse-editor-src/text/vim/vim.go`。
- **文档交叉核对**：`README.md`（"Typora's keys"）、`docs/editor-interaction-plan.md`、`docs/editor-model.md`、`docs/vim-support.md`、`docs/directory-tree-interactions.md`、`docs/search-anytype-surface.md`、`docs/drag-and-drop.md`、`docs/block-actions-audit.md`、`docs/tab-preview-snapshot-plan.md`、`docs/page-and-table-appearance.md`、`CHANGELOG.md`、`website/index.html`。
- **测试检索**：`tester.Key(` 41 处、`RightClickAt` 若干；没有任何中键或用例覆盖标签键盘；`explorer_integration_test.go` 无键盘用例（G2 未被端到端验证过）。本文未运行测试，也未修改任何产品代码。

## 附录 B：假设与不确定项

1. **"用户预期"的引用来源**：Chrome/Firefox（中键关页、双击空条开页、`Ctrl+Tab`）、VS Code（`⌘W`、`⌘⇧T`、`⌘G`、行操作、`⌘`+单击打开到侧边）、Obsidian（`⌘`+单击文件新标签、中键标签、双击标签固定）、Typora（格式键与 `⌘⇧C`）。这些是约定，不是 Muse 的既有承诺；Muse 的既有承诺以 §5"接线点"列出的文档为准。
2. **`⌘O` 的冲突**：`app_test.go:146` 把"`⌘O` 打开工作区搜索"固定为行为，故本文不把它算作缺口，只记为与 VS Code/Typora 的约定差异；真正的"打开文件"没有快捷键（`run.go:304`）。
3. **G25 是推断**：`⌥` 组合被 `Shortcut()` 返回后 `input` 返回 true，但系统是否仍补发 `InputText` 取决于平台与 IME；需真实 mac 按键验证，故标"很可能"。
4. **G2 的"未接线"**以静态调用图为准：`HandleKey` / `StandardPanelBindings` / `FocusRouter` 都没有生产调用者。若另有外部接线（不在本仓），结论需修正；未做运行时验证。
5. **行号可能漂移**：工作树里 `nativeui/app.go`、`imagepreview/view.go` 等文件有其他改动未提交；本文行号按当前工作树读取，合入后请以符号名（`closeTab`、`HandleKey` 等）为准。
6. **计数口径**：键盘按 §3 的表格条目计，一条可含多个键位组合（如 `⌘C/⌘X/⌘V/⌘⇧V`）；Vim/Helix 未计入 64 条默认条目；鼠标按交互组而非元素实例计；§2 与 §5 的缺口编号一一对应。
7. **未审计**：Windows 原生菜单的实际加速键分发（`internal/windows/menu.go`）、Linux GTK 菜单的按键等价行为、以及真实触摸屏上的引脚手势，均只依据工具包文档与代码推断。
