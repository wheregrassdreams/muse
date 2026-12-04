# mygo fork 收敛：从 v0.8.3 到 v0.11.1（2026-12-04 更新）

## 0. 当前状态：v0.11.1（本节取代下面 v0.8.3 / v0.10 的记录）

- **基线**：fork 的 `v0.11.1`（upstream `a6b14439`），分支 `muse/v0.11.1`，tag
  `v0.11.1-muse.3`。回退点：`v0.10.0-muse.3`、`v0.8.3-muse.7`。
- **携带的补丁（5 条）**：`GradedBlur`（含 `v0.10.0-muse.3` 的 flatten-once、band 与
  两个开关）、wheel 穿浮层、hover 静音（`Context.HoverSuppressed`）、`Context.Drag`。
  另加 2 条 PR-ready 的解析器补丁：**已完成解析的源码里未闭合的 `\[` 是转义文字**，
  不是 math 块（`v0.11.1-muse.2`）；**`SetSingleLine`：解析一整段不透明单行**（如超大
  图片的 data URL），不必为找行尾扫描整个 payload（`v0.11.1-muse.3`）。
- **暂缓**：GPU shader clip mask。`v0.11.1` 改过 `shader.metal`，生成 Metal 库需要
  Xcode，本机没有；CPU 的 `internal/raster/clipmask.go` 仍是默认路径，**像素不变**，
  只是 Metal 滚动帧 CPU 成本回到 `v0.10` 未打这两条补丁时的水平。恢复步骤写在 fork 的
  `MUSE_PATCH.md`（重新应用 `v0.10.0-muse.3` 的 `28ae2e1d`、`696852ef` 后用
  `go generate` 重新生成）。
- **依赖**：`native/go.mod` 的 `replace` 指向 `v0.11.1-muse.3`；`muse-editor` 升到
  `v0.1.0-muse.4`，它不再自带一份解析器。
- **解析器去重（本次最大收益）**：`muse-editor/markdown/syntax/internal/incremental`
  的 5,499 行拷贝（MIT MyGo，源自 `v0.8.3-muse.2`）删除，改 import
  `github.com/egoist/mygo/ui/markdown/parser`。为了保持 Muse 的读法：
  - GFM 常量与默认扩展都去掉 `ExtTagFilter`：编辑器自己画 HTML 块，不把
    `<script>`/`<style>` 转义成文字（旧拷贝的行为）；
  - `SetSingleLine` 没有丢：它作为 fork 补丁回来了（`v0.11.1-muse.3`），大 data-URL
    单行图片仍走单行快速路径。实测 20 MB 的 `Set` 为 3.2 ms（没有该 API 时 7.4 ms，
    `v0.10` 3.3 ms），50 MB 为 8.8 ms（19.1 ms；`v0.10` 9.0 ms）；这段成本本来也被
    data URL 的 Base64 校验（20 MB 约 22 ms、50 MB 约 55 ms）盖住；
  - 上游新增的 Frontmatter / TagFilter / 表格归属修复都随解析器一起进来，行为差异由
    muse-editor 的 CommonMark 652 例一致性测试与 app 的编辑器测试把守。
- **性能（同机 `testing.Benchmark`，旧 = v0.10 拷贝，新 = v0.11.1）**：整篇解析反而更快，
  因为上游解析器比 `v0.8.3-muse.2` 的拷贝省分配：
  - 1 MB 合成文档 `parser.Set`：16.0 ms / 35.8 MB → 10.9 ms / 26.3 MB；
  - 1 MB 真实文档（重复 `docs/native-migration.md`）：5.7 ms / 12.9 MB → 3.0 ms / 5.7 MB；
  - `Parse+projection`：68.2 ms → 56.4 ms（合成），19.1 ms → 14.0 ms（真实）；
  - 200 KB 上连续 2000 次编辑：1.76–2.08 s 区间内两边基本相同（该基准被每次重建整篇
    source 的字符串分配主导，约 4.4 GB），没有回归。

- **验证**：
  - `go build ./...`：workspace（`go.work` 指本地 fork 目录）与 `GOWORK=off`（模块
    代理路径）都通过；
  - muse-editor 全量 `go test`：0 失败；
  - `nativeui/workbench/features/editor/...`：失败集合与 v0.10 基线逐条相同（107 条，
    全部由本机缺 Pango/GObject 或夹具引起；补 `LD_LIBRARY_PATH` 后跑，两棵树的失败
    名单完全一致）；
  - `go test ./...`（两棵树，带同一套 Pango/GObject 库路径）：v0.10 基线 122 条独有失败，
    v0.11.1 树 117 条，**没有新增**；少的 5 条都在 `application/document` 的恢复类用例，
    属于本就时序敏感、偶发失败的测试；
  - `nativeui/workbench/...` 的失败集合与基线逐条相同（113 条）；
  - 视觉：`cmd/mdshot` 渲染 `testdata/all-syntax.md` 与 `testdata/playground.md`
    的 PNG，在浅色与深色两套主题下与 v0.10 树逐字节相同（SHA-256 一致），
    说明解析器换实现没有动到只读视图的像素。
- **已换（追加）：命令面板 → `ui/command`**（用户拍板接受新外观）。
  `nativeui/workbench/features/commandpalette` 只保留目录、宿主与 Hint→Shortcut 的
  解析，渲染、搜索、键盘、滚动与无障碍交给 MyGo；外观是居中的 48 DIP 行、
  平台化快捷键标签、无底部计数，选中行沿用 `theme.RowSelected`（见
  `paletteTheme`）。代码 341→194 行，测试 314→126 行；命令执行路径不变。
- **还没换的（都是 UI 可见或会改行为，为了保持外观先不动）**：
  1. 只读 Markdown 视图（`nativeui/workbench/framework/markdown`，3,633 行）→
     `ui/markdown`：预览卡、链接预览、反链、目录、notepreview 的排版、Mark 高亮与
     高度估算要整体重做，Mermaid/公式/图片要走 `Code`/`Math`/`LoadImage` 钩子；
     试排后字号/行距/配色可以对齐，但软换行、代码卡、表格、`Marks` 与预览预算
     仍没有对应 API，净省只有约 1.1–1.4k 行，先不动；
  2. 网络图片（`markdown/images` 约 800 行抓取与缓存）→ `ui/netimage`：它是元素级
     API，编辑器是 painter 级，接进来要改图片宿主；
  3. 剪贴板 flavours（`native/copy` 598 行）→ `ui/richtext` 的 codec 与 `transfer`：
     上游作用于它自己的富文本模型，不是我们的 Block；
  4. `platform/cachepath`（38 行）→ `mygo.App.Path(PathCache)`：会失去
     `MUSE_CACHE_DIR` 的测试隔离，收益太小；
  5. 递归文件监视（`vault/watch` 392 行 + `platform/.../watcher` 118 行）→
     `mygo.WatchFiles`：它的快照式监视在 Linux/Windows 默认最多 8192 个条目
     （`MaxEntries`），大 vault 会直接 `ErrWatchLimit`；我们的适配器按目录挂句柄，
     不受这个上限约束，所以先保留。
- **升级带来的一处行为差异（已修）**：v0.11.1 让列表行内获得焦点的按钮接管 Enter
  （"Enter clicks a button inside a list's rows"）。文件树的行本身就是按钮，所以点击行
  后按 Enter 会变成再次点击该行，而不再走 `list.Submitted()`。现在行被点击时把键盘焦点
  交回列表（`list.Focus()`），Enter 仍提交当前行，外观不变。
- **v0.11 新增、不需要我们改代码就能用的**：`crash.log`（mygo 启动时自动挂）、
  `ui.FindBar`、`ui/editor` 的 `SetBlocks`/`ShowPopup`、`ui/richtext` 表格、
  `ui/markdown` 的 frontmatter 折叠、平台侧的回收站落点 / 触摸板 swipe / 窗口圆角 /
  FitWindow / 缩略图工具栏 / Mac 键位、字体的可变字体描述符。

下面的 §1–§7 是 2026-12-01/02 针对 **v0.8.3-muse.6 / v0.10.0** 的记录，数字与结论
在当时的基线上成立，作为历史保留。


结论先给：**今天做不到零补丁**，但 fork 的 11 条提交里只有 **1 条（GPU 的 shader clip mask）放不进 Muse
或插件**。其余可以拆成「app 已经有等价实现」「插件能接」「一次约 50–70 行、不改公开 API 的上游 PR」。
真正卡住升级的不是代码量，是三个产品决定（见 §6）。

本文所有数字都在 2026-12-01 的检出处实测，命令写在括号里，没验证的写在 §7。

## 1. 口径

| 项 | 值 | 怎么测的 |
| --- | --- | --- |
| fork 基线 | `v0.8.3` = `5add3817`，与 upstream tag 同 SHA | `git ls-remote upstream refs/tags/v0.8.3` |
| fork HEAD | `4731718e` = tag `v0.8.3-muse.6` | `git rev-parse v0.8.3-muse.6^{commit}` |
| fork 提交数 | **11**（issue 写的 12 是估算） | `git log --oneline v0.8.3..HEAD \| wc -l` |
| 其中纯测试 | 3 条（`97f18c4a`、`9a98c9a2`、`c778c594`） | 逐条 `--numstat` |
| 其中本地工具 | 1 条（`f7daacdf` `cmd/edgeplay`） | 同上 |
| 手写改动 | 1471 增 / 163 删 | 排除 `shaderlib.go`、`shaders_darwin.go`、`shader_upstream.metal` |
| 生成文件改写 | 另有约 1.6 万行（同一批文件整体重排） | 同上，差值 |
| 上游最新 tag | `v0.10.0` = `ebde9399`（没有 v0.10.1） | `git ls-remote --tags upstream` |
| 上游 main | `2b2ff53d`，`v0.10.0` 之后又 436 条 | `git describe --tags upstream/main` |
| 落后量 | `v0.8.3..v0.10.0` 344 条，`v0.8.3..upstream/main` 780 条 | `git rev-list --count` |

一处要更正 issue：**fork 现在不裁剪文档和示例**。`git diff --diff-filter=D --name-only v0.8.3 v0.8.3-muse.6`
为空，文件数 2325（v0.8.3 是 2321，多出来的是 `cmd/edgeplay` 和测试）。`MUSE_PATCH.md` 里
"docs, examples… were pruned" 描述的是 `v0.8.3-muse.1` 之前的打包方式（见 `a382465e:MUSE_PATCH.md`），
不是现在 pin 的 `.6`。

## 2. 分类

| # | 提交 | 行为 | 桶 | 依据 |
| --- | --- | --- | --- | --- |
| 1 | `48b9a91f`（+`97f18c4a` 测试、`f7daacdf` 工具） | `GradedBlur`：沿渐变遮罩分级模糊元素自身像素 | **B**（插件已实测，暂不迁移，见 §2.2） | 上游只有 backdrop 版 `plugins/glass.Blur{Radius, Mask}`（`plugins/glass/blur.go:20`），没有元素自身像素版；PR egoist/mygo#2514 closed，评审意见倾向「做成 glass 插件里的 `ui.Effect`」；app 只有 `vaulthome/view.go:211` 一处在用。插件版已实现并测：GPU 帧时间不输核心路径，但单 pass 采样在 σ=10 DIP 走样、headless 6.7 s/帧 |
| 2 | `72f523c8` | 竖滚轮 → 横向滚动容器 | **A** | app 自己已经在 `tabs/view.go:643` `scrollStrip` 里做（更保守：触控板竖滑留给页面、`MaxX<=0` 不吞事件）；实测 v0.10.0 上 `TestTheWheelScrollsTheStripAndNotThePage` 通过 |
| 3 | `a306ba61` | 轮子穿透浮层，交给下面真正能滚的元素 | **C** | 约 77 行（含 21 行测试）+ 7 行删除，不动公开 API；上游 v0.10.0 仍只取 `appendHitChain`（`ui/input.go:216`，`scroll()` 在 `:906`）；实测 `TestWheelOverCardScrolls` 在 v0.10.0 失败 |
| 4 | `4731718e` | 拖拽在飞时 `Hovered()` 一律 false，新增 `Context.HoverSuppressed` | **C**（B 可行但贵） | 上游 `Hovered()`（v0.10.0 `ui/input.go:1713`）在按下时对指针下的非源元素返回 true；实测 4 个 app 测试失败（table 3 个、navigationrail 1 个），另有 `sidebar/drag_hover_test.go:38` 一个 |
| 5 | `99646b57` | `Context.Drag()` 查全局拖拽；拒绝的落点显示 `CursorNotAllowed` | **C**（B 可行但侵入） | 新公开方法约 20 行 + `ui/runtime.go` 46 行 + 143 行测试；上游 grep 不到 `func (c *Context) Drag(`；app 只有 `sidebar/view.go:1093` 一处 |
| 6 | `26bdc78c` | 线性渐变 clip mask 由 fragment shader 求值 | **C / D** | 手写 175 行（`shaderMaskOf`、`Instance.Mask`、`Builder.ShaderMasks`）+ Metal 28 行 + 生成 9600 行；只在 Metal 打开（`internal/gpu/metal/metal.go:563`），GL/D3D11 仍走 CPU |
| 7 | `c5d207f8` | 圆角 + `Stops` 的 clip mask 也在 shader 里求值 | **C / D** | 同 6，手写 346 行 + Metal 153 行；`internal/raster/clipmask.go` 上游自 v0.8.3 起没动过 |
| 8 | `9a98c9a2`、`c778c594` | 上面两条的像素一致性测试 | 随 6/7 | `internal/gpu/gputest/shadermask.go`、`metal_test.go` |
| — | `f7daacdf` | `cmd/edgeplay` 判图窗口 | 不进上游 | PR #2514 评审已指出 `cmd/` 是 CLI 的地盘，建议放 `examples/gallery` 或测试里 |

### 2.1 逐条的依据

**1｜GradedBlur（B）。** 这不是「上游有别的名字」，是上游确实没有：`git grep -n "GradedBlur\|blurMask" upstream/main` 全空。
上游贴近的是 `glass.Blur{Radius, Mask}`，但它是 **backdrop** 模糊（读元素下面已经画过的像素），Muse 要的是
**元素自身图层**模糊（保留元素 alpha，半透明窗口才不会出现一块自己的颜色）。app 里 editor 和 sidebar
已经各自绕开：`nativeui/view.go:657` 的 `renderEditorScrollEdge` 用 shader 条带，`sidebar/view.go:372`
用 `overflowfade.Paint` 的 `DrawOver`；只剩 home 一处还在用 GradedBlur，而 `598bb40`
（"keep the graded edge, keep only the paper foot"）明确说它是**故意留下的**：

> The strip's veil lights a block over the page's own margins… The graded edge stays until the mask it
> pays for can be evaluated in the shader.

所以这条的归属取决于 §6 决策一，不是纯技术问题。

**2｜wheel 竖→横（A）。** 核心补丁是 8 行：`if sx == 0 && sy != 0 && flagScrollX && !flagScrollY { sx, sy = sy, 0 }`。
Muse 在 app 层已经做了同一件事，而且做了核心补丁没做的两件事：`ev.Precise && dx == 0` 时把触控板竖滑
留给页面，`scroll.MaxX <= 0` 时不吞事件。实测把 go.mod 指到 v0.10.0（无 fork replace）后
`go test ./nativeui/workbench/features/tabs -run TestTheWheelScrollsTheStripAndNotThePage` 通过。
**这条可以从 fork 删掉，不需要改 app。**

**3｜轮子穿浮层（C）。** 上游的 `scroll()` 只对 `appendHitChain` 的最内层元素链逐个尝试，浮在列表上的
header 没有滚动容器，链就断了。补丁改成「按下坐标上的每一条命中的链都试一遍」。改动 70 行、
测试 21 行、**不动公开 API**，是最标准的上游小 PR。实测：v0.10.0 上 `TestWheelOverCardScrolls`
（`vaulthome/wheel_test.go:12`）在"轮子在 header 上往上滚"那半段失败。

**4｜hover 静音（C）。** 上游 `Hovered()` 的实现（`ui/input.go:1713`）在 `rt.pressed != nil && p.id != e.id`
时返回"指针是否在元素里"，也就是**拖拽经过的元素照样 hover**。而 `ui/dragdrop.go` 的注释早就写着
"dragging over other elements does not light them up"——文档承诺了、代码没做到，所以这更像修 bug 而不是加 API：
核心 19 行 + 14 行 + 77 行测试。实测 v0.10.0 上失败的是
`TestADragPaintsNoAddRowPlate`、`TestADragPaintsNoRowHandle`、`TestADragPaintsNoCellKebab`、
`TestADragAcrossTheHeadingRailOpensNoCard`、`TestADragPaintsNoHoverButItsDropTargetStillDoes`。
app 侧替代方案是包一层 `hovered(el, c)` 并改 63 个 `Hovered()` 调用点，机械但面广，而且核心的
`hoverLook` 缓存仍会在拖拽中重算。

**5｜`Context.Drag()`（C）。** 唯一跨 surface 的「有没有拖拽在飞」查询：垃圾桶在侧栏，拖拽来自标签条、
文件树、编辑器，各 surface 自己的 `dnd.Session`（`nativeui/workbench/framework/dnd/session.go`）互相看不见。
新增一个只读方法约 20 行。注意实测发现 **app 的测试没钉住这个行为**：`sidebar/trash_visibility_test.go`
把拖拽停在垃圾桶上，`over` 已经让它显示，所以把 `c.Drag()` stub 成 false 后该测试仍通过。真正的回归是
「拖拽在别处时垃圾桶隐藏」，目前没有测试覆盖——迁移时应该补一个。

**6/7｜GPU shader mask（C/D）。** 这不是 API，是渲染器内部：`Builder.ShaderMasks` 让 fragment shader
直接算「clip 矩形覆盖 × 线性渐变 alpha」，省掉 CPU 光栅整张 mask。`26bdc78c` 的提交信息给的数是
1100×700@2x 的滚动帧 **118 ms → 0.7 ms**（其中 mask 113 ms）。上游有先例：
`Builder.ClipSkip` 也是「只有 Metal shader 懂」的开关（`internal/gpu/gpu.go` 注释），所以 Metal-only
的 PR 形状是能被接受的；但 GL/D3D11 要同样收益得再写 GLSL/HLSL，那是这条补丁留在 fork 的真实理由。
它也是 §6 决策一的先决条件：home 想留 graded edge 又不想每帧付 CPU mask，就得先有它。

### 2.2 插件实测：`muse/plugins/gradedblur`（2026-12-01）

按评审建议把 graded blur 写成插件（own module `muse/plugins/gradedblur`，`Tint{Angle, Stops, Sigma}`
实现 `ui.Effect`，一个 `LayerEffect` 读 `shader.LayerImage`，sigma = `Sigma × maskAlpha`，9×9
tap 到 3σ，`MaxSampleOffset = 3σ`）。在 fork 上实测，结论是**这一版不能替换核心路径**：

| 口径 | 无 edge | fork `GradedBlur` | 插件（81 tap） |
| --- | ---: | ---: | ---: |
| headless `ui.Tester` 900×680，滚到 200（10 帧） | 17–34 ms | 109–282 ms | **4.8–6.7 s** |
| 真窗口 Metal 1065×633@2x，46 篇，滚动 12 s，两轮交替，p50 / p95 | — | 3.8 / 20.4、7.2 / 31.5 ms | 4.2 / 14.7、5.5 / 28.9 ms |
| `vaulthome` 整包测试 | — | 14.8 s | 261.9 s |

- **GPU 不亏**：真窗口里 present p50 1.0 ms，插件 1.0/1.2 ms，p95 还更低；单 pass 比 fork 的四层
  合成便宜。所以「慢」只在 CPU/headless：`ui.Effect` 没有 band，整个 body 每帧入 layer（900×680 的
  612k px），CPU shader 解释器约 1 µs/px，band 内 95k×81 = 7.7M samples 再乘 ~0.8 µs。
- **观感不达标**：9×9 tap 在 σ=10 DIP（2x 下 20 px）时是 15 px 间隔，`layerSample` 只有双线性、
  没有 box 预滤，文字被采样成 crosshatch；真窗口截图里 band 内可见网格。headless 对 fork 路径
  逐通道比较：band 以下 0 差异，band 内 max 99 / p95 51（76–110 行），而「完全不加 blur」与 fork
  的差异只有 max 37 / p95 8——**这版近似比不模糊还远离已批准的观感**。
- **要达标只能付 O(σ²)**：25×25 仍会走样且 headless 进分钟级；真正等价的是「先降采样再一遍
  Gaussian」（fork 自己的算法，2–3 张 canvas），或把效果放回 toolkit 的 `scene.Effect` 走渲染器
  的 blur pass（能带 band）。两者都越过了本任务「一个 pass、不改 toolkit」的边界。

因此 app 仍然调用 `Element.GradedBlur`（`vaulthome/view.go:211` 未改）。

### 2.3 决策与收尾（2026-12-02）

- **决定：graded blur 留在核心。** 真机 3.8 ms、观感已眼调过；换成插件版是「更慢的 CPU 路径 +
  更差的观感」，不是等价替换。补丁从「待插件化」改成**长期保留**。
- **插件模块已删除**（`native/plugins/gradedblur`，含它在 `native/go.work` 里的 `use` 行）。删除
  而非保留，是因为它不进任何构建路径、也不会被 CI 编译，留着只是死代码；上面的数字与结论留在
  本文 §2.2，`git show 9ed96e6` 仍可取回实现。
- **fork 已到 `v0.10.0-muse.1`**：tag 在远程，模块公开，proxy 可解析；`native/go.mod` 的
  `replace` 与 `go.sum` 已同步到 `.1`。本机 `native/go.work`（未跟踪）的 fork 检出也从
  `muse/v0.8.3` 切到分支 `muse/v0.10.0`，workspace 与 CI 现在取同一份代码。**回退点仍是
  `v0.8.3-muse.7`**（`go.sum` 里保留着它的 `h1:`），把 `replace` 改回 `.7` 即可。
- **2026-12-03 再升到 `v0.10.0-muse.2`**：graded blur 只 flatten 渐变显示的条带，条带之外按原样
  直接绘制；`MYGO_GRADED_BLUR_LEVELS`（2..4，默认 3）与 `MYGO_GRADED_BLUR_BAND`（`0` 退回整层）
  可在启动时调，`ui.SetGradedBlurLevels/Band` 可在运行时切。`native/go.mod`、`go.sum` 与本地
  `go.work` 检出已同步到 `.2`；`v0.8.3-muse.7` 仍是回退点。
- 现在 fork 的补丁面：**graded blur（保留）** + **3 条 PR-ready（未提）** + **GPU shader masks**。

## 3. 升级到 v0.10.0 的真实差异面

把 app 的 `native/` 整份拷到 `/tmp`，`go.mod` 改成 `require github.com/egoist/mygo v0.10.0`、删掉
`replace`，`GOWORK=off go build ./...` + `go vet ./nativeui/...`，结果是：

1. **编译只差 3 个 API、7 处调用**：`Context.HoverSuppressed`（5 处：`table/tableui.go:100`、`:313`、
   `table/selection_ui.go:110`、`editor/navigationrail/view.go:122`，以及 `nativeui/view.go:719`）、
   `Context.Drag`（`sidebar/view.go:1093`）、`Element.GradedBlur`（`vaulthome/view.go:211`）。
   把这些 stub 掉之后 `go build ./...` 与 `go vet ./nativeui/...` 全过——**除此之外没有任何改名/删除**，
   344 条上游提交（`ui/` 4.3 万行增量）没有伤到 Muse 用的接口。
2. **行为回归正好 6 个 app 测试**：4 个 hover-during-drag（table 3 + navigationrail 1）、1 个 sidebar
   drag-hover、1 个 `TestWheelOverCardScrolls`。这是 fork 上同一批 `go test ./nativeui/workbench/...`
   的结果对比出来的增量；两边都失败的 19 个 editor 测试、`surface` 的 1 个、以及 `library`/`quickopen`/
   `search/workspace` 三个 **build failed** 包是这条分支本来的状态（不是 mygo 造成的）。
3. **`go.mod` 可以变成普通 require**：`require github.com/egoist/mygo v0.10.0` 能解析，
   `go.sum` 只多两行（`h1:` 和 `/go.mod`），`tool github.com/egoist/mygo/cmd/mygo` 在 v0.10.0 仍然存在。
4. **`native/go.work` 是个陷阱**：它（未被 git 跟踪，`native/go.work` 写在 `.git/info/exclude` 里）
   把 `github.com/egoist/mygo` **replace 到本地 fork 检出** `/Users/zane/Workspace/code/worktrees/mygo-muse`。
   也就是说本机编译用的是 worktree 里那个 checkout，而 CI（`.github/workflows/release.yml`）用的是
   `go.mod` 里的 `replace` 到 `wheregrassdreams/mygo v0.8.3-muse.6`。两边可能不是同一份代码，
   迁移时必须一起处理，否则「本地过了、CI 用的是另一个」。
5. **链接错误不是升级问题**：`cmd/muse-native` 链接失败在 `-lresolv`（Nix 的 clang 找不到系统库），
   在 fork 上也一样复现，属于本机环境；`muse/nativeui` 的集成测试因此在这台机器上跑不起来。

另外两个「能编译但要看一眼」的点：`upstream/main` 上 `scroll()` 的签名已经从 `func` 变成
`(took, sideways bool)`（v0.10.0 还是旧签名，所以 pin v0.10.0 不受影响；但 fork 的两条 wheel 补丁
重新 rebase 到 main 时会冲突，不是重写）；上游 v0.8.3→v0.10.0 有 25 条提交动
`layout.go`/`scroll.go`/`input.go`、5 条动 `ui/shader`/`plugins/glass`/`effect.go`，Muse 的 header fade
用了 `shader.Options.BackdropBlur`（上游 `ui/shader/shader.go:253` 仍在，语义没变）。

## 4. 计划

前置：**先合 redesign，再升级单开一条 `chore/mygo-0.10` 分支**。现在这条分支上有 19 个 editor 测试红、
3 个包编译不过，升级的真实增量（6 个）会被噪音盖住，也没法当验收基线。

| 步 | 改什么 | 会坏什么 | 怎么验 | 量 |
| --- | --- | --- | --- | --- |
| 0 | 打 tag 固定 `.6` 作为回退点 | — | `git rev-parse` | 0 |
| 1 | 删 fork 的 `72f523c8`（竖轮→横滚） | 理论上无；app 的 `scrollStrip` 更严格 | `go test ./nativeui/workbench/features/tabs -run 'Wheel\|TheWheel'` | fork −8 行，app 0 行 |
| 2 | 轮子穿浮层：向 upstream 提 PR（约 77 行，含 21 行测试） | 无 API 变化；上游可能要求补 Linux/Windows 行为 | `TestWheelOverCardScrolls`、`TestHomeCardPreviewIsInert` | 1 个 PR，1 天（等 review 另算） |
| 3 | hover 静音：向上游提 PR（19+14 行 + 77 行测试） | 全局行为变化，影响所有 app；维护者可能要求加开关 | table 3 个、navigationrail 1 个、sidebar 1 个 | 1 个 PR，1 天 |
| 4 | `Context.Drag()`：向上游提 PR（约 20 行 + 测试）或 app 侧 shell 级 session | 新公开 API，PR #2514 的先例说明维护者会挑 API；app 侧要跨 surface 传状态 | 补一个「拖拽在别处时垃圾桶隐藏」的测试（现在没有） | PR 1 天 / app 侧 2–3 天 |
| 5 | home 的 graded edge 拍板（§6 决策一） | 走 backdrop 会丢「页面边缘不成块」；留 graded 要付 mask 成本；插件版实测 GPU 不亏但观感/headless 不达标（§2.2） | `vaulthome` 目视 + `header_fade_integration_test.go`（现在 3 个 `t.Skip`） | 插件已写 0.5 天；要等价还需降采样层或 toolkit 改动 |
| 6 | GPU shader mask 提上游（先 Metal-only）或留 fork | 上游要 GLSL/HLSL 才等价；留 fork 就意味着 fork 不消失 | fork 已有 `internal/gpu/metal` 像素一致性测试，可直接复用 | 手写 521 行 + 生成 1.6 万行；3–5 天 |
| 7 | `require v0.10.0`、删 `replace`、删/改 `native/go.work`、`go mod tidy` | 6 个已知测试；`go.work` 忘了改会「本地用 fork、CI 用上游」 | `go build ./...`、`go vet ./nativeui/...`、`go test ./nativeui/workbench/...` 与基线逐条 diff | 0.5 天 |

到第 7 步为止，若第 2/3/4 步的 PR 都被接受、且 GPU 那条也进了上游，fork 可以完全消失；
否则最少剩 **1 条**（GPU）或 **2 条**（GPU + 拖拽查询）。

### 4.1 第 7 步的验收线（先写下来，切依赖时照此逐条对）

切到 upstream 的那一刻，**只允许这三类差异**，多一个都算回归：

**A. 编译断点 3 个 API / 7 个调用点**（在 `/tmp` 复制 `native/`、`require v0.10.0`、去掉 `replace` 实测）：

| API | 调用点 |
| --- | --- |
| `Context.HoverSuppressed` | `editor/blocks/table/tableui.go:100`、`:313`、`table/selection_ui.go:110`、`navigationrail/view.go:122`、`nativeui/view.go:719` |
| `Context.Drag` | `sidebar/view.go:1093` |
| `Element.GradedBlur` | `vaulthome/view.go:211`（按 §2.3 决策保留在核心，所以切上游前必须先有等价物） |

**B. 已知测试回归 6 条**（与 fork 基线对比，多出来的就是真回归）：

- `TestADragPaintsNoAddRowPlate`
- `TestADragPaintsNoRowHandle`
- `TestADragPaintsNoCellKebab`
- `TestADragAcrossTheHeadingRailOpensNoCard`
- `TestADragPaintsNoHoverButItsDropTargetStillDoes`
- `TestWheelOverCardScrolls`

前 5 条都来自 `4731718e`（hover 静默）与 `99646b57`（`Context.Drag`）；第 6 条来自 `a306ba61`（轮子穿浮层）。
也就是说：**只要这三条补丁还在 fork 里，这 6 条就不会红**——它们是「补丁被保留」的直接证据。

**C. 基线本身是红的**：`editor` 的 **18 个顶级测试**（`-v` 下 **21 条 `--- FAIL` 行**，其中 3 条是
`TestThreeRowStructureRetracesEveryStep/{left,right}` 与
`TestVimMotionAcrossInlineMathKeepsItsDestination/Linewise_Visual`）与 `editor/surface` 的 1 条在 fork
与 upstream 上完全相同，不属于升级回归；`library`/`quickopen`/`search/workspace` 的测试二进制在
本机仍因 `-lresolv` 链接失败（和 `cmd/*` 同一个 Nix clang 问题），不是编译错误，也不进这份名单。
切依赖前后都按 `-count=1 -v` 跑包，再 diff 排序后的 `--- FAIL` 名，**不要拿它们当升级的锅**。

旧文里的「19 + 1」是 §3 那次 `/tmp` 实验留下的旧口径，和本次按包重测的 18 + 1 差一条；以本节末
的实测名单为准（21 条 FAIL 行 = 18 个顶级测试 + 3 个子测试）。

**命令**（在 `native/` 下，`GOWORK=off` 才能看到 CI 的形状）：

```
GOWORK=off go build ./...
GOWORK=off go vet ./nativeui/...
GOWORK=off go test ./nativeui/workbench/... ./nativeui/... 2>&1 | grep -E '^(--- )?(FAIL|ok)'
```

**切之前必须同步的两处**：`native/go.mod` 的 `replace`，以及本机未跟踪的 `native/go.work`（它 `replace`
到 `/Users/zane/Workspace/code/worktrees/mygo-muse`）。只改一处就会出现「本地用 fork、CI 用上游」。

**结果（2026-12-02，`native/` 下 `GOWORK=off`，`go.mod` 指向 `v0.10.0-muse.1`）**

- `go build ./...`：只有 `cmd/searchbench` 与 `cmd/muse-native` 的 `-lresolv` 链接失败（Nix clang，
  §3 已记为环境问题），其余包全部编译。
- `go vet ./nativeui/...`：通过，无输出。
- B 的六条：全过（`editor/blocks/table` 3、`editor/navigationrail` 1、`sidebar` 1、`vaulthome` 1）——
  fork 的三条补丁仍在这个 tag 里，所以它们没有变成红线。
- 基线：`editor` **18 个顶级测试 / 21 条 `--- FAIL` 行**，`editor/surface` **1 条**
  （`TestSaveActionsCommitSaveAsThroughApplicationWorkflow`）。与 `v0.8.3-muse.7` 按排序名逐条
  diff：**零差异**，没有名字消失，也没有因切换新增。
- 排序后的 21 条，留给下一次对比：

```
    --- FAIL: TestThreeRowStructureRetracesEveryStep/left
    --- FAIL: TestThreeRowStructureRetracesEveryStep/right
    --- FAIL: TestVimMotionAcrossInlineMathKeepsItsDestination/Linewise_Visual
--- FAIL: TestAppEditWaitsForPaint
--- FAIL: TestDocumentVerticalSelectionCrossesTableAtomically
--- FAIL: TestFourthRowPartialSelectionRoundTrip
--- FAIL: TestFullSyntaxFixture
--- FAIL: TestLowercaseVLongTableHorizontalRowWrapAndBidirectionalFocus
--- FAIL: TestLowercaseVReenteredTableReprojectsSuspendedRegionToCaret
--- FAIL: TestPolishAcceptancePlaygroundGeometry
--- FAIL: TestPolishAcceptancePlaygroundSelection
--- FAIL: TestRealHomeMouseWheelRoundTripKeepsImagesAndTextShaped
--- FAIL: TestRowVisualSelectionReversesAcrossContentBridge
--- FAIL: TestSmoothCursorNavigationRebasesFromCurrentVisualPosition
--- FAIL: TestSmoothCursorOnlyTracksModalNormalNavigation
--- FAIL: TestStructuralSelectionCanLeaveDocumentEdge
--- FAIL: TestTextVisualHFromBodyLicenseAcrossWrappedTableTracksSelectionState
--- FAIL: TestThreeRowStructureRetracesEveryStep
--- FAIL: TestVimMotionAcrossInlineMathKeepsItsDestination
--- FAIL: TestVimVisualTextSelectionPromotesAcrossCellsAndStaysStructural
--- FAIL: TestVVisualCrossCellThenLeaveTableKeepsCellProjection
```

## 5. 底线

- **零补丁今天不可达。** GPU 的 shader mask 改的是 `internal/gpu`，既不能放 app，也不能放插件（`ui/shader`
  拿不到 clip mask 的求值阶段）。
- **但「fork 只剩一条」是可达的**：`72f523c8` 直接删；`a306ba61`、`4731718e` 是两个不改公开 API 的小 PR；
  `99646b57` 是一个只读 API 的 PR，或者 app 侧 2–3 天的活。
- **GradedBlur 不是硬依赖，但也不是一个 pass 能替的**：全 app 只有 home 一处在用，editor 和 sidebar
  已经用 shader 条带和 `DrawOver` 各写了一遍。插件版（§2.2）证明 GPU 不亏、但单 pass 在 σ=10 DIP
  走样，CPU/headless 慢 25–60 倍；要等价就得降采样或回到 toolkit，见 §6 决策一。
- **升级值得做，但排到 redesign 之后**：现在这条分支的测试基线本身是红的（19 + 1 + 3 个包），
  升级的真实增量只有 6 个测试，先合分支能让这 6 个成为干净的验收线；而且第 5、6 步都依赖 redesign 对 header
  的最终决定。

## 6. 需要你定的三件事

**一｜home 的 graded edge 怎么收？**（`598bb40` 说它「留到 mask 能在 shader 里算」）
- A. 接受 `glass.Blur{Radius, Mask}` 的 backdrop 版：0 行 core，app 改约 30 行，代价是 commit `598bb40`
  记录的「header 浮在页面外，条带的 backdrop 采样到窗口材质，读成一块自己的矩形」。
- B. 保留 graded 语义，把它做成插件里的 `ui.Effect`（用 `ui/shader` 的 `LayerImage` + `MaxSampleOffset`，
  PR #2514 评审推荐的方向）：fork 少一条，但要多写一个插件 module 并接进 app。**已实测（§2.2）：
  这个形状在 GPU 上不慢，但一个 pass 无法在 σ=10 DIP 预滤，观感与 headless 成本都不达标；** 要做成
  得加一层降采样（2–3 张 canvas，正是评审不想要的）或把效果放回 toolkit 的 `scene.Effect`。
- C. 保留现在的 GradedBlur，同时把 GPU shader mask 提上游：观感不动、滚动帧回到 ~0.7 ms，但要多等一个 PR。

**二｜两个「修 bug 型」的小 PR 提不提上游？**（轮子穿浮层 70 行、hover 静音 33 行）
提：fork 各少一条，但要看维护者节奏（当前 100+ open PR，合并很勤但 API 类改动慢，PR #2514 就是被关掉的）。
不提：fork 长期保留这两条，每次升级 rebase 一次（两条都在 `ui/input.go`，冲突面小）。

**三｜GPU shader mask 的归属？**
留 fork：只需维护 Metal，Muse 立刻受益，但 fork 永远存在，且每次上游动 `shader.metal` 都要重新生成
`shaderlib.go`（1.6 万行，工具链在本机不一定齐）。
提上游：先 Metal-only（抄 `ClipSkip` 的形状），但维护者大概率要 GLSL/HLSL 一起，工作量翻倍；
好处是彻底不再维护 fork。

## 7. 没能验证的

- **113 ms 的 mask 成本没有复测。** app 的 `BenchmarkHomeScroll` 在 fork 和 v0.10.0 上都是 ~1.4 ms/帧
  （`1600x1000`，各 3 次），因为 headless `ui.Tester` 不走 Metal 光栅，看不到 mask 成本。这个数字来自
  fork 提交信息 `26bdc78c` 和 `docs/present-split.md` 的实测（88.7 ms），是同一台机器的历史测量，不是我今天重跑的。
- **GradedBlur 的插件版只在两个口径上量过**（§2.2）：headless `ui.Tester` 与真窗口 `MYGO_FRAME_STATS=all`
  的 `build/layout/paint/present` 分段；没有 fork 的 `MYGO_PRESENT_STATS` 那种 GPU 命令缓冲/等待分解，
  也没有在空载机器上重复。真窗口的两轮 A/B 是在其他任务占着机器时跑的，绝对值只作同一分钟内的相对比较。
- **插件版的观感是目视 + 逐像素差量出来的**，不是与已批准截图逐像素对齐：band 内文字边缘可见
  crosshatch，`native/plugins/gradedblur/README.md` 记了行级差异；band 以下与元素本身 0 差异。
- **`muse/nativeui` 的集成测试跑不了**（链接 `-lresolv` 失败，fork 同样失败），所以 6 个回归测试里不包含
  `nativeui` 包内的集成用例。
- **PR #2514 只有一条评审评论**（`gh` 显示作者是 egoist，结尾带 `mygo-triage` 标记），没有看到维护者对
  「是否接受 `GradedBlur` 这类核心 API」的最终表态；`gh pr list -R egoist/mygo --state all --author wheregrassdreams`
  也只有这一个 PR，所以「上游愿不愿意收」仍是从 `ClipSkip` 这类先例推的，不是被明确答复过的。
- **上游 v0.10.0 之后 main 又走了 436 条**，本文的「上游有没有」以 `upstream/main` 和 `v0.10.0` 两处都查过为准；
  若之后有人补了 hover 静音或轮子穿浮层，需要重新确认。
