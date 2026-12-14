# Tarn 架构重组计划

> **状态（2026-12-14）**：这是 `reorg/tarn` 结构重组的执行记录，不是唯一现行计划。
> 分支后来合入了 MyGo v1 迁移（见 [mygo-v1-migration.md](mygo-v1-migration.md)）并进入
> `wip/integration-*`；未勾选项可能已被后续结构取代。现行目标分层见
> [architecture-target.md](architecture-target.md)，当前代码树见
> [architecture.md](architecture.md) 的 “Current structure”。
>
> 分支 `reorg/tarn`，基线 `6c2cf0c3`（ui/redesign-20261128）。每完成一项勾一项；有出入就
> 改这里，不改别处。每阶段完成并验证后由主会话做一次 commit（消息 `reorg(phase N): …`），不 push。

## 已定决策

1. 项目更名 **tarn**（muse 是 fork 遗留名）。module 路径改为 `github.com/wheregrassdreams/tarn`，与目录搬家同一次完成。
2. module 提到仓库根：`cmd/` + `internal/`，去掉 `native/` 层。
3. 编辑器是自研的，作为专门模块：`internal/editor`，同一 Go module 内的独立目录（不拆成单独 Go module——它依赖 locales/theme/images 等应用包，且引擎契约要求引擎不依赖 MyGo）。
4. `platform` 保留，压成一个包 `internal/platform`。
5. 开发工具集中到 `tools/`，删掉不影响产品构建。前置条件是倒转耦合：字体选择进 settings，删 TabStyle/IconSet 分支、每帧 ResetBoxes、SetCanvasShift，窗口菜单的 Style Lab 项。fontlab 保留为 stylelab 面板的一个 section，合并两边重复的 helper。`native/fonts` 是产品资源，留在产品侧。
6. 自建框架 `internal/ui`（不是换回裸 MyGo，是自己封装归拢）。zlayers 的页面裁剪盒机制保留；overflowfade 的 shader 保留；QuietScroll 的 700ms 策略保留；块拖拽快照保留。真正删除的只有死代码：`interactions/focus`、`framework/overlay`、`interactions/commands`（ActionDispatcher 从未接线）、`editor/session`（与 EditingPort 重复）。
7. `hosting` 取消：窗格部分进 `panes`；模态开关状态由各 feature 用普通字段持有（`ui.Modal` / `DialogBase`）。浮层只剩 `popup` 一个包（定位、停留、scrim、菜单模型 + 页面裁剪盒）。
8. previewcard 更名 **peek**；`framework/preview` 更名 **viewer**；两者是同一产品概念（只读预览）的两个形态，共享目录 `internal/ui/preview/{peek, viewer}`。
9. vault 做成一个系统：吸收 `vault/{files,index,links,watch}`、`application/vault`、`application/vault/{files,iconpreferences}`；`symbols` 的位置感知改写并入 `document/frontmatter`；迁移引擎名词化为 `vault/migration`；`RenameType` 用例与 `.muse/symbols.json` 声明表为 `vault` 根的文件；不设 `typerename` 包。`document` 与 `search` 在 vault 之外平级（依赖方向 document ← search ← vault）。`workspace` 暂不改名（可选：session/layout）。
10. 重复实现合并：Place×3、Entry/Source×2、QuickOpenMatch×2、frontmatter 解析×3、笔记摘要结构×6、键盘循环×5、行绘制×6、scrim×4、定位×7、停留×3、菜单模型×3、悬浮图片卡×3、查看器 controller×3、icon button helper×12、字阶×3、Rect 转换×4。
11. 死代码删除：`interactions/focus`、`framework/overlay`、`notepreview`（无引用）、`explorer/filetree` 视图层、`native/vaulthome.test`（33 MB）、fontlab 无调用方的窗口代码。
12. **UI 层收拢（2026-12-10 修订）**：`internal/app` 保留**根包 + feature 子包**，不合并为单一扁平包。原因：22 个 feature 各有 `ViewModel/Action/Host/Content/Snapshot/Controller` 等同名导出符号，完整扁平化需要数百个符号前缀改名，并会把 app 变成万行级神包；当前根包依赖子包、子包间无环的方向已经满足可理解性。只保留已完成的低冲突合并（diagnostics/settings）作为文件前缀规则的样板；`mermaidpreview` 已按命名统一恢复为子包。
13. 编辑器包结构：根 + `render`、`textlayout`、`ime`、`surface`、`navigationrail`、`blocks/{table,media,inline}`；`feedback`/`navigation`/`inputadapter`/`paragraph` 并回根；`blockcaps`、`floattoolbar`、`blockactions`、`dragghost` 从 framework 移入编辑器；`copy` 并入编辑器；只有 `surface` 可以 import 应用层。
14. 标识符改名（工具批量做）：Host、Snapshot、Session、Place→Position、Quiet→Muted、Band→TitleBar、Eyebrow→SectionLabel、Ghost→DragImage、Corridor→HoverZone。实测修正（tools/refactor/renames-p6.tsv）：Snapshot 实为 14 个顶层声明（逐包定名）；Place 是 3 个不同类型（逐个 gopls 改）；Host 有 69 个复合字面量键；Band/Ghost/Eyebrow 是字段级词、sed 可改；Corridor 本仓库无出现；Quiet 2 处 sed 可改。策略：sed 仅限 Quiet/Eyebrow/Band/Ghost；Snapshot/Place/Session/Host 一律 gopls（tools/refactor/rename-ident.sh --strategy gopls，含 LSP 批量驱动 cmd/rename-driver）；gorename 实测漏跨包引用，弃用；引擎侧限定引用（如 tablemodel.Snapshot）必须排除在 sed 范围外（实测 3 处编译错误）。（2026-12-13 备注：在飞代码仍有旧名残留，如 `ui/preview/viewer.Policy.Band` 未改成 `TitleBar`，按本决策改名，目标名不变，不因在飞改动回退。）
15. `check-architecture.sh` 整体重写为依赖方向检查（go list 实现）。
16. **业务模型化原则（owner，2026-12-08）**：上层业务只接触业务实体和渲染视图——app 不处理源码与 fs；vault 把文件抽象成业务模型（Document：类型/标题/带类型属性/正文/链接），frontmatter 与 YAML 只存在于 document/vault 内部，UI 零感知（properties 绑定 PropertySet 实体，不解析 YAML）；正文源码只有 editor 与 findreplace 允许接触，peek/home/linkpreview 等只读展示一律消费渲染视图（editor 页面快照或只读渲染管线）；editor/渲染引擎是文本层（源码↔渲染的唯一主人）。**布局信号**：vault/document/search/platform 为公共包（外部可导入，vault=完整可独立使用的基于 fs 的笔记系统，不带编辑壳），其余全部 internal/；vault 经自身端口用 fs，cmd 装配时注入 platform 适配器。
17. **实体与类型命名（owner，2026-12-08）**：通用实体 `vault.Document`；`Note` 是默认 Type（富文本 markdown），不是实体名；image/audio/video 是各自独立的 Type，不设 Media 父类型；`Type.Category`（text/image/audio/video/data）为扁平粗分类，驱动图标/预览/索引；共享属性走字段库（组合）；类型继承这类成熟产品都不做的复杂功能明确不上。
18. **集合收敛为单一 `query` Type（owner，2026-12-08）**：不建静态 collection——手动/层级归类归 folder（fs 既有概念），跨维度圈定走"成员属性 + query"；Notion 无静态集合（只有数据库+属性）是最强先例。名字取 `query` 而非 `view`：view 携带布局语义（Notion/Linear 的 view=过滤+布局），我们存的是一条可执行查询，字面对应 `search/query.Parse` 语法（Logseq 同名先例）。未来布局（网格/看板）作为 query 文档的属性，不提前占 view 一词。
19. **编辑器长轨（owner，2026-12-08）**：P5 先在 UI 内把选区/命令各统一到一套（无论如何要做）；之后以独立渐进轨道向引擎收敛——CodeMirror 式 State/View 边界：引擎（`text.Session` 扩展）拥有文档状态/事务/选区/命令注册表/位置代数，UI 退为纯视图（视口、块视图工厂、输入翻译、手势、反馈）。不变式：UI 不持有编辑状态副本。取向：文本优先（源码即文档，块作锚点 widget），不做**全局**模型优先（markdown 无损往返是研究级难题，ArcMD 的 5,279 行 markdown.go 是代价样本；完整对照与演进路线见 docs/editor-model.md §8）。增补（2026-12-09）：允许**块内结构化模型**（table 优先）作为投影层混合形态——局部 model + 确定性 span 回写，源码仍是真相；只有块级 codec 证明字节稳定后才评估全局模型优先。
20. **本地优先路线（owner，2026-12-08）**：c→b→a 三步——(c) 仅实时协作会话（文件仍纯 markdown）；(b) **日志兼容**：运行时状态仍是引擎 session，每个事务双写一条 Yjs update 按文档落盘，多设备合并=更新日志并集回放收敛（git 传输，CRDT 顺序无关）——落地即获得"git 合并永不丢字"；(a) CRDT 即状态，挂决策 19 的引擎边界定案之后。(b) 的库选定 **reearth/ygo**：纯 Go 零 FFI（CGO_ENABLED=0 原样成立，优于 yffi/purego 方案）、CI 对 yjs@13.6.30 fixture 逐字节兼容验证、V1/V2 全覆盖、MIT、v1.x API 稳定；实现时注意其三个已知约束：Transact 闭包内禁读（死锁）、Transact 不随 panic 回滚（先校验后写入）、Y.Text 按 UTF-16 索引（与引擎偏移一致，对账一次即可）。**增补（Tolaria 变体，2026-12-08）**：Tolaria 桌面端不用 Yjs（仅 Web 多人协作），markdown 始终权威，Yjs 快照是可丢弃缓存；git 进来的编辑用行级三路合并回账，冲突复制分叉。他们为此付出 BlockNote 序列化非字节稳定的代价（33 篇仅 1 篇无损往返，专门造了 sourcePreserve 保全层）——**我们的引擎字节稳定，天然免掉这层，这是文本优先（决策 19）的结构性红利**。由此并列一个更便宜的变体 **(b′)：会话级 Yjs + 落账三路合并**（Tolaria 配方且无需保全层；单人 git 流根本没有 Yjs，Yjs 只存在于 (c) 的实时会话内；复用 document 现成的 merge/rebase session，无 (b) 的日志压缩/二进制 diff 问题）。(b) 与 (b′) 在引擎边界定案后并列评估，(c)→(b′)/(b)→(a) 顺序不变。
21. **Tolaria 借鉴（owner 调研 refactoringhq/tolaria，2026-12-08；20.7k 星，TypeScript）**：
    - **`_` 前缀系统键**：tarn 私有的系统键（`_icon`、`_display`、`_archived`、`_pinned`…）落盘 frontmatter 并对属性面板隐藏；**生态通用键（title/tags/aliases/date）保持裸名**，即便系统维护——互操作优先于命名整齐。变更检测（内容哈希）必须排除系统键，防"保存触发脏"自指循环；日期取值链：YAML `_created` → git log（有 git 时批量）→ fs birthtime/mtime 兜底。
    - **frontmatter 语义关系**：含 `[[...]]` 的键动态成为语义关系；`Relation` 进 PropertySet 类型集（第一类公民，含校验），动态规则作为 schema 外键的回退；多值数组必须支持。vault/links 图分两条边通道（正文反链 / 关系引用），反链面板分栏是 P5 UI 活。与决策 18 协同：关系可被 query 文档过滤。
    - **Type 定义即库文件**（21-3）：`type: Type` 的普通笔记声明类型（图标/颜色/钉住字段/排序/新文档默认值/模板）。是 P3c schema 端口的非默认实现；P3c 只做端口 + **识别**，创作体验放后续；坏类型文件回退默认注册表（不拖垮 vault）；元类型 `Type` 在默认注册表引导。
    - **语义与渲染解耦**：`_display` 类 per-Document 渲染覆盖仅记观察，P3c 后评估。
    - **派生缓存放库外**：搜索索引/缩略图已在 OS 缓存（cachepath）；增量是 **vault 稳定身份**——`.muse/vault-id`（UUID，不用路径哈希，防移动/改名失效）；git-HEAD 增量扫描与 git log 时间戳仅对 git 仓库启用，git 可选（桌面用户未必装）。
    - 来源标注：sourcePreserve 命名、"33 篇仅 1 篇无损"、桌面端不 import Yjs 三项来自调研记录，公开面未逐条复核；yjs fixture 版本号（13.6.30）与 Tolaria 根 package.json 实际锁定（13.6.29）差一个小号，实现 ygo 对接时再核对。标签模型差异（Tolaria 仅 frontmatter 数组，无行内 #tag）是产品决策，模型两侧兼容，不现在定；其 wikilink 不支持 `#标题`/`^块` 锚点，是我们对它的超集（vim/表格块寻址需要），保持现状。
22. **vault 注册表子系统（owner 提议，2026-12-08）**：vault 增加名词子模块 `registry`，作为**键语义的唯一权威**——统一回答"这个键/类型是什么"：系统键（`_` 前缀，21-1）、字段目录条目（P3c）、关系键（21-2）、类型声明（现 `.muse/symbols.json` 并入，未来含 21-3 文档式类型）三层来源合并出有效注册表。`type_rename` 从独立用例降为 registry 的一个操作；**迁移器即现有 `vault/migration` 引擎**——任何 registry 变更产生迁移计划（改名类型已有；改名字段/字段改型/删字段 = 新计划类型，沿用 journal/undo）。注册表文件自身的格式版本迁移也走同一路径（读旧 `symbols.json` 一次性升级，复用 fontlab.json 迁移模式）。偏好分层：**系统字段的启用/停用/排序/钉住**是偏好（扩展现有 FieldDisplayPreference）；**自定义字段**是字段目录条目（用户键，无 `_` 前缀）；计算字段（如字数）是未来类别。排期：P3d（P3c 落地后，见阶段表）。

23. **模块边界收口（owner，2026-12-08）**：`exporter` 独立为 `internal/exporter`（名词包），依赖 `document` 与渲染引擎，拥有格式选择、Markdown→HTML→PDF、导出文件名与写盘端口；`document` 删除 `export.go`，不 import `muse-editor/render`，**不为导出保留薄接口**——`document.Record` 值本身足够，只有测试确实需要注入时才加端口。`document` 只保留 typed `Property` 与持久化生命周期；type/status/date/structure 的本地化展示归 properties/UI，`document` 不再 import `internal/i18n` 做展示。`InspectDocument(source, path, metadataReader)` 一次解析返回 `Properties/YAMLSource/Valid/Error/Facts/Body`，不再暴露 `frontmatter.Parsed`，adapter 不再二次解析。公共包（vault/document/search/platform）不得 import `internal/*`：P6 把 `internal/events` 改端口/回调、frontmatter 的 i18n 错误改 typed error，并由 `check-architecture.sh` 强制。
24. **文件粒度：高内聚大文件（owner，2026-12-10）**：允许把一个 feature 的 state/actions/view 收进一个大文件（ArcMD 式），目标是同 package 内的“局部可完整阅读”，减少跨文件导出与跳转。边界：只在同一 feature/package 内合并，不跨 feature 造 god file，不合并 app 根与 feature 子包；测试可独立成 `_test.go`（也可随实现同文件，按可读性）。ArcMD 的 5k 行 `markdown.go` 是全局模型序列化器，不作为 feature 文件的目标规模。试点选 `backlinks`（10 文件）→ `backlinks.go`（必要时拆 `backlinks_test.go`），合并前后测 LOC/文件数/构建测试，再决定是否推广到 tablepreview/quickopen/outline。
25. **preview 家族合并（owner，2026-12-13，取代 2026-12-11 命名决策）**：三个 previewer 合并为**一个** feature 包 `internal/shell/features/viewer`——`image.go`/`table.go`/`mermaid.go` 三个薄 kind 文件，加共享 `session.go`（生命周期、缩放/平移、按压/关闭、invalidate）与 `host.go`（`hosting` 句柄装配）；`internal/ui/preview/viewer` 保持**纯渲染契约**（`Model`/`Policy`/`Content`/`Render`），不做 feature 宿主；`<subject>preview` 包名（`imagepreview`/`tablepreview`/`mermaidpreview`）全部退役。同名不同层由 import 别名区分（`viewer` 与 `uiviewer`）。图片页同批：不再有独立页包，图片 body（适配位图、点击开 viewer、解码失败文案、上下文复制、只读 media 投影）并入 note editor 的页 surface（`internal/shell/editor/surface`，media body：`media.go`/`media_view.go`），page frame/header/metadata/lifecycle 由 note editor 页提供，`internal/shell/features/imagepage` 删除；lightbox/viewer 仍独立（它是 overlay，不是页）。（本条即目标架构：在飞分支收尾前旧包可能短暂共存，按本条推进，不据此回退。）
    - 理由：三个 previewer 重复的是同一套生命周期（host handle / self-close / invalidate）、缩放平移与按压手势——按 subject 各抄一遍只统一了 `hosting.Content` 契约、没统一实现；图片页重复的是 note 页的 frame/header/metadata 与打开-恢复链。直接来自 owner 2026-12-13 的用户决定（当日指令优先于早先设计）。
    - 保留：行为/视觉测试随迁保留（dismiss、zoom、press、toolbar、图片页 chrome 与 note 页对照），合并不放松验收；`Session`/`Host` 是共享实现而非新抽象层，kind 文件只留各自的 content/verb。
    - 取代范围：P5c-2b/P5c-2c/P5f 与决策 12 中关于 `mermaidpreview`/`imagepreview`/`tablepreview`/`imagepage` 的命名结论一并失效；其中“不把 feature 扁平化进 app 根”的结论与包名无关，保留。
    - 旧文（superseded 2026-12-13）：~~`viewer` 只指通用查看器 `internal/ui/preview/viewer`；feature 宿主用 `<subject>preview`：`tablepreview`（表格渲染预览）、`mermaidpreview`（mermaid 全屏预览）、`imagepreview`（图片全屏预览）；图片**页面/tab** 用 `imagepage`（原 `imagedocument`）。三者都实现 `internal/ui/panes/hosting.Content`，统一的是契约而不是包名；不把 table/mermaid/image 都改叫 viewer。~~ 该命名已废：`imagepage` 不再存在，三个 previewer 用统一的 `viewer` feature 包。

## 目标结构

```
<repo root>                        module github.com/wheregrassdreams/tarn
├── cmd/tarn/                      唯一入口
├── vault/                         公共：完整可独立使用的 fs 笔记系统（不含编辑壳）
├── document/                      公共：单篇笔记模型（Note 实体、属性、frontmatter、types）
├── search/                        公共：索引与查询（不知道 vault 存在）
├── platform/                      公共：OS/文件适配器（实现 vault/document 的端口）
├── internal/
│   ├── app/                       界面，扁平包（window_/tabs_/sidebar_/frame_/home_/…）
│   ├── editor/                    根 + render, textlayout, ime, surface, navigationrail, blocks/{table,media,inline}
│   ├── ui/                        自建框架
│   │   ├── theme/ icons/ widgets/ list/ popup/ motion/ drag/ scroll/ edgefade/
│   │   ├── image/ commands/ panes/
│   │   ├── markdown/              只读渲染
│   │   └── preview/{peek, viewer}/
│   ├── workspace/                 窗口会话与布局状态
│   ├── settings/                  config
│   ├── agent/                     agent 类型 + 用例
│   ├── i18n/                      locales
│   ├── boot/                      进程装配（原 native/app，P5 并入 app 或 cmd）
│   └── nativeui/                  P3b 过渡名：现 UI 树原样搬入，P4/P5 拆解为 app/editor/ui
├── tools/                         删掉不影响产品
│   ├── stylelab/ fontlab/(section) shots/ searchbench/ mdshot/ searchprobe/
│   └── refactor/                  本次重组用的批量改名脚本（长期保留）
├── docs/ resources/ website/ scripts/
```

依赖方向（脚本强制）：
- `cmd/tarn → internal/*, vault`
- `internal/app → internal/editor, internal/ui, vault, document, …`
- `internal/editor → internal/ui, document, …`（仅 `editor/surface` 可 import 应用层）
- `internal/ui → 仅 MyGo`（不 import app/editor/领域包）
- `vault, document, search, internal/{workspace,settings,agent} → 不 import MyGo、app、editor`；vault 不 import internal/*
- `platform → 实现 vault/document 定义的端口，不反向`
- 任何 internal 包不得 import `tools/`
- `internal/` 下除 editor/surface 与 findreplace 外，禁止 import document/frontmatter（渲染分层：只读展示消费渲染视图，不碰源码细节）

## 阶段

### P1 修复构建 ✅（2026-12-08，未提交）
- [x] go.work 镜像指向正确；mygo replace 检查
- [x] 引擎副本过期：`blocks/table/operations.go:21` 调 `Controller.InsertRowBefore`，磁盘引擎没有该方法。先试 `go mod download` 固定版本后去掉本地 replace；否则找更新的镜像（其他 worktree 的 deps）
- [x] 本机无 gcc：确认 `CGO_ENABLED=0 go build ./...` 通过
- [x] `go vet ./...` 干净；至少一个 UI 测试包 headless 通过（验证测试基线）

P1 事实记录（2026-12-08）：
- 根因：c767d88f（ui/table-affordances，已在本分支祖先链里）给 muse-editor 加了 `Controller.InsertRowBefore`，改动只存在于写该提交时的磁盘副本（.mygo 被 gitignore，未同步上游）。muse-redesign 的副本是旧快照（缺该方法）；固定 pseudo-version `v0.1.0-muse.1.0.20261207131234-bb0197db6cf4` 下载失败（模块走 SSH，本机无密钥）；已发布 tag v0.1.0-muse.1..4 均无该方法。全机扫描 19 个 worktree，只有 muse-table-affordances 的副本含该方法（3 个文件与 muse-redesign 副本不同：table/structure_operations.go、edit/table.go、edit/edit_test.go），其自带测试通过，与 operations.go/e2e_flow_test.go 在 c767d88f..HEAD 间零 diff，即为本代码所配对的引擎状态。
- 改动一：`cp -r` muse-table-affordances 的 muse-editor-src → 本 worktree `native/.mygo/deps/muse-editor-src`（gitignore 覆盖 `**/.mygo/`，副本内无 .git，git status 保持干净）。
- 改动二：go.work（untracked，`.git/info/exclude` 忽略）仅改 muse-editor replace 指向本 worktree；mygo replace 检查过无需改（muse-lab-inset-scale 路径存在、是 Muse worktree（branch lab/inset-scale）、mygo-src 为 `module github.com/egoist/mygo` 且含 MUSE_PATCH 的 GradedBlur）。最终 replace 行（逐字）：
  - `replace github.com/wheregrassdreams/muse-editor => /home/zane/Workspace/code/projects/muse-reorg-tarn/native/.mygo/deps/muse-editor-src`
  - `replace github.com/egoist/mygo => /home/zane/Workspace/code/projects/muse-lab-inset-scale/native/.mygo/deps/mygo-src`
- go.mod/go.sum 未动。
- 结果：`CGO_ENABLED=0 go build ./...` 一次通过（本机无 gcc，MyGo 纯 go 实现成立）；`CGO_ENABLED=0 go vet ./...` 干净；smoke 包全绿（zlayers、motion、search 5 包、blocks/table 共 8 包，headless）。
- 全量 `CGO_ENABLED=0 go test ./...`（约 9 分钟）：108 包 ok，17 包 FAIL。失败归因：多数因本机缺 libgobject-2.0.so.0（MyGo 回退 "text will not show"，文字塑形/几何断言失败）——环境限制，非本分支问题；真实失败两个：`application/vault/files` 的 TestFileUseCasesOwnCatalogPathResolution panic（比较不可比较类型，测试代码 bug）；`nativeui` 的 TestE2ETableCmdEnterAddsRow（插入静默返回 false，行被原位覆盖）——该失败在 c767d88f 提交时即存在（测试与 dispatch 代码自该提交零改动），为基线事实，留待后续阶段处理。
- **headless 测试修复（2026-12-08）**：
  - 根因与机制：本机实为 WSL2 **NixOS 25.11**（无 `/usr/lib` 与 `/etc/ld.so.cache`）。MyGo Linux 文字引擎（`internal/text/pango_linux.go`）经 `purego.Dlopen` 必需加载 `libgobject-2.0.so.0`、`libpango-1.0.so.0`、`libglib-2.0.so.0`、`libpangocairo-1.0.so.0`、`libcairo.so.2`，可选加载 `libharfbuzz.so.0`、`libpangoft2-1.0.so.0`、`libfontconfig.so.1`（headless 渲染不依赖 GTK3）。全部 `.so` 与 fontconfig 配置（`/etc/fonts/fonts.conf`，含 DejaVu Sans / YaHei / SimHei）已在 `/nix/store` 就绪，仅因 `LD_LIBRARY_PATH` 未包含而触发 `text will not show` 回退。
  - 修复方式（Mode B / 非侵入包装）：新增 `tools/headless/{test.sh,README.md,.gitignore}`。`sh tools/headless/test.sh [args]` 在 Linux/NixOS 下通过 `ldd` 从 `/nix/store/*-pango-*/lib/libpangocairo-1.0.so.0` 自动推导同 ABI 闭包目录写入 `LD_LIBRARY_PATH`（仅含 MyGo 探测库，不污染 glibc；兼容非 NixOS `libs-root/` 本地解包与系统安装，并兼容 P3 前后 `go.mod` 位置）。
  - 验证结果（P3a 合并后 112 包基线，经 `sh tools/headless/test.sh -count=1 ./...`）：`text will not show` 警告由 **2100 → 0**；16 个对照目标包中失败用例数由 **148 → 107**（46 个文字塑形/几何用例转绿；`sidebar`、`framework/previewcard` 整包转绿；`framework/markdown` 3 个塑形失败全清仅余 1 个色值断言；`vaulthome` 卡片渲染转绿仅余 2 个 alloc 性能门）。
  - **新预期失败基线（14 个确定性失败包 + 1 个并发时序抖动包）**：经真实塑形验证，P1 误归为 libgobject 的多数剩余失败实为 **非环境问题**（macOS `Cmd`/CoreText 假定、过时色值/布局常量、性能门或真实 bug）：
    1. `vault/files`（原 `application/vault/files`，已知 bug：`TestFileUseCasesOwnCatalogPathResolution` panic）
    2. `nativeui`（10 失败：含已知 `TestE2ETableCmdEnterAddsRow`、高度/淡出/悬停预览/多窗与中文 locale 文本断言）
    3. `nativeui/workbench/features/editor`（72 失败，较无库 93 减 21：大量为 Linux 下 `ui.Cmd=Ctrl` 与 macOS `ModMeta` / Vim `Ctrl+V` 冲突，另有真实塑形新暴露 2 项 `TestInlineMathSessionSourceStyle/invalid_TeX`、`TestVirtualScrollNeverReshapesLaidOutText`）
    4. `nativeui/workbench/features/editor/inputadapter`（1 失败：Linux `ui.Cmd` 映射到 Ctrl 而非 `ModMeta`）
    5. `nativeui/workbench/features/editor/surface`（1 失败：`TestSaveActionsCommitSaveAsThroughApplicationWorkflow`）
    6. `nativeui/workbench/features/editor/textlayout`（3 失败：Pango/DejaVu 度量与 fastlane/胶水断言差异，含新暴露 `TestFastLanePaintsIdentically/latin-justified`）
    7. `nativeui/workbench/features/imagedocument`（1 失败：`TestImagePageStartsWhereANoteStarts` 43.00 vs 44.34）
    8. `nativeui/workbench/features/naviconpicker`（**真实塑形新暴露** 1 失败：`TestWheelOverTheIconPickerStaysInThePicker`，有真实文字高度后滚轮坐标未命中网格）
    9. `nativeui/workbench/features/tabs`（6 失败，原 7 减 1：布局常量 36/24、12/0、420/374）
    10. `nativeui/workbench/features/vaulthome`（2 失败，原 4 减 2：`TestHomeScrollAllocations{,AtScale}` 9980 allocs/frame）
    11. `nativeui/workbench/framework/markdown`（1 失败，原 4 减 3：色值断言 `TestBearTypographyAccentAndNeutralCode`）
    12. `nativeui/workbench/framework/shell`（4 失败：布局/alpha 常量断言，与塑形无关）
    13. `platform`（原 `platform/filesystem/configstore`，1 失败：默认配置字段断言）
    14. `theme`（2 失败：对比度与暗色正文色值断言，与塑形无关）
    - 另：`nativeui/workbench/features/editor/blocks/media`（`TestDataImageAssetsDoesNotRetainSettleReusedPixels`）全量高负载下偶发时序失败，单独运行 `ok`（非环境问题）。

### P2 清障与工具倒转 ✅（2026-12-08，未提交）
- [x] 删死代码（决策 11 清单）。grep 实证后的出入：
  - 已删：`interactions/focus`（零引用，含测试）；`features/notepreview`（零引用）；`native/vaulthome.test`（33 MB）；`explorer/filetree` 视图层（panel.go/model.go/image_preview.go + view.go 只留值类型；projection.go 只留目录投影；连带删 explorer/catalog_panel.go、api.go 的 RenderPanel/快照类型/RenderTrashDropTarget、nativeui/view.go 的 renderFilesSurface 及其测试——该链唯一入口 renderFilesSurface 仅被一个测试调用，sidebar 走的是 state 控制器路径不受影响）。审计名单里的 filetree/rows.go 实为活代码（sidebar_ui.go:217 经 Controller.Rows 调 BuildRows），未删。
  - **未删（偏差）**：`framework/overlay`。审计称仅 linkpreview/overlay.go 一个文件在用；实测 linkpreview 的 controller/view/overlay + 三个测试文件与 nativeui/app.go（Anchor 类型）都在 import，是活代码。保留。
- [x] 字体族/字重进 settings。`config.Font{Document,Heading,Code,Chrome}FontChoice{Family,Weight}`，零值=未选择=平台链+typography 默认（与原 !fontlab stub 完全一致）；权重规整到 0/300..900。迁移在 configstore.LoadPreferences：settings.json 无 font 段且目录下有 fontlab.json → 只迁移有 family 的 slot、原子写回 settings.json、删 fontlab.json（一次性，避免日后再把显式"系统字体"覆盖回旧值）。生产读取点全部切换：editor_font.go（参数化 config.Font）、app.go configureActiveNote/tablePreviewFont、view.go chromeFont(a.fontChoice())、settings RuntimeSettings.Font；editor 侧 fontlab 覆盖改为 Options 新字段 HeadingFont/BodyWeight/MonoWeight。迁移行为有单元测试。
- [x] 删 TabStyle/TabClose/IconSet 分支——保留 stub 默认（Resident/Solid/Lucide）。tabs/view.go 全部分支（joined/tinted/glass 涂装、hover 关闭、RegisterBox）；icons.go 两处 Solar 分支 + solar.go/zenfolder.go 及其 stub（Zen 双层文件夹动画 drawFolderMark 一并删除）；sidebar RegisterBox 三处。icons/zen/ SVG 资产目录无任何 Go 引用，未在本阶段处理（记录待办）。
- [x] 删每帧 ResetBoxes（view.go）、guides.go+guides_off.go 整体删除、SetCanvasShift/SetPaperShift + canvasShift/paperShift/shifted（theme/chrome.go 回到纯常量）、styleslab_window.go + styleLabWindow 字段 + run.go "Style Lab" 菜单项与 OnReady 开窗。
- [x] stylelab/fontlab 搬 tools/stylelab（单一程序）：own go.mod（`module tools/stylelab`，`replace muse => ../../native` + 两条本地镜像 replace——**不采用 go.work use 方案**，这样 `mv tools` 后 go.work 不需要改，native 构建从不依赖 tools/）；faces.go+fonts/ embed（fetch.sh 随迁，路径已改）；旧 configDir/readState/save 重复 helper 由 configstore 取代；renderHeader/closeButton 合并进 panel.go。工具把四行选择写进 settings.json 的 font 段（muse/config + configstore），产品下次启动读取。旧 stylelab 开关（icon/tab/guides/canvas/paper）无产品读者，未搬。
- [x] mdshot、searchbench（各自 go.mod，同 replace 模式）、experiments/searchprobe（自带 go.mod，git mv）、shots.sh+shotsdiff.go → tools/shots/（内部路径已更新；nativeui/shots_test.go 位置未动）。scripts/build-fontlab.sh 删除（用法并入 tools/stylelab/README.md）；dev.sh 去 stylelab 默认 tag；play.sh 去 --stylelab/--plain 与 lab 挂载；go.sh 本就没有默认 lab tag。相关文档路径（architecture/building/tantivy-search/search-index-plan/frame-inset）已同步。
- [x] 验收：`CGO_ENABLED=0 go build ./...` 绿；`go vet ./...` 干净；全量 `go test ./...` 失败包集合 ⊆ 基线（基线 16 包，P1 记录 17 含 quickopen，本次运行 quickopen 未失败）；`grep -rn 'muse/stylelab\|muse/fontlab' native --include='*.go'` 排除 .mygo 后 0 命中；TabStyle/TabClose()/IconSet()/ResetBoxes/SetCanvasShift 0 命中；`mv tools /tmp && go build ./...` 通过（tools 可整体丢弃）。

### P3 module 到仓库根 + 更名 tarn
- [ ] module 根上移：go.mod 到根，`module github.com/wheregrassdreams/tarn`
- [ ] 用 tools/refactor 脚本批量改 import（约 1600 处）+ `muse/` 路径段
- [ ] cmd/muse-native → cmd/tarn；`muse-vault-item` → `tarn-vault-item`；MUSE_* → TARN_*（脚本处理，先列出清单人工过目）
- [x] 目录归位：application/* 并入领域包；platform 22 包合一；document/search/vault 按领域合并做（symbols 的位置感知改写并入 document/frontmatter；迁移引擎名词化为 vault/migration；RenameType 用例与 .muse/symbols.json 声明表为 vault 根的文件；不设 typerename 包；vault 吸收 iconpreferences；Entry/Source、QuickOpenMatch、frontmatter、摘要结构体合并）
- [ ] resources/logo muse-icon 改名；scripts/CI 路径更新；README/website 品牌文案
- [ ] 待确认（不阻塞）：用户数据目录 Muse→Tarn 迁移；macOS bundle id；更新公钥/发布渠道名
- [ ] 验收：构建+测试绿；架构脚本（旧版只跑 import 部分）无违规

P3a 事实记录（2026-12-08，领域层收拢，未提交）：
- 包数变化：`native/` 从 **141 → 112**（-29 包）。`native/application/` 与 `native/symbols/` 整体删除。
- **platform 22 → 1**：`platform/filesystem/*`（18 包）+ `platform/{agent,cachepath,externalopener,vaultsearchindexer}` 合为扁平包 `native/platform`（文件按子域前缀命名；`Store`/`New` 按前缀消歧；`VaultFilesSource` 与 `VaultIndexSource` 实现完全一致，合并为一个 `VaultIndexSource` 同时满足 `vault/files.Source` 与 `vault/index.Source`）。同步更新 `native/` 及 `tools/{mdshot,stylelab,searchbench}` 共 53 处 importer。
- **settings**：删除 `application/config`（93 行透传 `Service`），`Repository` 端口与 `ErrRepositoryUnavailable` 迁入 `native/config/repository.go`，4 处调用方直接调端口。
- **agent**：`application/agent` 并入 `native/agent`（无符号冲突；实查 `application/agent` 已无 `locales` import）。
- **workspace**：`application/workspace` 并入 `native/workspace`（保留唯一权威 `workspace.Place`；编辑器内部 `features/editor/place.go` 与 `editor/surface` 的 Place 副本留待 P5）。
- **document**：`application/document` 并入 `native/document`（含 `EditingPort`、`MetadataSource`、`CoreMetadataSource`）。
- **search**：`application/search` 并入 `native/search`；`application/vault.QuickOpenMatch` 与 `search/quickopen.Match` 合并（向 `quickopen.Match` 补 `PathText` 字段并删除前者）。
- **vault 系统**：
  - `Entry`/`EntryKind`/`ErrSkipDir`/`Source` 去重：定义归 `vault/files`，`vault/index` 复用类型别名并嵌入 `vaultfiles.Source`。
  - `application/vault` + `application/vault/links` 并入 `native/vault` 根包（解决 `vault/links ↔ vault` 循环依赖：`vault/links` 保持零 muse 依赖纯图结构，链接导航用例归 `vault` 根包）。
  - `application/vault/files` 并入 `vault/files`；`CreateUntitledNote` / `CreateDefaultFolder` 的 `locales` 调用提升至 UI 调用点（`nativeui/app.go`），领域层零 `locales` import。
  - `application/vault/iconpreferences` → `vault/iconpreferences`。
  - `symbols` + `application/vault/typerename` 按“包必须是名词、操作归属聚合根文件”原则拆解（owner: verbs are not packages）：位置感知 frontmatter 改写/字节拼接并入 `document/frontmatter/splice.go`；多文件事务迁移引擎（Journal/Apply/Undo/Recover）名词化为 `vault/migration`；`RenameType` 用例与 `.muse/symbols.json` 声明表归入 `vault` 根（`vault/type_rename.go`、`vault/type_rename_planner.go`、`vault/type_registry.go`）；不设 `typerename` 包。
- **frontmatter 解析 3 → 1**：`document/frontmatter` 为唯一入口；`vault/index/parse.go` 的快路径扫描器迁入 `document/frontmatter.ScanHeaders` 保持索引吞吐；位置感知标量解析与字节拼接迁入 `document/frontmatter/splice.go`（`ParseScalarFields`/`SpliceBytes`）。
- **摘要结构体**：`vault/index.Match` 设为 `search.Hit` 类型别名；`quickopen.Match` 吸收 `QuickOpenMatch`；`vault/index.Document`、`search.Document`、`quickopen.Candidate` 因语义与依赖方向（`search` 不得 import `vault`）刻意保持独立。
- **偏差（events）**：`native/events`（94 行泛型 `Dispatcher[T]`，零外部依赖，3 处实例化中 2 处为 workspace 事件）保持独立不并入 `document`。
- **验收**：`CGO_ENABLED=0 go build ./...` 绿，`CGO_ENABLED=0 go vet ./...` 干净；所有领域包测试全绿（`platform` 仅含基线已知的 `TestSettingsDefaultsRoundTripAndPrivatePermissions`，`vault/files` 仅含基线已知的 `TestFileUseCasesOwnCatalogPathResolution` panic，零新增失败）。

### P3b module 到仓库根 + 更名 tarn（纯机械，用 tools/refactor）✅（2026-12-08，未提交）
- [x] 目录归位（纯移动，不改内容）：`native/{vault,document,search,platform}` → 根（公共包）；`native/nativeui` → `internal/nativeui`（结构原样，P4/P5 再拆）；`native/app`（装配）→ `internal/boot`；`native/{config,workspace,agent,events,copy,markdown,theme,typography,fonts}` → `internal/*`；`native/ui`（iconlibrary+scrollbar 子包）→ `internal/ui`；`native/locales` → `internal/i18n`（目录+包名，需同步 mygo.json 与 generate.sh）；`native/cmd/muse-native` → `cmd/tarn`；go.mod/go.sum/mygo.json 到根；testdata → 根；删过期的 native/README.md
- [x] module 名 `muse` → `github.com/wheregrassdreams/tarn`（rename-module.sh，实测 1423 处/608 文件）；go.work `use .`；`.mygo` 镜像目录随迁并更新 replace 路径；tools/*/go.mod 的 replace 同步
- [x] `MUSE_*` → `TARN_*`（脚本 sed，先 git grep 列清单）；`muse-vault-item` → `tarn-vault-item`；代码内用户可见品牌串 "Muse" → "Tarn"（窗口标题/菜单；**用户数据目录 Muse 不动**，迁移待确认；resources/website 品牌资产延后）
- [x] scripts/（common/go/dev/test/build/generate/play/worktree/prepare-tantivy/README）与 release.yml、package.json、tools/shots/shots.sh 的 `native/` 路径更新；check-architecture.sh 留待 P6 重写，仅注记
- [x] 验收：开始前自测全量记录失败集为基线；完成后 build/vet 绿、失败集 ⊆ 自测基线；残留检查：`git grep 'muse/'` 于 *.go 为 0、代码/脚本/CI 中 `MUSE_` 为 0（除刻意保留的数据目录串与历史文档）

P3b 事实记录（2026-12-08，纯机械搬家 + 更名，未提交）：
- **目录映射（`git mv`，`native/` 已清空并删除）**：
  - 公共包到根：`native/{vault,document,search,platform}` → `{vault,document,search,platform}`
  - 私有包进 `internal/`：`native/nativeui` → `internal/nativeui`；`native/app` → `internal/boot`（包名仍为 `app`）；`native/internal/cache` → `internal/cache`；`native/{config,workspace,agent,events,copy,markdown,theme,typography,fonts,ui}` → `internal/<same>`；`native/locales` → `internal/i18n`（包名 `locales`→`i18n`，155 处调用重写，`internal/nativeui/app.go` 将 `github.com/egoist/mygo/i18n` 别名化为 `mygoi18n` 消歧）
  - 入口与根文件：`native/cmd/muse-native` → `cmd/tarn`；`native/{go.mod,go.sum,mygo.json,testdata}` → 根；`native/.mygo` → `.mygo`；删除 `native/README.md`；`mygo.json` 更新为 `"dir": "internal/i18n"`；同步更新 12 个 `internal/` 测试文件的 `../testdata` 相对路径与 `internal/theme/one_selection_test.go` 的模块根遍历路径
- **module 与 workspace**：
  - `go.mod`：`module github.com/wheregrassdreams/tarn`
  - `go.work`（untracked）：`use .` + 两条 replace（逐字）：
    - `replace github.com/wheregrassdreams/muse-editor => /home/zane/Workspace/code/projects/muse-reorg-tarn/.mygo/deps/muse-editor-src`
    - `replace github.com/egoist/mygo => /home/zane/Workspace/code/projects/muse-lab-inset-scale/native/.mygo/deps/mygo-src`
  - 改名计数：`tools/refactor/rename-module.sh --apply` 重写 **1423** 处 `.go` 导入/引用（**608** 文件）+ **7** 处 `go.mod` 命中（随后人工修正 `rename-module.sh` 误伤的 4 处非导入 `"muse"` 字面量：`platform/cachepath_cachepath.go` `appDir`、`e2e_flow_test.go`、`findreplace/state_test.go`、`sidebar/brand_name_test.go`）
  - **tools 偏差**：`tools/stylelab`（导入 `internal/config`、`internal/theme`、`internal/nativeui/...`）与 `tools/mdshot`（导入 `internal/markdown`、`internal/nativeui/...`）因 Go 的 `internal/` 可见性规则不能作为独立模块导入根模块的 `internal/*`，故删除 `tools/{stylelab,mdshot}/go.{mod,sum}` 使其归属根模块构建（产品包零导入 `tools/`，删除模拟仍绿）；`tools/searchbench` 只导入公共包 `document/types`、`platform`、`search`，保留独立 `go.mod` 并更新 replace 为 `../..` 与 `../../.mygo/deps/muse-editor-src`；`tools/searchprobe` 无产品依赖未动；`tools/shots/shotsdiff.go` 仅用标准库
- **机械更名**：
  - `MUSE_*` → `TARN_*`：重写 65 个代码与脚本文件（`*.go`、`scripts/*.sh`、`tools/shots/shots.sh`）；`muse-vault-item` → `tarn-vault-item`：2 处（`internal/nativeui/app.go`、`dragdrop/app_host.go`）
  - 品牌串 `"Muse"` → `"Tarn"`：窗口标题/关闭提示（`internal/nativeui/run.go`）、侧边栏与搜索回退名（`sidebar_ui.go`、`view.go`、`sidebar/view.go`）、PDF 导出窗口标题（`mygo_pdf_renderer.go`）、以及 `internal/i18n/{en,zh-Hans}.json`（并经 `sh scripts/generate.sh` 重新生成 `catalog_gen.go`）
  - **刻意保留（数据目录/持久化键/待 owner 确认）**：`platform/configstore_store.go:32` (`filepath.Join(base, "Muse")`)、`platform/recentstore_store.go:27` (`Muse/recent.json`)、`platform/workspacestore_store.go:30` (`Muse/workspace.json`)、`platform/cachepath_cachepath.go:16` (`appDir = "muse"`)、`platform/temporaryimages_store.go:16` (`"muse-images"`)、`platform/vaultsearchindexer_reconciler.go:17` (`--muse-internal-vault-search-indexer`)、`internal/nativeui/run.go:31` (`StateKey: "muse-native"`)、`vault/migration/engine.go:12` (`.muse/migrations`)、`vault/type_registry.go:12` (`.muse/symbols.json`)、`thumbnail/store.go:68` (`muse-thumbnail-v1`)、`search/backend_bleve.go:38-41` (`muse_edge*`/`muse_han*`)、`editor/input_rectangle.go:13` (`x-muse-rectangle+json`)、`resources/`、`website/`、`scripts/build-macos-app.sh`（bundle id）
- **脚本与 CI 更新**：`scripts/{common.sh,go.sh,dev.sh,test.sh,build.sh,generate.sh,play.sh,worktree.sh,prepare-tantivy.sh,README.md}`、`tools/shots/shots.sh`、`package.json`、`.github/workflows/release.yml`。`scripts/check-architecture.sh` 未改（所有 `native/` 路径已过期，留待 P6 重写）。
- **验收**：
  - `CGO_ENABLED=0 go build ./...` 绿、`CGO_ENABLED=0 go vet ./...` 干净、`gofmt -l` 干净；`sh scripts/generate.sh` 正常生成 `internal/i18n/catalog_gen.go`；`tools/{stylelab,mdshot,searchbench,searchprobe,shots}` 全可构建；移走 `tools/{stylelab,mdshot,searchbench}` 后 `go build ./...` 与 `go vet ./...` 均绿
  - 全量 `CGO_ENABLED=0 go test ./...`：基线 84 ok / 16 FAIL / 12 `?`（148 失败用例）→ P3b 后 85 ok / 15 FAIL / 18 `?`（147 失败用例，`document` 转绿，失败包集 ⊂ 基线，0 新增失败用例）
  - 残留检查：`git grep -n '"muse/' -- '*.go'` = 0；代码/脚本/CI 中 `MUSE_` = 0；`*.go` 中 `muse-vault-item` = 0（文档/CHANGELOG 中的历史记录未动）

### P3c 业务模型化（决策 16 落地；在 P4 前做，因为要动 features/{properties,linkpreview,library} 的 import，先于大搬迁可少动一遍）
执行切片（2026-12-08 owner 确认全做，含 query Type）：3c-1 命名让位+模型基座 ✅ → 3c-2 vault.Document 实体 ✅ → 3c-3 面板/库/预览脱 YAML ✅ → 3c-4 query Type 集合收敛 ✅ → 3c-5 核心子系统 README ✅（每个 16 行，含 WIP 行）→ 3c-6 边界清理（exporter 独立 / display 归位 / facts 合流）✅。
- [x] **3c-1 命名让位与模型基座**：`frontmatter.Document → Parsed`、`search.Document → Doc`（gopls）；`document/types` 新增 PropertyKind/Property/PropertySet（Text/Date/Number/List/Select/Checkbox；structure 保为 KindUnknown 行）、系统字段、Category、FieldDefinition/FieldCatalog、Schema 端口与默认实现；`document` 别名再导出；`frontmatter.Parsed.Properties()` 解析一次产出 PropertySet
- [x] **实体命名（owner 已定，2026-12-08）**：通用实体 = `vault.Document`，`Note` 降级为默认 Type 的名字（富文本 markdown）。机械冲突处理：`frontmatter.Document` → `frontmatter.Parsed`；`search.Document` → `search.Doc`；`vault/index.Document` 并入实体（3c-2 执行）
- [ ] **媒体类型区分（3c-1 已落 Category 字段；Type 细分随媒体产品面再做）**：不设 "Media" 父类型——image/audio/video 各自是独立 Type（各有 schema、图标、预览面）；共享属性（如 duration、source）走共享字段库；`Type.Category`（text/image/audio/video/data）只用于驱动默认图标、预览策略（缩略图/波形/播放器）、索引行为（二进制不进全文索引），不构成层次。公共 API（vault/document）不出现 media 一词；"media" 仅留在实现层（editor/blocks/media 渲染分组，P5 时评估是否拆 blocks/image + blocks/math）。框架已带 mp3/ogg/flac/aac 解码与视频组件，未来加音频/视频 Type 是注册类型+字段+预览面的产品工作，模型无需重构
- [x] **document：`PropertySet` 类型模型（3c-1）**（Text/Date/Number/List/Select/Checkbox）+ 系统内置字段（title/type/created/modified 由系统维护，不进用户 schema）
- [x] **document/types：共享字段目录（3c-1）**（全局字段定义一次，类型按引用挑选——组合而非继承）；schema 来源做成可注入端口（vault 独立使用时默认 document/types 注册表）
- [x] **vault：`Document` 实体 API（3c-2）**（Type/Title/Properties/Body/Links/Dates），属性读写内部经 frontmatter，UI 零 YAML；`vault/index.Record` 退为存储记录，`Session.Document` 负责投影；`document.Note → Record` 让出实体名
- [x] **properties feature 改绑实体 API（3c-3）**，删 `document/frontmatter` import；linkpreview/library 的 ad-hoc frontmatter 剥离删除
- [x] **渲染分层规则进契约（3c-3）**：只有 editor/surface 与 findreplace 接触正文源码；peek/home/linkpreview 消费渲染视图
- [x] **集合收敛（决策 18，3c-4）**：只设一个 Type `query`，不建静态 collection；library/collections UI 改为渲染 query 文档，主页集合区= query 列表；查询条件存在 query 文档属性里（`search/query.Parse` 语法字符串或结构化条件属性）
- [ ] **明确不做（延后）**：类型继承（Media←Image 类）；触发条件=出现真实类型家族时，做单亲继承+加载期扁平化+显式覆盖。模板（类型预填值）在继承之前考虑
- [x] **3c-5 核心子系统 README（owner 2026-12-08）**：`vault/`、`document/`、`search/`、`platform/`、`internal/boot/`、`internal/workspace/` 各一个 10–16 行 README（职责/公共面/依赖边界/不变量），让模块看起来是独立高内聚自洽的子系统；不写长文、不复制计划。已落 `vault`/`document`/`search`/`platform`/`internal/boot`/`internal/workspace` 六份，各 16 行，统一含一行 WIP 状态
- [x] **3c-6 模块边界清理（owner 2026-12-08）**：
  - [x] 新建 `internal/exporter`（名词包）：`Request{Document document.Record; Format; BaseURL; Language}`、`Prepare(ctx, req, renderers...)`；拥有 `Format`、`PDFRenderer`/`Writer` 端口、`FileBaseURL`/`ExportBaseName`、HTML 模板；依赖 `document` + `muse-editor/markdown/render`；测试从 `document/export_test.go` 迁入。
  - [x] `document/export.go` 整体删除；`internal/nativeui` 与 dialogs 的导出接线改调 `exporter`；`document` 不再 import `muse-editor/*`。
  - [x] 展示格式化归位：`DisplayPropertyValue`/`IsDateProperty`/`FormatDateValue` 从 `document` 移到 properties feature（或 `internal/display`，若第二个消费者出现）；`document` 只保留 `types.Property.DisplayValue()` 这种无 i18n 的中性格式；相关测试随迁。
  - [x] `InspectDocument(source, path, metadataReader) DocumentSnapshot`：一次解析产出 `Properties/YAMLSource/Valid/Error/Facts/Body`；删 `InspectDocumentProperties` 对 `frontmatter.Parsed` 的暴露；properties adapter 只调一次，去掉二次解析。
  - [x] 守卫：`grep -rl 'muse-editor' document/` 为 0；`document` 公共面不出现 `frontmatter`/YAML 类型；脚本先查这几条，P6 再扩成 go list 全量规则。
  - [x] 验收：build/vet 绿；document/properties/exporter 测试全绿；`./internal/nativeui/...` 失败集 ⊆ 基线（6 包/49 用例，新增 0）；导出产物（md/html/pdf fake）与迁移前逐字节一致。
  - 设计补充（地道的做法）：`exporter.Request` 直接持有 `document.Record`（Path+Source），document 侧**不新增导出端口**；只有 exporter 自己的 `PDFRenderer`/`Writer` 端口，由 app/platform 注入。HTML 模板、`Format`、`FileBaseURL`、`ExportBaseName` 原样搬迁，先搬测试做 md/html/pdf(fake) 逐字节 golden，再改接线，保证零视觉/字节回归。`internal/exporter/README.md` 同样 10–16 行 + 一行 WIP。
  - `document/README.md` 的 Use 改成两个任务型示例：属性面板用 `InspectDocument` 一次解析；持久记录用 `NewRecord`，**不要**把 `NewRecord` + `InspectProperties` 串在同一路径（会双解析）。README 的 Public surface 同步补 `InspectDocument/Facts/Body`。
  - `document/doc.go` 补 5–8 行包合同：owns（Record/PropertySet/Revision/持久化用例）与 does-not-own（编辑缓冲区/渲染/本地化/导出格式），给 godoc 读者一个边界声明；README 保留用法示例。
  - 命名与位置：`internal/exporter` 而非 `export`（动词不是包）；dialogs 只保留 UI 枚举/请求展示，映射在 app 完成；`document` 不 re-export exporter 类型。
- [x] 验收：`git grep -l 'frontmatter' nativeui --include='*.go'` 仅剩白名单（editor/surface、find）；properties 无 YAML 解析（3c-3/3c-6 后实测仅 `features/editor/**` 4 文件）

P3c 事实记录（3c-1，2026-12-08，未提交）：
- 环境切换：本机为 macOS arm64（go1.27.3），与 P1-P3b 的 Linux/WSL2 记录不同。全量 `CGO_ENABLED=0 go test -count=1 ./...` 基线 = **91 ok / 9 失败包 / 73 失败用例**：`internal/nativeui`、`editor`、`editor/surface`、`tabs`、`framework/markdown`、`framework/shell`、`theme`、`platform`、`vault/files`（Linux 记录里的 `imagedocument`/`naviconpicker`/`vaulthome`/`inputadapter` 在本机通过）。后续以"失败包集 ⊆ 本基线"验收。
- 3c-1a 改名：`frontmatter.Document → Parsed`（gopls rename，外部唯一引用 `document/inspector.go`）、`search.Document → Doc`（gopls rename，42 处含接口/接收者/测试/vault/tools；gopls 未加载的 `//go:build tantivy` 文件与独立 go.mod 的 `tools/searchbench` 手工补齐）。`DocumentType`、`vault/index.Document`、`vault/links.Document`、`tantivy.Document` 未动。
- 3c-1b 模型基座（新增 8 文件）：`document/types/property.go`（PropertyKind 七值、Property、PropertySet 插入序+原位覆盖+List 深拷贝、系统字段）、`document/types/schema.go`（Category、FieldDefinition/FieldCatalog 内置 8 字段、Schema 端口+DefaultSchema）、`Type.Category` 与 `Registry.ByID`、`document/property.go` 别名再导出、`frontmatter.Parsed.Properties()`（structure 保为 KindUnknown 行，多值从 YAML node 精确取项，坏 YAML 空集）。
- 验收：`gofmt -l` 空；`CGO_ENABLED=0 go build ./...` 绿；`go vet` 干净；定向 `go test ./document/... ./search/... ./vault/... ./platform/... ./library/...` 仅基线既有失败（`vault/files` panic、`platform` settings 断言），0 新增失败。

P3c 事实记录（3c-2，2026-12-08，未提交）：
- 改名（gopls 工具，`--find` 因类型与 `Index.Document` 方法同名冲突，改用 `--list` 精确定位）：`vault/index.Document → Record` dry-run 8 文件/48 处；`document.Note → Record` 15 文件/86 处；`document.NewNote → NewRecord` 17 文件/33 处。重建的 `tools/refactor/bin/rename-driver` 已还原，无二进制 diff。
- 索引：`vault/index.Record` 增加 `Properties document.PropertySet`；`parseDocument` 复用同一次 `frontmatter.Parse` 的 `.Properties()`；`cloneDocument` 与 Session 克隆均 `Clone()` 深拷贝；Metadata/Headings/Blocks/Links/SearchSnapshot 行为未变。
- 实体：`vault/document.go` 新增 `Document{Path,Title,Type,Properties,Source,Links,CreatedAt,UpdatedAt,Archived,Revision,bodyStart}`；`Body()` 无 frontmatter/越界回退整段 Source；`documentFromRecord` 投影并深拷贝 Properties/Links，空 Type 落 `note`；`Session.Document(path) (vault.Document, bool)`，`IndexPort` 保持 `Record`。
- 消费方：library `VaultPort` 改 `vault.Document`，`Body()`/`Properties.List("tags")` 取代自带 `stripFrontmatter` 与 `Tags` 字段读取；`vault/type_rename.go` 改用实体；app/tabs 的 Title/Source/Revision 调用点兼容。重复的列表提取收敛为 `document/types.PropertySet.List(key)`（大小写不敏感、List 拷贝、逗号回退），vault 与 library 共用。
- 验收：gofmt/build/vet 绿；`vaultindex.Document`、`document.Note`、`stripFrontmatter` 均 0 残留；指定套件仅两个基线失败（`vault/files` uncomparable fixture panic、`platform` settings 断言）；`./internal/nativeui/...` 失败集与 91fd6eda 基线逐用例一致（6 包/49 用例，新增 0；加上 theme/platform/vault/files 即全量 9 包/73 用例）。

P3c 事实记录（3c-5，2026-12-08，未提交）：
- 文档先行：`vault`/`document`/`search`/`platform`/`internal/boot`/`internal/workspace` 各一份 16 行 README，统一含一行 WIP 状态与指向本计划的链接；内容只写职责/公共面/依赖边界/不变量，不复制计划、不写未来才有的包（`internal/editor`、`internal/app` 未创建）。

P3c 事实记录（3c-3，2026-12-08，未提交）：
- 3c-3a（document 投影策略）：`Property.Editable`；`PropertySet.List` 已在前一步；键语义收敛到 `document/types`（CanonicalPropertyKey/IsCoreProperty/IsManagedProperty/OmitFromSummary/IsSecondaryProperty），frontmatter 委托；`document.ProjectProperties` 逐组等价旧 `ProjectInspector`（core 合成/排序/hidden/secondary/summary/omit/legacy created/duplicate canonical/structure 全有对照测试）；`DisplayPropertyValue`/`IsDateProperty`/`FormatDateValue`；`InspectProperties`/`PropertiesSnapshot`/`ValidFrontmatter`/`DocumentTitle`。document 包补 5 个薄委托，UI 不需要 import types。
- 3c-3b（UI 改绑）：properties 的 ProjectionInput 改 `document.PropertyProjection`，Field 映射 `document.Property`（Kind→FieldKind、Editable/Core 能力、List tags 原样拷贝）；adapter 用 InspectProperties/ProjectProperties；app.go 用 DocumentTitle/ValidFrontmatter；library 在 3c-2 已改实体。删除 `frontmatter/inspector.go` 及 `HasField/CoreFields/DocumentType/DisplayValue/IsDateKey/FormatDateValue`；`internal/nativeui` 的 frontmatter import 只剩 `features/editor/**` 4 个文件（渲染/编辑器层白名单），properties/library/linkpreview 为 0。
- 行为保真：Number/Checkbox 的作者原文（`1.50`/`TRUE`）保留在 `Property.Text`，UI Value/DisplayValue 优先用它，避免编辑保存把原文规范化；List tags 不再按逗号拆分（YAML 项含逗号保持一项）；adapter 目前仍调用 InspectProperties + InspectDocumentProperties（facts）导致源码二次解析，留作后续优化。
- 验收：gofmt/build/vet 绿；定向 document/properties/library 全绿；全量 `./internal/nativeui/...` 49 失败 / 6 包，与 3611fa8f 基线逐用例一致（新增 0、缺失 0）。

P3c 事实记录（3c-4，2026-12-08，未提交）：
- 模型：`types.QueryType = "query"`；registry 注册无扩展名 query Type（CategoryText/Markdown/NoteSurface/Icon search，不劫持 .md）；字段目录加 `query`(Text)/`sort`(Select)/`limit`(Number)。
- library：Note 增 Metadata(Type/Tags/Aliases/CreatedAt/UpdatedAt) 与 IsQuery；Kind Query、Snapshot.Queries、Collection.Query/QueryError；query 文档从 Inbox/All/Recent/Archive/Folder/Types 全部排除，只进 Queries；表达式用 `search/query.Parse` + `fields.NewDefaults` 对 Metadata 匹配，自由文本对 Title/Body 全 term 包含；sort=title|recent（recentPaths 顺序，未知值回退 title），limit<=0 不限；解析/未知字段/坏日期/坏 limit 记 QueryError 且不影响其他集合。
- UX（owner 选“复用集合主页”）：侧栏新增 Queries 区（Collections 后、Types 前，可折叠），选中 query 行复用现有集合主页卡片网格；不新增独立页面/路由；query 文档仍是普通 markdown，留在文件树可进编辑器。i18n 加 SidebarQueries（en/zh-Hans）并重新生成 catalog。
- 取舍记录：query 结果默认排除 archived（Metadata 无 archived，暂不能在表达式里显式纳入）；缺失 query 属性=匹配全部非归档非 query 笔记；QueryError 已入模型但未加新 UI 文案，空结果复用 CollectionEmpty；query Type 的 Icon 目前只作注册信息，侧栏行按 ID 前缀用 Search 图标。
- 验收：gofmt/build/vet 绿；document/search/library/sidebar 定向全绿；新增 query 端到端集成测试；全量 `./internal/nativeui/...` 49 失败/6 包，与 c46a04b0 基线逐用例一致（新增 0）；frontmatter import 仍只 editor/**。

P3c 事实记录（3c-6，2026-12-09，未提交）：
- exporter 独立：新增 `internal/exporter`（`Format/Request{Document document.Record;...}/PrepareExport/PDFRenderer/Writer/FileBaseURL/ExportBaseName` + HTML 模板），HTML 模板与 golden 从 `document` 整字节搬迁；document 删除 `export.go`/`export_test.go`；app/boot 改 `exporter.Writer/Format`，platform 不再持有 document 断言（boot 赋值处编译期匹配）。
- document 去 engine 依赖：`document/types` 自带 imageExtensions 副本 + test-only parity test（import 引擎 inline，`reflect.DeepEqual` 锁集合/顺序）；生产 `.go` 中 `muse-editor` 为 0，`document/export` 不再是隐式渲染入口。
- 展示归位：`DisplayPropertyValue/IsDateProperty/FormatDateValue` → `properties/display.go`（unexported），document 删除 `property_display.go`；document 公共面不再 import `internal/i18n` 做展示（frontmatter 的错误文案仍待 P6 typed error）。
- 一次解析：`PropertiesSnapshot` 增 `Body/Facts`，新增 `InspectDocument(source,path,MetadataReader)` 一次 Parse；删 `InspectDocumentProperties`/`DocumentInspectorSnapshot`，不再暴露 `frontmatter.Parsed`；properties adapter 只调一次。`InspectProperties` 保留为属性-only 入口（内部走 InspectDocument）。
- 合同与示例：`document/doc.go` 8 行 owns/does-not-own；README Use 改为两个任务型示例（面板用 InspectDocument；持久记录用 NewRecord），并明确“不要串 NewRecord+InspectProperties（会双解析）”。
- 验收：gofmt/build/vet 绿；document/exporter/properties 定向全绿；全量 `./internal/nativeui/...` 49 失败/6 包与基线逐用例一致（新增/缺失 0）；md/html golden 与迁移前整字节一致，PDF fake 收到的 HTML 与 HTML 导出一致。

### P3e API 审计排期（2026-12-09，来源 docs/api-audit-20261209.md）

按“现在 / P5 前置 / P6”排，不在本轮做架构大改。

| 审计项 | 阶段 | 动作 | 风险 |
|---|---|---|---|
| P0 #1 路径契约 ✅ | 已完成 | `appCoreMetadataSource.Paths()` 转绝对 + 真 session 回归测试（`08dbb3af`） | 低 |
| P1 #3 `Result` 丢 `Changed` ✅ | 已完成 | 覆盖时合并 Changed/Full，poll 按信号协调（`58621846`） | 低 |
| P1 #9 `Record.Metadata` 死字段 ✅ | 已完成 | Record 构造不解析；元数据归 `InspectDocument`（`3544a3da`） | 低 |
| P1 #4 Session 面 | P5 | 按消费面拆 `Docs/Links/Files/Search`；不删 `Entry/WatchFile`（端口能力）与 `ApplyActiveDocument`（workflow 生产调用） | 中 |
| P1 #10 `Ready()` ✅ | 已完成 | additive 就绪 channel（`58621846`）；`Lookup` 状态化留 P6 | 低 |
| P1 #5 backlinks 面板状态 | P5 | 改 `Links(path) LinkView` 纯查询，面板自持 open | 中 |
| P1 #8 workspace 双 owner | P5 前置 | Session 收纯状态机，持久化只留 Restorer | 低 |
| P1 #7 boot Runtime | P5 前置 / P6 | `RuntimeOptions` + 分组 Runtime + `DesktopDeps()` | 低-中 |
| P1 #6 platform 重边 | P6 | 只外移 agenthttp/searchstore/imagefiles，根包保持扁平 | 中 |
| P1 #11 公共包 internal | P6 | events 端口、typed error、files 端口 | 中 |
| P2 exporter.Request | P6 | `Request{Source,Path}` + `Service{PDF}`，下次触碰时做 | 低 |
| P2 ProjectProperties | P5 | 搬回 properties feature；document 只留 typed Property | 低 |
| P2 Document clone/Links | P5/P6 | 先删 `Links`、去重 clone；`NoteMeta` 后置 | 低-中 |
| P2 Result 字段/QueryRequest | P6 | 删 `Result.Document`、`Token` 类型化、`QueryRequest` | 中 |
| P2 platform 命名/失败契约 | P6 | 与 #6 同批 | 低 |
| P2 fields.Match clone | P6/性能批 | 去 Clone 与重复校验 | 低 |

**3c-7 完成标准**：build/vet 绿；`vault`/`document`/`nativeui` 定向测试绿；全量 UI 失败集 ⊆ 基线（6 包/49 用例，新增 0）；本轮只做 P0 #1（已完成）、P1 #3 `Result.Changed`、P1 #9 `Record.Metadata`、P1 #10 `Ready()`；#4 的删方法已复核撤回，拆端口留 P5。

### P3f 代码健康巡检排期（2026-12-09，来源 docs/code-health-audit-20261209.md）

与 P3e 不重复；只收“功能雷同/面条代码”新发现。

| 巡检项 | 阶段 | 动作 | 风险 |
|---|---|---|---|
| #1 Quick Open / 命令面板同卡 ✅ | 已完成 | `framework/components/palette` 壳；feature 净 −28 行，壳+测试新增（`b1ed2b7a`） | 低 |
| #2 文件种类判定 4 份 ✅ | 已完成 | 删 backlinks/search/properties/thumbnails 的本地扩展名判定，统一 `document/types`（`2a94718f`） | 低 |
| #3 `After(16ms)` 帧循环 ✅ | 已完成 | 23 个动画调用点改 `motion.Frame`；布局/测量保留 After（`37934e03`） | 低-中 |
| #5 workspace Persist 错误 ✅ | 已完成 | `App.persistWorkspace` 统一过滤 `ErrUnavailable` + notice | 低 |
| #4 图片文档双 owner | P5 | `openImageDocument` 走 pane，删 legacy controller；抽 paneSurface | 中 |
| #6 路径相对/包含 9 份 | P6（并入 RelPath） | `Rel(root,path)` + `DisplayRel`，UI 只调这两个 | 低 |
| #7 inline style 两套 19 布尔 | P5（编辑器收敛） | 以 `render.InlineStyle` 为唯一值，唯一 to/from + round-trip 测试 | 低 |
| #8 属性 kind 三套枚举 | P5 | UI 直接用 `document.PropertyKind`，删 FieldKind/PropertyValueKind | 低-中 |
| #9 表格列宽 fit 两套 | P5/P6 | 抽 `tablelayout.Fit` 共用溢出策略 | 低-中 |
| #10 指示器弹簧/续帧 | P5（motion 收口） | `motion.Tick` + `scroll.IndicatorFrame` | 低 |
| #11 App 179 字段两条装配 | P5/P6 | `applyDependencies` 共用；构造器拆三段；勿一次搬 | 中 |
| #12 文档 modal 4 bool | 下一批 | `modalKind` enum + Open 清前值 | 低 |
| #13 横向滚轮两份 | 下一批 | `scroll.HorizontalWheel` 共用 | 低 |
| #14 tabs 菜单 ID 三处 | 下一批 | `MenuAction` enum + 一张表 | 低 |
| #15 渲染链 10–13 位置参数 | P5 | 每条链一个 view struct，先做最长的 2 条 | 低 |

面条函数：`tabs.Render`(318)、`sidebar.treeRow`(238)、`App.NewWithDependencies`(317)、`render.ProjectHTMLBlock`(188)、`Editor.layoutDoc`(309) 暂不在本轮动；P5 动 tabs/editor 时顺路拆，App 装配随 P6 Runtime 收口一起。

**建议顺序**：#2 → #1 → #5 → #13/#14/#12（小 PR），#3 单独按视觉验证排；其余随 P5/P6。

### P3g 充血模型巡检排期（2026-12-09，来源 docs/rich-model-audit-20261209.md）

| 巡检项 | 阶段 | 动作 | 风险 |
|---|---|---|---|
| #1 EditingSnapshot 草稿哨兵 ✅ | 已完成 | `IsDraft/Destination` + 共享 sentinel（`2cd91983`） | 低 |
| #3 library `Note.Class()/Belongs()` ✅ | 已完成 | 7 处合一 + System 类（`b185b0c0`） | 低 |
| #4 SessionState payload 指针化 ✅ | 已完成 | `SavePhase + 指针`，镜像 bool 已删（`2cd91983`/`013f7b1b`） | 中低 |
| #2 LayoutNode 变体方法 ✅ | 已完成 | `IsLeaf/IsSplit/Leaf/Walk`，25 处收口（`06309d23`） | 中 |
| #5 Collection.Kind 表现表 ✅ | 已完成 | `collectionFace` 表（`b185b0c0`） | 低 |
| #6 LinkDestination 自身链接 ✅ | 已完成 | `SelfReference/FollowsCurrent/ClearsPendingWiki`（`41c5a9fc`） | 低-中 |
| #7 Type.Surface 重推 ✅ | 已完成 | 3 处改 `IsMedia()` + tab facts（`a3b79e8c`） | 低 |
| #8 Property 能力布尔 ✅ | 已完成 | `Property.Caps`（`a3b79e8c`） | 低 |
| #9 Snapshot 可导航/搜索状态 ✅ | 已完成 | `CanNavigate/SearchStatus`（`41c5a9fc`） | 低 |
| #10 KindUnknown 即 structure ✅ | 已完成 | `Property.IsStructure()`（`a3b79e8c`） | 低 |
| #11 Valid+Error ✅ | 已完成 | `PropertiesSnapshot.ParseErr()`（`a3b79e8c`） | 低 |
| #12 VaultSwitchPlan 派生 ✅ | 已完成 | 删 `VaultChanged`，`ResetsWorkspace()`（`06309d23`） | 低 |

**建议顺序**：#1 → #3 → #4（三件都杀一类漂移，且 #4 是 P5 前置）；#2 留给 P5；#5/#6/#8/#9/#10 可搭下一批小 PR；#7/#11 并入 P6。

**删除预算（2026-12-09）**：每个“收口/合并”PR 的生产代码净增必须 ≤ 0（统计口径：`git diff --numstat` 排除 `_test.go`、`docs/`、生成的 `catalog_gen.go`、`testdata/`）；测试不计入预算，但同一行为只保留一份 fixture/表驱动。迁移完成即删旧 API（谓词、bool、字段、wrapper），不允许“新 API 加了、旧实现还留着”跨阶段常驻。新增能力（如 query Type、exporter）单独标注，不套此预算。

### P3d vault 注册表子系统（决策 22；P3c 落地后做）
- [ ] `vault/registry`（名词子模块）：三层来源合并（内置代码注册表 + `.muse/registry.json` 持久声明 + 未来 21-3 文档式类型），对外一个有效注册表视图
- [ ] 吸收 `vault/type_registry.go`（`.muse/symbols.json` → `.muse/registry.json`，读旧写新一次性升级）；`type_rename` 改为 registry 操作 + migration 计划（行为不变）
- [ ] 迁移计划类型扩展（复用 `vault/migration` 引擎）：改名字段（frontmatter 键全库改写，含碰撞校验与 journal 回滚）、字段改型（值转换 + 校验报告）、删字段（破坏性，需确认）；注册表文件自身格式版本迁移
- [ ] 键语义权威：系统键清单（`_` 前缀 + 生态裸名键）、关系键识别、字段目录投影——properties 面板的隐藏/显示改为问 registry
- [ ] 偏好接线（作用域修正 + 简化，owner 2026-12-08）：**语义配置进 vault，个人/派生在外**——判定标准："换机 clone 后语义必须原样回归"。系统键风格是此域内**唯一的偏好开关（是否带 `_` 前缀）**；风格落盘 `.muse/registry.json` 随 dotfile 走（非极端情况用户一直带着，永不重问）。**切换开关 = 触发一次迁移**（全库系统键改名，走迁移计划，journal 可 undo）——不是各机器各写各的，杜绝 A 机 `_created`/B 机 `created` 的静默分叉。**极端情况**（首次打开有文档但无 dotfile 的库）：扫描已知系统键的两种形态做启发式识别，预填建议并**询问一次**，答案写入 `.muse/registry.json`。系统字段启用/停用同样在 `.muse/registry.json`；**显示/钉住/排序**才是用户偏好（扩展现有 FieldDisplayPreference）；派生缓存（索引/缩略图）在 OS 缓存、按 `.muse/vault-id` 寻址（决策 21-5）。`.muse/` 即 Obsidian `.obsidian/` 模式的 dotfile，随文件夹走；趋势：用户创作语义持续从 `.muse/` 迁进文档（18/21-3），`.muse/` 终态只留机器管理的最小件
- [ ] 验收：type_rename 行为与现状一致（现有测试全绿）；registry 变更→迁移计划→undo 全链路有测试；语义配置在换机 clone 后回归（两台机器字段开关一致性测试）；切换下划线风格=迁移计划（undo 可还原），外来库首开有识别询问流程

### P4 建 internal/ui（先纯移动，后合并）
- [ ] 4a 纯移动：theme, icons, widgets(actionbutton/grip/keycap/controlrow/blockactions/reveal/list), popup(定位7+停留3+scrim4+菜单3+页面裁剪盒), motion(+Clock), drag(dnd+dragdrop+dragghost几何), scroll(QuietScroll+scrollbar+wheelscope+viewport), edgefade(overflowfade 原样), image(imagebitmap+thumbnail+加载门面), markdown, preview/peek(previewcard 更名), preview/viewer(+controlrow), commands(keybindings 多键序列), panes(workspace+hosting 窗格部分)
  - [x] 4a-1 `internal/nativeui/workbench/framework/motion` → `internal/ui/motion`；`internal/theme` → `internal/ui/theme`；`framework/overflowfade` → `internal/ui/edgefade`（包名 edgefade）。153 文件纯 import/路径；全量 UI 失败集仍 49/6 包（`9f256e5b`）。
  - [x] 4a-2 icons/widgets 小件（actionbutton/grip/keycap/controlrow/blockactions/reveal/list/palette/picker）→ `internal/ui/{icons,widgets}`。9 个目录纯 `move-pkg.sh` 移动、包名不变（icons/palette 归 `internal/ui`，其余归 `internal/ui/widgets`）；dry-run 引用合计 91 处/91 文件。**临时反向边 3 条（无环、非 app/editor 耦合）**：`ui/widgets/controlrow → nativeui/components/viewport`、`ui/widgets/blockactions → nativeui/zlayers`、`ui/widgets/picker → nativeui/components/{scroll,thumbnail}`。
  - [ ] 4a-3 popup/drag/scroll(viewport/wheelscope)/image(thumbnail)/markdown/preview/commands/panes + `zlayers`。**前置（4a-3a）已完成**，之后 P4 验收（`ui` 只 import MyGo）才成立。
  - [x] 4a-3a 清 4a-2 临时反向边：`framework/zlayers` → `internal/ui/zlayers`、`components/scroll` → `internal/ui/scroll`、`components/viewport` → `internal/ui/scroll/viewport`、`framework/imagebitmap` → `internal/ui/image/imagebitmap`、`components/thumbnail` → `internal/ui/image/thumbnail`。5 个目录纯 `move-pkg.sh` 移动、包名不变；dry-run 引用 16/7/11/25/9（合计 68 处）、16 个文件重命名 + 44 个文件改 import，纯 import 68+/68−。`go list ./internal/ui/...` 中 `internal/ui → internal/nativeui` 边 **0**。全量 UI 失败集仍 49/6 包（新增 0），`go test ./internal/ui/...` 仅 theme 2 个基线失败。
  - [x] 4a-3b 第一批纯移动（叶子先，`move-pkg.sh`）：`framework/interactions/context` → `internal/ui/commands/context`、`framework/interactions/commands` → `internal/ui/commands`、`framework/interactions/keybindings` → `internal/ui/commands/keybindings`、`framework/dnd` → `internal/ui/drag/dnd`、`framework/interactions/dragdrop` → `internal/ui/drag/dragdrop`、`framework/wheelscope` → `internal/ui/scroll/wheelscope`、`framework/preview` → `internal/ui/preview/viewer`（`--pkgname viewer`，qualifier 全量同步）。dry-run 引用 4/10/3/18/4/6/9（合计 54 处、54 文件），27 文件重命名 + 47 文件改 import，+178/−178 全为 import 路径与包名。这 7 包除彼此外零 `internal/nativeui` 依赖，故叶子先行不会新增反向边：`go list ./internal/ui/...` 中 `internal/ui → internal/nativeui` 边 **0**。commands 一步因目标目录已被先移入的 `context/` 占用（工具拒绝已存在目标），改为逐文件 `git mv` + 同一 sed 重写（等价语义，残留 0）。全量 UI 失败集仍 49/6 包（新增 0），`go test ./internal/ui/...` 仅 theme 2 个基线失败，7 个移动包自身测试全绿。
  - [x] 4a-3c 余项：`components/mathvisual` → `internal/ui/mathvisual`；`framework/overlay` → `internal/ui/popup`（pkgname popup）；`framework/hosting` → `internal/ui/panes/hosting`；`framework/workspace` → `internal/ui/panes/workspace`；`framework/previewcard` → `internal/ui/preview/peek`（pkgname peek）；`framework/markdown` → `internal/ui/markdown`；顺带 `internal/nativeui/internal/scrollcheck` → `internal/testutil/scrollcheck`（测试 helper internal 可见性）。133 文件（`62579975`）；`internal/ui → internal/nativeui` 生产边 0。
  - [ ] 4a-4 余项：`framework/dragghost` 的几何部分按决策 13 留到 P5 随编辑器归位（Snap 移回编辑器）；`framework/{shell,pageshell}` 随 P5 的 app 扁平化处理；`blockcaps/linkfmt/diagnostics` 不在 4a 清单。P4 的“`ui` 只 import MyGo”已记录例外：`ui/markdown` 的渲染依赖、`ui/panes/workspace` 的 `internal/workspace`，P5 用端口收。
  - **P4 验收例外（待 P5/P6 收）**：`internal/ui/markdown` 仍依赖 `internal/markdown`/`document/types`/`internal/i18n`/`typography`；`internal/ui/panes/workspace` 依赖 `internal/workspace`。严格“ui 只 import MyGo”不成立，需在 P5 把渲染/领域依赖改为端口，或把该规则改成“ui 不 import app/editor”。
- [ ] 4a′ MyGo 官方组件逐项评估：`AnimationFrame`/`Modal`/`Scroll`/`List`/`Menu` 等，若当前 MyGo 版本提供且能保持视觉/行为/性能，则替换自建；否则保留 `internal/ui` 薄封装。**不做 wholesale 替换**，每项单独合入。
- [ ] 4b 删死代码包（focus/overlay/commands 旧实现）；dragghost.Snap 移回编辑器
- [ ] 验收：构建+测试绿；`ui` 包只 import MyGo（脚本检查）；每个合并/替换组做 `tools/shots` 前后对比，布局/像素断言不变；采用 MyGo 组件的项补行为测试

### P5 app 收拢 + 编辑器归位
- [x] nativeui 根、framework、features（除 editor）git mv 进 internal/app；**不做单一扁平包合并（决策 12 修订）**
  - [x] P5c-1 根包并入：`internal/nativeui/*.go`（128 文件，含 e2e harness）→ `internal/app/`，包名 `nativeui`→`app`；`framework/diagnostics` → `internal/app/diagnostics`；`cmd/tarn`、`e2e/*`、`vault/type_rename_test.go` 的 import/qualifier 更新；`internal/nativeui` 目录删除。135 文件（`e41f5236`）；`go build/vet`、`sh scripts/e2e.sh`（11/11）绿；`go test ./internal/app/...` 为既有基线失败。
  - [x] P5c-2a：只合并根单方依赖的 `diagnostics`/`settings` 到 `internal/app` 根（文件前缀 `diagnostics_`/`settings_`，package app，qualifier 去掉）；22 文件（`4f191498`）。`chrome` 因被 sidebar/shell 子包引用，必须与 shell/sidebar 组一起合并，暂留子包。
  - [~] P5c-2b 曾试点 `mermaidpreview` → app 根（`12f33dcf`），已按 2026-12-11 命名统一恢复为 `internal/app/mermaidpreview`（`1076e964`）；规则结论保留：文件前缀 + 导出符号前缀，只合并无子包 importer 的包。
  - [x] P5c-2c/2d 取消：按 2026-12-10 owner 决策停止扁平化；`chrome/shell/sidebar` 及 22 个 feature 子包保持现状。已完成的 `diagnostics/settings` 合并保留，作为“文件前缀+符号前缀”的样板，不再扩大（`mermaidpreview` 已按 2026-12-11 命名统一恢复为子包）。
  - [x] P5a 首批：`features/sidebar` → `internal/app/sidebar`；`framework/components/chrome` → `internal/app/chrome`；`framework/shell` → `internal/app/shell`。47 文件纯移动（`ad18e6bd`）；`internal/app` 内依赖闭合，无 `internal/app → internal/nativeui` 边；shell 既有 4 个布局基线失败不变。
  - [x] P5b-1 独立 features：`agent/backlinks/commandpalette/library/linkpreview/mermaidpreview/naviconpicker/outline/quickopen/settings/tablepreview/vaulthome` → `internal/app/<name>`；131 文件（`5a8477c0`）。`go list ./internal/app/...` 无 `internal/nativeui` 边。
  - [x] P5b-2a editor 归位：`framework/pageshell` → `internal/ui/pageshell`；`features/editor` 整树 → `internal/editor`（根 + render/textlayout/ime/surface/navigationrail/navigation/feedback/inputadapter/blocks/...）；`blockcaps`/`floattoolbar`/`dragghost`/`linkfmt` → `internal/editor/*`。438 文件（`a7f087b3`）；`internal/editor` 生产代码无 `internal/nativeui` 边（仅 `page_rhythm_test.go` 一条 test-only edge 到 properties，P5b-2b 清）。顺带修 `tools/refactor/move-pkg.sh` 支持 `PKG`/`PKG_test` 双测试包。
  - [x] P5b-2b 依赖 editor 的 features：`properties/search/tabs/dialogs/explorer/imagedocument/imagepreview` → `internal/app/<name>`（包名不变，含 `search/{workspace,findreplace}`、`dialogs/{document,export,files}`、`explorer/filetree` 子包）。7 步 `move-pkg.sh` 纯移动，dry-run 引用 10/12/5/10/8/3/1（合计 49 处、45 文件）；85 文件重命名 + 29 文件改 import，+79/−81 全为 import 路径、`visual-language.md` 路径与一处 `page_rhythm_test.go` fixture。旧路径 0；`go list ./internal/app/...` 生产与测试代码均无 `internal/nativeui` 边，app 内无环。顺带清掉 editor→properties 的 test-only 边：`page_rhythm_test.go` 改用本包 24 DIP 行，不再 import app（properties 自己的 `summary_row_test` 钉行高）。`internal/nativeui/...` 失败集 18→11（迁走 features/tabs 整包及 6 条已失败用例，新增 0）；app+editor 新增 0（tabs 6 条同基线失败随测试移到 app/tabs）。
  - [x] P5d-1 primary window session：App 增加 `primary *windowSession`，第一窗口的 history 归它；删除 `navigationHistory` 字段与 `historyFor(nil)` 分叉；`viewing==nil` 仍表示第一窗口（tab/pane 同步留 P5d-2）。6 文件（`28b6a4cb`）；定向 History/Navigation 测试绿，未跑重全量。
  - [ ] P5d-2 WindowSession 聚合（下一步）：一个 WindowSession 拥有标签/窗格/历史/Place/recents，公开 OpenDocument/Snapshot/Restore/Back-Forward；tabs/panes 退为视图；App 抽走约 30-40 个 feature 字段。
  - [x] P5e 高内聚大文件试点：`internal/app/backlinks` 的 4 个生产文件（content/quote/snippet/view，569 行）合并为 `backlinks.go`（567 行，含 12 行导航注释；38 个顶层声明逐块一致，逻辑/符号不变）。测试文件保持独立；文件从 10 降到 7。轻量验收：build/vet、`go test ./internal/app/backlinks`、根包定向 `Backlink|History|Navigation` 全绿（`97f1240b`）。结论：单一 feature 内“完整可读”成立，不做跨 feature 合并。第二个试点 `quickopen`：5 个生产文件 455 行 → `quickopen.go` 458 行（`10342a44`），测试独立，`go test ./internal/app/quickopen` 绿。第三个试点 `tablepreview`：7 个生产文件 1346 行 → `tablepreview.go` 1335 行（`f9019a59`），测试独立，`go test ./internal/app/tablepreview` 绿。`outline` 已是单文件，无需合并。500–1300 行区间内的单 feature 大文件可读性成立；再大就按 render/layout 拆两个文件。
  - [x] P5f 预览命名统一：`imagedocument` → `imagepage`（`--pkgname imagepage`）；`mermaidpreview` 从 app 根恢复为 `internal/app/mermaidpreview`（`Content`/`NewContent`）；`tablepreview`/`imagepreview` 保持；`viewer` 只留给通用查看器。16 文件（`1076e964`）；build/vet、4 个 preview 包测试、e2e 11/11 绿。**本行为历史记录，已被 2026-12-13 决策 25 取代**：三个 previewer 合并为 `internal/shell/features/viewer`，`imagepage` 删除、图片 body 并入 note editor 页 surface；后续工作按决策 25，不再按本行命名。
  - [x] P5g 分散实现收拢：文档对话框 4 bool → `modalKind`（互斥、Open 清前值、Render switch）；标签 More 菜单三处 ID 字符串 → `tabMenuAction` + 一张表（渲染/过滤/dispatch 同源）。7 文件（`1d7d1547`）；build/vet、dialogs 包测试绿；tabs 仅既有 6 条基线失败。
  - [x] P5h 横向滚轮手势收拢：`ui/scroll.HorizontalWheelTarget(ev, state)` 统一输入判定/DX→DY 回退/clamp；`ui/markdown.scrollFence` 与 `app/tabs.scrollStrip` 只保留各自 edge 策略（fence 穿透、strip 消费）。4 文件（`d7eb4cd6`）；build/vet、scroll 测试绿；markdown 仅既有 1 条基线失败。
  - [x] P5i App 装配共用：`applyDependencies(deps, replace)` 收敛 New/Set 两条路径的 21 个简单端口 + Workspace/Places 分支；New 仍做默认初始化/host 构造，Set 保留 NavIcons/缩略图 side effect。`app.go` 1 文件（`afbb702b`）；build/vet、定向测试绿。179 字段与 SetDependencies 删除仍是后续。
  - [x] P5j 死代码清理：`internal/editor/session`（零引用，108 行）删除；`Dependencies.AssistantProvider/AssistantStream`、`boot.Runtime` 同名字段与构造、`cmd` 填充、无人构造的 `appAssistantModelProvider` 删除。5 文件（`b7c7297d`）；build/vet、agent/platform 定向测试绿。
  - [x] P5k 属性 kind 收拢：删除 `properties.FieldKind` 与 6 个常量，`Field.Kind`/`AddDraft.Kind` 直接用 `document.PropertyKind`；`KindSelect` 不再折叠为 Text（UI 仍文本编辑），`appPropertyValueKind` 改接 document kind。7 文件（`7099b5c8`）；build/vet、properties 测试绿。
  - [x] P5l moon 远程测试入口：`tools/test-remote.sh`（本地 vendor + rsync 工作树 → moon，远程离线 `-mod=vendor`；默认 `go build`，透传 go test，`--heavy` 跑 app/editor/ui）。实测默认 build 端到端 7s；moon 为 M1/8GB，heavy 建议 `REMOTE_P=4` 单跑。`68d26c61`。
  - [x] P5m tabs 碎片合并：`tabs_ui.go`+`tabs_navigation.go` → `tabs.go`（661 行）；`tabs_preview.go`+`tabs_preview_page.go`+`tabs_preview_picture.go` → `tabs_preview.go`（977 行）；`tabs_preview_capture_test.go`+`tabs_preview_cost_test.go` → `tabs_preview_test.go`（1697 行）。8 文件（`277a0043`）；build/vet 绿，定向 Tab/Preview 仅既有 linkpreview 基线失败。
  - [x] P5n settings 碎片合并：5 个生产文件（accent/host/state/native_adapter/view，1198 行）→ `settings.go` 1194 行；8 个测试文件（624 行）→ `settings_test.go` 596 行。13 文件变 2（`707deb57`）；build/vet 绿，定向 Settings/Accent/Preferences 测试全绿。
  - [x] P5o properties 合并：6 个生产文件 → `properties.go`（1252 行，display/state/projection/host/native adapter）+ `properties_view.go`（952 行）；8 个测试文件 → `properties_test.go`（1043 行，37 个测试函数不变）。14 文件变 3（`8537e0f0`）；build/vet、properties 37 tests 全绿。
  - [x] P5p type_* 合并：`type_rename_everywhere.go`+`type_rename_recovery.go` → `type_rename.go`（694 行）；`type_display.go` 保持独立；3 个测试文件 → `type_test.go`（856 行）。5 文件变 3（`57a31139`）；build/vet、定向 Type/Rename 测试绿。
  - [ ] 扁平化 app 根（窗口/标签/侧栏/检查器/框架前缀化）。
- [ ] 合并重复实现（决策 10 的 UI 部分）：控件组 widgets 落地，键盘循环/行/scrim/定位/停留各剩一套
- [ ] editor：并包为决策 13 结构；切 Editor 197 字段为子系统结构；统一手势（7 状态机）与命中测试（16 个 *At）；命令 6 路径归一
- [ ] **workspace 会话聚合**：一个 WindowSession 拥有标签/窗格/历史/Place/recents，公开 API = OpenDocument/Snapshot/Restore/Back-Forward；tabs/panes 退为视图；抽走根包约 30-40 个 feature 字段（Place×3 的编辑器副本在此一并统一）
- [ ] **document 生命周期状态机**：Draft→Dirty→Saving→Synced/Conflict/NeedsMigration/Recovered 显式状态；自动保存（document_tick）、关闭门卫、冲突/迁移对话框全部绑状态，不绑标志位
- [ ] 小对齐：`[[…]]` 语法解析收敛到 vault/links 一处（editor/copy 消费）；Type→页面注册表（note→editor，image/table/diagram→viewer，未来 audio/video→player，配 Category）；agent 工具改调 vault 公共 API（vault 独立可用的活验证）；UI document_tick 改订阅领域事件
- [ ] 验收：构建+测试绿；每个控件组合并/替换做 `tools/shots` 前后对比，布局/像素断言不变；采用 MyGo 官方组件的项补行为测试与键盘/焦点回归

### P6 架构分层（2026-12-11，详见 docs/architecture-target.md）
- 目标：core（纯状态/多 pane 预留）→ application（用例+端口，不碰 MyGo）→ shell（App/窗口/feature 视图）→ ui/editor；feature 包退为 view-only。
- 多 pane：core 永远持 LayoutNode 树；application 提供 Split/Close/Focus；当前 `Policy{MaxPanes:1}` 只开单 pane，未来调大策略即可，不改接口。
- [x] P6.0 基线：落 `docs/architecture-target.md`；`internal/workspace` → `internal/core/workspace`（`5082ebc3`）；`internal/ui/panes/workspace` → `internal/shell/panes/workspace`（清 ui→core 旧边）；新增 `scripts/check-layering.sh`（core 不碰 MyGo/UI/shell/application/editor；application 不碰 MyGo/UI/shell/editor；ui 不碰 application/shell/core）。`f994a8db`；build/vet、workspace 测试、layering 绿。
- [x] P6.1 `internal/application/window`：`Session`（ID/Tab/Pane/History/Primary）+ `Service`（Focus/Activate/Split/ClosePane/PaneCount）+ `Policy{MaxPanes:1}`/`ErrPaneLimit`；`SplitLeaf` 在 core。App 的 `windowSession` 只留 `win/workbench`，状态委托 Session；`windowService` 初始化；辅助窗口的 activate/focus 走 service。Place 由 History 条目持有，recents 保持 workspace 级（per-window 复制无意义）。`db9d2fd1` + `5812b6a8`；build/vet、window 单测、定向 app、e2e 11/11、layering 绿。
- [x] P6.2 `internal/application/documents`：只读门面 `Open/Editable/Drafts/History/ReadHistory`（`f36fe997`）；App 的 validateTextSource/openWorkspacePane 接入并在 SetDependencies 重建 service（`9014e032`）。Save/SaveAs/Autosave/Recover/Conflict 已在 `document.SessionWorkflows`（公共 application 逻辑，editor surface 复用；不搬 internal 以避免 editor→application 反向依赖），App 的 paneWorkflow 仅做 editor 端口映射。验收：documents 单测、定向保存/恢复测试、e2e 11/11、layering 绿。
- [x] P6.3 `internal/application/library` 已落（`6842351b`）；preview/search 的领域逻辑在公共 `search`/`ui/preview`，feature 包只持有 UI state/typed intent，随 P6.4 位于 `shell/features`，不再重复造 application 服务。
- [x] P6.4 `internal/app` 根 → `internal/shell`；所有 feature 子包 → `internal/shell/features`（search/backlinks/outline/quickopen `ed36f28d`；其余 15 个与 app/shell→workbench、根 121 文件 `86a9b868`）。`internal/app` 已删除；`shell/features` 无反向 app 边；build/vet/e2e 11/11/layering 绿，tabs 仅既有 6 条基线。
- [x] P6.5 editor 分层：`internal/editor/surface` → `internal/shell/editor/surface`（`2304fe51`）即视图适配层；navigationrail/ime/floattoolbar/blockcaps/dragghost 按决策 13 属于编辑器内部（rail 状态、IME、浮动工具、块能力、拖拽几何），不搬 shell，避免 editor→shell 环。
- [~] P6.6 App ≤40 字段 + WindowSession 聚合；删除 SetDependencies。字段聚合进度：181→40（panel/home/tabs/sidebar/library/document 端口）；SetDependencies 仍有 15 个测试调用，WindowSession 已收 tab/pane/history。
- [~] P6.7 契约重写：公共包 internal 清零 ✅（`check-architecture.sh` 扫描所有公共包，0 边）；identifier 已完成 Quiet/Eyebrow/Ghost/Place→Position、全部 14 个 Snapshot 逐包定名、Host struct 清零、document.Session→DocumentSession；剩余 workspace/window/dnd/agent/vault 的 Session 定名与 docs 对齐；docs 对齐进行中。

### P6 标识符改名 + 契约重写
- [~] 决策 14 的批量改名：`QuietScroll→MutedScroll`（`59168f55`）、`Eyebrow→SectionLabel`（`5994ef73`）、表格 `Ghost→DragImage`（`866c2775`）已完成；Host/Snapshot/Place/Session 需 gopls 逐包定名。P6.7 剩余 platform/workspace 一条旧债（需 platform DTO/端口重构，不能纯 move）。
- [ ] API 审计落地（`docs/api-audit-20261209.md`）：现在修 P0 路径契约、P1 `Result.Changed` 合并、`Record.Metadata` 去解析与低风险死面；P5 收 Session 子端口/backlinks/workspace/Runtime；P6 收 DocID/Revision、platform 重边、Lookup 状态、公共包 internal 依赖与签名。
- [x] 测试分层契约：单元/组件测试留包内（可访问 unexported）；真正 e2e 放 `e2e/`（package e2e_test，`//go:build e2e`，CI 单独 `-tags=e2e -p 1`）；需要 App 内部状态的用 `internal/nativeui/apptest` harness，禁止为测试导出生产内部符号。试点已落 `e2e/vault_flow_test.go`（真实临时 vault：index/catalog/search/query/repository save/refresh/close）+ `scripts/e2e.sh`（`f0989f70`）；默认 `go test ./...` 不跑 e2e。**UI harness 已验证**：`internal/nativeui/e2e_harness.go`（`//go:build e2e`，`E2EApp` 用私有字段但只在 e2e tag 编译，默认 build/vet 不可见）驱动首条 `TestE2EOpenEditSaveRoundTrip` 迁到 `e2e/ui_open_edit_save_test.go`（`7ad47eba`）；`sh scripts/e2e.sh` 两条 e2e 全绿。`internal/nativeui/e2e_flow_test.go` 剩余 9 条已整批迁入 `e2e/ui_flow_remaining_test.go`（`922734d9`），原文件删除；harness 增 `NewE2EUntitledApp/NewE2EBareApp/StubSaveDialog/LoadSource/ToggleOutline/NewFindReplaceHost/CodeLanguageFor`，仍只在 e2e tag 编译。`sh scripts/e2e.sh -v` **11/11 PASS**；nativeui 基线/迁移后失败集均 48 条且完全一致（迁走用例不再出现，新增 0）。e2e 拆分完成，CI 接线留 P6。
- [ ] 公共包内部依赖清零：`vault/document/search/platform` 不 import `internal/*`；`internal/events` 改端口/回调，frontmatter 的 i18n 错误改 typed error（本地化留在 UI）；`check-architecture.sh` 用 `go list` 强制这些边与 3c-6 的 `document !→ muse-editor` 规则
- [ ] 实现细节包降级：评估 `document/frontmatter` → `document/internal/frontmatter`、`vault/index` → `vault/internal/index`（外部确实无消费者后）；`check-architecture.sh` 同时禁止 UI import 这两个实现包
- [ ] 路径谓词收口（充血模型）：`document/types` 增加 `ForPath(path) *Type`，永远返回对象——未注册/二进制返回只读空对象 `Unknown`；`Type` 上提供语义方法 `Is(categories...)`、`IsMedia()`、`CanEdit()`、`PreviewKind()`、`IndexesText()`、`IsUnknown()`。调用方不再写扩展名 switch，也不再为 video/audio/pdf 新增 `IsXxxPath`；UI 只把语义策略映射成 glyph/视图。保留 `IsMarkdownPath`（可开为笔记，含无扩展名）与 `IsMarkdownDocumentPath`（已存在文件）的语义区分；旧 `IsXxxPath` 逐步改为薄委托。`Unknown` 不可变、方法 nil-safe；目录/空路径由调用方先判定，不混进文件类型。
- [ ] 单次解析入口收敛：让 `Record`/`Snapshot` 之一承载 `Metadata+Properties+Body`，repository/index/inspector 共享一次 Parse；先测量仓库读路径与编辑器打开的分配成本，再决定是把 `Properties` 并入 `Record`，还是保留 `InspectDocument` 作为唯一 UI 快照入口（不要两边都 Parse）
- [ ] check-architecture.sh 重写：上述依赖方向 + 禁入边
- [ ] docs/architecture.md 重写对齐新结构
- [ ] 验收：脚本 0 失败

### P7 API 契约收尾（2026-12-11，完成）
- [x] `vault.Lookup(path) (Document, LookupStatus)`：`LookupReady/NotReady/Missing`；`Document` 保留兼容包装（`7c37ec51`）。
- [x] `search.DocID` + `DocumentIDForPath`，`Hit.ID`；`Doc/Hit.Revision` 改 `document.Revision`（`7988ed80`）。
- [x] `exporter.Request{Source,Path}`、`Format.Extension() (string,bool)`、`Service{PDF}`（`8c5943cf`、`df3968e9`）。
- [x] `fields.Match` 去掉 `metadata.Clone()`（`90baf8f0`）。
- [x] `vault.Document.Links` 删除（`a28258e5`）；`ProjectProperties` 迁回 properties（`a3570ffd`）。
- [x] `boot.RuntimeOptions` + `Runtime.DesktopDeps()`（`fc0e8308`、`33bf4e43`）；`QueryRequest`/`Result` 去重（`94e9c0ed`、`af05dff2`）。
- [x] platform 三条重边外移：imagefiles/agentio/searchstore+atomicfile（`776d7e64`、`fcc3d7b3`、`b8e3e81f`）；根包不再 import search/images/agent/i18n。
- [x] frontmatter 错误加 `ErrorCode`（`39965287`）；公共包 internal 依赖已清零（events/i18n/cache/images 公共化）。
- 说明：Runtime 仍保留扁平字段（`DesktopDeps` 是唯一装配投影）；`files` 端口已随 `vault/files` 公共化，不再由 platform 构造绑定 internal。

## 长轨（P6 之后，独立渐进，不阻塞重组）
- **编辑器收敛（决策 19，P8 进行中，详见 [editor-convergence.md](editor-convergence.md)）**：按块推进——选区 → 命令注册表 → 表格 → vim——每收敛一块，UI 删一块对应实现，测试绿了才合；终态 UI 侧只剩视口/块视图/输入翻译/手势/反馈，5 套选区→1、6 条命令→1、12 个 revision 计数器→引擎唯一修订号。进度：P8.0 审计完成；P8.1 keymap 后端接口（`d461a252`）；P8.2a 表格/原生命令表（`817966b2`）；P8.2b 对象选区模型（`18f8494a`）
- **table 块级模型 spike（决策 19 增补）**：`table.Model`（rows/cells/alignments）+ 源码 span 双向映射；交互只改 model，提交只重写该 table 区间。验收：真实 vault 中未编辑 table 往返 0 字节变化；编辑一个 cell 只变该 cell（及必要的结构分隔符）字节；cell 坐标↔源码偏移 property test；按键路径不做全文扫描（1MB 文档仍走 `TestTypingFrameBudget`）；table 现有 7 状态选择测试全绿；记录 model 替代掉的 UI 状态/分支数量。通过后再评估 callout/math/code fence 是否同样需要局部 model。
- **本地优先（决策 20）**：(c) 实时会话 → (b) 日志兼容（reearth/ygo 双写，git 合并永不丢字）→ (a) CRDT 即状态
- 竞品观察：Tolaria（BlockNote/ProseMirror + Yjs + git 同步，另有 IronCalc 表格 WASM、tldraw 白板）；ArcMD 自研模型优先编辑器的代价样本

## 约定
- 子代理只在 `/home/zane/Workspace/code/projects/muse-reorg-tarn` 内工作；不 commit（主会话验证后提交）、不 push。
- 所有批量改动必须用 tools/refactor 脚本或 gopls，不手工逐文件改。
- 每阶段以"构建绿 + 测试绿"为完成标准；UI 观感变化需截图对比。
- **测试强度（2026-12-11）**：默认只跑 `go build ./...` + `go vet ./...` + 目标包/定向 `-run`；全量 `./...` / `./internal/app/...` 等密集测试由 owner 指定时机，禁止多个代理并发跑全量（曾导致内存/磁盘打爆，磁盘一度 96%）。e2e 11 条属轻量，可按需跑。
- 提效代理产出：tools/refactor/{README.md, move-pkg.sh, rename-module.sh, rename-ident.sh}，附测量报告。

## 风险
- 引擎镜像同步：app 侧新 API（InsertRowBefore）领先磁盘副本；P1 解决后，P3 起引擎引用改名（muse-editor 257 处）取决于引擎仓库是否更名——默认不改引擎 module 路径。
- 用户数据目录与 bundle id 的更名影响已安装用户，P3 内单独确认。
- widgets 迁移（8 套 row 合一）可能引起视觉回归，靠截图测试兜底。
