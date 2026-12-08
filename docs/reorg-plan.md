# Tarn 架构重组计划

分支 `reorg/tarn`，基线 `6c2cf0c3`（ui/redesign-20261128）。本文档是执行的唯一计划来源：每完成一项勾一项，有出入就改这里，不改别处。每阶段完成并验证后由主会话做一次 commit（消息 `reorg(phase N): …`），不 push。

## 已定决策

1. 项目更名 **tarn**（muse 是 fork 遗留名）。module 路径改为 `github.com/wheregrassdreams/tarn`，与目录搬家同一次完成。
2. module 提到仓库根：`cmd/` + `internal/`，去掉 `native/` 层。
3. 编辑器是自研的，作为专门模块：`internal/editor`，同一 Go module 内的独立目录（不拆成单独 Go module——它依赖 locales/theme/images 等应用包，且引擎契约要求引擎不依赖 MyGo）。
4. `platform` 保留，压成一个包 `internal/platform`。
5. 开发工具集中到 `tools/`，删掉不影响产品构建。前置条件是倒转耦合：字体选择进 settings，删 TabStyle/IconSet 分支、每帧 ResetBoxes、SetCanvasShift，窗口菜单的 Style Lab 项。fontlab 保留为 stylelab 面板的一个 section，合并两边重复的 helper。`native/fonts` 是产品资源，留在产品侧。
6. 自建框架 `internal/ui`（不是换回裸 MyGo，是自己封装归拢）。zlayers 的页面裁剪盒机制保留；overflowfade 的 shader 保留；QuietScroll 的 700ms 策略保留；块拖拽快照保留。真正删除的只有死代码：`interactions/focus`、`framework/overlay`、`interactions/commands`（ActionDispatcher 从未接线）、`editor/session`（与 EditingPort 重复）。
7. `hosting` 取消：窗格部分进 `panes`；模态开关状态由各 feature 用普通字段持有（`ui.Modal` / `DialogBase`）。浮层只剩 `popup` 一个包（定位、停留、scrim、菜单模型 + 页面裁剪盒）。
8. previewcard 更名 **peek**；`framework/preview` 更名 **viewer**；两者是同一产品概念（只读预览）的两个形态，共享目录 `internal/ui/preview/{peek, viewer}`。
9. vault 做成一个系统：吸收 `vault/{files,index,links,watch}`、`application/vault`、`application/vault/{files,typerename,iconpreferences}`、`symbols`。`document` 与 `search` 在 vault 之外平级（依赖方向 document ← search ← vault）。`workspace` 暂不改名（可选：session/layout）。
10. 重复实现合并：Place×3、Entry/Source×2、QuickOpenMatch×2、frontmatter 解析×3、笔记摘要结构×6、键盘循环×5、行绘制×6、scrim×4、定位×7、停留×3、菜单模型×3、悬浮图片卡×3、查看器 controller×3、icon button helper×12、字阶×3、Rect 转换×4。
11. 死代码删除：`interactions/focus`、`framework/overlay`、`notepreview`（无引用）、`explorer/filetree` 视图层、`native/vaulthome.test`（33 MB）、fontlab 无调用方的窗口代码。
12. UI 层扁平化：`internal/app` 一个扁平包，文件按主题前缀分组（window_/tabs_/sidebar_/inspector_/frame_/home_/…）。
13. 编辑器包结构：根 + `render`、`textlayout`、`ime`、`surface`、`navigationrail`、`blocks/{table,media,inline}`；`feedback`/`navigation`/`inputadapter`/`paragraph` 并回根；`blockcaps`、`floattoolbar`、`blockactions`、`dragghost` 从 framework 移入编辑器；`copy` 并入编辑器；只有 `surface` 可以 import 应用层。
14. 标识符改名（工具批量做）：Host、Snapshot、Session、Place→Position、Quiet→Muted、Band→TitleBar、Eyebrow→SectionLabel、Ghost→DragImage、Corridor→HoverZone。实测修正（tools/refactor/renames-p6.tsv）：Snapshot 实为 14 个顶层声明（逐包定名）；Place 是 3 个不同类型（逐个 gopls 改）；Host 有 69 个复合字面量键；Band/Ghost/Eyebrow 是字段级词、sed 可改；Corridor 本仓库无出现；Quiet 2 处 sed 可改。策略：sed 仅限 Quiet/Eyebrow/Band/Ghost；Snapshot/Place/Session/Host 一律 gopls（tools/refactor/rename-ident.sh --strategy gopls，含 LSP 批量驱动 cmd/rename-driver）；gorename 实测漏跨包引用，弃用；引擎侧限定引用（如 tablemodel.Snapshot）必须排除在 sed 范围外（实测 3 处编译错误）。
15. `check-architecture.sh` 整体重写为依赖方向检查（go list 实现）。

## 目标结构

```
<repo root>                        module github.com/wheregrassdreams/tarn
├── cmd/tarn/                      唯一入口
├── internal/
│   ├── app/                       界面，扁平包（window_/tabs_/sidebar_/frame_/home_/…）
│   ├── editor/                    根 + render, textlayout, ime, surface, navigationrail, blocks/{table,media,inline}
│   ├── ui/                        自建框架
│   │   ├── theme/ icons/ widgets/ list/ popup/ motion/ drag/ scroll/ edgefade/
│   │   ├── image/ commands/ panes/
│   │   ├── markdown/              只读渲染
│   │   └── preview/{peek, viewer}/
│   ├── document/                  单篇笔记模型 + frontmatter + types + 保存合并
│   ├── vault/                     库系统：目录/索引/链接图/监控/文件操作/类型重命名/图标偏好
│   ├── search/                    索引与查询（不知道 vault 存在）
│   ├── workspace/                 窗口会话与布局状态
│   ├── settings/                  config
│   ├── agent/                     application/agent + agent 类型
│   ├── i18n/                      locales
│   └── platform/                  所有 OS/文件适配器，一个包
├── tools/                         删掉不影响产品
│   ├── stylelab/ fontlab/(section) shots/ searchbench/ mdshot/ searchprobe/
│   └── refactor/                  本次重组用的批量改名脚本（长期保留）
├── docs/ resources/ website/ scripts/
```

依赖方向（脚本强制）：
- `cmd/tarn → app, editor, internal/*`
- `app → editor, ui, document, vault, workspace, search, settings, agent, i18n`
- `editor → ui, document, …`（仅 `editor/surface` 可 import 应用层）
- `ui → 仅 MyGo`（不 import app/editor/领域包）
- `document, vault, search, workspace, settings, agent → 不 import MyGo、app、editor`
- `platform → 实现 internal/* 定义的端口，不反向`
- 任何 internal 包不得 import `tools/`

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
- [ ] 目录归位：application/* 并入领域包；platform 21 包合一；document/search/vault 按 P5 领域合并做（vault 吸收 symbols、typerename、iconpreferences；Entry/Source、QuickOpenMatch、frontmatter、摘要结构体合并）
- [ ] resources/logo muse-icon 改名；scripts/CI 路径更新；README/website 品牌文案
- [ ] 待确认（不阻塞）：用户数据目录 Muse→Tarn 迁移；macOS bundle id；更新公钥/发布渠道名
- [ ] 验收：构建+测试绿；架构脚本（旧版只跑 import 部分）无违规

### P4 建 internal/ui（先纯移动，后合并）
- [ ] 4a 纯移动：theme, icons, widgets(actionbutton/grip/keycap/controlrow/blockactions/reveal/list), popup(定位7+停留3+scrim4+菜单3+页面裁剪盒), motion(+Clock), drag(dnd+dragdrop+dragghost几何), scroll(QuietScroll+scrollbar+wheelscope+viewport), edgefade(overflowfade 原样), image(imagebitmap+thumbnail+加载门面), markdown, preview/peek(previewcard 更名), preview/viewer(+controlrow), commands(keybindings 多键序列), panes(workspace+hosting 窗格部分)
- [ ] 4b 删死代码包（focus/overlay/commands 旧实现）；dragghost.Snap 移回编辑器
- [ ] 验收：构建+测试绿；`ui` 包只 import MyGo（脚本检查）

### P5 app 扁平化 + 编辑器归位
- [ ] nativeui 根、framework、features（除 editor）git mv 进 internal/app，前缀化命名
- [ ] 合并重复实现（决策 10 的 UI 部分）：控件组 widgets 落地，键盘循环/行/scrim/定位/停留各剩一套
- [ ] editor：并包为决策 13 结构；切 Editor 197 字段为子系统结构；统一手势（7 状态机）与命中测试（16 个 *At）；命令 6 路径归一
- [ ] 验收：构建+测试绿；截图对比（shots.sh）控件组迁移前后

### P6 标识符改名 + 契约重写
- [ ] 决策 14 的批量改名（gopls/gorename，工具由 tools/refactor 提供）
- [ ] check-architecture.sh 重写：上述依赖方向 + 禁入边
- [ ] docs/architecture.md 重写对齐新结构
- [ ] 验收：脚本 0 失败

## 约定
- 子代理只在 `/home/zane/Workspace/code/projects/muse-reorg-tarn` 内工作；不 commit（主会话验证后提交）、不 push。
- 所有批量改动必须用 tools/refactor 脚本或 gopls，不手工逐文件改。
- 每阶段以"构建绿 + 测试绿"为完成标准；UI 观感变化需截图对比。
- 提效代理产出：tools/refactor/{README.md, move-pkg.sh, rename-module.sh, rename-ident.sh}，附测量报告。

## 风险
- 引擎镜像同步：app 侧新 API（InsertRowBefore）领先磁盘副本；P1 解决后，P3 起引擎引用改名（muse-editor 257 处）取决于引擎仓库是否更名——默认不改引擎 module 路径。
- 用户数据目录与 bundle id 的更名影响已安装用户，P3 内单独确认。
- widgets 迁移（8 套 row 合一）可能引起视觉回归，靠截图测试兜底。
