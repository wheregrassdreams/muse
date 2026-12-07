# 一次成功的视觉对齐：属性面板与 backlinks

这份记录回答一个问题：**一个"完全另一种风格"的表面，怎么在不发明新词汇的前提下回到我们的语言。**
它是 `lab/inspector-visual` 那轮的复盘，也是后续类似工作的模板。

## 起点

属性面板挂在**窗口框外**，每一条属性一张大圆角卡，标签在左、值在右、`Pin`/`Hide` 是第二行的文字按钮，`Linked Notes` 居中排版，底部一个悬空的 `Hidden` 说明；backlinks 是一张自造的两栏弹窗，带一颗紫色 `Open` 药丸。
问题不在"难看"，在**它们说的不是这套语言**：卡中卡、自造 pill、文字按钮、居中列表、与页面不同的字号阶梯。

## 用了什么（全部是已有 token）

| 表面 | 复用的东西 |
| --- | --- |
| 面板本身 | `DressCard` + `CardRadius` 12 + `Paper`/`PaperBorder` + 两层影 |
| 与页面的距离 | `PaneSeam` 8（后来补成"两侧各给一半"，见 §24e） |
| 分区 | `theme.Eyebrow`（10.5/650）作 eyebrow，下面 32 DIP 行 |
| 行 | 12.5/450 标签、12.5/500 值、11/400 空值、14 图标、`RowHover`、radius 7 |
| 动作 | 24×24 图标控件 + tooltip（§24c），hover 或 focus 时出现 |
| 标签值 | 22/r6 chip（与搜索面板的模式 chip 同族） |
| 关联笔记 | 应用的行语言 + 11 计数 |
| 滚动 | `QuietScroll`（§24a） |
| backlinks | 一张卡：44 头 + eyebrow 标题 + 28 关闭 + 32 行 + 一列发丝 + 0.11 accent 引文底 + 文字动作 |

**没有新增任何一个视觉 token。** 唯一的"新"是布局关系（右栏并入 `PaneSeam`），而它也是把已有规则延伸过去。

## 为什么成功

1. **先分析后实现**：分析文档（`docs/inspector-visual.md`）在代码之前写成，逐条给出"现在的数 / 应该的 token"；
2. **借而不是造**：每一块都指向已有的组件，找不到依据的写进清单而不是发明；
3. **交付时自评**：17 条"我还不满意"，把最贵的判断提前给审阅者（§24f）；
4. **验收有数**：`TestPropertyRowsAreThirtyTwo`、`TestInspectorKeepsThePaneSeam`、`TestSectionLabelsUseTheEyebrow`、`TestCardRowsAndPaperAreTheFamilyNumbers` 把"看起来对"变成"量出来对"。

## 仍然欠的（不是执行的问题，是 token 与结构的缺口）

按用户评审整理：

1. **两块卡之间的缝**：页面卡与右栏卡之间的距离是两段相加，应并为一个被定义的值（§24e）。
2. **"右侧栏"从未被系统定义**：properties 是右栏，大纲轨道（rail）也应当属于它，而不是左侧。缺的是这一层概念。
3. **右栏的开关**：没有打开/关闭右栏的控件（左栏有 toggle）。
4. **右栏的多 pane 导航**：现在有 properties，即将加大纲（outline），需要 pane 之间的切换方式。
5. **探索方向**：右栏是否像左栏一样**露出半透明背景**，让它更轻、更强调"它是编辑区的附属"。未定，留作后续探索。

执行者另列的 18 条细则（"Details" 名词缺失、标签裁剪、就地编辑仍带 Save/Cancel、pinned 只在 hover 可见、无开合动画、无 resize、缺 tag/count/scrim/row 四类 token、72 DIP 标签列会截断 "Word count" 等）都在 `docs/inspector-visual.md` §8，等待逐条排期。

## 下次怎么用这份记录

- 拿到一个"另一种风格"的表面时，先写那张表：**每块现在是什么 → 对应我们哪个组件**；
- 表里如果出现"没有对应物"，那就是 token 缺口，写进交接清单，不要当场发明；
- 交付前对照 §24a–§24f 逐条自检；
- 交付时附「我还不满意的地方」，越具体越好。
