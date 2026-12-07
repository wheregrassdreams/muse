# 图片缩略图存储与跨表面覆盖审计

审计时间：2026-12-07。分支 `ui/redesign-20261128` 工作树（含其他 agent 未提交的改动：`imagebitmap` 的 DPI/回退位图、`markdown/images` 的 settle 防抖）。行号是本次快照，若与最新工作树有偏移，以函数名为准。只读审计；测量在 `native/zzaudit` 临时包内完成，已删除。

## 0. 结论

**存储本身极省，省到了"不存"的程度；代价是解码极贵。**

- 缩略图**只存在内存**：没有缩略图磁盘目录。`platform/filesystem/imagecache` 只缓存远程原图字节（`store.go:11`），本地缩略图从不落盘。
- **格式**：内存里只有解码后的 RGBA（`images.DecodeAt` → `canonicalRGBA`），**没有 PNG/JPEG/WebP 编码**，因此 quality/DPI/文件字节都不存在。
- **尺寸**：`edge = TargetWidth(14 DIP) = 28 px @2x`（`thumbnail/store.go:461`；1x 时钳到下限 16，`store.go:55`）。宽图先按比例解到 ≤512 px 再中心裁方（`store.go:489-519`）。
- **字节**：28×28×4 = **3,136 B**/张（缓存自估 4,181 B）。上限 256 项 / 2 Mi px（`store.go:33,38`），满 256 张 28 px 也只有 **0.8 MiB**。
- **解码代价（实测，4000×3000 JPEG，CGO=0，i5 级）**：一张 28 px 缩略图 **103.5 ms**，瞬时分配 **17.3 MiB**；100 张 = **9.7 s CPU、1.73 GiB 累计分配**（2 个 decode worker 下墙钟约减半）。原因是 `DecodeSquare` 走 `images.DecodeAt`（`store.go:509`），JPEG 与 ≤4 MP 的 PNG 仍解完整平面再缩放（`decode.go:168`；仅 >4 MP 非隔行 PNG 走 scaled 解码）。
- 对照理想：把 28×28 方图编码成 blob（JPEG q85 713 B / PNG 2,450 B），再解码只要 **0.014 ms**——约 **7,000 倍**差距。缺的不是编码算法，而是持久化与复用。
- **绘制尺寸与解码尺寸一致**：tab 与文件树都画 28 px、解 28 px；搜索 40 DIP→80 px；不存在"28 px 画 560 px"的浪费。浪费在 CPU/IO 与跨表面重复，不在像素数。

### 与绘制、理想策略对照

| 表面 | 解码目标 | 实际保留 | 绘制 | 落盘 | 结论 |
|---|---|---|---|---|---|
| tab 项缩略图 | 28 px | 3.1 KB | 28 px (14 DIP) | 无 | 尺寸准，解码贵 |
| 文件树行缩略图 | 28 px | 3.1 KB | 28 px | 无 | 同上 |
| 搜索行 | 80 px | 25.6 KB | 80 px | 无 | 同上，独立再解一次 |
| wiki 选择器 | 48 px | 9.2 KB | 48 px | 无 | 同上，独立再解一次 |
| 文件树悬停卡 | 560 px | 835 KB | ≤508 px | 无 | 约 10% 过解 |
| 拖拽 ghost | 368 px | 361 KB | ≤176 px 高 | 无 | 方图过解约 4× |
| 首页卡片正文图 | 284–416 px | 0.2–0.4 MB | ≤416 px | 无 | 竖图按高度封顶时过解 |
| 编辑器页 | 1640 px→2 MP 封顶 | 8.4 MB | ≤1640 px | 无 | 合理 |
| 图片文档页 | 源平面 ≤16 MP | 64 MB | ≈820 DIP | 无 | 同步解码，>16 MP 直接失败 |
| 预览浮层 | 源平面 ≤16 MP | 64 MB | fit 视口 | 无 | 同上，>16 MP 打不开 |
| **理想** | `(source, size bucket)` 一个 96 px blob | 3–25 KB 内存 | 按槽绘制 | 0.7–2.5 KB/图 | 一次编码、全表面复用 |

## 1. 覆盖矩阵

列：加载/解码 API；TargetWidth 来源；缓存键；last-good 位图；StillOnly；大图支持；判定。

| 表面 | 加载 API（file:line） | TargetWidth 来源 | 缓存键 | 回退 | StillOnly | 大图 | 判定 |
|---|---|---|---|---|---|---|---|
| 编辑器正文图（md/wiki/HTML） | `media/image_object.go:94` → `media_assets_host.go:27` | 每页常量 `DecodeWidth()=columnMaxWidth`（`media_assets_host.go:46`） | loader `(path,mod,width bucket)` | ✅ `image_slot.go:385,437` | ❌ | ✅ width>0 | OK |
| 图片文档页 | `imagedocument/view.go:48` → `markdown/view.go:1095` | **0（源平面）** | **无**（同步解码，不进 LRU） | ❌ | ❌ | ❌ >16 MP 拒绝 | GAP |
| 图片预览浮层 | `imagepreview/view.go:96` | **0** | loader width=0 | ❌ | ❌（GIF 播放，符合预期） | ❌ | PARTIAL |
| 首页网格卡片正文 | `vaulthome/view.go:562` → `previewcard/card.go:455` | 内容宽×DPI ≈284–416 px（列宽 184–250 DIP） | loader bucket | ❌ skeleton | ❌ | ✅ | PARTIAL（无回退；竖图过解） |
| 首页列表 | `vaulthome/view.go:625` | — 纯文本行，无图 | — | — | — | — | N/A |
| 链接悬停笔记卡 | `linkpreview/view.go:267` | 同上，卡更宽（≈600 px） | loader bucket | ❌ | ❌ | ✅ | PARTIAL |
| 链接图片悬停卡 | `app.go:2778` | `TargetWidth(280)=560` | loader bucket | ❌ | ❌ | ✅ | OK |
| 文件树行缩略图 | `sidebar_ui.go:252` → `thumbnails.go:44` | store edge 28 | store `(mod,size,ino,edge)` | 字形常驻 | ❌ | ✅ | PARTIAL（整平面解码） |
| 文件树悬停预览 | `filetree/image_preview.go:35` | `TargetWidth(280)=560` | loader bucket | ❌ | ❌ | ✅ | OK |
| 拖拽 ghost | `filetree/projection.go:230` | `TargetWidth(184)=368` | loader bucket | ❌ | ❌ | ✅ | PARTIAL（方图过解） |
| 文件夹封面 | **不存在**：目录行只有图标（`sidebar_ui.go:243-252`） | — | — | — | — | — | N/A |
| tab 项缩略图 | `tabs_ui.go:98` → `thumbnails.go:31` | store edge 28 | 同 store | 字形常驻 | ❌ | ✅ | PARTIAL |
| tab 悬停预览 | `tabs_preview.go:149` → `tabs_preview_picture.go:40` | 卡内容盒 `TargetWidth(285)=570` | loader bucket | ❌ | ❌ | ✅ | OK |
| 搜索结果行 | `view.go:285,344` → `thumbnails.go:56` | store edge 80 | store | 字形 | ❌ | ✅ | PARTIAL |
| wiki 链接选择器 | `inline_wiki_suggestions_adapter.go:115` → `app.go:2880` | store edge 48 | store | 字形 | ❌ | ✅ | PARTIAL |
| 助手聊天图 | `agent/controller.go:414` 只打开文档，不渲染图 | — | — | — | — | — | N/A |
| 搜索/反链片段 | `backlinks/quote.go:57` 仅文字+图标 | — | — | — | — | — | N/A |
| Mermaid/图表 | `mermaidpreview/content.go:34` 矢量直绘 | — | — | — | — | — | N/A |
| 数学预览 | `markdown/math_image.go:17` 按字号栅格化 TeX | — | — | — | — | — | N/A |
| PDF/导出 | `dialogs/export/mygo_pdf_renderer.go:15` 交给 Chromium | — | — | — | — | — | N/A |

**结论：近期优化只完整落在编辑器页与图片类卡片上。**"每页一个解码宽度"仅编辑器（`media_assets_host.go:46`）；140 ms settle 防抖只在 loader 路径（`loader.go:386`），store/文档页/浮层没有；DPI 感知 `TargetWidth` 覆盖全部 loader 与 store，但文档页/浮层传 0 直接绕过；last-good 位图只有编辑器（`image_slot.go:385`）；`StillOnly` 实现了但没有一个生产调用者（只有 `loader_settle_test.go:158`）；大图支持（`maxDisplayDecodeTransientBytes`，`decode_budget.go:29`）只在 width>0 时生效。

## 2. 直接回答

1. **缩略图存储效率高吗？** 内存维度高（3 KB/张，总量 <1 MiB，几乎无格式/质量损耗），但"存储"整体是缺失的：零落盘、零跨会话复用、零跨表面复用，换来每张 ~100 ms 的整平面解码。按"每 (源,尺寸桶) 一个编码 blob"的常规做法，磁盘成本仅 0.7–2.5 KB/图（500 图 ≈0.5–1.2 MB），却能把这 100 ms 变成 0.02 ms。**判定：尺寸与 DPI 合格，存储策略不合格。**
2. **resize/高分优化同步到所有显示图片处了吗？** 没有。覆盖率约一半：编辑器页、首页/悬停卡、tab 悬停、文件树悬停/拖拽拿到了 TargetWidth；**图片文档页与预览浮层完全没有**（width=0、同步、>16 MP 失败）；**所有缩略图表面都没有落盘与复用**；**last-good 回退与 StillOnly 基本没接**。

## 3. 差距排序（按影响）

1. **缩略图每次都解源平面，且不缓存编码结果** — `thumbnail.DecodeSquare`（`store.go:489`，`DecodeAt` 在 509）、`startDecode`（`374`）。浪费：28 px 一张 103.5 ms / 17.3 MiB 瞬时；100 图文件夹 9.7 s CPU / 1.73 GiB 分配；每次启动、每次 LRU 淘汰后重来。改法：解码后用 `xdraw.ApproxBiLinear` 得到 28/48/80 px 方图，编码一次写 `images.CacheStore`（键 `(ino, edge bucket)`，`atomicfile` 原子写），命中时直接解 blob（0.014 ms）。收益：命中路径 ~7,000× 解码提速，磁盘 0.7–2.5 KB/图，瞬时分配降到 KB。成本 **M**。复用：`images.DecodeStillAt`、`CacheStore`、`atomicfile.Write`、`DisplayWidthBucket`。
2. **图片文档页同步全分辨率解码** — `imagedocument/view.go:48`（`LoadImageWithLocalFiles`）→ `markdown/view.go:1095` → `DecodeDocument`（`decode.go:176`），且同步发生在 `imagedocument/content.go:36`。在打开动作里同步读+解+建位图：12 MP 实测 141.7 ms / 25.3 MiB，16 MP 常驻 64 MB；`decode.go:199` 的 16 MP 上限让 **24/48 MP 手机照片在"自己的文档页"直接显示 decode failed**，而缩略图/编辑器却正常。改法：改走 `LoadImageAssetForDisplay(path, TargetWidth(column))` 异步加载，绘制用 `BitmapStill`；仅"查看原图"才请求源尺寸。收益：16 MP→~1.6 MP（约 10× 内存），消除 UI 卡顿，大图可打开。成本 **S**。复用：`LoadImageAssetForDisplay`、`TargetWidth`、`Still`。
3. **预览浮层 width=0** — `imagepreview/view.go:96`。任何图都按源平面解码并保留 64 MB 纹理，>16 MP 直接打不开（`decode.go:119,199`）。改法：基础缩放用 `TargetWidth(fit 视口)` 解码，`Zoom>1.5` 时再请求更高桶；复用 loader 的 settle 与 bucket。收益：常见 12 MP 图内存 4–10× 下降，大图可用，100% 缩放画质不变。成本 **M**。复用：`TargetWidth`、`DisplayWidthBucket`、settle、`imagebitmap`。
4. **`StillOnly` 未接线** — 定义在 `loader.go:50`，生产代码零调用；`DecodeSquare:509` 用 `DecodeAt`；卡片/悬停/tab 悬停/缩略图都只画首帧（`BitmapStill`），却让 loader 保留整段动画（`decode.go:80` `keepAnimation`）。按代码自带测量：800×600 八帧 GIF 保留 13.4 MB，StillOnly 后 18.8 KB。改法：给"图片卡/缩略图"用的 `LoadImageAssetForDisplay` 增 `StillOnly:true` 变体；`DecodeSquare` 改 `DecodeStillAt`。收益：GIF 内存 3 个数量级、省 `gif.DecodeAll` CPU。成本 **S**。复用：`DecodeStillAt`、`AssetKey.StillOnly`。
5. **同一源按表面各解一次（最多 8 种宽度）** — 28/48/80（store）、368（拖拽）、560–576（悬停/tab 悬停）、320–448（首页卡）、约 600（悬停笔记卡）、1640（编辑器）、0（文档/浮层）。store 与 loader 互不相通：store 自己 `ReadFile`（`store.go:470`），连 loader 的 32 MiB 编码字节 LRU（`source_cache.go:13`）都不共享。改法：以 96 px（覆盖 28/48/80）为"基础 blob"，三档缩略图从它下采样；或统一个 store，请求最大槽宽、绘制时缩小。收益：一张图从 8 次整平面解码降到 1 次；100 图文件夹 9.7 s→约 1 s。成本 **M–L**。复用：`CacheStore`、`DecodeStillAt`、`ApproxBiLinear`。
6. **last-good 位图只在编辑器** — `imagebitmap.RememberFallback/Fallback`（`imagebitmap.go:216,246`）仅被 `image_slot.go:385,428,437`、`paint.go:895` 调用；卡片走 skeleton（`markdown/view.go:853`），缩略图保留字形（`thumbnail.go:61-71`）。DPI 改变或窗口拖动时卡片/悬停会先白一下（一次 100–300 ms 解码）。改法：卡片与悬停绘制成功后 `RememberFallback`，pending 时先画它。收益：消除可见闪烁，无额外像素。成本 **S**。复用：`RememberFallback`/`Fallback`。
7. **缩略图 store 从不 `Invalidate`** — `Store.Invalidate`（`store.go:196`）在产品代码中无调用者；只靠每 2 s 对每个可见路径 stat（`DefaultRevalidate`，`store.go:47`）。200 行图片树在 9p 挂载上约 100 次 stat/s（推断）。且键是 `(mod,size,ino)` 非内容哈希，同尺寸同 mtime 的替换会留旧图。改法：vault watcher 刷新时调用 `thumbnails.Invalidate()`（挂到 `nativeui/app.go:1681` 一带）。成本 **S**。
8. **`maxEdge=128` 上限** — `store.go:56`。4× 屏上 40 DIP 搜索行需 160 px，被压到 128（约软 20%）；`maxDecodeWidth=512` 对超宽全景也会先软后裁。改法：上限提到 256，或按实际槽宽解码。成本 **S**。
9. **远程原图磁盘缓存无配额/无 TTL** — `platform/filesystem/imagecache/store.go` 只有 Read/Write/Delete，单张上限 20 MB（`remote_cache.go:15`）但总量无限。与缩略图无关，但同属"图片存储效率"，建议加总量 LRU。成本 **S–M**。

## 4. 重复、顺序与淘汰风险

- **同一源 8 种宽度并存**：`AssetCache` 键含 width（`asset_cache.go:27`），缩略图 store 键含 edge（`store.go:120`），两套缓存不共享；一张照片在 tab、树行、搜索、悬停、卡片、编辑器之间切换会留下 6–8 份解码结果。
- **三重淘汰互不协调**：解码 LRU 64 MiB（`loader.go:15`，按 8 B/px 计，2 MP 图 ≈16 MB，只装 ~4 张）、位图 LRU 64 MiB（`imagebitmap.go:32`，按 4/3 计 ≈10.7 MB/2 MP）、编码字节 LRU 32 MiB（`source_cache.go:13`）、缩略图 2 Mi px（`store.go:38`）。首页翻一屏卡片就可能把编辑器页的大图挤出解码 LRU，切回时重新 100–300 ms 解码。
- **DPI 变化全局失效**：`SetDeviceScale`（`app_layout.go:352`）一变，所有 `TargetWidth` 键换桶；缩略图 edge 从 28 变 21/42，新条目加入、旧 edge 条目要等 256 项上限才淘汰。没有预热，也没有跨表面淡入（除编辑器）。
- **顺序**：同帧内缩略图与卡片各自提交到 2 个全局 decode worker（`scheduler.go:6`），store 另限 4 个 inflight（`store.go:43`）。长文件夹滚动时 100 个 ~100 ms 任务会排在卡片/编辑器前面，观感是"图慢慢长出来"。
- **易误判**：`app.go:2798` 给悬停卡设的 `ImageTargetWidth(346)` 会被 `previewcard` 用自己的内容宽覆盖（`previewcard/view.go:402`），看起来"已按卡宽优化"，实际生效的是另一条路径。

## 5. 已验证 vs 推断

- **已验证（读码）**：存储路径与上限、无缩略图落盘、键构成、`edge` 钳制、`StillOnly` 无生产调用、`Store.Invalidate` 无调用、文档页/浮层 width=0 与 16 MP 拒绝、各表面 `file:line`。
- **已验证（实测，合成图）**：28 px 缩略图 103.5 ms / 17.3 MiB；100 张 9.7 s / 1.73 GiB；28×28 编码 713 B（JPEG q85）/2,450 B（PNG），解码 0.014 ms；12 MP 全平面 141.7 ms / 25.3 MiB；24 MP 全平面被拒。合成图的熵与真实照片不同，绝对耗时会有偏差，量级与比例可信。
- **推断（未实测）**：48 MP 4:2:0 JPEG 在 width>0 时可通过（依据 `decode_budget.go` 的估算与注释，未跑 48 MP）；9p 上 stat 成本；"64 MiB 只装 4 张 2 MP"的算术；真实相册的 JPEG 解码时间。
- **不确定**：其他 agent 正在改 `markdown/images`、`editor/media`、`imagepreview`、`imagebitmap`，部分行号与行为（尤其 DPI、settle、fallback）在本文写作后可能前移；若他们已把 `StillOnly` 或 `TargetWidth` 接到缩略图，差距 4/6 的结论需重跑。

## 6. 后续接线（2026-12-07，本次改动）

审计之后已接上的部分，便于下次审计从当前状态开始：

- **StillOnly**：tab 悬停卡（`tabs_preview_picture.go`）、缩略图 store（`DecodeSquare` 改 `DecodeStillAt`）、所有卡片/悬停/拖拽（`LoadImageAssetForDisplay` 现为 still 变体）都只解首帧。图片预览浮层与编辑器页仍走动画路径（新增 `LoadImageAssetForDisplayAnimated`）。
- **图片文档页 / 预览浮层**：不再用 width=0 同步解码。文档页按 `TargetWidth(PageColumn-2*contentAir)` 走 loader 异步加载；预览浮层按窗口宽度解码，并在绘制超过 1:1 设备像素后请求更宽桶。
- **回退位图**：卡片/首页网格（`framework/markdown/view.go` 的 `renderImage`）与链接图片悬停（`linkpreview`）会在 pending 时画 `imagebitmap.Fallback`，成功后 `RememberFallback`。
- **TooLarge**：`imageTooLarge` 已加入 en/zh-Hans；编辑器图片、图片文档页、图片预览状态会显示它而不是 missing-file 文案。
- **缩略图失效**：`Store.Invalidate` 已由 vault refresh 调用（`nativeui/view.go` 的 `pollVault`），并新增“替换文件后显式失效会重新解码”的测试。

### 6.1 宽度桶已统一（任务 7，2026-12-07 完成）

**已解决**：宽度只有一张梯子，定义在 `native/markdown/images/display_width.go`（`displayWidthLadder` / `DisplayWidthBucket`），loader 的缓存键与 `imagebitmap.TargetWidth` 共用它；表面仍只报绘制盒子的 DIP 宽。

| 区间 | 梯子值（设备像素） | 步长 | 最坏像素余量 |
|---|---|---|---|
| 缩略图 | 16 20 24 28 32 40 48 56 64 | 1.14–1.25× | 极小的绝对成本；28 恰为一档 |
| 小盒/卡片头 | 80 96 112 128 160 192 224 256 | 1.14–1.25× | +56% |
| 内容卡/悬停 | 320 384 480 576 | 1.2–1.25× | +56% |
| 宽卡/1x 页 | 704 864 1024 | 1.19–1.23× | +50% |
| 页列/浮层 | 1152 1280 1440 1600 1792 2048 2304 2560 2880 3200 3584 4096 | ≤1.143× | **+30.6%** |

超过 4096 按 512 向上取整（8K 窗口不缩小）。取整只向上、幂等、单调，所以绘制从不放大，缓存键也只认梯子值。

**场景实测**（同一张图，2x、1512 DIP 窗口、生产页列 696 DIP；测试 `nativeui/image_width_ladder_test.go` 的 `TestTheSamePictureConvergesOnTheLadder`）：

| 表面 | 绘制设备像素 | 统一前请求 | 统一后解码 | 宽度余量 | 像素余量 |
|---|---|---|---|---|---|
| tab / 文件树缩略图（14 DIP） | 28 | 28 | 28 | 0 | 0 |
| 文件树悬停（280 DIP） | 560 | 560 | 576 | +2.9% | +5.8% |
| 首页卡片（180 DIP 卡的内容宽） | 294 | 294 | 320 | +8.8% | +18.5% |
| 链接图片悬停（280 DIP） | 560 | 560 | 576（与上一行同键） | +2.9% | +5.8% |
| tab 悬停预览（285 DIP） | 570 | 570 | 576（同键） | +1.1% | +2.1% |
| 编辑器页（696 DIP） | 1392 | 1392 | 1440 | +3.4% | +7.0% |
| 图片文档（原 648 DIP 内容盒） | 1296→1392 | 1296 | 1440（与编辑器同键） | +11.1%（对原盒 +7.0%） | +23.5% |
| 预览浮层（视口−80 DIP） | 2864 | 2864 | 2880 | +0.6% | +1.1% |

- **独立宽度数：7 → 5**（28, 294/1296/1392/2864/560/570 → 28, 320, 576, 1440, 2880）；其中 loader 解出的档位 **4**（320/576/1440/2880），28 属于缩略图 store 自己的 tiny 预算。全部表面（再加搜索 80、wiki 48、拖拽 368→384、笔记悬停 692→704、助手）约 13 → 10。
- 目标 ≤4 只差一档：首页卡绘制 294–380 px，与悬停档 560 相差 1.9×；合并需要每张卡片图多解约 2.8× 像素（294→576），与“≤25% 余量”冲突，故保留卡片档并在测试中钉住。
- 图片文档改为请求 `theme.PageColumn`（与编辑器页同一 page tier），在 1x/1.25x/1.5x/2x/2.5x/3x/4x 全部与编辑器同键；代价是该图比绘制盒宽 7.4%（+15% 像素）。

**缩略图存储**：`edgeFor` 仍走梯子并被 `[16,128]` 夹住，28 保留为独立桶；存档键本就含 `edge`，无需 bump 版本（旧 edge 的 blob 只是不再被请求，`decodeCachedThumbnail` 也会拒绝 edge 不符的 blob）。实测（`thumbnail/width_test.go` 的 `TestTinyThumbnailStaysCheapAtTheLadderEdge`）：28 px 照片 JPEG **1153 B**、截图 PNG 138 B、RGBA 3136 B；若改为 32 px 桶则是 1170 B / 145 B / **4096 B**（像素 +30.6%，编码 +1.5%），所以 28 必须留在梯子上。1x/2x/3x/4x 的 14 DIP edge = 16/28/48/56，搜索行 40 DIP = 80/128/128/128。

**测试**：`markdown/images` 新增 `TestDisplayWidthLadderIsCanonical`、`TestDisplayWidthLadderWorstCaseAreaPadding`、`TestDisplayWidthLadderKeepsTheTinyThumbnailExact`、`TestDisplayWidthLadderCoversEveryDisplayDensity`；`nativeui` 新增 `TestTheSamePictureConvergesOnTheLadder`；`thumbnail` 新增 `TestThumbnailEdgeIsACanonicalBucket`、`TestThumbnailPersistentKeyFollowsTheBucketedEdge`、`TestTinyThumbnailStaysCheapAtTheLadderEdge`。旧宽度断言（`image_target_test.go` 820→1792、`imagebitmap` 100→224、编辑器 DecodeWidth 1640→1792/820→864/2460→2560、loader settle 的 burst 宽度）已改为梯子值，意图不变。

**保留的例外**：① 4x 屏上 40 DIP 搜索行绘制 160 px，store 的 `maxEdge=128` 会软 20%（审计 §3.8；tiny 预算优先，未改策略）；② 预览浮层按视口宽解码（全窗口查看器的本意），不是 96 px 底图；③ 需要逐像素精确的表面（无）不写在代码里，未来如有需在此登记。
