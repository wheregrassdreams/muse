# 统一键盘路由与按键呈现（设计提案）

状态：**设计已实现**（2026-12-07，分支 `design/keyboard-routing`）。本文保留目标模型与验收口径；文末「实现状态」记录落地范围、隐藏决策与延期项。行号对应当前分支 `ui/redesign-20261128` 的 HEAD `5e6727d4`（`ui/redesign-20261128` 工作树另有图像链路的未提交改动，与本文无关）。

依据：`docs/input-coverage-audit.md`（2026-12-07，输入覆盖审计；该文件当前只在主工作树中，尚未提交，本分支只提交本文档）。审计的结论不是"少几个键"，而是"按键被登记在四个互不相认的地方，显示与执行没有共同事实源"。

一句话目标：**快捷键只声明一次**；菜单加速键、命令面板提示、tooltip、右键菜单提示、快捷键速查表都由这一份声明投影出来；显示出来的组合不可能没有实现，也不可能与实际绑定不同。

---

## 0. 决策摘要

1. **`Registry` 是唯一事实源。** 一个 `Binding` 描述"按什么键、在哪个作用域、谁执行、显示什么"。显示层只接收 binding ID，不接收字面量组合。
2. **执行仍走两条既有路径，不新建第三套。** 应用/窗口命令用 MyGo 的窗口快捷路径（`Context.Shortcut` → `engine.shortcut(0, …)`）；面板、标签栏、浮层用**焦点子树**快捷路径（`Element.OnShortcut`，只在该元素获得焦点时命中）。编辑器保持自己的 `HandleInput` 执行链。
3. **编辑器拥有的键只桥接显示，不桥接执行。** `Owner` 区分 `Executor` 与 `Editor`；Router 永不注册 `Editor` 条目，菜单原生加速键也不得占用它们。漂移由测试而不是约定来防。
4. **原生菜单栏是唯一不能"自动"承载编辑器键的显示面。** macOS/Windows 的原生菜单加速键是 OS 级第二分发器，会先于内容拿到键（§4.4）。因此 P0/P1 只给 `Executor` 键挂原生加速键；`Editor` 键先进入 tooltip、命令面板、右键菜单（纯显示）与速查表，菜单栏要等"执行权转移"决策。
5. **不重建焦点模型。** MyGo 已有焦点链、`insideModal`、overlay 优先级；审计里 `focusedPanel`/`FocusRouter` 之所以是死代码，是因为它们想并行造一套。Router 只声明"这个元素上的绑定"，焦点由工具包裁决。
6. **不变量测试是交付物的一部分。** 没有这几条测试，"统一注册"只是口头承诺；测试名与断言见 §3.3、§8。

---

## 1. 现状：四个注册点、两个死层、三类漂移

### 1.1 按键实际从哪进来

| 路径 | 入口 | 事实 |
|---|---|---|
| 编辑器 | `native/nativeui/workbench/features/editor/virtual_view.go:744` 的 `HandleInput(e.scrollInput)` → `input_production.go:28` `input` → `:171` `DispatchKey` → `:732` `key` → `:885` `inputadapter.Shortcut(event, isMac)` | 编辑器的键在**事件到达时**由元素 `HandleInput` 先拿；返回 true 就不会进入窗口快捷路由（`ui/input.go:1197` `keyDownPhysical`）。 |
| 原生菜单 | `native/nativeui/run.go:214` `installNativeMenu`，加速键字面量在 `:269`、`:271-272`、`:284`、`:287`、`:291-292`、`:301-305` | MyGo 把 `mygo.MenuItem.Accelerator` 交给平台菜单；Windows 上应用菜单项**先于内容**拿键（`.mygo/deps/mygo-src/internal/windows/surface.go:990`、`:1274`），macOS 转成 NSMenu 的 key equivalent（`internal/darwin/menu.go:1366`）。 |
| 命令面板 | `native/nativeui/workbench/features/commandpalette/catalog.go:31-42` 的 `Hint: "⌘N"` 等 | 纯字面量，固定 `⌘`/`⇧`，与平台和真实绑定都无关；13 条命令只有 6 条有提示（`:31-42`）。 |
| tooltip | 全仓 39 处 `Tooltip(...)`（不含测试） | 只有名字，例如 `tabs/view.go:1396` `Tooltip(locales.CommonClose())`、`shell/app_layout.go:1006` 面板开关。没有任何一处带键。 |

另有两条**已实现但从未接线**的"准路由层"：

- `native/nativeui/workbench/framework/interactions/{keybindings,focus,commands,context}`：`keybindings.StandardPanelBindings()`（`keybindings/workbench.go:18`）声明了 `⌘⇧E` 聚焦文件面板，`focus.FocusRouter` 有完整面板顺序模型，但生产代码零引用。
- 文件树键位：`explorer/api.go:394` `HandleKey` 与 `explorer/filetree/keybindings.go` 的桌面/Vim 解析器都存在，但 `explorer/catalog_panel.go` 的 `PanelCapabilities` 没有 `KeyInput`，生产路径从不把键交给它。`app.go:365` `focusedPanel` 只在 `:464` 初始化，之后既不读也不写；`treeFocusRequested`（`:367`）同样未用。

### 1.2 三类漂移（都有代码证据）

| 漂移 | 显示/承诺 | 实际 | 证据 |
|---|---|---|---|
| 平台错误 | 命令面板在 Windows/Linux 也显示 `⌘N`、`⇧⌘S` | 实际绑定是 `CmdOrCtrl`，Windows/Linux 是 `Ctrl` | `commandpalette/catalog.go:31-42`；`run.go:301-305` |
| 同一动作两个键 | 菜单 `⇧⌘L` 开关文件面板；文档承诺 `⌘⇧E` 聚焦文件树；死代码 `StandardPanelBindings` 也用 `⌘⇧E` | 只有 `⇧⌘L` 生效，且只是开关，不是聚焦 | `run.go:269`；`docs/directory-tree-interactions.md:50`；`keybindings/workbench.go:18` |
| 承诺未实现 | Quick Open 文案"↑↓ / Ctrl+N/P 选择" | 只处理 `Ctrl+N/P`；`TextInput` 不吃方向键 | `locales/catalog_gen.go:1636`；`quickopen/view.go:81` |
| 承诺与产品不同 | 官网首页 "`⌘O` 快速打开" | 应用里 `⌘O` 是工作区搜索；Quick Open 无快捷键 | `website/index.html:293`；`run.go:303`；`app_test.go:150` 固定该行为 |
| 学习入口缺失 | 段落/格式子菜单完全不带加速键 | 右键菜单里同样的动作带键（`virtual_view.go:1668-1721`），用户从系统菜单学不到 `⌘B` | `run.go:235-262` |
| 提示缺失 | 39 处 tooltip 都不显示键 | 无 | §1.1 |

### 1.3 根因

上面每一条都不是"忘了加一个字符串"，而是**显示字符串与执行表各自演化**：

- 执行表在 `inputadapter.Shortcut`（编辑器）、`run.go`（菜单）、`quickopen/view.go`（浮层）、`explorer/filetree/keybindings.go`（树）里各有一份；
- 显示字符串在 `catalog.go`、39 处 tooltip、菜单字面量里另有一份；
- 测试只验证其中一份，另一份永远不会失败。

所以修复方式必须是**让显示没有独立写法**。只要还存在"手写 `⌘N`"的 API，漂移就会回来。

---

## 2. 模型：Binding / Registry / Router

### 2.1 三层职责

```
                 ┌──────────────────────────────┐
                 │  Registry（启动时冻结）        │
                 │  Binding[]：唯一键位事实       │
                 └───────┬───────────┬──────────┘
                         │           │
        ┌────────────────┘           └─────────────────┐
        │ 执行                                           │ 呈现
┌───────▼─────────┐                          ┌──────────▼─────────────┐
│ Router           │                          │ Presenters             │
│ 窗口级 / 焦点子树 │                          │ Hint / MenuAccelerator │
│ 跳过 OwnerEditor  │                          │ Tooltip / Palette / 速查│
└───────┬─────────┘                          └────────────────────────┘
        │
┌───────▼──────────────────────────────────────────────┐
│ MyGo 既有分发：focusChain → overlay → window(0)      │
│ 编辑器 HandleInput 仍在最前（未注册的键不受影响）     │
└──────────────────────────────────────────────────────┘
```

设计原则：**注册表不执行按键，路由器不发明焦点，呈现层不拼字符串。**

### 2.2 `Binding` 字段

| 字段 | 类型（示意） | 说明 |
|---|---|---|
| `ID` | `keys.ID`（string） | 稳定标识，点分命名，如 `file.save`、`editor.format.bold`、`quickopen.next`。菜单、面板、测试都引用它。 |
| `Label` | `func() string` | 人类可读名称；用函数以支持运行时语言切换。纯导航键可为 nil。 |
| `Chords` | `[]Chord` | 同一动作的等价键（如平台别名、legacy 别名）；每个 `Chord` 带平台掩码。 |
| `Scope` | `Scope` | 作用域 ID（`global`/`tabs`/`tree`/`editor`/`panel.find`/`palette`/`quickopen`/`modal`），见 §2.3。 |
| `Owner` | `Owner` | `OwnerExecutor`：Router 执行；`OwnerEditor`：编辑器执行，注册表只显示。 |
| `Group` / `Order` | `string` / `int` | 速查表与菜单分组的唯一排序来源。 |
| `Enabled` | `func() bool` | 可用性谓词，如"当前文档是图片时禁用 Save"。nil 视为恒真。 |
| `Repeat` | `Repeat` | `RepeatReject`（默认，切换/命令）或 `RepeatAllow`（导航）。 |
| `Run` | `func()` | 唯一执行入口。菜单点击、面板动作、Router 都调用它。`OwnerEditor` 时为 nil。 |
| `Menu` | `MenuPolicy` | `InMenu`、`ShowAccelerator`、`InPalette`；决定呈现适配器是否把它投影到某个面。 |
| `PrecedenceNote` | `string` | 跨作用域同键时必填，说明谁先谁后（见 §2.7）。 |
| `ActionID` | `string`（可选） | 与既有语义动作层（`framework/interactions/commands/actions.go`）的桥；用字符串避免 `keys` 反向依赖，P1 用，不强制。 |

`Chord`：`{Mods, Key, Platforms, Hidden}`。`Mods` 是自有位集 `ModPrimary | ModControl | ModAlt | ModShift`；`Key` 是规范逻辑名（`A`、`BracketLeft`、`Slash`、`Comma`、`PageUp`、`F5`、`Escape`……）。**`ModPrimary` 不是 `Ctrl`**：macOS 上是 ⌘，Windows/Linux 上是 Ctrl；物理 Control 单独用 `ModControl`。`Hidden` 标记只执行、不参与显示的别名（如 `⇧⌘L` legacy），`Hint/MenuAccelerator` 只考虑非隐藏且匹配当前平台的第一条。

### 2.3 作用域与优先级

| 层级 | 作用域 ID | 典型内容 | 交付路径 |
|---|---|---|---|
| 500 | `modal` | `DialogBase`、设置、原生对话框 | 焦点子树（dialog 内部），`insideModal` 自动挡住窗口级 |
| 450 | `palette`、`quickopen`、`preview` | 命令面板、Quick Open、预览卡 | 焦点子树 + 宿主 overlay |
| 300 | `panel.find`、`panel.search`、`panel.outline`、`panel.ai`、`tree` | 当前获得焦点的面板 | 焦点子树 |
| 200 | `editor` | 正文编辑 | 编辑器 `HandleInput`（**不注册**） |
| 150 | `tabs`、`sidebar` | 标签条、侧栏列表 | 焦点子树 |
| 100 | `global` | 应用/窗口命令（菜单那 11 条） | 窗口级 `Context.Shortcut` |

与既定优先级一致：**modal > focused panel > active editor > tab strip / tree > global**；`overlay` 放在 modal 与 panel 之间，因为 palette/quick open 关闭前不应把键漏给正文或全局。

**关键简化：优先级由 MyGo 的焦点链兑现，不由 Router 重新实现。** 每个作用域的元素把自己的绑定注册在自己的元素上（`Element.OnShortcut`），引擎的 `routeKey` 先查焦点链（`ui/input.go:1392` 起），再查 overlay，最后才是 window(0)；`DialogBase` 打开时 `insideModal` 让根级 `Context.Shortcut` 直接返回 false（`ui/context.go:627-633`、`ui/scope.go:162`）。Router 只做两件事：把 `global` 条目注册到窗口级；把其余条目注册到各自元素。因此不需要 `focusedPanel` 也能正确路由。

### 2.4 焦点跟踪

Router 不维护"当前面板"镜像，只接收一个很小的 `FocusSnapshot`：

```go
type FocusSnapshot struct {
    OverlayOpen  bool // hasModalKeyboardOwner()：palette / quick open / 工作区搜索 / 设置 / 属性编辑 / 导航图标选择器
    TextFocused  bool // c.FocusTakesText()
    IMEComposing bool // ObserveInput 观察到 InputCompose 且尚未提交
}
```

- `OverlayOpen` 用于**暂停 `global` 绑定**：palette/quick open/属性编辑等不是 `DialogBase`，`insideModal` 不会挡住根级 `c.Shortcut`；不暂停的话，在面板里按 `⌘N` 会同时开新文档。快照直接复用并扩展现有的 `hasModalKeyboardOwner`（`native/nativeui/view.go:547`），再把 `commandPalette.IsOpen()`、`quickOpenOpen()` 补进去。
- `TextFocused` 用工具包的 `Context.FocusTakesText()`（`.mygo/deps/mygo-src/ui/focus_events.go`），只对**无修饰键**绑定生效。
- `IMEComposing` 来自根节点唯一的 `ObserveInput` 观察点。注意 `node.ObserveInput` 是**单值赋值**（`ui/handler.go:175`），`view.go:459` 已经装了一个用于隐藏鼠标指针的观察器，必须扩展它而不是再装第二个。
- 面板/标签/树的"焦点"完全交给工具包：`Handle.FocusWithin()`、`Element.Focused()`、焦点链。审计中的 `focusedPanel`（`app.go:365`）在 P1 只用于动作可用性与状态展示，不再作为路由事实源。

### 2.5 按键语法与显示

**书写语法**（也是测试与 `MUSE_*` 覆盖的语法）：沿用 MyGo accelerator 的词表，但只允许四个修饰键：

- `CmdOrCtrl`：逻辑主修饰键（macOS ⌘，其他 Ctrl）；
- `Ctrl`：物理 Control（macOS ⌃）；
- `Alt` / `Option`：macOS ⌥；
- `Shift`。

示例：`CmdOrCtrl+Shift+L`、`CmdOrCtrl+,`、`CmdOrCtrl++`、`Ctrl+Tab`、`Alt+Up`、`F5`、`Shift+Home`。

禁止在注册表里写 `Cmd`/`Super`：它们在 MyGo 里表示物理 Super，在 Windows 上是 Win 键，和应用的 `ui.Cmd` 语义不同；允许 `Cmd` 是平台 bug 的温床。

**规整规则**：单字符键大小写不敏感，统一为大写规范名（`A`、`1`、`[`、`]`、`,`、`/`、`+`、`-`、`=`）；命名键统一为 `Escape`、`Enter`、`Tab`、`Space`、`Backspace`、`Delete`、`Up/Down/Left/Right`、`Home/End`、`PageUp/PageDown`、`F1..F24`。解析器只接受一张固定的 `Key` 表；未知键是启动错误。

**显示格式**：

| 平台 | 规则 | 示例 |
|---|---|---|
| macOS | 修饰键按 Apple 习惯顺序 **⌃ ⌥ ⇧ ⌘**，符号相连；字母大写；标点原样 | `⌘⇧L`、`⌘⌥S`、`⌃⇧Tab`、`⌘,`、`⌘[`、`⌘⇧→`、`⌘F5` |
| Windows / Linux | `Ctrl+Alt+Shift+Key`；`ModPrimary` 显示 `Ctrl`；命名键用英文单词；标点原样 | `Ctrl+Shift+L`、`Ctrl+,`、`Ctrl+Tab`、`Ctrl+Shift+Right`、`Ctrl+PageDown`、`Ctrl+F5` |

**平台别名**：`Chord.Platforms` 可以是 `All`、`Darwin`、`WindowsLinux`。用于 Redo（mac `⌘⇧Z` / 其他 `Ctrl+Y`）、`⌃Tab` 这类真正的平台差异。呈现层只选当前平台的第一条；冲突检测按平台展开。

**菜单加速键格式**：交给 MyGo 的 `Accelerator` 字符串，规范顺序 `CmdOrCtrl,Ctrl,Alt,Shift,Key`，键名用 MyGo 词表（`Up`、`PageUp`、`Escape`、单字符小写或大写均可）。`+` 键写成 `CmdOrCtrl++`。`MenuAccelerator(id)` 只做这一件事，不返回显示符号。

**与 `ui.Key` 的映射**：`keys` 包维护唯一一张 `Key ↔ ui.Key` 表（含 `ui.KeyBracketLeft`、`ui.KeyComma`、`ui.KeySlash`、`ui.KeyEqual`、`ui.KeyMinus`、`ui.KeyPageUp`、`ui.KeyF1..`）。`Chord.UI() (ui.Modifiers, ui.Key)` 是注册表到工具包的唯一边界；`ModPrimary → ui.Cmd`（macOS Super / 其他 Ctrl），`ModControl → ui.Ctrl`，其余直接映射。

### 2.6 文本输入与键盘布局

- **结构性守卫**：`ScopeGlobal` 的绑定必须带至少一个非 Shift 修饰键；无修饰键绑定只允许出现在焦点作用域（面板/浮层/树），且必须显式 `AllowBare`。因此输入 `b` 永远不会命中 `⌘B`，也不会命中任何全局字母绑定。
- **焦点文本守卫**：`AllowBare` 绑定在 `FocusTakesText()` 为真时不派发。这正是工具包文档推荐的单键守卫（`ui/focus_events.go` 的示例 `if !c.FocusTakesText() && c.Shortcut(...)`）。
- **IME 守卫**：`InputCompose` 开始到 `InputText`/提交之间，跳过所有 `AllowBare` 绑定；带主修饰键的命令不受影响。切换输入法时系统发送的是文本/组合事件，不会伪造 keydown。
- **不消费文本**：Router 只由 `Shortcut`（keydown）驱动，绝不从 `InputText` 推断组合，避免"输入法上屏被当成快捷键"。
- **布局**：MyGo 的 `keyDownPhysical`（`ui/input.go:1197`）在非 US 布局下会把物理键位映射成逻辑快捷键；注册表不重复实现，只按 `ui.Key` 比较。需要按物理位置的绑定（极少数）另设 `Physical: true`，P2 再讨论。
- **`⌥` 组合**：`OwnerEditor` 的 `⌥X`/`⌥C`/`⌥⇧5` 由编辑器自己承担字符冲突（审计 G25）；Router 不碰。若未来给 `Executor` 加 alt-only 绑定，注册表启动时要求显式 `TextIntent: true` 并强制测试，防止吞字符。

### 2.7 冲突检测（启动即失败）

`Registry.Freeze()` 汇总所有错误，组合根在启动时直接失败（测试里 `t.Fatal`），不做"告警后继续"：

| 编号 | 条件 | 处理 |
|---|---|---|
| E1 | `ID` 为空或重复 | 启动错误 |
| E2 | `OwnerExecutor` 但 `Run == nil`；`OwnerEditor` 但 `Run != nil` | 启动错误 |
| E3 | 同一作用域内同一规范化 chord 出现两次（按平台展开后比较） | 启动错误 |
| E4 | 同一 chord 出现在不同作用域，且没有 `PrecedenceNote` | 启动错误 |
| E5 | 同一 chord 同时属于 `OwnerExecutor` 与编辑器表（`OwnerEditor`） | 启动错误（双执行） |
| E6 | 平台归一化后碰撞：Windows/Linux 上 `ModPrimary+ModControl` 显示都是 `Ctrl`；`CmdOrCtrl+S` 与 `Ctrl+S` 在该平台相同 | 启动错误 |
| E7 | 菜单项带加速键，但 `MenuAccelerator` 反查不到 binding | 启动错误（菜单构建期） |
| E8 | 呈现层请求未知 ID | 返回空串并记录；测试失败，运行时只记一次日志 |

E4 的典型合法例子：`Escape` 在 `modal`、`palette`、`panel.find`、`tree` 各有一条，且每条都写清"Esc 由最内层焦点作用域消费"。编辑器内部的 Esc（关闭公式预览、取消图片拖拽，`input_production.go:858`）不进入注册表，它没有跨面显示承诺，也不会被 Router 拦截。冲突检测不猜优先级，要求作者把优先级写成文字——这就是"documented precedence"的机器化版本。

### 2.8 键重复

`Binding.Repeat`：

- `RepeatReject`（默认）：开关、保存、打开面板等；Router 在 `c.Shortcut` 返回 true 后检查 `c.ShortcutRepeated()`，重复事件消费但不执行。
- `RepeatAllow`：Quick Open 上下移动、标签循环、树/列表导航；按住方向键连续移动。
- 原生菜单点击没有 repeat 语义；同一 binding 的两种入口不因此分叉。

MyGo 的 `routeKeys` 每个目标每帧只吃一个键（`ui/input.go:1392` 的注释），帧慢时重复键会排队而不是丢；这一事实要在 P0 的验收里用 `tester.KeyRepeat` 覆盖。

### 2.9 Router 行为

```go
// 窗口级：只处理 global / 由 OverlayOpen 暂停
func (rt *Router) RouteWindow(c *ui.Context, f FocusSnapshot) Result

// 焦点子树：把某个作用域的绑定声明到 owner 元素上，返回该元素
func (rt *Router) BindElement(c *ui.Context, e ui.Element, scope Scope) ui.Element
```

`RouteWindow` 的伪代码：

```go
func (rt *Router) RouteWindow(c *ui.Context, f FocusSnapshot) Result {
    if f.OverlayOpen { return Result{} }        // palette/quick open 期间暂停全局
    for _, b := range rt.reg.ByTier(TierGlobal) {
        if b.Owner == OwnerEditor || !enabled(b) { continue }
        for _, ch := range b.ChordsFor(platform) {
            if !c.Shortcut(ch.UI()) { continue }          // 同时把该 chord 注册给下一帧
            if b.Repeat == RepeatReject && c.ShortcutRepeated() {
                return Result{Handled: true, ID: b.ID}    // 消费，不执行
            }
            b.Run()
            return Result{Handled: true, ID: b.ID, Scope: b.Scope}
        }
    }
    return Result{}
}
```

`BindElement` 的伪代码：

```go
func (rt *Router) BindElement(c *ui.Context, e ui.Element, scope Scope) ui.Element {
    for _, b := range rt.reg.ByScope(scope) {
        if b.Owner == OwnerEditor || !enabled(b) { continue }
        for _, ch := range b.ChordsFor(platform) {
            b := b
            e = e.OnShortcut(ch.UI(), func() {
                if b.Repeat == RepeatReject && c.ShortcutRepeated() { return }
                b.Run()
            })
        }
    }
    return e
}
```

`Handled` 只用于日志/测试断言；真正的"消费"由 `c.Shortcut` 的 delivered 表和 `Element.OnShortcut` 的路由完成。**一个键永远不会既走 Router 又走面板自己的 `c.Shortcut`**，因为迁移后面板不再自己写按键字面量。

### 2.10 钩子点与 MyGo 能力边界（必须明确）

**MyGo 没有窗口级 `OnKey`/`SetKeyHandler`。** 实际存在、且能消费键的只有：

| API | 位置 | 能力 |
|---|---|---|
| `Context.Shortcut(mods,key)` | `ui/context.go:627` → `ui/input.go:1485` `engine.shortcut(0,…)` | 窗口级；注册到 `nextRegs`，下一帧参与 `routeKeys`；返回本帧是否投递给窗口。`!insideModal` 时直接 false。 |
| `Element.OnShortcut` | `ui/actions.go:45` | 焦点子树；只有焦点在该元素内才命中。 |
| `Context.OnWindowShortcut` | `ui/actions.go:58` | 声明式窗口级，等价于 `Shortcut` 的投递，但拿不到"是否命中"的返回值。 |
| `Element.HandleInput` | `ui/handler.go:146` | 事件到达时消费键；编辑器用它。若窗口已注册同一 chord，`claimed(k)` 为真，`HandleInput` **拿不到**该键（`ui/input.go:1215`）。 |
| `Element.ObserveInput` | `ui/handler.go:175` | 只看不消费，且每个元素只有一个观察者；适合 IME/焦点观察，不能做路由。 |

因此 P0 的窗口级 Router 挂在 **`native/nativeui/view.go:414` `renderWindow`** 开头（`syncNativeNoteCommands` 之后、`workbench.Render` 之前）：

- 这里构建的是当前窗口的帧；每个窗口各有一份 Router 调用，注册表是进程级共享的。
- 放在这里，`global` 绑定才注册为窗口级；面板/浮层/标签的绑定在各自 render 里通过 `BindElement` 声明，晚于窗口级构建，但 MyGo 的 `routeKey` 先查焦点链，所以焦点子树仍然优先。
- 现有 `c.Shortcut(ui.Cmd, ui.KeyO)`（`view.go:452`）删除，改由 `workspace.search` binding 接管；现有 Esc 链（`view.go:432-450`）保留给 DialogBase/导航图标选择器/属性面板，面板 Esc 改走 `BindElement`（安全，见 §4.2）。

**取舍（必须写进实现 PR）**：

1. **帧节拍**：窗口级键在下一帧构建时参与投递，不是事件即时回调；状态切换瞬间按下的键依赖 `settleKeys` 的重试（`ui/input.go:1467`）。菜单点击是即时的，两者不完全同拍；验收用 `ui.NewTester` 连续帧覆盖。
2. **注册即声明**：调用 `c.Shortcut` 的帧会把 chord 登记到下一帧的 `rt.regs`；如果该键与编辑器 `HandleInput` 冲突，会挡住编辑器（§2.10 表格最后一行）。所以 `OwnerEditor` 条目绝不允许进入 `RouteWindow`，且 E5 在启动时拦截。
3. **菜单绕过 Router**：OS 菜单加速键在内容之前执行，不经过 `FocusSnapshot.OverlayOpen`；palette 打开时 `⌘N` 仍会触发菜单。这是既有行为，P2 可用菜单项 Enabled 收窄，不在 P0 改。
4. **`ObserveInput` 看不到菜单吃掉的键**（`ui/handler.go:175` 注释：菜单命令以 `InputCommand` 形式出现），所以 IME 观察器不承担菜单路径的判断。

---

## 3. 呈现适配器：唯一注册，自动投影

### 3.1 五个适配器

| 适配器 | API（示意） | 输出去向 |
|---|---|---|
| `Hint(id) string` | 平台正确显示串，如 `⌘⇧L` / `Ctrl+Shift+L` | 命令面板行、tooltip、速查表、测试 |
| `Tooltip(label, id) string` | `label + " · " + Hint(id)`；hint 为空时只返回 label | 所有 `Tooltip(...)` 调用点 |
| `MenuAccelerator(id) string` | MyGo accelerator；`OwnerEditor` 或 `ShowAccelerator=false` 时返回 `""` | `native/nativeui/run.go` 的 `mygo.MenuItem.Accelerator` |
| `UIChord(id) (ui.Modifiers, ui.Key, bool)` | 供 `ui.MenuItem.Shortcut(mods,key)` 使用（**纯显示**，`ui/menu.go:406` 只写 Accelerator 文本） | 右键菜单、popover menu |
| `Catalog/CheatSheet` | 按 `Group/Order/Scope` 遍历注册表生成 | 快捷键速查表（P2）、帮助面板 |

显示格式细节统一在 `keys` 包一处：`·` 分隔符、macOS 符号顺序、Windows/Linux 的 `Ctrl`、标点与命名键表。任何调用点都不允许再出现 `"⌘"`、`"⇧"`、`"CmdOrCtrl+"` 字面量（lint 测试扫描 `native/nativeui` 的字符串常量，白名单只留 `keys` 包与 `locales` 中说明性文本）。

### 3.2 未知 ID 的行为

```go
func Hint(id ID) string {
    b, ok := Current().lookup(id)
    if !ok {
        Current().noteMissing(id) // 记一次，带调用点
        return ""                 // 绝不回退到旧字符串
    }
    return b.displayChord(platform)
}
```

- 运行时：渲染为空（菜单项没有加速键文本、tooltip 只有名字），并记录 `missing[id]`；`MUSE_KEYS_DEBUG=1` 时打到 stderr。
- 测试：`Registry.Missing()` 非空即失败（`TestNoUnknownDisplayIDs`）。因此"未知 ID"不会静默变成空白，也不会拿过期字符串顶替。
- 菜单构建期：若某个 `Accelerator` 反查不到 binding，直接 `Freeze` 失败（E7），不发布一个"点了没反应"的菜单项。

### 3.3 不变量测试（名字即契约）

| 测试名 | 断言 |
|---|---|
| `TestNoUnknownDisplayIDs` | 构建完注册表并渲染一次所有迁移面后，`Registry.Missing()` 为空。 |
| `TestEveryMenuAcceleratorHasBinding` | 遍历 `App` 的菜单树，每个非空 `Accelerator` 都能被 `AcceleratorFor` 反查，且等于该 binding 的 `MenuAccelerator`。 |
| `TestPaletteHintsResolve` | 遍历 `paletteCatalog()`：每个 `HintID` 都存在；解析出的 hint 等于 `Hint(id)`；没有字面量 hint 字段。 |
| `TestTooltipHintsResolve` | 迁移过的 tooltip helper 返回值以 `Hint(id)` 结尾；未知 ID 返回原文。 |
| `TestNoBindingWithoutHandler` | 每个 `OwnerExecutor` 都有 `Run`，每个 `OwnerEditor` 都没有 `Run` 且能在编辑器表中找到。 |
| `TestNoDuplicateChordsInScope` | 注册表内同作用域同 chord 为零；跨作用域重复必须带 `PrecedenceNote`。 |
| `TestCrossScopeChordsDocumented` | 所有跨作用域重复的 `(chord, scopeA, scopeB)` 与测试内 golden 表逐条相等（新增重复必须改测试）。 |
| `TestHintIsPlatformCorrect` | 注入 `darwin` 平台：含 `⌘`、不含 `Ctrl+`；注入 `windows`/`linux`：不含 `⌘`/`⇧`，含 `Ctrl+`；`⌘⇧L` 与 `Ctrl+Shift+L` 是同一 binding 的两种投影。 |
| `TestMenuAndKeyboardInvokeTheSameHandler` | headless：点击菜单项（`item.Click(item,nil)`）与 `tester.Key(ui.Cmd, ui.KeyS)` 各触发一次同一 binding 的 `Run` 计数；两次结果相同。 |
| `TestEditorFirstNoDoubleDispatch` | 编辑器聚焦时按 `⌘B`：编辑器命令计数 1，Router 的 `Run` 计数 0；按 `⌘S`：binding 计数 1，编辑器不收到。 |
| `TestTypingLetterDoesNotFireBinding` | 输入 `b` 不触发任何 binding；中文/IME 组合期间同样不触发；带主修饰键仍触发。 |
| `TestEditorTableAndDispatchAgree` | 遍历 `inputadapter.Shortcuts()`，用合成 `text.KeyEvent` 调 `Shortcut()`，每条都得到表中命令。 |
| `TestEditorTableMatchesRegistry` | `OwnerEditor` 集合与 `inputadapter.Shortcuts()` 的规范化 chord 集合完全相等（双向差集为空）。 |
| `TestQuickOpenArrowNavigation` | Quick Open 打开时 `↑/↓`（无修饰）移动选择；`Ctrl+N/P` 仍可用；`Enter` 打开。 |
| `TestEscapeClosesPanelAndReturnsToEditor` | 面板聚焦时 `Esc` 收起面板并把焦点还给编辑器；编辑器聚焦时 `Esc` 不触发面板关闭。 |
| `TestNoLiteralHintsInUI` | 扫描 `native/nativeui` 的 Go 字符串常量，禁止 `⌘`/`⇧`/`⌥`/`⌃` 与 `CmdOrCtrl+`（`keys` 包、locales 说明文本、测试白名单除外）。 |

这些测试存在之后，"显示一个不存在的快捷键"在 CI 上就是红的，而不是等用户发现。

---

## 4. 编辑器拥有的键：所有权桥

### 4.1 为什么不能简单把编辑器键也注册到 Router

MyGo 的投递顺序（`ui/input.go:1197` `keyDownPhysical`）是：

1. 若窗口/祖先已注册该 chord（`rt.claimed(k)`），跳过焦点元素的 `HandleInput`；
2. 否则 `HandleInput`（编辑器）先拿；
3. 然后 `OnTextKey`、编辑器键队列；
4. 构建帧时 `routeKeys` 才把未被吃掉的键交给焦点链/overlay/window(0)。

所以，**把 `⌘B` 注册成窗口级快捷键，会让编辑器的 `HandleInput` 拿不到 `⌘B`**。如果两边都保留，就是一次按键只执行一边（更糟的是菜单路径与键盘路径各执行一次）。这正是"最大风险是拦截编辑器键"的机制性原因。

### 4.2 Owner 模型

- `OwnerExecutor`：Router/焦点子树执行；`Run` 非空；不得出现在编辑器表中。
- `OwnerEditor`：编辑器执行；`Run == nil`；Router 与 `BindElement` 都跳过；只允许出现在呈现适配器（tooltip、palette、右键菜单、速查表）。
- 启动检查 E5：同一规范化 chord 不能同时出现在两个 Owner。这样"双执行"在启动时就失败，而不是靠 code review。

**证明"编辑器优先"的测试**：`TestEditorFirstNoDoubleDispatch` 用 `ui.NewTester` 建一个带编辑器和 Router 的最小视图，聚焦编辑器，按 `⌘B`，断言编辑器命令计数为 1、Router 计数为 0；再按 `⌘S`，断言 binding 为 1、编辑器未收到。测试必须覆盖 `OwnerEditor` 与 `OwnerExecutor` 两条路径。

### 4.3 编辑器快捷键表化（唯一来源）

现状：`inputadapter.Shortcut(event, isMac)` 是一个手写 switch（`inputadapter/shortcut.go:39-113`），编辑器在 `input_production.go:885` 调它。注册表若另抄一份，必然漂移。

P0 的机械改造（不改行为）：

1. 在 `inputadapter` 内新增表：

```go
type ShortcutSpec struct {
    Chord    keys.Chord   // 或本包内等价的 Chord 类型，避免反向依赖
    Command  ShortcutCommand
    MacOnly  bool
    OtherOS  bool // Windows/Linux
    AltFirst bool // 保持 ⌥ 分支在 command 分支之前的匹配顺序
}
func Shortcuts() []ShortcutSpec
```

2. `Shortcut()` 改为按原顺序遍历表；`AltFirst` 段先匹配（保持 `⌥X`/`⌥C`/`⌥T`/`⌥⇧5` 的优先级），command 段后匹配（保持 `⌘⇧K` 与 `⌘K` 的先后）。
3. `nativeui` 组合根导入 `inputadapter.Shortcuts()`，把每一条注册成 `OwnerEditor` 的 `Binding`（补 `Label/Group/Order`），`keys` 包**不 import 编辑器**，避免依赖倒挂。
4. 测试：`TestEditorTableAndDispatchAgree`、`TestEditorTableMatchesRegistry`。

这样"编辑器键的唯一声明"仍是编辑器表，注册表只是并集视图；漂移测试保证并集完整。

### 4.4 原生菜单加速键的特殊性（必须明说的限制）

- Windows：应用菜单项在 `WM_KEYDOWN` 里先执行（`internal/windows/surface.go:990`、`:1274` 注释："The app's own items take their keys before the content, which gets only what they leave"）。
- macOS：`Accelerator` 被转成 NSMenu key equivalent（`internal/darwin/menu.go:1366`），由菜单而不是内容处理。
- 因此，把 `⌘B` 挂到系统菜单 = **把执行权从编辑器转给菜单**，不是"多一个显示"。

三个选项：

| 选项 | 做法 | 代价 |
|---|---|---|
| A（P0/P1 推荐） | 原生菜单只为 `OwnerExecutor` 设置 Accelerator；`OwnerEditor` 菜单项保持空加速键 | 菜单栏看不到 `⌘B`；但 tooltip、命令面板、右键菜单、速查表都能看到，行为零变化 |
| B（P2 决策） | 菜单接管：菜单点击调用同一个编辑器命令，编辑器表删除该 chord | 一次性行为迁移；需要逐键验证上下文（表格、代码块、Vim 模式）并改编辑器表；风险高 |
| C（拒绝） | 把键写进菜单项 Label 伪装成加速键 | 非原生、重复字符串、违反"单一注册" |

**在应用内菜单里显示编辑器键是安全的**：`ui.MenuItem.Shortcut(mods,key)` 只写 `Accelerator` 文本（`ui/menu.go:406-411`），不注册按键。所以右键格式菜单可以立刻从注册表取键显示，不会抢编辑器输入。这条区分是本文最重要的平台结论之一。

### 4.5 结论

- `OwnerEditor` 条目 P0 就进入注册表，并立刻服务 tooltip/palette/右键菜单/速查表；Router 明确跳过。
- 原生菜单栏的编辑器键显示与"谁执行"绑定在一起，单列为 P2 决策；没有这个决策之前，不做任何"看起来统一、实际抢键"的迁移。

---

## 5. 迁移计划

### 5.1 P0：地基 + 行为等价的垂直切片

目标：11 条菜单加速键、命令面板、tooltip、Quick Open 箭头、面板 Esc 全部由注册表驱动；既有行为不变（除两处已承诺未实现的修复）。

| # | 内容 | 文件 / 函数 | 验收 |
|---|---|---|---|
| P0-1 | 新建 `native/nativeui/workbench/framework/keys`：`chord.go`（解析/规整/平台显示）、`registry.go`（注册/冻结/冲突/缺省 ID）、`router.go`（RouteWindow/BindElement）、`present.go`（Hint/Tooltip/MenuAccelerator/UIChord）、`default.go`（`Use/Current`）与测试 | 新包；只依赖 `ui`，不依赖 features/application/locales | 冲突、格式化、优先级、未知 ID 单测 |
| P0-2 | 注册 11 条菜单命令：`file.new`、`palette.open`、`workspace.search`、`file.open-folder`、`file.save`、`file.save-as`、`panel.files.toggle`、`find.document`、`find.workspace`、`app.settings`、`dev.style-lab` | `native/nativeui/run.go:214-318` 改为 `keys.MenuAccelerator(id)` + `a.invokeBinding(id)`；菜单顺序/结构不动 | `TestEveryMenuAcceleratorHasBinding`、`TestMenuAndKeyboardInvokeTheSameHandler` |
| P0-3 | 安装 Router；构建 `FocusSnapshot`；删除 `view.go:452` 的 `c.Shortcut(ui.Cmd, ui.KeyO)`（由 `workspace.search` 取代） | `view.go:414` `renderWindow` 开头；`hasModalKeyboardOwner`（`:547`）扩展 | `TestTypingLetter...`、`TestEditorFirst...` |
| P0-4 | 命令面板：`Command.Hint string` 改为 `HintID keys.ID`；`paletteCatalog()` 用 `keys.Hint` 填充；`runPaletteCommand` 对已迁移命令改走 `invokeBinding` | `commandpalette/catalog.go:31-42`（删字面量）、`commandpalette/view.go`（渲染字段不变）、`app.go:1816/1853` | `TestPaletteHintsResolve`、`TestHintIsPlatformCorrect` |
| P0-5 | tooltip helper 并迁移第一组：标签关闭（`tabs/view.go:1396/1435`）、侧栏/面板开关（`shell/app_layout.go:1006`）、查找替换（`search/findreplace/view.go:43`）、工作区搜索关闭（`search/workspace/view.go:308`） | 这些调用点把第二个参数换成 binding ID | `TestTooltipHintsResolve`、`TestNoLiteralHintsInUI` |
| P0-6 | Quick Open `↑/↓`：删除"只支持 Ctrl+N/P"的不完整实现；用注册表 `quickopen.next/prev`（`Scope: quickopen`，`RepeatAllow`），`Ctrl+N/P` 保留为别名 | `quickopen/view.go:67-92`；locales 文案不变（`catalog_gen.go:1636`） | `TestQuickOpenArrowNavigation` |
| P0-7 | 面板 Esc：`panel.escape`（`Scope` 为各面板/树，`PrecedenceNote` 说明"最内层焦点消费"）通过 `BindElement` 挂到面板根元素；执行"关闭/离开面板 + 焦点回编辑器" | 面板 render 的根元素；`app.go:1199 togglePanel` 附近新增 `closePanelToEditor`；`view.go:432-450` 原 Esc 链保留 | `TestEscapeClosesPanelAndReturnsToEditor` |
| P0-8 | 文件面板键对齐：canonical `CmdOrCtrl+Shift+E`（`docs/directory-tree-interactions.md:50`、死代码 `StandardPanelBindings` 一致），`CmdOrCtrl+Shift+L` 作为 `Hidden` 别名保留一版、不参与显示；菜单加速键显示 `⌘⇧E`。P0 仍执行现有的"开关面板"动作，P1 再改为"聚焦树" | `run.go:269`；`directory-tree-interactions.md` 不改（它已经是这个键） | 同 P0-2 + `TestCrossScopeChordsDocumented` |

P0 结束后仍成立：编辑器所有键、`⌘O` 语义、`⌘W` 关窗、系统角色菜单、右键菜单、图片/预览包行为都不变。

### 5.2 P1：接线与补齐（仍不碰编辑器执行权）

| 内容 | 位置 | 备注 |
|---|---|---|
| 标签命令：`tabs.close`（`⌘W`）、`tabs.new`（`⌘T`）、`tabs.next/prev`（`⌃Tab`/`⌃⇧Tab`，平台别名） | `tabs_ui.go:119` 动作表、`tabs_navigation.go:258`、`run.go:310` | 替换 `RoleClose` 是行为变更（审计 G1），单独 PR + 独立测试 |
| 查找导航：`find.next/prev`（`⌘G`/`⇧⌘G`） | `search/findreplace/view.go:18`、`view.go` | 审计 G5 |
| 文件树键盘：把 `StandardTreeBindings`/`VimTreeBindings` 的**单键**部分注册进注册表（`Scope: tree`），Vim 多键序列仍留在 `KeySequenceMatcher` | `explorer/filetree/keybindings.go`、`explorer/api.go:394` | 需要 `PanelCapabilities.KeyInput`；焦点事实改用 `treeFocusHandle` |
| 面板/侧栏/标签焦点：`focusedPanel` 真正更新；标签条可聚焦 | `app.go:365/1199`、`tabs/view.go` | 只用于动作可用性与视觉，不用于路由 |
| 命令面板其余命令的 binding ID；未迁移命令显式 `HintID=""` | `catalog.go`、`app.go:1853` | "没有键"是一个显式事实，不是漏填 |
| 39 处 tooltip 全量迁移（除 `imagepreview`，该包由其他 agent 负责） | 各 feature | 按 binding 归属分批 |
| 右键/上下文菜单从注册表取显示键（`UIChord`） | `editor/virtual_view.go:1668-1721` 等 | 纯显示，安全；与编辑器媒体文件改动解耦后排期 |

### 5.3 P2：需要产品/架构决策

- **编辑器键进菜单栏**（选项 B）：逐键转移执行权 + 上下文回归；没有决策不做。
- 快捷键速查表 UI（`CheatSheet`：按 Group/Scope 生成）。
- 用户自定义键位与导入导出；`MUSE_KEYMAP`；冲突 UI。
- 非 US 布局的物理键绑定、可访问性重映射。
- Windows/Linux 原生菜单加速键的对齐验证（审计附录 B 标注未实测）。
- Split pane 后的焦点/作用域扩展（依赖 split 功能本身）。

### 5.4 明确不做

- 不重写编辑器 `HandleInput`、Vim/Helix 序列、文本编辑语义；
- 不新增产品功能（`⌘W` 关标签、`⌘T`、`⌘G` 等只在 P1 作为独立行为变更）；
- 不改变 `⌘O` = 工作区搜索（`app_test.go:150` 固定），官网文案另行修；
- 不动 `native/markdown/images/`、`framework/imagebitmap/`、编辑器 media/paint、`features/imagepreview/`；
- 不接管系统角色菜单（`RoleEditMenu`/`RoleClose`/`RoleWindowMenu`）；
- 不把多键序列塞进 `Registry`：序列匹配器继续归 `interactions/keybindings`，注册表只描述单 chord；两者在 P1 通过 ActionID 对接。

---

## 6. 兼容与发布

- **P0 行为等价**：Router 调用的都是现有 handler（`a.newDoc`、`a.save`、`a.openWorkspaceSearch`…）；菜单顺序、Label、平台加速键字符串保持不变（唯一例外：文件面板从 `⇧⌘L` 改为 `⇧⌘E` 显示，旧键作为隐藏别名继续可用一版；执行的动作仍是"开关面板"）。
- **菜单显示变化**：`⇧⌘L` → `⌘⇧E` 是修复审计发现的"菜单与文档不一致"；不改菜单结构。
- **Windows/Linux**：命令面板从 `⌘N` 变为 `Ctrl+N`（修复 G20），不改任何实际绑定。
- **新增行为**：Quick Open `↑/↓`（兑现文案）、面板聚焦时 `Esc` 回编辑器（兑现 G15）。两者都有独立测试。
- **回滚开关**（仅 P0 过渡期）：
  - `MUSE_KEYS_LEGACY=1`：跳过 Router 的窗口级派发，保留菜单/呈现适配器（用于紧急回退实际按键，但显示仍来自注册表，不产生漂移）。
  - `MUSE_KEYS_DEBUG=1`：打印缺失 ID 与每次命中（`id/scope/chord`）。
  - `MUSE_KEYS_STRICT=1`：缺失 ID 直接 panic（仅供测试/开发构建）。
- **测试环境**：`MUSE_SEARCH_BACKEND=bleve sh scripts/test.sh <pkg> -count=1`；无 gcc 时 `CGO_ENABLED=0 go test`；提交前 `gofmt -l`。
- **架构检查**：`sh scripts/check-architecture.sh` 目前有既存失败（不在本提案修复范围）；实现 PR 需记录基线，确保新包不新增跨层依赖（`framework/keys` 只允许 import `ui`）。

---

## 7. 风险与开放问题

1. **编辑器键进菜单栏**：走 A（不挂原生加速键，其他面全显示）还是 B（菜单接管执行）？这决定"菜单栏自动同步"能覆盖多少键。推荐 A 作为 P0/P1，B 单独立项。
2. **面板 Esc 的焦点语义**：Esc 先"离开面板回编辑器"还是"关闭面板并回编辑器"？两者都符合审计 G15，但用户预期不同；建议先统一为"关闭/收起当前面板并回编辑器"，与 `togglePanel` 一致。
3. **文件面板键**：`⌘⇧E` 作为唯一显示键、`⇧⌘L` 保留隐藏别名，还是直接移除旧键？保留别名会多一条"不可见但可用"的键；移除则是可见的行为变更。
4. **注册表作用域**：`keys.Use` 进程级单例（简单、适合深层层调用）vs 每个 feature 注入 formatter（可测性好、改动面大）。P0 建议单例 + `ResetForTest`，需要确认没有多 vault/多窗口隔离需求。
5. **Quick Open 的宿主**：它经 `hosting.Manager` 以 `ModalOverlay` 渲染在同一个 `ui.Context` 里；P0 依赖 `OverlayOpen` 快照 + 焦点子树即可。如果未来改成独立原生窗口，需要每窗口一个 Router 实例（注册表仍共享），这一层要提前确认。
6. **编辑器表改造的归属**：`inputadapter/shortcut.go` 属于编辑器输入适配层，把它改成表需要编辑器 owner 同意；不改的话，P0 只能做"注册表镜像 + 现有测试"的弱漂移检查。
7. **`⌘O` 的产品语义**：官网承诺 Quick Open、应用固定为工作区搜索（`app_test.go:150`）。注册表能统一显示，但不能替产品做选择；先修官网文案，还是改应用？
8. **多键序列与 Vim**：树/面板的 Vim 键位是否也进入注册表（作为 `SequenceBinding`）？本提案明确暂不，避免把 chord 模型撑成序列模型。

---

## 8. 测试计划

### 8.1 单元（新包 `native/nativeui/workbench/framework/keys`）

- 解析：`TestParseChordTable`（`[`、`]`、`,`、`/`、`+`、`-`、`=`、方向键、PageUp/Down、Home/End、F1/F12/F24、大小写）。
- 格式：`TestDisplayMac`、`TestDisplayWindowsLinux`（`⌘⇧L` ↔ `Ctrl+Shift+L`；mac 顺序 ⌃⌥⇧⌘；Win/Linux 不出现 `⌘`）。
- 加速键：`TestAcceleratorGrammar`（`CmdOrCtrl++`、`CmdOrCtrl+,`、`Ctrl+Tab`）。
- 注册：`TestDuplicateChordRejected`、`TestCrossScopeRequiresPrecedenceNote`、`TestOwnerRules`、`TestPlatformNormalizationCollision`。
- 呈现：`TestHintUnknownIDIsEmptyAndRecorded`、`TestTooltipFormat`、`TestHintIsPlatformCorrect`。
- 路由：`TestRouteWindowSkipsEditor`、`TestRouteWindowSkipsWhenOverlayOpen`、`TestRepeatRejectConsumesWithoutRunning`、`TestBindElementScope`。

### 8.2 集成/端到端（`native/nativeui` 包，`ui.NewTester`）

- `TestMenuAcceleratorAndKeyRunSameAction`：构造 App 菜单树（`installNativeMenu` 拆出可测的 `nativeMenu()`），点击 `file.save` 菜单项与 `tester.Key(ui.Cmd, ui.KeyS)` 各一次，断言同一计数从 0→2。
- `TestEditorFirstNoDoubleDispatch`：编辑器聚焦，`⌘B`/`⌘S` 各一次，断言归属与次数。
- `TestTypingLetterDoesNotFireBinding`、`TestIMEComposeDoesNotFire`。
- `TestQuickOpenArrowNavigation`、`TestEscapeClosesPanelAndReturnsToEditor`。
- `TestPanelFilesChord`：菜单显示 `⌘⇧E`，`⌘⇧E` 与 `⌘⇧L` 都打开/关闭面板，且只触发一次。
- `TestPaletteHintsPlatformCorrect`（注入平台，不在测试里改 `runtime.GOOS`）。
- 编辑器回归：`inputadapter` 表/分发测试 + `go test ./nativeui/workbench/features/editor/...`（媒体相关包按其他 agent 的改动单独跑）。

### 8.3 命令

```sh
# 新包
MUSE_SEARCH_BACKEND=bleve sh scripts/test.sh native/nativeui/workbench/framework/keys -count=1

# 无 gcc 环境
cd native && CGO_ENABLED=0 go test ./nativeui/workbench/framework/keys/... -count=1
cd native && CGO_ENABLED=0 go test ./nativeui/workbench/features/commandpalette/... ./nativeui/workbench/features/quickopen/... ./nativeui/workbench/features/editor/inputadapter/... -count=1
cd native && CGO_ENABLED=0 go test ./nativeui -run 'TestMenu|TestEditorFirst|TestQuickOpen|TestEscape|TestPanelFiles' -count=1

# 格式与架构
gofmt -l native/nativeui/workbench/framework/keys native/nativeui
sh scripts/check-architecture.sh   # 记录既存失败，不改基线
```

### 8.4 验收口径

- 同一 binding 的三个入口（菜单点击、键盘、命令面板）落在同一个 `Run` 计数上；
- 所有显示键可反查到 binding；所有 binding 有 owner/handler；
- 编辑器键的显示集合与编辑器表集合完全一致；
- 焦点/IME 下无单键误触；
- 菜单/面板/浮层无重复派发（计数断言，不靠肉眼）。

---

## 9. 如何新增一个快捷键（唯一注册点）

以"保存"为例，P0 完成后：

```go
// native/nativeui/shortcuts.go（组合根，唯一声明处）
reg.MustRegister(keys.Binding{
    ID:     "file.save",
    Label:  locales.MenuSave,
    Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+S")},
    Scope:  keys.ScopeGlobal,
    Owner:  keys.OwnerExecutor,
    Group:  "file", Order: 40,
    Repeat: keys.RepeatReject,
    Menu:   keys.MenuPolicy{InMenu: true, ShowAccelerator: true, InPalette: true},
    Run:    a.save,
})
```

然后：

1. 菜单：`Accelerator: keys.MenuAccelerator("file.save")`，`Click: a.invokeBinding("file.save")`；
2. 命令面板：`Command{ID: DocumentSave, HintID: "file.save"}`；
3. tooltip：`keys.Tooltip(locales.MenuSave(), "file.save")`；
4. 跑 `TestEveryMenuAcceleratorHasBinding`、`TestPaletteHintsResolve`、`TestNoUnknownDisplayIDs`；
5. 不再在 `run.go`、`catalog.go`、任何 view 里写组合字符串。

如果新增的是编辑器键：只改 `inputadapter.Shortcuts()` 表，注册表由组合根自动镜像，`Run` 保持 nil；Router 不注册它。**没有任何理由在三个地方各写一次。**

---

## 10. API 草图（仅签名，不含实现）

```go
package keys // native/nativeui/workbench/framework/keys

type ID string
type Scope string          // "global" | "tabs" | "tree" | "panel.find" | "palette" | "quickopen" | "modal" | ...
type Owner uint8           // OwnerExecutor | OwnerEditor
type Repeat uint8          // RepeatReject | RepeatAllow
type Mods uint8            // ModPrimary | ModControl | ModAlt | ModShift
type Key string            // "A" | "BracketLeft" | "Comma" | "Slash" | "PageUp" | "F5" | "Escape" | ...
type Platform string       // "darwin" | "windows" | "linux"

type Chord struct {
    Mods      Mods
    Key       Key
    Platforms PlatformMask // All | Darwin | Other
    Hidden    bool         // 只执行、不显示（legacy 别名）
}

func Parse(s string) (Chord, error)
func MustParse(s string) Chord
func (c Chord) Display(p Platform) string       // ⌘⇧L / Ctrl+Shift+L
func (c Chord) Accelerator() string             // CmdOrCtrl+Shift+L（MyGo 语法）
func (c Chord) UI() (ui.Modifiers, ui.Key)      // 工具包边界

type Binding struct {
    ID             ID
    Label          func() string
    Chords         []Chord
    Scope          Scope
    Owner          Owner
    Group          string
    Order          int
    Enabled        func() bool
    Repeat         Repeat
    Run            func()
    Menu           MenuPolicy
    PrecedenceNote string
    ActionID       string // 可选，语义动作层
}

type MenuPolicy struct {
    InMenu          bool
    ShowAccelerator bool
    InPalette       bool
}

type Registry struct{ /* … */ }

func NewRegistry() *Registry
func (r *Registry) Register(b Binding) error
func (r *Registry) RegisterEditor(s EditorShortcut) error
func (r *Registry) Freeze() error
func (r *Registry) Binding(id ID) (Binding, bool)
func (r *Registry) Bindings() []Binding
func (r *Registry) ByScope(scope Scope) []Binding
func (r *Registry) ByTier(t Tier) []Binding
func (r *Registry) Conflicts() []Conflict
func (r *Registry) Missing() []MissingHint
func (r *Registry) ResetMissing()

// 进程级默认实例：呈现层在 feature 深处调用，避免层层注入 formatter。
func Use(r *Registry)
func Current() *Registry
func ResetForTest()

// 呈现适配器
func Hint(id ID) string
func HintOn(id ID, p Platform) string
func Tooltip(label string, id ID) string
func MenuAccelerator(id ID) string
func UIChord(id ID) (ui.Modifiers, ui.Key, bool)
func AcceleratorFor(accel string) (ID, bool)

// 路由
type FocusSnapshot struct {
    OverlayOpen  bool
    TextFocused  bool
    IMEComposing bool
}
type Result struct {
    Handled bool
    ID      ID
    Scope   Scope
}
type Router struct{ /* … */ }

func NewRouter(r *Registry) *Router
func (rt *Router) RouteWindow(c *ui.Context, f FocusSnapshot) Result
func (rt *Router) BindElement(c *ui.Context, e ui.Element, scope Scope) ui.Element

type EditorShortcut struct {
    Chord   Chord
    Command string        // inputadapter.ShortcutCommand 的稳定名
    Label   func() string
    Group   string
    Order   int
}
```

---

## 11. 三个具体例子

### 11.1 保存（`OwnerExecutor`，完整闭环）

注册：见 §9。投影：

- 菜单：`{Label: locales.MenuSave(), Accelerator: keys.MenuAccelerator("file.save"), Click: click(a.invokeBinding("file.save"))}`；
- 键盘：`RouteWindow` 调用 `c.Shortcut(ui.Cmd, ui.KeyS)`，命中后 `a.save()`；
- 命令面板：`DocumentSave` 的 `HintID = "file.save"`，行尾显示 `⌘S` / `Ctrl+S`；
- tooltip：若给工具栏保存按钮加 tooltip，写 `keys.Tooltip(locales.MenuSave(), "file.save")`；
- 测试：菜单点击与键盘各触发一次 `a.save`，计数 2；mac 显示 `⌘S`，Windows 显示 `Ctrl+S`。

### 11.2 `⌘K` 插入链接（`OwnerEditor`，显示桥）

- 唯一执行声明：`inputadapter.Shortcuts()` 中的 `{Chord: "CmdOrCtrl+K", Command: ShortcutInsertLink}`；编辑器 `input_production.go:885` 继续执行。
- 注册表镜像：`{ID: "editor.format.link", Owner: OwnerEditor, Chords: ["CmdOrCtrl+K"], Scope: "editor", Run: nil}`。
- 显示：
  - 命令面板若有 "Insert Link" 命令，`HintID = "editor.format.link"` → `⌘K`；
  - 右键格式菜单用 `UIChord("editor.format.link")` 调 `ui.MenuItem.Shortcut(...)`（纯显示）；
  - 速查表列出；
  - **原生菜单的 Format › Link 不设 Accelerator**（选项 A），否则菜单会先于编辑器拿到 `⌘K`。
- 测试：`TestEditorTableMatchesRegistry` 双向差集为空；`TestEditorFirstNoDoubleDispatch` 证明 `⌘K` 由编辑器执行一次，Router 计数 0。

### 11.3 Quick Open `↑/↓`（修复承诺）

- 注册：
  - `quickopen.next`：`Chords: [Up]`，`Scope: "quickopen"`，`RepeatAllow`，`Run: func(){ move(+1) }`；
  - `quickopen.prev`：`Chords: [Down]`，`Scope: "quickopen"`，`RepeatAllow`，`Run: func(){ move(-1) }`；
  - `Ctrl+N`/`Ctrl+P` 作为同 binding 的别名（`Platforms: All`），保留肌肉记忆。
- 绑定：`quickopen/view.go` 的根元素 `keys.BindElement(root, "quickopen")`；`TextInput` 不再用 `OnTextKey` 手写方向键。
- 显示：locales 文案已经是 "↑↓ / Ctrl+N/P 选择"（`locales/catalog_gen.go:1636`），注册表使它与实现一致；命令面板/速查表可显示 `↑`/`↓` 或 "↑↓"。
- 测试：`TestQuickOpenArrowNavigation`；`TestNoLiteralHintsInUI` 防止有人又在文案里写一个假的组合。

---

## 附录 A：现状证据索引

| 主题 | 位置 |
|---|---|
| 编辑器输入总入口 | `native/nativeui/workbench/features/editor/virtual_view.go:744`；`input_production.go:28/171/732/885` |
| 编辑器快捷表 | `native/nativeui/workbench/features/editor/inputadapter/shortcut.go:39-113` |
| 原生菜单 | `native/nativeui/run.go:214`；加速键 `:269,271-272,284,287,291-292,301-305` |
| 命令面板字面量 | `native/nativeui/workbench/features/commandpalette/catalog.go:31-42`；渲染 `view.go` 行尾 Hint |
| Quick Open 承诺 | `native/locales/catalog_gen.go:1636`；`quickopen/view.go:81` |
| 面板 Esc 链 | `native/nativeui/view.go:432-450` |
| 根级 `⌘O` | `native/nativeui/view.go:452`；`app_test.go:150` |
| 面板开关 | `native/nativeui/app.go:1199` `togglePanel` |
| `focusedPanel` 死字段 | `native/nativeui/app.go:365`，仅 `:464` 初始化 |
| 死键位层 | `framework/interactions/keybindings/workbench.go:18`；`focus/focus.go`；`explorer/api.go:394`；`explorer/catalog_panel.go`（无 `KeyInput`） |
| tooltip 数量 | 39 处（不含测试）；代表点 `tabs/view.go:1396`、`shell/app_layout.go:1006`、`search/findreplace/view.go:43` |
| 文档承诺 | `docs/directory-tree-interactions.md:50`（`⌘⇧E` + 树键位）；`docs/input-coverage-audit.md` §5 G2/G5/G12/G15/G20/G22/G25 |
| MyGo 路由事实 | `.mygo/deps/mygo-src/ui/context.go:627`；`ui/input.go:1190/1392/1485`；`ui/actions.go:45/58`；`ui/handler.go:151/170`；`ui/scope.go:162`；`internal/windows/surface.go:990/1274`；`internal/darwin/menu.go:1366`；`internal/accelerator/accelerator.go`；`ui/menu.go:406`（菜单 `Shortcut` 仅显示） |

## 附录 B：键名/显示对照

| 逻辑名 | macOS | Windows/Linux | Accelerator |
|---|---|---|---|
| `A`..`Z` | `A`..`Z` | `A`..`Z` | `A`..`Z` |
| `0`..`9` | `0`..`9` | `0`..`9` | `0`..`9` |
| `BracketLeft` | `[` | `[` | `[` |
| `BracketRight` | `]` | `]` | `]` |
| `Comma` | `,` | `,` | `,` |
| `Slash` | `/` | `/` | `/` |
| `Equal` | `=` | `=` | `=` |
| `Minus` | `-` | `-` | `-` |
| `Plus` | `+` | `+` | `++`（`CmdOrCtrl++`） |
| `Backquote` | `` ` `` | `` ` `` | `` ` `` |
| `Left/Right/Up/Down` | `←/→/↑/↓` | `Left/Right/Up/Down` | `Left/...` |
| `PageUp/PageDown` | `⇞/⇟` | `PageUp/PageDown` | `PageUp/...` |
| `Home/End` | `↖/↘` | `Home/End` | `Home/End` |
| `Escape` | `esc` | `Esc` | `Escape` |
| `Enter` | `↩` | `Enter` | `Enter` |
| `Tab` | `⇥` | `Tab` | `Tab` |
| `F1..F24` | `F1..F24` | `F1..F24` | `F1..F24` |

> macOS 的方向键/翻页键符号可按产品偏好改为文字；显示格式只允许在 `keys` 包一处修改。

## 附录 C：审计缺口的阶段映射

| 审计编号 | 内容 | 本提案阶段 |
|---|---|---|
| G2 | 文件树键盘/`⌘⇧E` | P0 只做 `⌘⇧E` 与面板 Esc；树键盘 P1 |
| G5 | 查找 `Enter`/`⌘G` | P1 |
| G12 | Quick Open `↑↓` | P0 |
| G15 | `Esc` 退出面板 | P0 |
| G20 | 平台正确提示 | P0（命令面板 + tooltip） |
| G22 | `⌘T` 新标签 | P1（行为变更，单独 PR） |
| G25 | `⌥` 吞字符 | OwnerEditor 保持编辑器所有，不在本提案改 |

---

## 12. 实现状态（2026-12-07，branch `design/keyboard-routing`）

### 12.1 已落地

| 内容 | 位置 |
|---|---|
| 单一注册表、chord 解析/平台格式化、作用域/冲突检测、缺失 ID 记录 | `native/nativeui/workbench/framework/keys/{chord,registry,router,present}.go` |
| 唯一应用级注册点；编辑器表镜像；冻结失败即启动失败 | `native/nativeui/shortcuts.go`；`native/nativeui/app.go` 的 `NewWithDependencies` 调用 `installKeyboardRegistry` |
| 路由器安装 | `native/nativeui/view.go` 的 `renderWindow`：`applyUIZoom` + `routeWindowShortcuts`，随后才是 workbench 构建 |
| 焦点快照 | `keyboardFocusSnapshot`：`hasModalKeyboardOwner` + palette + Quick Open；`FocusTakesText`；根 `ObserveInput` 的 IME 组合状态 |
| 面板 Esc 作用域 | `workbench/framework/shell/app_layout.go` 的 `renderPanel` 用 `keys.BindElement(..., ScopePanel)` 包住面板根；`App.closePanelToEditor` 关闭面板并请求编辑器焦点 |
| Quick Open `↑/↓` | `features/quickopen/view.go` 用 `ScopeQuickOpen` 绑定；`Controller.MoveSelection/Selection`；无注册表时保留旧的 `Ctrl+N/P` 回退 |
| 编辑器快捷键表 | `features/editor/inputadapter/shortcut.go` 新增 `Shortcuts() []ShortcutSpec`，`Shortcut()` 改为遍历该表；组合根部镜像为 `OwnerEditor` 只显示条目 |
| 原生菜单 | `nativeui/run.go` 拆出可测的 `nativeMenu()`；应用项 `Accelerator: keys.MenuAccelerator(id)`、`Click: a.invokeBinding(id)`；`⌘W` 由自定义 Close 项接管 |
| 命令面板 | `features/commandpalette/catalog.go` 的 `HintID`；`runPaletteCommand` 优先走 `invokeBinding`；空 ID = 没有快捷键，显式事实 |
| tooltip | 标签关闭、面板开关、查找输入、图片预览关闭、Mermaid 预览关闭；`keys.Tooltip(label, id)` |
| 右键目标 | `input_production.go` 右键落点在选区外先移动光标；`virtual_view.go` 的链接/表格/块子菜单改读点击偏移 |
| 不变量测试 | `keys/keys_test.go`、`nativeui/keyboard_routing_test.go`、`quickopen/view_test.go`、`findreplace/host_test.go` |

### 12.2 已实现的快捷键（除既有 11 条菜单项外）

| 键 | ID | 行为 |
|---|---|---|
| `⌘W` / `Ctrl+W` | `tabs.close` | 关闭当前标签；有窗口且已是最后一个标签时关窗（无窗口的 headless 环境落回首页） |
| `⌘T` / `Ctrl+T` | `tabs.new` | 新建标签（有 vault 时新建文件，否则新建未命名文档） |
| `⌃Tab` / `⌃⇧Tab` | `tabs.next` / `tabs.previous` | 标签循环，`RepeatAllow` |
| `⌘G` / `⇧⌘G` | `find.next` / `find.previous` | 仅在查找面板打开时启用；与 Enter 共用 `Host.openMatch` |
| `Enter`（查找输入） | — | 打开下一个匹配（`findreplace` 的 `OnSubmit`） |
| `↑` / `↓`；`⌃N` / `⌃P` | `quickopen.next` / `quickopen.previous` | Quick Open 选择移动 |
| `Esc`（面板内） | `panel.escape` | 关闭面板并把焦点交回编辑器；编辑器聚焦时 Esc 仍归编辑器 |
| `⌘⇧E`；`⇧⌘L`（隐藏别名） | `panel.files.toggle` | 开关文件面板；菜单只显示 `⌘⇧E` |
| `⌘⇧=` / `⌘⇧-` / `⌘⇧0` | `view.zoom-in/out/reset` | 窗口内容缩放（0.5–3×） |
| `⌘,` 等菜单项 | 见注册表 | 菜单、键盘、命令面板共用同一 `Run` |

### 12.3 对 5 个待决策项采用的默认值

1. **编辑器键进原生菜单栏**：选 A。`OwnerEditor` 只在 tooltip/命令面板/速查表/右键菜单显示；原生菜单完全不挂这些加速键。`TestEveryMenuAcceleratorHasBinding` 明确拒绝编辑器绑定取得菜单加速键。
2. **面板 Esc 的焦点语义**：统一为「关闭/收起当前面板并回编辑器」，由 `closePanelToEditor` 实现；编辑器焦点时面板 Esc 绑定不在焦点链上，因此不会误触。
3. **文件面板键**：`⌘⇧E` 为唯一显示键与菜单加速键；`⇧⌘L` 作为 `Hidden` 别名保留一版，可执行但不参与任何显示。文档 `docs/directory-tree-interactions.md` 无需改动。
4. **注册表作用域**：进程级单例 `keys.Use/Current` + `ResetForTest`；每窗口一个 `Router`，注册表共享。没有多 vault 隔离需求。
5. **Quick Open 宿主**：仍由 `hosting.Manager` 以 `ModalOverlay` 渲染在同一 `ui.Context`；`OverlayOpen` 快照暂停窗口级绑定，作用域绑定挂在 overlay 根元素上。

### 12.4 延期项（未在本分支实现）

- 编辑器键以「选项 B」进原生菜单栏（执行权转移）；需要逐键上下文回归。
- 文件树键盘接线（`↑↓`、`F2`、`Delete`、`⌘A/C/X/V` 等）与树焦点模型；本分支只实现 `⌘⇧E` 面板开关。
- `⇧⌘T` 重开已关闭标签（需要关闭历史）。
- `⌘⇧C` 复制为 Markdown；`⌘⇧V` 已有编辑器处理。
- 中键关标签、双击空标签条新建、`⌘`+单击在新标签打开、标签固定。
- 文档级缩放（`⌘=`/`⌘-`/`⌘0` 与编辑器标题键冲突）；本分支改用 UI 缩放 `⌘⇧=` 等。
- Vim/Helix 多键序列进入注册表；序列匹配器仍归 `interactions/keybindings`。
- Split pane 的作用域扩展；依赖 split 功能本身。
- 快捷键速查表 UI；当前只保留 registry 的 `Group/Order` 元数据，未新增面板。

### 12.5 开放产品问题

- 官网首页仍写 `⌘O` = 快速打开；应用内 `⌘O` 固定为工作区搜索（`app_test.go` 的既有断言）。注册表能统一显示，但产品语义仍需决定：改官网文案还是改应用。
- 平台归一化后 `⌃N/P` 在 Windows/Linux 与 `⌘N/P` 同形；当前用「Quick Open 焦点作用域更近」的 `PrecedenceNote` 解决冲突检测，未改实际按键。
- `⌘W` 在最后一个标签时关窗：生产窗口按浏览器约定关窗；headless 测试无窗口时落回首页。多窗口场景下「哪个窗口最后关闭」仍需产品确认。
- UI 缩放是全局窗口偏好，未持久化；是否按窗口/按文档记忆待定。

### 12.6 验证

```sh
# 新包
cd native && GOWORK=<worktree-local go.work> CGO_ENABLED=0 go test ./nativeui/workbench/framework/keys/ -count=1

# 受影响的 feature 包
CGO_ENABLED=0 go test ./nativeui/workbench/features/editor/inputadapter/ \
  ./nativeui/workbench/features/quickopen/ ./nativeui/workbench/features/commandpalette/ \
  ./nativeui/workbench/features/search/findreplace/ -count=1

# 组合根：不变量 + 端到端
CGO_ENABLED=0 go test ./nativeui/ -run 'TestEveryMenuAccelerator|TestNoUnknownDisplayIDs|TestPaletteHintsResolve|TestTooltipHintsResolve|TestEditorTableMatchesRegistry|TestMenuAndKeyboardInvokeTheSameHandler|TestEditorFirstNoDoubleDispatch|TestTypingLetterDoesNotFireBinding|TestEscapeClosesPanelAndReturnsToEditor|TestPanelFilesChord|TestNoLiteralHintsInUI|TestShortcutDisplayProjection|TestCmdWClosesActiveTab|TestCtrlTabCyclesTabs' -count=1
```

环境说明：本工作树的 `go.work` 指向较旧的本地 MyGo 快照（`muse-redesign/native/.mygo/deps/mygo-src`），分支代码需要主工作树当前使用的 `muse-lab-inset-scale/native/.mygo/deps/mygo-src`。验证时用临时 `GOWORK` 指向同一份源码，不修改主工作树，也不把 `go.work` 改动带进本分支。

既存失败（与本分支无关，已在 HEAD `10d4c8c3` 的干净 worktree 复现）：`TestTabPreviewIsThePagesOwnFrame`、`TestTabPreviewMatFramesThePage`、`TestTheSourceWindowKeepsShowingTheTornOutNote`、`TestTwoWindowsShowDifferentNotesOfOneVault`、`TestClosingOneWindowLeavesTheOtherAlone`；`inputadapter` 的 `TestKeyEventMapsLogicalKeysAndModifiers` 亦为既存失败（`Repeat:true` 期望值）。

---

**结论**：这个设计不要求一次改完全部 64 条键，也不要求先重写编辑器。它要求先建立一条不可能漂移的**声明—投影**链：11 条菜单命令在 P0 收口，编辑器键只桥接显示，所有显示面从 ID 取键。等这条链在 CI 上有测试兜底之后，再谈标签、树、Vim 与菜单接管，才不会把"统一"做成第二次分裂。
