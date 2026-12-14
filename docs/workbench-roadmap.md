# Workbench 收敛 roadmap（2026-12-14）

状态：W1–W6 已完成（2026-12-14）；W6 的可选复杂度度量未做。workbench 之后的
`internal/shell` 包级收敛见冻结设计 [shell-design.md](shell-design.md)。目标不是“删掉 workbench”，
而是把它退成**一个窗口的组装宿主**：
只接线，不造第二套 layout，也不反向依赖 feature。

## 1. 定位

```
App（internal/shell 根包：产品状态 / 用例接线）
  └─ WorkbenchHost（窗口组装）
      ├─ Frame / Surface / Action 端口
      ├─ ChromeHost      —— 标题带几何 + 绘制
      ├─ SidebarHost     —— open / width / reveal / drag
      ├─ OverlayHost     —— 层级 / Escape / backdrop
      └─ Composer        —— 页面与画布编排（原 Layout）
           └─ internal/ui + internal/shell/layout
```

workbench 拥有：

- 窗口级 `Frame` 快照；
- surface 注册表与 action 转发；
- 窗口运行时（close gate / result pump / lifecycle）；
- 把 App 状态翻译成 host 输入；
- 页面/画布的**组装**。

workbench 不拥有：

- tabs / document / vault / search 的业务状态；
- 设计 token、控件、动画原语（`internal/ui`）；
- 窗口顶部几何（`internal/shell/layout` + `chrome.Host`）；
- 侧栏状态（`SidebarHost`）、浮层层级（`OverlayHost`）；
- feature 实现。

依赖方向：**workbench → hosts/layout/ui；feature → ui；任何层都不反向 import workbench。**

## 2. 当前证据（2026-12-14）

- `internal/shell/workbench` 约 5.1k 行；`app_layout.go` 1053 行，仍拥有页面/画布几何常量与
  `canvasScaffold` / `stripRow` / `underBand` / `inspectorColumnWidth`。
- `workbench` 里的 package 名是 `shell`，与根包 `internal/shell` 同名；外部统一用 alias
  `shellui` 区分。两个包都自称 “shell / window lifecycle”。
- `workbench/app_layout.go` 反向 import `internal/shell/features/chrome`（band 辅助），
  `features/sidebar` 也用它：共享的 band 原语被放进了 feature 目录。
- 正面：`ChromeHost` / `SidebarHost` / `OverlayHost` 已接管各自状态；workbench 的
  `WorkbenchHost` 本身只有 174 行，surface 全是回调，不认识 feature。

## 3. 阶段

### W1 · band 原语回到框架层

- [x] `internal/shell/features/chrome` → `internal/ui/band`（pkgname `band`，符号不变）。`6faf7754` / merge `1edafe4f`。
- [x] 更新 `workbench/composer.go`、`page_frame.go`、`features/sidebar/view.go`、相关测试的 qualifier。
- [x] `internal/ui/band` 只依赖 MyGo + `internal/ui/theme`，不依赖 shell/feature。
- 验收：build/vet；`go list ./internal/shell/workbench` 的 deps 不再出现
  `internal/shell/features/chrome`；workbench 与 sidebar 测试不新增失败。

### W2 · `Layout` → `Composer`，按职责拆文件

- [x] `workbench.Layout` 改名为 `Composer`（以及 `NewLayout` → `NewComposer`）。`3080ab55` / merge `0dc5c969`。
- [x] `app_layout.go` 拆为：
  - `composer.go`：`Render`、theme、hosts/surfaces/actions、sidebar/inspector 接线；
  - `page_frame.go`：canvas/page 的几何与 `canvasScaffold` / `stripRow` / `underBand`。
- [x] 纯移动优先：不改行为、不改测试意图；文件名/类型名先落地。
- 验收：build/vet；`go test ./internal/shell/workbench` 与基线一致；无新增失败；
  生产代码净 LOC ≤ 0（不计测试）。

### W3 · 页面几何收口到 `internal/shell/layout`

- [x] 在 `layout` 增加页面级输出 `PageInput/PageOutput/ComputePage`（`c6a94f61` / merge `653a52d6`），
  表驱动测试 + 不变量扫描；先落 API，W3b 再接线。
- [x] `PaneSeam`、`CanvasInset`、`CardPageInset`、`inspectorColumnWidth` 等常量/函数
  迁到唯一 owner；workbench 只读 `layout.Output`/`layout.PageOutput`。`e89fb75e` / merge `d15363dc`。
- [x] `canvasScaffold` 保留为“绘制脚手架”，但不再发明 rect。
- 验收：workbench 中页面几何常量数量降到 0（或只剩指向 layout 的别名）；build/vet；
  workbench 测试与基线一致；`tools/shots` 或 e2e 无视觉回归。

### W4 · 边界守卫

- [x] 新增依赖检查 `scripts/check-window.sh`（原 `check-workbench.sh`）：workbench 允许 import
  `shell/{layout,chrome,sidebarhost,overlay,contract}`、`internal/ui/*`、公共包；
  **禁止** `internal/shell/features/*`、`internal/shell/editor/*`。`55b26d54` / merge `2b565b37`。
- [x] 接入 `scripts/check-layering.sh`（因此 `check-architecture.sh` 也跑），并在 `scripts/README.md` 记录。
- 验收：脚本 0 失败；故意加一条违规 import 时脚本报错。

### W5 · 包身份收尾

- [x] `internal/shell/workbench` 的 `package shell` → `package workbench`；
  import alias `shellui` → `workbench`（纯机械）。`3ce2dd19` / merge `331eb79a`。
- [x] 更新 `docs/architecture-target.md`、`docs/mygo-v1-ui-architecture.md` 的包名说明。
- 验收：build/vet；全仓无 `shellui`；`go list` 中不再有两个 package `shell`。

### W6 · 复杂度回款

W1–W5 的净增主要来自 W3a 的页面几何 API、测试和守卫脚本；owner 数下降，但 API 面积
上升。W6 只做“减法”，不再加新抽象。

- [x] 删除 workbench 的几何别名：`PaneSeam`、`CanvasInset`、`CardPageInset`、
  `InspectorColumnWidth`、`TabsHeight`；消费者直接读 `internal/shell/layout` / `internal/ui/theme`
  （`internal/shell/view.go`、`page_test.go`、`integration_test.go`）。`d3e5687c` / merge `c73a130f`。
  生产净变化 **−41 行**。
- [x] 复核 `layout.PageInput` 的 10 个字段：结论是**保持扁平**。三个 dress 模式共享同一组独立数字，
  分组只会给同一组数字再起一套名字；生产侧只有一个调用点（`Composer`），由 frame/theme 一次填满。
  已在 `page.go` 的 `PageInput` 注释里写明这个取舍，不为“看起来更面向对象”增加子结构。
- [x] 生产代码预算：搬家/改名/收口类切片生产净增 ≤ 0；新能力切片允许增加，但必须删除旧
  owner 并报告净变化（本仓库 2026-12-09 删除预算规则的延续）。W6a 为 **−41**，满足。
- [ ] 可选（本轮不做）：对 `layout.ComputePage` 与 `Composer.Render` 记录/限制函数长度与分支数。
- 验收：build/vet；workbench/layout 测试绿；guard/layering 绿；workbench 导出几何名只剩
  layout/theme 一套；`git diff --numstat` 的生产净变化 ≤ 0（W6 范围内）。

## 4. 非目标

- 不重写 `ChromeHost` / `SidebarHost` / `OverlayHost`；
- 不把 workbench 合并进 App 根包，也不新建“统一 layout 引擎”；
- 不在这一轮改视觉；所有几何移动以像素不变为准；
- 不为了 LOC 而删测试；测试只随所有权移动。

## 5. 并行与合并

- W1 与 W3a（`layout` 页面 API + 测试）文件不重叠，可并行。
- W2 与 W1 都会碰 `app_layout.go` 的 import；允许并行分支，合并时人工解冲突。
- W4 依赖 W1（先清掉 feature 依赖，守卫才有意义）。
- W5 依赖 W2/W3（先拆文件/改名，再做 package 改名，冲突最小）。
- 每个阶段独立 commit；合并后由主会话跑 build/vet + 目标测试，最后由 owner 决定 e2e/shots。

## 6. 验收口径

- `CGO_ENABLED=0 go build ./...`、`go vet ./...` 绿；
- `go test ./internal/shell/workbench -count=1` 与基线一致（新增失败 0）；
- `go list -deps ./internal/shell/workbench` 无 feature/editor 边；
- 页面几何常量/函数只剩 layout/theme 一处 owner；
- 行为/视觉不变（e2e 或 shots 对比）。
