# 图片解码成本模型：固定家族宽度 vs 按需解码

状态：分析文档（2026-12-07，分支 `ui/redesign-20261128`）。用于回答一个问题：

> 一张图在界面上很小、宽度又有界时，是“一次按家族上限解码、之后零重解码”便宜，还是“每次 resize settle 后按实际宽度解码”便宜？

结论先行：**对 home 卡片这种“宽度有界、会反复 resize、单张又小”的家族，固定家族宽度的一次解码总成本更低**；按需解码只在“整个会话只看一次”或“内存红线优先”时更省，而且省下的 CPU 往往被高估——解码成本主要不在目标宽度上，而在源图解码本身。

---

## 1. 两种策略

### 固定家族宽度（pinned family width）

一个“图族”（同一类容器，例如 home 卡片）的所有图片，都按该族**能画到的最大内容宽度**解码一次：

- home 卡片：`previewcard.ContentWidthAt(vaulthome.gridCardStretchCap=212)` → 内容 174.3 DIP → `imagebitmap.TargetWidth` → **192 px @1x / 384 px @2x**；
- 编辑器正文：`ImageTargetWidth(columnMaxWidth=696)` → **704 px @1x / 1440 px @2x**；
- 图片文档：页面列宽 → 同一个桶。

布局只改变**绘制盒**，不改变解码键，因此列数变化、窗口 resize、栏宽变化都不触发重新解码。

实现位置：

- `native/nativeui/workbench/framework/imagebitmap/imagebitmap.go`（`TargetWidth`：DPI × canonical ladder）
- `native/markdown/images/display_width.go`（`DisplayWidthBucket`：唯一宽度阶梯）
- `native/nativeui/workbench/framework/previewcard/card.go`（`ViewModel.DecodeWidth` / `ContentWidthAt` / `imageTargetWidth`）
- `native/nativeui/workbench/features/vaulthome/view.go`（`cardImageDecodeWidth`）
- `native/nativeui/workbench/features/editor/media_assets_host.go`（`editorMediaHost.DecodeWidth`）

### 按需解码（on-demand width）

每次布局稳定后，按**当前实际绘制宽度**请求解码；宽度变化跨桶就重新解码：

- loader 的 `displayWidthSettleWindow = 140ms`（`native/markdown/images/loader.go`）；
- 旧宽度资产在 settle 期间继续绘制（`reuseSettled`），解码到点后替换；
- 绘制侧用 last-good 位图垫底，编辑器另有 140ms 溶解（`image_slot.go`）。

---

## 2. 成本模型

设：

| 符号 | 含义 |
|---|---|
| `D` | 源图解码成本（JPEG 的 YCbCr 解码 / PNG 的 inflate + 反滤波）。**只和源图像素、格式有关，和目标宽度基本无关** |
| `s(w)` | 解码后缩放到目标宽度 `w` 的成本 + 目标位图分配（∝ w²，但只是 `D` 的一小部分） |
| `U(w)` | 纹理上传/更新成本 |
| `M(w)` | 位图/纹理驻留内存（RGBA ≈ `4·w·h`，渲染器 mip 另加不超过 1/3） |
| `R` | 一次会话内该图真正停留过的稳定宽度数（含首次） |

固定：

```
C_fixed = D + s(Wmax) + U(Wmax) + M(Wmax) × 驻留时间
```

按需：

```
C_ondemand = Σ_{i=1..R} [ D + s(w_i) + U(w_i) ] + 缓存峰值压力
```

两者的差：

```
C_ondemand - C_fixed ≈ (R - 1) × (D + s + U) - [s(Wmax) - s(w₁)] - ΔM
```

因为 `s + U` 远小于 `D`，只要 `R ≥ 2`（一次 resize 落过新宽度），右边第一项就通常已经把首次多解的 `s(Wmax)-s(w₁)` 赚回来。**盈亏平衡点几乎就在“第一次 resize”**。

### 解码 LRU 的记账与单条上限（2026-12-07 修正）

上面的 `M(w)` 只是单张图的像素账；它进入哪个预算，决定了整个工作集的规模。此前 `EstimateRetainedBytes` 给静止帧记 **8 B/px**：4 B/px 的 Go RGBA（`canonicalRGBA`）之外，又加了一份“renderer copy”。但渲染器纹理并不在解码 LRU 里，`imagebitmap` 用另一个 64 MiB 预算按 `4 × 4/3 ≈ 5.33 B/px` 单独记账。同一批像素被两个预算各收一次，解码 LRU 的有效容量因此只有名义值的一半。

修正后只收解码缓存真正持有的内存：

| 资产类型 | 旧记账 | 新记账 | 说明 |
|---|---:|---:|---|
| 静止帧 | 8 B/px | **4 B/px** | 一份 `canonicalRGBA` 像素缓冲 |
| GIF 动画 | indexed 帧 + 20 B/px | 不变 | indexed 源帧 + 合成画布，全是 Go 内存，不含纹理 |
| GPU 纹理 | 另由 `imagebitmap` 记 `≈5.33 B/px` | 不变 | 与解码 LRU 是两个预算，不叠加 |

GIF 动画分支的 20 B/px 是合成器若干张 RGBA 画布的估算（当前代码取 5 张画布的等价值），它没有“renderer copy”这一项；`DecodeStill` 只留一帧，按 4 B/px，所以 still 永远比动画便宜。

另外给共享解码 LRU 加一条**单条上限** `maxRetainedAssetBytes = 16 MiB`：一条 entry 的 `EstimateRetainedBytes` 超过它时，`AssetCache.Finish` 不把 entry 留在 LRU 里（调用方仍拿到已解码、可用的 `*Asset`，settle/`onSize`/`onLoad` 回调不受影响）。理由是一张图不该买断整个工作集：

- 2× 页面图（1440×1080）新账约 5.9 MiB，3×（2160×1620）约 13.3 MiB，都能驻留；
- 2880×2160 的全窗口预览约 6.22 MP，新账约 23.7 MiB（旧账约 47.5 MiB），超过 16 MiB，因此不进入共享 LRU；
- 若让它驻留，64 MiB 预算会被一张预览占掉三分之一以上，并为此逐出数张页面图。重开预览时再解码一次，比让页面工作集抖动便宜。

注：当前 inline 静止图还有 `maxInlineImagePixels = 2 MP` 的像素上限（`pixel_budget.go`），所以静止图实际最多驻留约 8 MiB；16 MiB 规则现在最直接约束的是 indexed 帧 + 画布可到几十 MiB 的动画，以及将来不受 inline 截断的全尺寸预览路径。

---

## 3. 解码成本对目标宽度不敏感（实测）

来自本仓已有测量（headless、linux/amd64、CGO off；详见 `docs/image-thumbnails-audit.md` 与 `native/markdown/images/display_test.go`）：

| 用例 | 目标宽度 | 时间 | 备注 |
|---|---:|---:|---|
| 4000×3000 JPEG | 1472 | 99.9 ms | 编辑器页宽度 |
| 4000×3000 JPEG | 0（源尺寸） | 117.2 ms | 全分辨率 |
| 4000×3000 PNG | 1472 | 140.7 ms | scaled PNG 路径 |
| 4000×3000 PNG | 0（源尺寸） | 154.4 ms | 同上 |
| 4000×3000 JPEG，EXIF 旋转 | 400 | 74.3 ms | 旋转已改为降采样后做 |

要点：

- JPEG/PNG 的 stdlib 解码仍要处理整张源平面；目标宽度主要省的是**缩放和分配**，不是解码主成本。把目标宽度从 1472 降到 400，省下的是十几到几十毫秒，而不是线性比例。
- 大 PNG 有 `decode_scaled.go` 的缩放解码路径，目标宽度影响更大，但受 128 MiB 预算约束；这属于“大图”场景，不是卡片。
- 因此“按需解小一点”省得最多的是**内存和纹理上传**，CPU 只是零头。用 CPU 理由放弃固定宽度，通常算不过账。

---

## 4. home 卡片的具体账

固定宽度（192/384） vs 一个典型窄列的按需宽度（152/305）：

| 指标 | 152 @1x | 192 @1x | 305 @2x | 384 @2x |
|---|---:|---:|---:|---:|
| 4:3 图 RGBA 位图 | ≈68 KB | ≈108 KB | ≈273 KB | ≈432 KB |
| 相对窄列多出的像素 | — | +59% 面积（+26% 宽） | — | +59% 面积（+26% 宽） |
| 相对家族上限 174/345 | — | +21–24% 面积 | — | +21–24% 面积 |
| 每图多出内存 | — | ≈+40 KB | — | ≈+160 KB |
| 8 张可见卡 | — | +≈0.3 MB | — | +≈1.3 MB |
| 100 张卡最坏 | — | +≈4 MB | — | +≈16 MB |

对比按需：每跨一次宽度桶就多一次 `D + s + U`。卡片图源常见 1000–3000 px 宽，`D` 在几十到一两百毫秒量级；一次 reflow 往往同时影响所有可见卡（8 张就是 8 次解码 + 8 次上传）。固定方案用“每图几十 KB 到一百多 KB”的内存换掉了这笔重复工作。

还要算两类**系统级成本**，它们不体现在单张图上：

1. **缓存键多样性**：按需会把同一源在多个宽度各留一份 entry，挤占 64 MiB 解码 LRU / 64 MiB 位图缓存，导致别的图片被逐出、再解码。固定宽度是“一源一键”，总量更可控。
2. **反复拖拽的抖动**：debounce 只是把工作推迟到 settle 后；用户来回拖三次就是三轮解码 + 三轮上传。固定方案没有这轮抖动，GPU 上传和主线程回调都更安静。

修正记账后，64 MiB 解码 LRU 对页面图的实际容量（4:3，4 B/px；key 字节忽略）：

| 页面图 | 解码尺寸 | 新账/张 | 新容量 | 旧账/张 | 旧容量 |
|---|---|---:|---:|---:|---:|
| 1× | 704×528 | 1.42 MiB | ≈45 张 | 2.84 MiB | ≈22 张 |
| 2× | 1440×1080 | 5.93 MiB | **≈10 张** | 11.87 MiB | ≈5 张 |
| 3× | 2160×1620 | 13.35 MiB | ≈4 张 | 26.70 MiB | ≈2 张 |

也就是说，2× 页面工作集从“五六张”变成“十张左右”；3× 在只看记账时是四张，但当前 `maxInlineImagePixels = 2 MP` 会把 3× 静止图截到约 8 MiB，实际约八张。2880×2160 的预览在新账下约 23.7 MiB，超过 16 MiB 单条上限，不进入共享 LRU；它的旧账约 47.5 MiB，正是“一张 overlay 几乎占满解码缓存”的来源。

---

## 5. 什么时候按需解码确实更优

| 场景 | 选择 | 原因 |
|---|---|---|
| 全窗口预览的缩放/视口（无界） | 按需 + 旧图 + 溶解 | 固定到最大值可能接近源图，内存/解码不可接受 |
| 图片文档放大查看 | 按需（按缩放桶） | 同上 |
| 缩略图 / 悬停卡（宽度固定） | 固定宽度（等价于按需一次） | 本来就不变，无重解码 |
| 一次性出现的预览图 | 按需 | 只解一次，内存更省 |
| 几百张卡片、3×/4× 屏、内存红线优先 | 固定 + 家族 LRU 上限，或按需 | 高分辨率驻留可能到几十 MB |
| DPI 变化（跨屏） | 必须重解码 | 像素密度变了，固定宽度帮不上；用旧图/溶解过渡 |

---

## 6. 决策树

```
图会不会随布局改变绘制宽度？
├─ 不会（缩略图、悬停卡固定宽） → 直接按该宽度解码一次
└─ 会
   ├─ 宽度有界且目标小（例如卡片 < 256 px、页面列 ≤ 820 DIP）
   │   ├─ 内存可接受 → 固定家族上限（零重解码）
   │   └─ 内存红线 → 固定 + 家族 LRU/降桶（仍零重解码），或按需 + 叠图
   └─ 宽度无界/由用户控制（缩放、视口）
       → 按需 + settle + 旧图 + 溶解
```

“有界”比“智能”更重要：一个可枚举的宽度上限，可以用一个常量买断所有 reflow 的解码；无界场景才需要 debounce/叠图。

---

## 7. 为什么不做“全局更智能的 debounce”

- 平台目前只发 `SurfaceResize`（每个新尺寸一条，`internal/platform/surface.go:432`），没有 resize begin/end，也没有窗口边框拖拽的 pointer-up；所谓“智能”仍然是对结束时刻的猜测。
- 现有两个私有计时器（grid 200ms、loader 140ms）之所以出过 home 卡片重解码的问题，就是因为跨模块时间耦合：grid 的 settle 比 loader 的复用窗口长，reflow 必然落在窗口外。
- 正确的“智能”不是给每个表面再加计时器，而是 shell 层一个**交互会话**：resize/zoom 进行中只记录目标，结束时发一次 layout-stable，所有解码策略共用同一个信号。这可以以后做，但它不改变本节的成本结论：有界家族仍然优先固定宽度。

---

## 8. 当前各表面的策略（与本模型一致）

| 表面 | 宽度来源 | 策略 | 位置 |
|---|---|---|---|
| 编辑器正文图片 | 页面列宽上限 696 DIP | 固定（704/1440） | `media_assets_host.go` |
| 图片文档 | 页面列宽 | 固定 | `imagedocument/view.go` |
| home 卡片（网格） | 家族上限 212 DIP | 固定（192/384） | `vaulthome/view.go`、`previewcard/card.go` |
| home 列表 | 不画图 | — | `vaulthome` |
| 文件树 hover / 标签悬停 | 固定内容宽 | 固定 | `image_preview.go`、`tabs_preview_picture.go` |
| 缩略图 store | 28/48/80 px 边 | 固定（另有持久化 blob） | `components/thumbnail/store.go` |
| 全窗口图片预览 | 视口 + 缩放 | 按需 + settle + 旧资产 | `imagepreview/`、`markdown/images/loader.go` |
| Mermaid / 表格预览 | 矢量/自绘 | 无位图分辨率问题 | `mermaidpreview/`、`tablepreview/` |

home 卡片的旧行为（按当前列宽解码）在 186→209 DIP 的 reflow 中会稳定触发一次重解码，已由 `TestHomeResizeKeepsCardImages` 钉住并修复；跨表面宽度收敛见 `TestTheSamePictureConvergesOnTheLadder`。

---

## 9. 如何验证/复测

```sh
# 解码耗时
cd native && CGO_ENABLED=0 go test ./markdown/images \
  -run '^$' -bench 'DecodeAt|EXIFOriented' -benchtime=3x -benchmem

# 卡片 resize 不重解码、逐帧不空白（1x/2x）
MUSE_SEARCH_BACKEND=bleve sh scripts/test.sh ./nativeui/workbench/features/vaulthome \
  -run TestHomeResizeKeepsCardImages -count=1

# 跨表面宽度收敛
MUSE_SEARCH_BACKEND=bleve sh scripts/test.sh ./nativeui \
  -run TestTheSamePictureConvergesOnTheLadder -count=1
```

新增图片面时，至少回答三件事：

1. 它的绘制宽度会不会随布局变化？
2. 宽度上限是否可枚举？可枚举就用固定宽度。
3. 若不可枚举，旧像素从哪里来、settle 多久、由谁发帧？

---

## 10. 开放问题

- 2×/3× 屏、几百张卡片时，卡片族是否需要独立的解码内存预算（例如 8–16 MiB）而不只是全局 LRU？
- 如果以后平台提供 resize-end/手势事件，哪些无界表面值得从 settling 改为会话式（先记录目标、结束时一次解码）？
- 表格/Mermaid 这类非位图内容没有“分辨率”成本，但其首次布局成本属于另一个提案：`docs/large-content-rendering-proposal.md`。
