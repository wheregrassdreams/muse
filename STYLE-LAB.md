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
