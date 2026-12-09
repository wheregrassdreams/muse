# 视觉与结构待办 / The backlog

**所有在做视觉对齐时发现的问题都记在这里，等一次统一审计。**
不在这里的条目不存在——消息会丢，文件不会。每条给出：来源、现状、影响、优先级（P0 违反硬规则 / P1 家族不一致 / P2 打磨）。

## 一、缺失的 token（被多次引用，仍未定义）

| 项 | 现状 | 来源 |
| --- | --- | --- |
| 同心圆角 | 每个面各自写数；应由 `cardRadius − padding` 求出 | 用户提出，`docs/picker-family.md` |
| 边缘等距 | 贴窗口边时各处的 `clamp` 写法不一 | 同上 |
| ✅ **阴影阶梯** | 两档已具名：静息 = `theme.DressPageCard`（接触发丝线），抬起 = `theme.DressCard`（接触 + 悬浮，窗口卡的成色）；配套姿态 token `LiftScale`/`LiftRise`/`PressDepth`（`theme/chrome.go`）。首个应用点：收藏首页卡（hover 抬起、press 挤压）。其余面板各写各的照旧，待 Tier 3 逐个收编 | 图片查看器与补全两轮各自发现 |
| picker 行高 | 大 56 / 小 40 / 单行 32 分散三处 | 同上 |
| picker 内距与行圆角 | backlinks 外壳已具名（`picker/metrics.go` 6/6），仍非 `theme` token | `lab/picker-small` |
| 面板淡入 | `120ms` 无 token | 同上 |
| 键位提示（keycap） | 已抽成 `internal/ui/widgets/keycap`，但尺寸/墨色无 token | 同上 |
| 动作行高度 | 44 DIP + 分隔线；backlinks 外壳已具名，属性/搜索仍各写 | `docs/inspector-visual.md` §8 |
| 标签 chip | 22/r6 无 token | 同上 |
| 计数（行尾数字） | 11/400 无 token | 同上 |
| scrim（弹窗遮罩） | backlinks 已是 `metrics.go` 的具名常量 0.32，仍非 `theme` token | 同上 |
| **over-media 语义** | 浮在不可预测图像上的控件材质（黑 62% + 白 92% 墨，最差 5.56:1） | 块动作审计 §2 |
| **overlay 背景** | 0.88 黑，半透明会透出下面页面自己的图片（第二份、不同缩放位置） | 媒体页 2026-12-06 |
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

### 5.2 收藏首页卡的 canvas 快照化（2026-12-06 提出）——**备用优化，触发才做**

现状：卡的抬起/按压姿态已走 150/90 ms 短 ease（`grip.LiftMotion/PressMotion`），用户实测够用。pose 帧是 paint-only（不重建视图、文字按 9% 一档 bucket 栅格化），每帧的成本是**整卡场景重绘**：几百个字形 blit + 两层 shadow blur + 放大后扩大的 damage 区，长度随笔记增长。

**方案**（照 tab-preview 模式，`tabs_preview_page.go`）：卡内容画进 `ui.NewCanvas`，缓存键 = revision / 宽度 / 明暗 / 显示 scale——**首页卡不内滚，没有 scroll 维度，比 tab 的键还干净**；卡片进入可视 band 时**预 capture**（避免首次 hover 的 20–36 ms 尖峰，tab 实测值）；LRU 4（2× 单卡 ~1.6 MB，≈6.5 MB）。阴影与姿态变换留在 canvas 外（阴影随 lift 两档变化，纹理只装纸 + 内容）。

**收益**：pose 帧从整卡场景重绘坍缩为一次纹理 blit（tab 实测命中帧 3–8 µs）。笔记越长收益越大。

**触发条件**：真机上长笔记卡 hover/按压仍掉帧时才做；不提前支付 capture 尖峰与缓存管理的复杂度。

## 六、拖入动作提示(用户提案,2026-12-06,待 UI 设计)

拖入落点应当**预告将发生的动作**:编辑区已有先例(拖块进入有光标/虚拟文本样式的插入提示);type、archive 这些业务动作行也需要同等的提示——悬停时预告"改变类型""归档"等动词,而不是只有虚线框"可放下"。**UI 样式未定,等设计;编辑区的提示可作为家族的第一个成员。** 与 §24o 的两类动作相关:预告的动词即动作分类。

## 七、排期审计清单(2026-12-06,来自 reconcile 与引用模型两轮的 agent 报告,只记录)

| 项 | 来源 | 状态 |
| --- | --- | --- |
| noteProperties 实例按 App 缓存 | reconcile 轮想法 1 | ✅ 已做 |
| 所有权歧义的错误提示改为用户引导(“已在另一窗口打开”,跳转或关闭副本) | reconcile 轮想法 2 | 待排期 |
| kind→YAML 名称映射是字符串协议,下沉 frontmatter 常量 | reconcile 轮想法 3 | 待排期 |
| 批量 assign(归档 N 篇)逐篇报错,可聚合为一次汇总通知 | reconcile 轮想法 4 | 待排期 |
| metadataEditorsFor 遍历全部窗口 pane,窗口多时可按 path 索引 | reconcile 轮想法 5 | 待排期 |
| SourceFamilies 表达不了"次引用只做非破坏"——将来 zone 可声明破坏/非破坏,框架按主/次判定 | dnd 轮想法 1 | 待排期 |
| FromSearch 暂无人使用(规则 3 预留) | dnd 轮想法 2 | 有意保留 |
| 关闭 zone 长期可挪到承接它的 surface(tabs)旁,helper 仅 5 行 | dnd 轮想法 3 | 待排期 |
| Carried.Tab 命名与 Kind: Tab 同名易误读,改名伤 tabs 代码 | dnd 轮想法 4 | 待排期 |
| 源忘传 From 会被带 SourceFamilies 的 zone 静默拒绝——调试先查这里 | dnd 轮想法 5 | 文档已提示 |

## 八、悬置的 bug:文件夹行之间的拖拽投递空窗(2026-12-07,待深挖 mygo)

**现象(app 级复现测试 `scope_judgment_test.go`,`MUSE_SCOPE_APP_DEBUG=1` 开启)**:指针从子文件行(如 Atlas/Overview)上移到父文件夹行(Projects)的瞬间,toolkit 的拖拽投递出现空窗——`d.over` 为空,没有任何行被判定,作用域冻结在上一个文件夹(框消失或停在原地),直到下一个 move 事件才恢复。

**已排除**:reflow 滑动(拖拽中已禁用,`cbcfaa86`);hit 矩形与可见布局的错位(逐帧 Bounds 对照一致);zone 注册(所有行/容器每帧都注册 accepts)。

**怀疑点(mygo 运行时)**:`d.over` 的更新时机只有两处——move 事件的 `dragMove`(每次 move 重算一次,用上一帧构建的元素 id)与帧末的 `retarget`(重算并用新 id)。元素 id 每帧重建,move 与 build 的交替可能让 `d.over` 指向已死 id 而在两次重算之间落空;`retarget` 的 `!rt.pointerIn` 早退也可能吞更新。

**修复方向**:在 mygo 侧把 `d.over` 的重算从 move 事件改为每帧 build 后恒定执行(或让拖拽中的 zone 注册携带稳定 Key 使 id 跨帧稳定)。工作区 checkout:`worktrees/mygo-muse`。

**影响面**:树作用域在文件夹行之间的过渡瞬间框会消失/冻结一帧到数帧;其余路径(悬停展开子树、收起行、根级文件行)已验证正确。


## 九、悬置的框架性能问题:静止的非零 pose 让子树逐帧全量重画(2026-12-07,待排期修 mygo)

**现象**:overview 卡的 hover 抬起(`AnimatePose{Y:-2, Scale:1.02}`)使**每一帧都全量重画整卡的文字**——即使 pose 已在终点、画面没有任何变化。基准(`BenchmarkHomeScrollHover`,30 张卡 900×680,单核):

(下表为 **perf 滚动 harness 修复后** 的数字;此前 harness 的步号反了,页面被钳在顶部,所有"滚动"基准量的一直是静止页——见 §十。)

| 场景(cpu p50,单核软件渲染) | 数字 |
| --- | --- |
| 真实滚动、指针在页头(地板) | 72.6ms |
| 真实滚动、指针悬在卡上 + **gate** | 63.1ms(与地板同档,gate 生效) |
| 静止悬停、抬起动画进行中(150ms 窗口) | 34.7ms |
| 静止悬停、抬起结束 | 1.1ms |

滚动卡顿的机制:页面滚动时卡从静止指针下滑过,hover 进出不断把抬起重启(每次 150ms 全量重画帧),近乎连续。** Muse 侧已修**:滚动中及滑行尾 200ms 内卡保持 rest pose(`GridState.Scrolling` gate,`hover_lift_test.go`),静止后抬起恢复;修好 harness 后量得"滚动+悬停"与"滚动"地板同档——hover 带来的超额已消失。

**最小复现(mygo)**:`worktrees/mygo-muse/ui/pose_probe_test.go` 的 `BenchmarkPoseTextProbe`——一个 24 段文字的静态列,rest 0.67ms/帧 vs `AnimatePose{Y:-2}` 静止后 5.6ms/帧(8.4×),无 invalidation、无运动。profile:textForeground 60%(每字形走 `glyphSpace.inlineTransform` + `Affine.Inverse/Mul`),即字形渲染的批量快路径(`sys.JoinsGlyphs() && !moves` 的 glyphRun)没有走。

**已排除**:
- Scale 非必要——`{Y:-2}` 单独也触发(app 场景甚至更差,~122ms,markdown 自身逐帧重排版);identity pose `{Scale:1}` 不触发;
- hover churn 非必要——动画结束、指针停着不动,每帧仍付 ~5ms;
- `Cache()` 边界无效——加在卡上无改善(CPU 渲染下 cache 仍全量重画"to tell")。

**怀疑点(mygo)**:pose 静止后 `poseM` 是常量,场景应逐帧一致、differ 应跳过;实际被逐帧重画。`showPose` 只在 `moving` 时置 `repaintFull`,静止时是谁标记 damage 未定位;differ 对 moved-only transform 的字形 op(`internal/scene/transform.go` 的 `MovedClip`/`Reshaped` 已有"只移动的变换走快路径"的意图)为何不复用,待读 `damage.go` 的 `sameGlyphs`。

**修复方向**:让 settled pose 不把子树打回逐帧重画——differ 复用 moved-only transform 的字形 op,或 glyph 批量路径接受平移变换。修好后 Muse 侧的 `Scrolling` gate 可以撤掉(或留作滚动期的额外安静)。工作区 checkout:`worktrees/mygo-muse`(probe 文件已就位)。

**影响面**:一切**常驻非 identity pose 的文字重表面**——卡 hover 抬起、press 挤压、任何浮层上的姿态动画;文字越多越痛(markdown 预览卡最重)。目前 Muse 用 gate 挡住滚动场景;静止悬停的 ~5ms 只在"有帧在渲染"时付出,暂不挡。

## 十、滚动基准 harness 的步号反了,页面从未滚过(2026-12-07,已修,顺带量出真实地板)

**现象**:`perf_bench_test.go` 的 `scrollFrames` 从 `step=-26` 起步,且在顶部把 step 重设回 `-26`——`scrollBy` 把 Y 钳在 0,**页面从未滚动过一帧**。`BenchmarkHomeScroll`/`Many`/`Resize` 与本轮全部"滚动"场景量的都是静止页(静止页 differ 跳过重画,~1ms,故从无人起疑)。已修:向下起步,到界折返。

**量出的真实地板**(30 卡 900×680,单核软件渲染):真实滚动 ~47-72ms/帧。profile 几乎全是光栅(`clipCoverage` 37%、`imagePixels` 34%、`blurImage` 14%),**没有字形成本**——differ 在滚动帧复用了字形,重的是整窗重栅 + 首页的 blur/graded 带。这是 mygo 渲染器的账(GPU 下这层不在主线程),Muse 侧的 cull/窗口走查没有出现在 profile 里,按设计工作。

**与 §九的关系**:用户体感"hover 时滚动卡"= 地板(始终在)+ pose 动画帧的超额(悬停进出不断重启,§九)叠加;§九的 gate 摘掉了叠加项,地板本身是下一笔账——同样记在 mygo 名下,修 GPU/栅格层,不在这轮展开。
