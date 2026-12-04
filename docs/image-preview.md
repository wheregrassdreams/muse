# 图片显示与预览

笔记内的 Markdown 图片、Wiki 图片嵌入和 HTML `<img>` 共用图片加载器；图片文件通过目录树或打开文件入口显示在编辑区的只读图片页面；页面上的“全局预览”按钮才打开缩放/拖动 overlay，不再默认遮住整个工作区。

全局预览覆盖整个工作区，支持缩放、拖动和平移，以及 Escape 关闭。预览不会替换当前笔记，也不会改变笔记的未保存内容。笔记内图片的预览和源码操作只在鼠标悬浮图片时显示；右下角 L 形把手用于调整显示尺寸，修改可撤销，图片原始文件不被重采样或覆盖。

显示宽度持久化在嵌入语法中，例如 `![说明|320](assets/photo.png)`、`![[assets/photo.png|320]]`，或 HTML `width` 属性。拖动期间预览尺寸，释放后只生成一次可撤销编辑。

本地图片优先相对当前笔记目录解析，其次支持笔记库根目录路径与 Wiki 裸附件名，支持 URL 转义后的文件名和 JPG/JPEG 大小写扩展名。位图通过 MyGo 解码（PNG、JPEG、GIF、WebP、BMP；动画 GIF 保留有界帧序列，播放受可见性控制）；SVG 通过已有 canvas 渲染器转换，最大栅格边长为 4096，避免尺寸异常的 SVG 分配过大像素缓冲。AVIF 虽可在目录树显示，底层解码器未支持时会显示失败状态。

远程 HTTP/HTTPS 图片在后台获取，超时 15 秒，读取上限 20MiB。笔记和预览同时订阅尚未完成的加载时，都能收到刷新通知。

Vim/Helix 非插入模式使用实心方块光标；方块宽度跟随当前字符的排版宽度，中文比拉丁字符更宽，行末仍保留可见空格宽度。插入模式仍为细线光标。

## 验收（2026-11-10，macOS arm64）

`sh scripts/go.sh -C native test ./...`、`vet ./...` 与 `scripts/build.sh` 通过；图片加载、拖动/取消/撤销、引用式图片、原图字节不变和 Vim 光标的相关 race 测试通过。独立测试窗口确认笔记内 PNG 显示，以及全局预览覆盖侧栏、工具栏和编辑区。按键预算实测约 4.8ms CPU（8.3ms 闸门）；这不是所有文档和所有设备的上限保证。

2026-11-11 回归修正：图片文件默认进入编辑区，显式预览按钮才打开 overlay；JPG/JPEG 使用真实编码文件覆盖文档相对路径、库根路径与裸附件名。保留原笔记未保存草稿，关闭全局预览回到图片页面，前后导航恢复对应页面。

## 加载与灾难分级（2026-12-04）

图片的“慢”不能占住主线程，也不能让页面在图片到达时跳。当前的分层是：

- **读文件、查头、解码、合成 GIF 帧都在工作线程**（`markdown/images` 的有界队列）。主线程只做 `ui.NewBitmap` 的包装和 GPU 上传，两者都按“显示需要的像素”计价，不再按源文件计价。
- **头信息先于像素**：读到字节后立刻 `DecodeConfig` 并发布内在尺寸，再排像素解码。所以一页里的几张图会先各自把盒子撑开，像素随后填进去；页面不会一张一张地长高。
- **按显示宽度解码**：页面图片按 `min(列宽, 720 DIP) × 2` 解码，tab 预览按 `页面列宽 × 卡片缩放 × 2`，卡片/悬浮缩略图按各自盒子 × 2。宽高比不变，也不会把源图放大；4096 像素的 JPEG 不再为 600 DIP 的框保留 2048 像素的纹理。显示密度只有一个来源（`imagebitmap.TargetWidth`），以后接入真实 DPI 只改这一处。
- **一张图一个 bitmap**：`framework/imagebitmap` 按“解码后的 `images.Asset`”共享 `ui.Bitmap`。同一张图在正文出现两次只上传一次；正文和 tab 预览请求同一宽度档时也共享，宽度档不同则按各自显示尺寸解码，不会为了共享而保留一张过大的纹理。视图重建和 GC 不会让它重新上传。缓存有 64 MiB 的像素预算，被淘汰后仍持有旧 bitmap 的视图会被直接收编，而不是再建一张。
- **预览表面不播放动画**：卡片、tab 预览、悬浮卡片和拖动缩略图只显示首帧，不调用 `c.After`。GIF 的时钟只属于正文里真正可见的图片，否则一个 20 ms 的动画会让整个首页或整个 tab 预览持续重绘。
- **灾难状态**：头信息到达前，正文图片保留稳定的占位高度；解码中显示低对比骨架和“图片加载中…”；失败时落到缺失图片提示。无论哪种状态，旁边的文字、滚动和其他面板都不等图片。
- **跨文件系统（Windows 读 WSL 路径）**：真正的慢往往不是 decode，而是每次布局都要做的 `Stat` / `EvalSymlinks`。这些元数据答案现在按文件端口、路径做有界 TTL 缓存；vault watcher 刷新时清空缓存，所以外部改图仍会重新读取。读文件用 `imagefiles.Local` 的 `ReadFile`，在 worker 上；不同显示宽度共用一份编码字节（`SourceCacheBytes`，32 MiB），不会因为正文/tab 预览/卡片宽度不同把同一张大图从 9p 重读几遍。
- **可观测性**：`play.sh` 的 memory 日志新增 `image_io_calls`、`image_io_hits`、`image_io_time_ms`、`image_encoded_entries`、`image_encoded_bytes` 和已有的 `image_bitmap_*`。如果 `image_io_time_ms` 很高而 `image_io_hits` 很低，问题在挂载点而不是图片管线。

对应的回归测试：`framework/imagebitmap` 的共享/收编测试、`image_animation_test.go` 的“预览不排帧”、编辑器 `TestTwoPlacementsOfAPictureShareOneBitmap`、`TestAPendingPictureShowsASkeletonInItsBox`、`TestLayoutStabilityPictureBoxIgnoresBitmap`、`TestHomeLayoutResolvesItsPicturesOnce`，以及 `markdown/images` 的元数据缓存和“不同宽度只读一次文件”测试。
