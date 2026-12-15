package provider

import "strconv"

// Built-in default labels. They mirror the app's source-language catalog
// so a zero Text renders the same labels without importing Tarn i18n. The
// shell injects the catalog-backed provider so the app stays localized.

func defaultCommonCollapse() string        { return "收起" }
func defaultCommonCopiedCode() string      { return "已复制代码" }
func defaultCommonCopiedImage() string     { return "已复制图片" }
func defaultCommonCopiedTable() string     { return "已复制表格" }
func defaultCommonCopiedText() string      { return "已复制" }
func defaultCommonCopyAction() string      { return "复制" }
func defaultCommonCopyAsMarkdown() string  { return "复制为 Markdown" }
func defaultCommonCopyAsPlainText() string { return "复制为纯文本" }
func defaultCommonCopyLinkAddress() string { return "复制链接地址" }
func defaultCommonCutAction() string       { return "剪切" }
func defaultCommonOpenLinkAction() string  { return "打开链接" }
func defaultCommonPasteAction() string     { return "粘贴" }
func defaultCommonPastePlainText() string  { return "粘贴为纯文本" }
func defaultCommonSelectAllAction() string { return "全选" }
func defaultDocumentLabel() string         { return "文档" }
func defaultDocumentMissingImage() string  { return "找不到图片。" }
func defaultDocumentMissingImageNamed(source string) string {
	return "找不到“" + source + "”。"
}
func defaultEditorAddColumnRight() string                  { return "在右侧新增列" }
func defaultEditorAddRowBelow() string                     { return "在下方新增行" }
func defaultEditorAlignCenter() string                     { return "居中" }
func defaultEditorAlignCenterColumn() string               { return "居中（此列）" }
func defaultEditorAlignLeft() string                       { return "左对齐" }
func defaultEditorAlignLeftColumn() string                 { return "左对齐（此列）" }
func defaultEditorAlignRight() string                      { return "右对齐" }
func defaultEditorAlignRightColumn() string                { return "右对齐（此列）" }
func defaultEditorChartAction() string                     { return "图表" }
func defaultEditorCircularEmbedBlocked(name string) string { return "循环嵌入已阻止：" + name }
func defaultEditorCopyAsMarkdown() string                  { return "复制为 Markdown" }
func defaultEditorCopyAsPlainText() string                 { return "复制为纯文本" }
func defaultEditorCopyBlockAction() string                 { return "复制块内容" }
func defaultEditorDeleteColumn() string                    { return "删除列" }
func defaultEditorDeleteRow() string                       { return "删除行" }
func defaultEditorDeleteTable() string                     { return "删除表格" }
func defaultEditorDiagramPreviewAction() string            { return "预览图表" }
func defaultEditorDragBlock() string                       { return "拖动此块" }
func defaultEditorFormatMenu() string                      { return "格式" }
func defaultEditorHeadingLevelLabel(level int, heading string) string {
	return "H" + strconv.Itoa(level) + " · " + heading
}
func defaultEditorHeadingNavigation() string                { return "标题导航" }
func defaultEditorImageLoading() string                     { return "图片加载中…" }
func defaultEditorInsertColumnLeft() string                 { return "在左侧插入列" }
func defaultEditorInsertColumnRight() string                { return "在右侧插入列" }
func defaultEditorInsertRowAbove() string                   { return "在上方插入行" }
func defaultEditorInsertRowBelow() string                   { return "在下方插入行" }
func defaultEditorLinkSuggestionClose() string              { return "关闭" }
func defaultEditorLinkSuggestionCreate(title string) string { return "新建“" + title + "”" }
func defaultEditorLinkSuggestionInsert() string             { return "插入" }
func defaultEditorLinkSuggestionLabel(item string) string   { return "链接建议：" + item }
func defaultEditorLinkSuggestionMove() string               { return "移动" }
func defaultEditorMathRenderError() string                  { return "公式尚未完成或无法渲染" }
func defaultEditorParagraphMenu() string                    { return "段落" }
func defaultEditorRailOpenSidebar() string                  { return "在侧栏打开" }
func defaultEditorRailOutlineShown() string                 { return "大纲已在侧栏" }
func defaultEditorSelectColumn(index int) string            { return "选择第 " + strconv.Itoa(index) + " 列" }
func defaultEditorSelectRow(index int) string               { return "选择第 " + strconv.Itoa(index) + " 行" }
func defaultEditorSourceAction() string                     { return "源码" }
func defaultEditorTableCellAlignment(row int, column int) string {
	return "第 " + strconv.Itoa(row) + " 行第 " + strconv.Itoa(column) + " 列对齐"
}
func defaultEditorTableClearCells() string       { return "清除内容" }
func defaultEditorTableColumnAlignment() string  { return "列对齐" }
func defaultEditorTableInsertHorizontal() string { return "水平插入" }
func defaultEditorTableInsertVertical() string   { return "垂直插入" }
func defaultEditorTableMenu() string             { return "表格" }
func defaultEditorTablePreviewAction() string    { return "预览表格" }
func defaultEditorVimSearch() string             { return "Vim 搜索" }
func defaultEditorWikiLinkSuggestions() string   { return "笔记链接建议" }
func defaultFormatBold() string                  { return "加粗" }
func defaultFormatHighlight() string             { return "高亮" }
func defaultFormatInlineCode() string            { return "行内代码" }
func defaultFormatItalic() string                { return "斜体" }
func defaultFormatLink() string                  { return "链接" }
func defaultFormatStrike() string                { return "删除线" }
func defaultFormatUnderline() string             { return "下划线" }
func defaultImagePreviewTitle() string           { return "图片预览" }
func defaultImageTooLarge() string               { return "图片过大，无法显示" }
func defaultParagraphBody() string               { return "正文" }
func defaultParagraphCodeBlock() string          { return "代码块" }
func defaultParagraphHeading1() string           { return "一级标题" }
func defaultParagraphHeading2() string           { return "二级标题" }
func defaultParagraphHeading3() string           { return "三级标题" }
func defaultParagraphHeading4() string           { return "四级标题" }
func defaultParagraphHeading5() string           { return "五级标题" }
func defaultParagraphHeading6() string           { return "六级标题" }
func defaultParagraphMathBlock() string          { return "公式块" }
func defaultParagraphOrderedList() string        { return "有序列表" }
func defaultParagraphQuote() string              { return "引用" }
func defaultParagraphRule() string               { return "分隔线" }
func defaultParagraphTable() string              { return "表格" }
func defaultParagraphTaskList() string           { return "任务列表" }
func defaultParagraphUnorderedList() string      { return "无序列表" }
