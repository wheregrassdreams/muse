# internal/editor 独立化：调研与目标设计

> 状态：E0–E6 已实施，E7 独立 module 未做（可选）；原私有 `muse-editor` 引擎已内联为
> `editor/core/`（2026-12-15）。**不是冻结设计**；冻结的是
> [`shell-design.md`](shell-design.md)，本文只针对编辑器。
>
> 范围：`internal/editor` 是否/如何独立成一个基于 MyGo 的 Markdown 编辑器；
> 对照 ArcMD 与 MyGo `ui/editor`。§1–§6 是只读调研（2026-12-14），实施进展见
> §12 与 §13。

## 0. 结论

- **当前 `internal/editor` 不能直接作为独立库**：它是 Tarn 的应用级编辑面，
  依赖 21 个 `internal/ui` 包、9 个 Tarn 领域包、私有 `muse-editor`，`Options` 61 字段，
  `Editor` 约 204 行字段声明、109 个公开方法。
- **核心编辑模型可以复用**：源码唯一状态、字节偏移、Session/事务、布局/渲染分层是好的；
  独立化主要是**公开 facade + 依赖倒置 + Options 收口**，不是重写编辑算法。
- **MyGo `ui/editor` 是最值得直接复用的组件**：通用代码编辑器 + diff viewer，
  我们目前只用了它的 `TokenKind`/`Theme`/`LanguageFor`，浪费了 `DiffView`、`FindBar`、
  `Buffer/State/View`、LSP、completion、hover、folds、多光标等能力。
- **ArcMD 是富文本 Markdown 编辑器的架构参考，不是可复用库**：`document`（7.3k 行，无 UI）
  的边界值得学，但 `editor` 70.7k 行、120 个 Options 字段、5.3k 行 `markdown.go`
  正是 model-first 的成本样本；不要整体照搬。
- **我们的 text-first 方向应保留**：源码即文档、字节稳定，总代码量明显小于 ArcMD；
  独立化应补宿主 API/主题/文本注入，而不是换成全局 model-first。

## 1. 调研对象与方法

| 对象 | 版本 | 许可 | 来源 |
|---|---|---|---|
| ArcMD | `Ciao1019/ArcMD` HEAD `e500e09`（v0.9.0） | MIT | 浅克隆 `/tmp/arcmd` |
| MyGo `ui/editor` | `github.com/egoist/mygo v1.0.0-beta.12` | MIT | 本机 module cache |
| 我们的 `internal/editor` | 当前分支 | — | 源码 + `go list` 依赖分析 |

方法：读源码/包文档/依赖边，统计生产 LOC 与公开 API；没有做运行时 benchmark，
ArcMD/MyGo 的数字来自当前 checkout/module cache，升级后可能变化。

## 2. ArcMD 的 editor 职责

### 2.1 分层

ArcMD 把编辑器拆成：

- **`internal/document`（7,310 生产行，15 文件，无 UI 依赖）**
  - 版本化富文档模型（当前 v13）：块、行内 marks、表格、分栏、callout、折叠、图片、
    注释、frontmatter、页面 icon/cover；
  - `Engine`：编辑事务、undo/redo、snapshot、JSON 编解码、source map；
  - `ImportSource` 保留原始 Markdown，未编辑块导出时原样保留。
- **`internal/editor`（70,736 生产行，105 文件）**
  - `View(e *Editor, o Options) ui.Element`；
  - 输入/IME、布局/虚拟化、Markdown 导入导出、表格/分栏/callout/annotation/whiteboard/
    database/mindmap/PDF/Book embed、评论、书签、大纲、小地图、slash menu、find、AI/插件菜单；
  - `Options` 120 字段，`Editor` 约 340 行字段声明；依赖 18 个 internal 包。

### 2.2 做得好的地方

1. **`document` 完全无 UI 依赖**：模型、事务、序列化可独立测试；这是干净的 model 边界。
2. **`Page` + `Theme` 注入**：`Options.Theme *ui.Theme` + `Options.Page`，
   `View(e, Options)` 是函数而不是 god object 方法，宿主配置显式。
3. **`ImportSource`/`ExportMarkdown`**：未编辑块保留原文，编辑块只重写局部；
   这是 model-first 里难得的保真机制。
4. **增量布局/索引**：`virtualize.go` 1,531、`sourcemap.go` 1,456、`fenwick.go` 113、
   `measure.go` 83、`viewupdate.go` 198；值得对照我们的 `textlayout`/虚拟滚动。
5. **块级局部模型**：表格/分栏/callout 等是“局部 model + source span + 确定性回写”，
   和决策 19 允许的混合形态一致。

### 2.3 不要照搬的地方

- 全局 model-first：`markdown.go` 5,311 行、editor 70k 行是代价样本；
  我们的 text-first 不需要这层。
- `Options` 120 字段、`Editor` 340 行字段：比我们更 god object，不是目标。
- 强 app 耦合：editor 依赖 18 个 internal 包，不是可分发库。

## 3. MyGo `ui/editor` 的职责

### 3.1 它是什么

**通用代码编辑器 + diff viewer**，不是 Markdown WYSIWYG：

- `Buffer`：文本、行尾、语言、`Edit`/`Undo`/`Redo`/`Snapshot`/`EditRemote`；
- `State`：选区、折叠、滚动、主题、绑定、多光标、find、blocks、LSP、completion、hover、diagnostics；
- `View(st *State) ui.Element`：虚拟化行视图、行号、折叠、scrollbar、hscroll、IME、
  find bar、completion、hover；
- `DiffView(d *DiffState)`：split/unified diff、词级 diff、折叠未变行、新侧可编辑；
- `FindBar`：Query/Replacement/Matches/Next/Previous/Replace/ReplaceAll；
- `SetBlocks([]Block)`：行间插入元素；
- `Theme`/`DefaultTheme`：语法 token 主题；
- LSP、snippet、patch、git diff、multi-cursor、keymap、Markdown 代码语义
  （列表续行、fence 等）。

规模：**23,223 生产行 / 43 文件**。它是可嵌入的 MyGo 组件，`View(st)`/`DiffView(d)` 直接返回 `ui.Element`。

### 3.2 边界

- 没有 Markdown 块模型、表格/图片/公式/白板/富文本 WYSIWYG；
- ArcMD 的 `AGENTS.md` 明确写“禁止使用 MyGo 的 `ui/richtext`、`ui/editor` 或本地复制编辑器组件”，
  因为他们要做富文本；我们的 WYSIWYG 也自研，这一点方向一致；
- 我们的编辑器目前只用了 `uieditor.TokenKind`/`Theme`/`LanguageFor`，没有用它的 `View`/`DiffView`。

## 4. 我们的 `internal/editor` 现状

### 4.1 数据

```text
17 个包
root 生产 29,328 行
Editor 约 204 行字段声明
Editor 公开方法 109
Options 字段 61
直接依赖 internal/ui/* 21 个包
直接依赖 Tarn 领域包 9 个
```

依赖里没有 `internal/shell`、`internal/application`、`workspace`、`config`、`agent`、`platform`；
测试也没有 shell/application。这是好的。

直接依赖：

- MyGo：`ui`、`style`、`transfer`、`ui/editor`、`ui/richtext`
- 私有引擎：`muse-editor` 的 `text/*`、`markdown/*`（15 个包）
- Tarn UI：21 个 `internal/ui/*`（theme、icons、widgets、scroll、motion、markdown、mainarea、zlayers、hosting…）
- Tarn 领域：`document/frontmatter`、`document/types`、`vault/links`、`search/quickopen`、
  `i18n`、`typography`、`markdown/images`、`markdown/render/math`、`cache`
- `internal/copy`

### 4.2 职责

| 层 | 内容 | 独立编辑器归属 |
|---|---|---|
| 核心编辑 | 源码、Session、事务、撤销、选区、Vim/Helix、输入、布局、渲染、块、表格、图片/公式、IME、导航 | 编辑器核心 |
| MyGo 视图 | `View()`、`Render()`、滚动、悬浮工具条、块控件、导航栏、上下文菜单 | 编辑器视图 |
| 宿主能力 | 图片读写、剪贴板、文件拖放、链接打开、预览回调、outline 回调 | Host/Capabilities 端口 |
| Tarn 产品语义 | wiki link、frontmatter 隐藏、quick open 排序、i18n、主题、页面 header/edge | 可选扩展或注入 |

`Editor` 实现了 `internal/ui/panes/hosting.Content`（`Render()`/`Close()`），
这是 Tarn pane 契约，不属于独立编辑器核心；应留在 `internal/shell/noteeditor`。

### 4.3 独立化阻塞

1. `internal/` 路径 + 21 个 `internal/ui` 包（独立 module 的最大阻塞）。
2. 主题全局：45 处 `theme.`，`View()` 直接 `ui.Current().Theme()`；无 `Theme` 注入。
3. i18n 硬编码：113 处 `i18n.*`；无 `Text` provider。
4. 领域依赖：frontmatter 11 处、vault/links 6 处、quickopen 3 处、document/types 若干。
5. `Options` 61 字段：Header/Edge/WikiLink*/Preview/SaveImage/DropFiles/Clipboard/Capabilities 混在一起。
6. `Editor` god object：约 204 行字段、109 个公开方法。
7. 私有 `muse-editor`：独立分发前必须发布固定版本或纳入编辑器模块。
8. `Render()` 是 pane 适配，不是核心。

## 5. 三方对比

| 维度 | MyGo `ui/editor` | ArcMD editor | 我们的 editor |
|---|---|---|---|
| 定位 | 通用代码编辑器 + diff | 应用级富文本 Markdown | 应用级 text-first Markdown WYSIWYG |
| 状态模型 | `Buffer`+`State` | `document.Document`+`Engine`（model-first） | `muse-editor` Session + 源码偏移 |
| 视图入口 | `View(st)`/`DiffView(d)` | `View(e, Options)` | `(*Editor).View()` |
| 主题 | `Theme` 注入 | `Theme`+`Page` 注入 | 全局 `ui.Current().Theme()` |
| Markdown | 代码高亮/列表续行/fence | 5,311 行导入导出 + `ImportSource` | 源码即文档，无独立序列化层 |
| 富块 | 无表格/图片/公式/白板 | 表格/分栏/callout/annotation/whiteboard/database/mindmap | 表格/图片/公式/Mermaid/callout |
| 扩展性 | 通用 State/Options | 120 Options，强 app 耦合 | 61 Options，强 app 耦合 |
| 生产代码 | 23,223 行 | 70,736 + 7,310 行 | root 29,328 + 子包，约 42k |
| 可独立复用 | 是 | 否 | 核心可，边界未做 |

## 6. 可复用清单

### 6.1 MyGo `ui/editor`（优先）

1. **`DiffView` / `DiffState`**：AI 提案 diff、历史版本 diff、git diff；split/unified、
   词级高亮、折叠未变行、新侧可编辑，全部现成。
2. **`FindBar` / `FindQuery` / `Replace`**：regex/whole-word/case/in-selection、matches 计数、
   replace one/all、状态信号；可替换或包一层 `features/search/findreplace`。
3. **`Buffer` + `State` + `View`**：source mode、`.go`/`.json` 等代码文件、代码块编辑器；
   行号、折叠、LSP、find、多光标、语法主题都现成。
4. **LSP / completion / hover / diagnostics / inlay hints**：代码块/代码文件的补全、悬浮、诊断。
5. **`Theme.Tokens` / `DefaultTheme`**：统一代码 token 颜色，减少我们自定义调色。
6. **`SetBlocks`**：source mode 行间插入图片/预览/控件。
7. **`Snapshot` / `EditRemote` / `Patch`**：外部编辑（AI/文件变更）与 patch 语义。
8. **测试/基准**：滚动、wrap、diff、LSP、fold、多光标 goldens/benchmarks 可作基线。

**不要**用 MyGo editor 替换 Markdown WYSIWYG 核心；它是行式代码编辑器。

### 6.2 ArcMD（选择性）

1. **`Page`/`Theme` 注入 + `View(e, Options)` 函数**：独立编辑器最该学的 API 形态；
   但 Options 要分组，不学 120 字段。
2. **UI-free `document` 边界**：不是改成全局 model-first，而是对**块级局部模型**
   （表格/分栏/callout）采用“model + source span + 确定性回写”。
3. **`sourcemap.go`/`ImportSource`**：局部模型回写的参考。
4. **`virtualize.go`/`fenwick.go`/`measure.go`/`viewupdate.go`**：增量布局/索引，
   先 benchmark 再决定是否借鉴。
5. **富块产品实现**：表格/分栏/callout/annotation/whiteboard/database/mindmap，
   作为后续产品能力参考，不进独立编辑器核心。

### 6.3 不采用

- 全局 model-first；
- ArcMD 的 5,311 行 `markdown.go`；
- 120 字段 Options / 340 行字段的 Editor；
- 用 MyGo editor 做 WYSIWYG。

## 7. 目标设计

### 7.1 两种“独立”

| 级别 | 含义 | 可行性 |
|---|---|---|
| A. 同仓库公开包 | 根 `editor/`，外部可 import `.../editor`；仍可用 Tarn `internal/ui`/公共领域 | 中等，2–4 周 |
| B. 独立 module/repo | 单独 Go module；不能 import Tarn `internal/*`；UI/engine 需公开或内置 | 大，1–2 个月 |

建议先做 A，再评估 B；A 的 facade 和 ports 是 B 的基础。

### 7.2 目标目录

```text
editor/                         公开 facade
├── editor.go                   Editor / New / Source / SetSource / commands
├── view.go                     View(e *Editor, opts Options) ui.Element
├── options.go                  Options 分组
├── theme/                      Theme 契约 + 默认主题
├── text/                       Labels/Text provider
├── assets/                     ImageLoader / Clipboard / FileSaver
├── links/                      LinkResolver / WikiLinkProvider
├── preview/                    PreviewHost
└── internal/                   现有实现：session/layout/render/input/blocks/table/vim/ime/navigation
```

`internal/shell/noteeditor` 继续做 pane adapter；`hosting.Content` 只在 adapter 里实现。

### 7.3 公开 API

```go
func New(src string, opts Options) *Editor
func (e *Editor) Source() string
func (e *Editor) SetSource(src string)
func (e *Editor) Replace(from, to int, text string)
func View(e *Editor, opts Options) ui.Element
func (e *Editor) Close()
```

`View(e, opts)` 与 MyGo/ArcMD 一致，主题和宿主配置显式；`Editor.View()` 可保留为兼容 shim。

### 7.4 Options 分组

```go
type Options struct {
    Behavior Behavior
    Theme    Theme
    Text     Text
    Assets   Assets
    Links    Links
    Host     Host
}

type Host interface {
    Invalidate()
    OpenLink(url string)
    SaveImage(data []byte, ext string) (string, error)
    DropFiles(paths []string)
    Preview(kind PreviewKind, payload any)
}
```

- `Behavior`：字号/行高/智能排版/软换行/Vim/光标动画/搜索脉冲等；
- `Theme`：颜色、标题阶数、圆角、代码 token；
- `Text`：所有 UI 文案；
- `Assets`：图片加载/保存、剪贴板、文件系统；
- `Links`：普通链接、wiki link、embed、hover；
- `Host`：窗口失效、打开链接、预览、拖放。

零值必须可用；宿主只实现自己需要的部分。

### 7.5 可选扩展

- `SourceFilter`：frontmatter 隐藏/遮罩；
- `WikiLinkProvider`：`[[...]]` 补全/解析；
- `SuggestionRanker`：wiki 候选排序（现在用 `search/quickopen`）；
- `FileKindResolver`：`.go`/`.json` 等代码模式；
- `PreviewHost`：image/diagram/table 预览。

这些不应成为核心依赖。

### 7.6 依赖规则

| 包 | 可以 import | 禁止 import |
|---|---|---|
| 公开 `editor` | MyGo、`editor/ports`、`internal/editor`（facade 适配） | `editor/core` 除外的 Tarn 领域包、shell、application（由守卫约束） |
| `editor/core/*` | 自身子包、标准库、`gse`/`goldmark`/`go-text`/`sketch` | 其他 Tarn 包（含 `README` 中的 facade）、MyGo、`internal/*`、Tarn 领域包 |
| `internal/editor/*` | `editor/core`、`editor/ports`、MyGo、`internal/ui`、公共 markdown/images/math | `internal/shell`、`internal/application`、Tarn 领域包、`panes/hosting` |
| 独立 module（E7 可选） | MyGo、engine、公开 UI/theme | Tarn `internal/*`、Tarn 领域包（除非改成端口） |

### 7.7 与 shell 的关系

- `internal/shell/noteeditor` 只做 pane 适配、App 回调映射；
- shell 不进入编辑器核心；
- 编辑器的 `View` 返回 MyGo 元素，宿主决定放在哪里。

## 8. 迁移路线

| 阶段 | 内容 | 验收 | 相对工作量 |
|---|---|---|---|
| E0 | 依赖审计 + `check-editor-architecture.sh`（禁 shell/application） | 脚本绿；当前树无违规 | 0.5 天 |
| E1 | 公开 `editor/` facade；`internal/editor` 作为实现层；`noteeditor` 适配 | build/vet；headless 测试；外部 `examples/editor` 可 import | 3–5 天 |
| E2 | Theme/Text 注入：去掉 45 处全局 theme、113 处 i18n | 主题/文案可替换；测试绿 | 3–5 天 |
| E3 | Options 分组 + Host/Assets/Links/Preview 端口 | Options ≤ 6 组；宿主只实现需要的部分 | 3–5 天 |
| E4 | 领域扩展：frontmatter/wikilink/quickopen/filekind 端口 | 核心不再 import vault/search/document/i18n | 3–5 天 |
| E5 | 复用 MyGo editor：DiffView / FindBar / source mode / code files | AI diff、findreplace、source mode 试点 | 1–2 周 |
| E6 | Editor 拆分 state/view/controller；移除核心 `hosting.Content` | 字段/方法下降；pane 适配在 noteeditor | 1–2 周 |
| E7 | 独立 module / 公开 UI / engine 发布（可选） | 独立 `examples/editor` 构建；无 Tarn internal | 1–2 个月 |

E1–E4 是“可嵌入的 Tarn 编辑器”；E5 是“复用 MyGo 成熟组件”；E7 才是真正独立 module。

## 9. 风险 / 非目标

**风险**

- text-first 与 model-first 的路线冲突：不引入 ArcMD 全局 model；只做块级局部模型。
- MyGo editor 不能替代 WYSIWYG；混用两个编辑器时，焦点/IME/undo/选区要统一。
- 21 个 `internal/ui` 包是独立 module 的硬阻塞；先做同仓库公开包更现实。
- ~~私有 `muse-editor` 必须发布或内置，否则外部无法构建。~~ 已解决：引擎内联为 `editor/core`（2026-12-15）。
- Options/Host 迁移会影响所有调用点；需要分阶段、保持兼容 shim。

**非目标**

- 不重写编辑算法；
- 不把 Markdown 源码改成全局富文档模型；
- 不把 MyGo editor 当作 Markdown WYSIWYG；
- 不在本轮改 shell 设计。

## 10. 下次开工清单

1. 决定 A（同仓库公开包）还是 B（独立 module）；建议先 A。
2. 加 `scripts/check-editor-architecture.sh`：禁 shell/application；列出允许的 UI/domain 边。
3. 试点 MyGo `DiffView`（AI 提案/历史 diff）和 `FindBar`（findreplace）。
4. 试点 MyGo `View(State)` 做 source mode / `.go` 代码文件。
5. 做 `Theme`/`Text` 注入 spike，先替换 editor 的全局 theme/i18n 各一处。
6. 建 `examples/editor`：一个 MyGo 窗口只 import 公开 `editor`，打开/编辑/保存 Markdown。
7. 再决定是否进入 E7 独立 module。

## 12. 实施进展（2026-12-15）

| 阶段 | 状态 | 提交 / 说明 |
|---|---|---|
| E0 | 完成 | `0c0216a7`：`scripts/check-editor-architecture.sh` 禁 shell/application；E4/E6a 后进一步禁领域包、`internal/copy` 与 `panes/hosting`，并打印允许边 |
| E1 | 完成 | `0c0216a7`：公开 `editor/` facade（`New`/`Source`/`SetSource`/`Replace`/`View`/`Close`）、分组 `Options`、`examples/editor`；内部实现仍在 `internal/editor` |
| E2 | 完成 | `d72e1cf2`：`provider.Theme`/`provider.Text` 注入，核心不再直接读全局主题/文案；零值回退内置默认 |
| E3 | 部分 | `0c0216a7`/`bf35b079`：`Behavior/Theme/Text/Assets/Links/Host` 六组，Assets/Links/Host 端口已映射；Header/Edge/Outline/Capabilities 仍由 shell 直接接线，未进入公开 facade |
| E4 | 完成 | `bf35b079`：`editor/ports` 公开领域契约；核心不再 import `cache/document/i18n/platform/search/vault/internal/copy`；shell 侧适配在根包 `editor_ports.go`/`editor_text.go` |
| E5 | 试点 | `d6b7d938`：`editor.Diff` 封装 MyGo `DiffView`（AI/历史 diff），`editor.Source` 封装 MyGo 代码编辑器（Buffer/State/View、查找条、折叠）；示例与单测覆盖，shell 集成仍待推进 |
| E6a | 完成 | `e9c459b1`：核心移除 `hosting.Content`，改为 `View`/`DrawPageChrome`/`Dispose`；`internal/shell/noteeditor` 做 pane 适配 |
| E6b | 完成 | 本次：`Editor` 顶层字段 201→18，拆出内嵌 `editorState`（104 字段：解析/选区/表格/rail/wiki/搜索缓存）与 `editorView`（79 字段：布局/滚动/光标/指针/绘制）；行为不变。公开方法面未变（109），E6 后续可把仅 shell 通过嵌入使用的命令方法收进 noteeditor 适配 |
| E7 | 未做 | 独立 module / 公开 UI（可选）；引擎已内联在 `editor/core`，当前剩 20 个 `internal/ui` 包（44 条边）与 4 个公共库（6 条边） |

说明：E6b 后 `internal/shell/editor/surface` 已折回 shell 根包
（`internal/shell/editor_ports.go`），因为冻结的 shell 目标树不允许该子包；
`sh scripts/check-architecture.sh` 恢复全绿。


## 13. 引擎内联：editor/core（2026-12-15）

原私有模块 `github.com/wheregrassdreams/muse-editor` 已内联为本仓库的 `editor/core/` 目录：

```text
editor/
├── editor.go / view.go / options.go / diff.go / source.go   # 公开 facade
├── ports/                                                    # 宿主扩展契约
└── core/                                                     # headless 引擎
    ├── text/                                                 # buffer/session/vim/layout/navigation
    ├── markdown/                                             # syntax/source/table/inline/paragraph/render...
    └── testdata/commonmark/spec.json                         # 一致性测试夹具
```

- 只搬了 Tarn 实际使用的 `text/` 与 `markdown/*` 子包；原引擎里的结构化块引擎根包
  `editor`、`block/*` 和 `markdown` 根 codec 没有被 Tarn import，未搬入，避免多出第二套
  闲置文档模型。
- 根 `go.mod` 删除 `github.com/wheregrassdreams/muse-editor`；`gse`/`goldmark`/`sketch`
  提升为直接依赖，版本与原引擎一致。`GOWORK=off` 可直接构建，不再需要私有仓库凭证。
- `scripts/check-editor-architecture.sh` 新增 headless 守卫：`editor/core` 在 Tarn 内只能
  import 自身子包，且不能 import MyGo；`scripts/check-architecture.sh` 把 `./editor/core/...`
  纳入公开包无 `internal` 依赖检查。
- `editor/core/README.md` 记录来源、边界和许可证；`markdown/syntax/internal/incremental/LICENSE`
  随其 parser fork 一起保留。原引擎的 `markdown/codec.go`/`codec_test.go` 及块模型未搬入。

## 14. 参考

- ArcMD: <https://github.com/Ciao1019/ArcMD>（MIT；v0.9.0，HEAD `e500e09`）
- ArcMD `AGENTS.md`（明确禁止 MyGo `ui/richtext`/`ui/editor` 做富文本）
- MyGo: <https://github.com/egoist/mygo>（MIT；`ui/editor` v1.0.0-beta.12）
- MyGo `ui/editor/doc.go`、`state.go`、`buffer.go`、`view.go`、`diffview.go`、`parts.go`
- 本仓库：[editor-convergence.md](editor-convergence.md)、[editor-model.md](editor-model.md)、
  [architecture-target.md](architecture-target.md)
