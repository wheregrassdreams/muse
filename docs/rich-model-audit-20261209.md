# 充血模型巡检：可优化为对象能力的判断（2026-12-09）

只读巡检，HEAD `b9b05e3d` 附近。口径：顶层 `Is/Has/Can/Should/Needs` 20 个 + 方法 44 个；`.Kind ==/!=` 445 处、`switch *Kind` 60 处；`LayoutNode` 变体判定 22 处；`TypeOfPath` 生产 4 处、`IsMediaPath` 生产 0 处。

已排期/刚做的不重复：`types.ForPath + Unknown + Type 语义方法`、文件种类收口、属性 kind 三套枚举、modal 4 bool、workspace/图片双 owner、Session 子端口。下面是“判断/布尔/空串/nil 组合”应收进对象的新发现。

## P1

### 1. `EditingSnapshot.Path == ""` 被当“草稿”哨兵
- 位置：`document/workflows.go:184/332/414/423/452/469/478` 等 8 处 `Path == ""`；同一句“document has not been saved”写了 3 份，2 份在同一个包；`:414/452/469` 用 `Replace("", …)` 把空串当草稿传入。
- 问题：空串同时是“草稿”和合法零值；新增未落盘分支要自己挑错误类型（已有 `ErrSaveAsRequired` + 2 个 `errors.New`）。
- 充血：
```go
func (s EditingSnapshot) IsDraft() bool { return s.Path == "" }
func (s EditingSnapshot) Destination() (string, error) {
    if s.Path == "" { return "", ErrSaveAsRequired }
    return s.Path, nil
}
```
- 成本/风险：低（纯新增 + 替换 8 处，行为不变）；是 P5 生命周期状态机的第一块砖。

### 2. `workspace.LayoutNode` 手写 sum type，两指针 nil 组合可构造非法态
- 位置：`internal/workspace/session.go`(12)、`state.go`(5)、`restore_plan.go`(2)、`platform/workspacestore_store.go`(4)、`framework/workspace/presenter.go`(1) 共 22 处 `Pane != nil`；`state.go:102-117` 只判 Pane 就解引用 Split，两空即 panic；只有 `state.go:171 Validate` 记得“恰好一个变体”。
- 充血：
```go
func (n LayoutNode) IsLeaf() bool  { return n.Pane != nil && n.Split == nil }
func (n LayoutNode) IsSplit() bool { return n.Split != nil && n.Pane == nil }
func (n LayoutNode) Leaf() (Pane, bool)
func (n LayoutNode) Walk(func(Pane)) // Panes/查找/校验共用
```
- 成本/风险：中（22 处 + platform 同步，json 形状不变）。属 P5 workspace 聚合的自然子项，单独做会撞车。

### 3. library 的“普通笔记”成员判定复制 7 份
- 位置：`library/model.go:212/233/242/254/275/305/352` 都是 `Archived || IsQuery`；`:172` 现推 `EqualFold(noteType, QueryType)`；`:190` 还有一条 `isQuery` 分叉。
- 问题：决策 21-3 的 `type: Type` 元类型文档落库后，这 7 处不会自动排除，会和 3c-4 当初“query 漏进六处集合”重复踩坑。
- 充血：
```go
type NoteClass uint8
const (Ordinary NoteClass = iota; Query; System)
func (n Note) Class() NoteClass
func (n Note) Belongs(c Collection) bool
```
- 成本/风险：低（纯函数 + 现有 table 测试）；建议在 21-3 落库前做。

### 4. `document.SessionState` 三对 bool+payload 可构造非法态
- 位置：`document/session.go:46-51` 字段；四处同段赋值 `:172-176/309-313/394-396/453-457`；读取 `:127-133/148/521`；`EditingSnapshot.HasInFlight` 又抄一份（`workflows.go:32`，读于 `:530-531`）；测试被迫三连断言（`session_test.go:84/115/145`）。
- 问题：`HasInFlight=true + Saving=false`、`Saving=true + InFlight` 零值都可构造；漏写一个 bool 会让 `CompleteSave` 的请求匹配静默失效。
- 充血：
```go
type SavePhase uint8 // Idle / InFlight / Deferring
type SessionState struct {
    Phase    SavePhase
    InFlight *SaveRequest // nil unless InFlight
    Deferred *Record      // nil unless Deferring
}
```
- 成本/风险：中低（5 个赋值点、对外只读）；是 P5 状态机地基。

## P2

### 5. `library.Collection.Kind` 的表现策略散在 5 个 switch
- `internal/nativeui/collections.go:238`（label）、`:256`（icon）、`:119`（是否落 home）；`sidebar_ui.go:68`（跳过 Folder）、`:77`（只有 Inbox/All 计数）。每处 `default` 同时兜 Folder 和“新 kind 忘写”。
- 收口：domain 只出 `Kind`，UI 一张 `map[library.Kind]collectionFace{label, icon, inSidebar, counted}`；新增 kind 改一处。
- 成本：低；与属性 kind 三枚举不同。

### 6. `LinkDestination` 是 enum+payload 联合体，`Note{Path:""}` 藏“自身链接”
- `vault/link_navigation.go:52-57` 一个 struct 装 7 种 kind 的 payload；`internal/nativeui/app.go:3078/3114` 两处 switch 同一 enum；`:3111` 单独判 Pending 清 `pendingWiki`；`:3082` 用 `destination.Path == ""` 把 Note 分成“指向自身/别处”，只有 `linkNavigates` 知道。
- 收口：`destination.SelfReference()`、`FollowsCurrent(root,current)`；或按 kind 拆 `SelfNote/OtherNote`，让空 Path 不可构造。
- 成本：低-中（先加方法，enum 不动）。

### 7. `Type` 能力被 UI 用字段 `==` 重推
- `tp.Surface == MediaSurface` 3 处（`tabs_ui.go:94`、`app.go:873`、`properties/native_adapter.go:57`）；`tabs_ui.go:90-95` 5 行内先 `isImage` 再被 surface 覆盖；`IsMediaPath` 生产调用 **0**，`IsImagePath` 23；`features/tabs/view.go:66-72` 注释的“engine answer / model answer”实际由同一次 `TypeOfPath` 赋值，二分已塌。
- 收口：P6 `Type` 方法集补 `OpensMedia()`、`TabMark() TypeMark`；UI 只映射 mark→glyph。并入 P6，不单开 PR。

### 8. `Property` 的 4 个能力布尔由调用方组合
- `properties/projection.go:196-206`：`Removable: Editable && !core`、`CanPin: Editable`、`CanHide: Editable`、`CanReorder: Editable && !core`；`host.go:247` 又单独 `if !field.Editable`；`document.IsCoreProperty` 被 projection 二次调用。
- 问题：“关系属性可删不可改”“系统键可钉不可改”时要在两处同步 4 个式子；`CanPin=Editable` 语义已错位（只读属性为什么不能钉）。
- 收口：
```go
type PropertyCaps struct{ Edit, Remove, Pin, Hide, Reorder bool }
func (p Property) Caps(catalog types.FieldCatalog) PropertyCaps
```
- 成本：低。

### 9. `vault.Snapshot` 的 ready/available 三布尔，“可导航”没有名字
- `Ready` 在 `vault/link_navigation.go:95/127/140/159/174/203` 六处与 `Root == ""` 组合，其中两处写法不同、有漏 Root 的；`CatalogReady+CatalogError`、`SearchAvailable`、`Search.Busy+Search.Error` 各成一对；`internal/nativeui/view.go:257` 又组合 `Ready && SearchAvailable`。
- 收口：`Snapshot.CanNavigate() bool`、`SearchStatus()`；成对字段要么由 status 派生，要么不可构造非法组合。
- 成本：低；与 P1 #10 `Lookup` 状态化互补。

## P3

### 10. “KindUnknown 即 structure”三处重推
- `document/property_projection.go:165`（`propertyIsStructure`）、`properties/display.go:18`、`properties/native_adapter.go:152`。
- 收口：`func (p Property) IsStructure() bool`（types，与 DisplayValue 同侧）；成本低；与属性 kind 枚举合并部分重叠。

### 11. `PropertiesSnapshot.Valid bool + Error string`
- `document/inspector.go:14-20`；消费仅 `properties/native_adapter.go:74/76`；`false + Error==""` 不可表示。
- 收口：`ParseErr() error`（Valid 由 err==nil 派生）或 `Outcome{Value,Err}`；成本低，仅 2 消费者，优先级最低。

### 12. `VaultSwitchPlan` 三字段说一件事
- `internal/workspace/restore_plan.go:64-69`（`VaultChanged/ResetWorkspace/Cause`）；生产只读 `ResetWorkspace` 与 `Cause`，`VaultChanged` 仅测试读；`session.go:100` 已用 `cause != VaultResetNone` 派生 reset。
- 收口：删 `VaultChanged`，`ResetsWorkspace() bool { return Cause != VaultResetNone }`；成本低。

## 如果只做三件

1. **#1 EditingSnapshot 草稿哨兵**：8 个字符串比较换 1 个方法，消除 4 种“未落盘”错误文案，P5 状态机第一块砖。
2. **#3 library `Note.Class()/Belongs()`**：7 处 `Archived || IsQuery` 合一，赶在 21-3 `type: Type` 落库前做。
3. **#4 SessionState payload 指针化**：两对 bool 从“可构造非法态”变成“nil 即不存在”，不依赖全状态机。

**不做/后置**：#2 LayoutNode 随 P5 workspace 聚合做；#7 并入 P6 `Type` 方法集；#5/#6/#8/#9 低风险顺手项可搭车；#10–#12 优先级最低。
