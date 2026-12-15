// Built-in body. Labels come from defaults.go unless the host overrides them.
package provider

// Text holds optional UI string overrides. A zero field or nil callback falls
// back to the editor's self-contained default labels, so the zero Text keeps
// the source-language defaults without importing Tarn i18n.
type Text struct {
	CollapseOverride               string
	CopiedCodeOverride             string
	CopiedImageOverride            string
	CopiedTableOverride            string
	CopiedTextOverride             string
	CopyOverride                   string
	CopyAsMarkdownOverride         string
	CopyAsPlainTextOverride        string
	CopyLinkAddressOverride        string
	CutOverride                    string
	OpenLinkOverride               string
	PasteOverride                  string
	PastePlainTextOverride         string
	SelectAllOverride              string
	DocumentLabelOverride          string
	MissingImageOverride           string
	MissingImageNamedOverride      func(source string) string
	AddColumnRightOverride         string
	AddRowBelowOverride            string
	AlignCenterOverride            string
	AlignCenterColumnOverride      string
	AlignLeftOverride              string
	AlignLeftColumnOverride        string
	AlignRightOverride             string
	AlignRightColumnOverride       string
	ChartActionOverride            string
	CircularEmbedBlockedOverride   func(name string) string
	CopyBlockActionOverride        string
	DeleteColumnOverride           string
	DeleteRowOverride              string
	DeleteTableOverride            string
	DiagramPreviewActionOverride   string
	DragBlockOverride              string
	FormatMenuOverride             string
	HeadingLevelLabelOverride      func(level int, heading string) string
	HeadingNavigationOverride      string
	ImageLoadingOverride           string
	InsertColumnLeftOverride       string
	InsertColumnRightOverride      string
	InsertRowAboveOverride         string
	InsertRowBelowOverride         string
	LinkSuggestionCloseOverride    string
	LinkSuggestionCreateOverride   func(title string) string
	LinkSuggestionInsertOverride   string
	LinkSuggestionLabelOverride    func(item string) string
	LinkSuggestionMoveOverride     string
	MathRenderErrorOverride        string
	ParagraphMenuOverride          string
	RailOpenSidebarOverride        string
	RailOutlineShownOverride       string
	SelectColumnOverride           func(index int) string
	SelectRowOverride              func(index int) string
	SourceActionOverride           string
	TableCellAlignmentOverride     func(row int, column int) string
	TableClearCellsOverride        string
	TableColumnAlignmentOverride   string
	TableInsertHorizontalOverride  string
	TableInsertVerticalOverride    string
	TableMenuOverride              string
	TablePreviewActionOverride     string
	VimSearchOverride              string
	WikiLinkSuggestionsOverride    string
	FormatBoldOverride             string
	FormatHighlightOverride        string
	FormatInlineCodeOverride       string
	FormatItalicOverride           string
	FormatLinkOverride             string
	FormatStrikeOverride           string
	FormatUnderlineOverride        string
	ImagePreviewTitleOverride      string
	ImageTooLargeOverride          string
	ParagraphBodyOverride          string
	ParagraphCodeBlockOverride     string
	ParagraphHeading1Override      string
	ParagraphHeading2Override      string
	ParagraphHeading3Override      string
	ParagraphHeading4Override      string
	ParagraphHeading5Override      string
	ParagraphHeading6Override      string
	ParagraphMathBlockOverride     string
	ParagraphOrderedListOverride   string
	ParagraphQuoteOverride         string
	ParagraphRuleOverride          string
	ParagraphTableOverride         string
	ParagraphTaskListOverride      string
	ParagraphUnorderedListOverride string
}

// CommonCollapse returns the label for Collapse, falling back to i18n.CommonCollapse.
func (tx Text) CommonCollapse() string {
	if tx.CollapseOverride != "" {
		return tx.CollapseOverride
	}
	return defaultCommonCollapse()
}

// CommonCopiedCode returns the label for CopiedCode, falling back to i18n.CommonCopiedCode.
func (tx Text) CommonCopiedCode() string {
	if tx.CopiedCodeOverride != "" {
		return tx.CopiedCodeOverride
	}
	return defaultCommonCopiedCode()
}

// CommonCopiedImage returns the label for CopiedImage, falling back to i18n.CommonCopiedImage.
func (tx Text) CommonCopiedImage() string {
	if tx.CopiedImageOverride != "" {
		return tx.CopiedImageOverride
	}
	return defaultCommonCopiedImage()
}

// CommonCopiedTable returns the label for CopiedTable, falling back to i18n.CommonCopiedTable.
func (tx Text) CommonCopiedTable() string {
	if tx.CopiedTableOverride != "" {
		return tx.CopiedTableOverride
	}
	return defaultCommonCopiedTable()
}

// CommonCopiedText returns the label for CopiedText, falling back to i18n.CommonCopiedText.
func (tx Text) CommonCopiedText() string {
	if tx.CopiedTextOverride != "" {
		return tx.CopiedTextOverride
	}
	return defaultCommonCopiedText()
}

// CommonCopyAction returns the label for Copy, falling back to i18n.CommonCopyAction.
func (tx Text) CommonCopyAction() string {
	if tx.CopyOverride != "" {
		return tx.CopyOverride
	}
	return defaultCommonCopyAction()
}

// CommonCopyAsMarkdown returns the label for CopyAsMarkdown, falling back to i18n.CommonCopyAsMarkdown.
func (tx Text) CommonCopyAsMarkdown() string {
	if tx.CopyAsMarkdownOverride != "" {
		return tx.CopyAsMarkdownOverride
	}
	return defaultCommonCopyAsMarkdown()
}

// CommonCopyAsPlainText returns the label for CopyAsPlainText, falling back to i18n.CommonCopyAsPlainText.
func (tx Text) CommonCopyAsPlainText() string {
	if tx.CopyAsPlainTextOverride != "" {
		return tx.CopyAsPlainTextOverride
	}
	return defaultCommonCopyAsPlainText()
}

// CommonCopyLinkAddress returns the label for CopyLinkAddress, falling back to i18n.CommonCopyLinkAddress.
func (tx Text) CommonCopyLinkAddress() string {
	if tx.CopyLinkAddressOverride != "" {
		return tx.CopyLinkAddressOverride
	}
	return defaultCommonCopyLinkAddress()
}

// CommonCutAction returns the label for Cut, falling back to i18n.CommonCutAction.
func (tx Text) CommonCutAction() string {
	if tx.CutOverride != "" {
		return tx.CutOverride
	}
	return defaultCommonCutAction()
}

// CommonOpenLinkAction returns the label for OpenLink, falling back to i18n.CommonOpenLinkAction.
func (tx Text) CommonOpenLinkAction() string {
	if tx.OpenLinkOverride != "" {
		return tx.OpenLinkOverride
	}
	return defaultCommonOpenLinkAction()
}

// CommonPasteAction returns the label for Paste, falling back to i18n.CommonPasteAction.
func (tx Text) CommonPasteAction() string {
	if tx.PasteOverride != "" {
		return tx.PasteOverride
	}
	return defaultCommonPasteAction()
}

// CommonPastePlainText returns the label for PastePlainText, falling back to i18n.CommonPastePlainText.
func (tx Text) CommonPastePlainText() string {
	if tx.PastePlainTextOverride != "" {
		return tx.PastePlainTextOverride
	}
	return defaultCommonPastePlainText()
}

// CommonSelectAllAction returns the label for SelectAll, falling back to i18n.CommonSelectAllAction.
func (tx Text) CommonSelectAllAction() string {
	if tx.SelectAllOverride != "" {
		return tx.SelectAllOverride
	}
	return defaultCommonSelectAllAction()
}

// DocumentLabel returns the label for DocumentLabel, falling back to i18n.DocumentLabel.
func (tx Text) DocumentLabel() string {
	if tx.DocumentLabelOverride != "" {
		return tx.DocumentLabelOverride
	}
	return defaultDocumentLabel()
}

// DocumentMissingImage returns the label for MissingImage, falling back to i18n.DocumentMissingImage.
func (tx Text) DocumentMissingImage() string {
	if tx.MissingImageOverride != "" {
		return tx.MissingImageOverride
	}
	return defaultDocumentMissingImage()
}

// DocumentMissingImageNamed returns the label for MissingImageNamed, falling back to i18n.DocumentMissingImageNamed.
func (tx Text) DocumentMissingImageNamed(source string) string {
	if tx.MissingImageNamedOverride != nil {
		return tx.MissingImageNamedOverride(source)
	}
	return defaultDocumentMissingImageNamed(source)
}

// EditorAddColumnRight returns the label for AddColumnRight, falling back to i18n.EditorAddColumnRight.
func (tx Text) EditorAddColumnRight() string {
	if tx.AddColumnRightOverride != "" {
		return tx.AddColumnRightOverride
	}
	return defaultEditorAddColumnRight()
}

// EditorAddRowBelow returns the label for AddRowBelow, falling back to i18n.EditorAddRowBelow.
func (tx Text) EditorAddRowBelow() string {
	if tx.AddRowBelowOverride != "" {
		return tx.AddRowBelowOverride
	}
	return defaultEditorAddRowBelow()
}

// EditorAlignCenter returns the label for AlignCenter, falling back to i18n.EditorAlignCenter.
func (tx Text) EditorAlignCenter() string {
	if tx.AlignCenterOverride != "" {
		return tx.AlignCenterOverride
	}
	return defaultEditorAlignCenter()
}

// EditorAlignCenterColumn returns the label for AlignCenterColumn, falling back to i18n.EditorAlignCenterColumn.
func (tx Text) EditorAlignCenterColumn() string {
	if tx.AlignCenterColumnOverride != "" {
		return tx.AlignCenterColumnOverride
	}
	return defaultEditorAlignCenterColumn()
}

// EditorAlignLeft returns the label for AlignLeft, falling back to i18n.EditorAlignLeft.
func (tx Text) EditorAlignLeft() string {
	if tx.AlignLeftOverride != "" {
		return tx.AlignLeftOverride
	}
	return defaultEditorAlignLeft()
}

// EditorAlignLeftColumn returns the label for AlignLeftColumn, falling back to i18n.EditorAlignLeftColumn.
func (tx Text) EditorAlignLeftColumn() string {
	if tx.AlignLeftColumnOverride != "" {
		return tx.AlignLeftColumnOverride
	}
	return defaultEditorAlignLeftColumn()
}

// EditorAlignRight returns the label for AlignRight, falling back to i18n.EditorAlignRight.
func (tx Text) EditorAlignRight() string {
	if tx.AlignRightOverride != "" {
		return tx.AlignRightOverride
	}
	return defaultEditorAlignRight()
}

// EditorAlignRightColumn returns the label for AlignRightColumn, falling back to i18n.EditorAlignRightColumn.
func (tx Text) EditorAlignRightColumn() string {
	if tx.AlignRightColumnOverride != "" {
		return tx.AlignRightColumnOverride
	}
	return defaultEditorAlignRightColumn()
}

// EditorChartAction returns the label for ChartAction, falling back to i18n.EditorChartAction.
func (tx Text) EditorChartAction() string {
	if tx.ChartActionOverride != "" {
		return tx.ChartActionOverride
	}
	return defaultEditorChartAction()
}

// EditorCircularEmbedBlocked returns the label for CircularEmbedBlocked, falling back to i18n.EditorCircularEmbedBlocked.
func (tx Text) EditorCircularEmbedBlocked(name string) string {
	if tx.CircularEmbedBlockedOverride != nil {
		return tx.CircularEmbedBlockedOverride(name)
	}
	return defaultEditorCircularEmbedBlocked(name)
}

// EditorCopyAsMarkdown returns the label for CopyAsMarkdown, falling back to i18n.EditorCopyAsMarkdown.
func (tx Text) EditorCopyAsMarkdown() string {
	if tx.CopyAsMarkdownOverride != "" {
		return tx.CopyAsMarkdownOverride
	}
	return defaultEditorCopyAsMarkdown()
}

// EditorCopyAsPlainText returns the label for CopyAsPlainText, falling back to i18n.EditorCopyAsPlainText.
func (tx Text) EditorCopyAsPlainText() string {
	if tx.CopyAsPlainTextOverride != "" {
		return tx.CopyAsPlainTextOverride
	}
	return defaultEditorCopyAsPlainText()
}

// EditorCopyBlockAction returns the label for CopyBlockAction, falling back to i18n.EditorCopyBlockAction.
func (tx Text) EditorCopyBlockAction() string {
	if tx.CopyBlockActionOverride != "" {
		return tx.CopyBlockActionOverride
	}
	return defaultEditorCopyBlockAction()
}

// EditorDeleteColumn returns the label for DeleteColumn, falling back to i18n.EditorDeleteColumn.
func (tx Text) EditorDeleteColumn() string {
	if tx.DeleteColumnOverride != "" {
		return tx.DeleteColumnOverride
	}
	return defaultEditorDeleteColumn()
}

// EditorDeleteRow returns the label for DeleteRow, falling back to i18n.EditorDeleteRow.
func (tx Text) EditorDeleteRow() string {
	if tx.DeleteRowOverride != "" {
		return tx.DeleteRowOverride
	}
	return defaultEditorDeleteRow()
}

// EditorDeleteTable returns the label for DeleteTable, falling back to i18n.EditorDeleteTable.
func (tx Text) EditorDeleteTable() string {
	if tx.DeleteTableOverride != "" {
		return tx.DeleteTableOverride
	}
	return defaultEditorDeleteTable()
}

// EditorDiagramPreviewAction returns the label for DiagramPreviewAction, falling back to i18n.EditorDiagramPreviewAction.
func (tx Text) EditorDiagramPreviewAction() string {
	if tx.DiagramPreviewActionOverride != "" {
		return tx.DiagramPreviewActionOverride
	}
	return defaultEditorDiagramPreviewAction()
}

// EditorDragBlock returns the label for DragBlock, falling back to i18n.EditorDragBlock.
func (tx Text) EditorDragBlock() string {
	if tx.DragBlockOverride != "" {
		return tx.DragBlockOverride
	}
	return defaultEditorDragBlock()
}

// EditorFormatMenu returns the label for FormatMenu, falling back to i18n.EditorFormatMenu.
func (tx Text) EditorFormatMenu() string {
	if tx.FormatMenuOverride != "" {
		return tx.FormatMenuOverride
	}
	return defaultEditorFormatMenu()
}

// EditorHeadingLevelLabel returns the label for HeadingLevelLabel, falling back to i18n.EditorHeadingLevelLabel.
func (tx Text) EditorHeadingLevelLabel(level int, heading string) string {
	if tx.HeadingLevelLabelOverride != nil {
		return tx.HeadingLevelLabelOverride(level, heading)
	}
	return defaultEditorHeadingLevelLabel(level, heading)
}

// EditorHeadingNavigation returns the label for HeadingNavigation, falling back to i18n.EditorHeadingNavigation.
func (tx Text) EditorHeadingNavigation() string {
	if tx.HeadingNavigationOverride != "" {
		return tx.HeadingNavigationOverride
	}
	return defaultEditorHeadingNavigation()
}

// EditorImageLoading returns the label for ImageLoading, falling back to i18n.EditorImageLoading.
func (tx Text) EditorImageLoading() string {
	if tx.ImageLoadingOverride != "" {
		return tx.ImageLoadingOverride
	}
	return defaultEditorImageLoading()
}

// EditorInsertColumnLeft returns the label for InsertColumnLeft, falling back to i18n.EditorInsertColumnLeft.
func (tx Text) EditorInsertColumnLeft() string {
	if tx.InsertColumnLeftOverride != "" {
		return tx.InsertColumnLeftOverride
	}
	return defaultEditorInsertColumnLeft()
}

// EditorInsertColumnRight returns the label for InsertColumnRight, falling back to i18n.EditorInsertColumnRight.
func (tx Text) EditorInsertColumnRight() string {
	if tx.InsertColumnRightOverride != "" {
		return tx.InsertColumnRightOverride
	}
	return defaultEditorInsertColumnRight()
}

// EditorInsertRowAbove returns the label for InsertRowAbove, falling back to i18n.EditorInsertRowAbove.
func (tx Text) EditorInsertRowAbove() string {
	if tx.InsertRowAboveOverride != "" {
		return tx.InsertRowAboveOverride
	}
	return defaultEditorInsertRowAbove()
}

// EditorInsertRowBelow returns the label for InsertRowBelow, falling back to i18n.EditorInsertRowBelow.
func (tx Text) EditorInsertRowBelow() string {
	if tx.InsertRowBelowOverride != "" {
		return tx.InsertRowBelowOverride
	}
	return defaultEditorInsertRowBelow()
}

// EditorLinkSuggestionClose returns the label for LinkSuggestionClose, falling back to i18n.EditorLinkSuggestionClose.
func (tx Text) EditorLinkSuggestionClose() string {
	if tx.LinkSuggestionCloseOverride != "" {
		return tx.LinkSuggestionCloseOverride
	}
	return defaultEditorLinkSuggestionClose()
}

// EditorLinkSuggestionCreate returns the label for LinkSuggestionCreate, falling back to i18n.EditorLinkSuggestionCreate.
func (tx Text) EditorLinkSuggestionCreate(title string) string {
	if tx.LinkSuggestionCreateOverride != nil {
		return tx.LinkSuggestionCreateOverride(title)
	}
	return defaultEditorLinkSuggestionCreate(title)
}

// EditorLinkSuggestionInsert returns the label for LinkSuggestionInsert, falling back to i18n.EditorLinkSuggestionInsert.
func (tx Text) EditorLinkSuggestionInsert() string {
	if tx.LinkSuggestionInsertOverride != "" {
		return tx.LinkSuggestionInsertOverride
	}
	return defaultEditorLinkSuggestionInsert()
}

// EditorLinkSuggestionLabel returns the label for LinkSuggestionLabel, falling back to i18n.EditorLinkSuggestionLabel.
func (tx Text) EditorLinkSuggestionLabel(item string) string {
	if tx.LinkSuggestionLabelOverride != nil {
		return tx.LinkSuggestionLabelOverride(item)
	}
	return defaultEditorLinkSuggestionLabel(item)
}

// EditorLinkSuggestionMove returns the label for LinkSuggestionMove, falling back to i18n.EditorLinkSuggestionMove.
func (tx Text) EditorLinkSuggestionMove() string {
	if tx.LinkSuggestionMoveOverride != "" {
		return tx.LinkSuggestionMoveOverride
	}
	return defaultEditorLinkSuggestionMove()
}

// EditorMathRenderError returns the label for MathRenderError, falling back to i18n.EditorMathRenderError.
func (tx Text) EditorMathRenderError() string {
	if tx.MathRenderErrorOverride != "" {
		return tx.MathRenderErrorOverride
	}
	return defaultEditorMathRenderError()
}

// EditorParagraphMenu returns the label for ParagraphMenu, falling back to i18n.EditorParagraphMenu.
func (tx Text) EditorParagraphMenu() string {
	if tx.ParagraphMenuOverride != "" {
		return tx.ParagraphMenuOverride
	}
	return defaultEditorParagraphMenu()
}

// EditorRailOpenSidebar returns the label for RailOpenSidebar, falling back to i18n.EditorRailOpenSidebar.
func (tx Text) EditorRailOpenSidebar() string {
	if tx.RailOpenSidebarOverride != "" {
		return tx.RailOpenSidebarOverride
	}
	return defaultEditorRailOpenSidebar()
}

// EditorRailOutlineShown returns the label for RailOutlineShown, falling back to i18n.EditorRailOutlineShown.
func (tx Text) EditorRailOutlineShown() string {
	if tx.RailOutlineShownOverride != "" {
		return tx.RailOutlineShownOverride
	}
	return defaultEditorRailOutlineShown()
}

// EditorSelectColumn returns the label for SelectColumn, falling back to i18n.EditorSelectColumn.
func (tx Text) EditorSelectColumn(index int) string {
	if tx.SelectColumnOverride != nil {
		return tx.SelectColumnOverride(index)
	}
	return defaultEditorSelectColumn(index)
}

// EditorSelectRow returns the label for SelectRow, falling back to i18n.EditorSelectRow.
func (tx Text) EditorSelectRow(index int) string {
	if tx.SelectRowOverride != nil {
		return tx.SelectRowOverride(index)
	}
	return defaultEditorSelectRow(index)
}

// EditorSourceAction returns the label for SourceAction, falling back to i18n.EditorSourceAction.
func (tx Text) EditorSourceAction() string {
	if tx.SourceActionOverride != "" {
		return tx.SourceActionOverride
	}
	return defaultEditorSourceAction()
}

// EditorTableCellAlignment returns the label for TableCellAlignment, falling back to i18n.EditorTableCellAlignment.
func (tx Text) EditorTableCellAlignment(row int, column int) string {
	if tx.TableCellAlignmentOverride != nil {
		return tx.TableCellAlignmentOverride(row, column)
	}
	return defaultEditorTableCellAlignment(row, column)
}

// EditorTableClearCells returns the label for TableClearCells, falling back to i18n.EditorTableClearCells.
func (tx Text) EditorTableClearCells() string {
	if tx.TableClearCellsOverride != "" {
		return tx.TableClearCellsOverride
	}
	return defaultEditorTableClearCells()
}

// EditorTableColumnAlignment returns the label for TableColumnAlignment, falling back to i18n.EditorTableColumnAlignment.
func (tx Text) EditorTableColumnAlignment() string {
	if tx.TableColumnAlignmentOverride != "" {
		return tx.TableColumnAlignmentOverride
	}
	return defaultEditorTableColumnAlignment()
}

// EditorTableInsertHorizontal returns the label for TableInsertHorizontal, falling back to i18n.EditorTableInsertHorizontal.
func (tx Text) EditorTableInsertHorizontal() string {
	if tx.TableInsertHorizontalOverride != "" {
		return tx.TableInsertHorizontalOverride
	}
	return defaultEditorTableInsertHorizontal()
}

// EditorTableInsertVertical returns the label for TableInsertVertical, falling back to i18n.EditorTableInsertVertical.
func (tx Text) EditorTableInsertVertical() string {
	if tx.TableInsertVerticalOverride != "" {
		return tx.TableInsertVerticalOverride
	}
	return defaultEditorTableInsertVertical()
}

// EditorTableMenu returns the label for TableMenu, falling back to i18n.EditorTableMenu.
func (tx Text) EditorTableMenu() string {
	if tx.TableMenuOverride != "" {
		return tx.TableMenuOverride
	}
	return defaultEditorTableMenu()
}

// EditorTablePreviewAction returns the label for TablePreviewAction, falling back to i18n.EditorTablePreviewAction.
func (tx Text) EditorTablePreviewAction() string {
	if tx.TablePreviewActionOverride != "" {
		return tx.TablePreviewActionOverride
	}
	return defaultEditorTablePreviewAction()
}

// EditorVimSearch returns the label for VimSearch, falling back to i18n.EditorVimSearch.
func (tx Text) EditorVimSearch() string {
	if tx.VimSearchOverride != "" {
		return tx.VimSearchOverride
	}
	return defaultEditorVimSearch()
}

// EditorWikiLinkSuggestions returns the label for WikiLinkSuggestions, falling back to i18n.EditorWikiLinkSuggestions.
func (tx Text) EditorWikiLinkSuggestions() string {
	if tx.WikiLinkSuggestionsOverride != "" {
		return tx.WikiLinkSuggestionsOverride
	}
	return defaultEditorWikiLinkSuggestions()
}

// FormatBold returns the label for FormatBold, falling back to i18n.FormatBold.
func (tx Text) FormatBold() string {
	if tx.FormatBoldOverride != "" {
		return tx.FormatBoldOverride
	}
	return defaultFormatBold()
}

// FormatHighlight returns the label for FormatHighlight, falling back to i18n.FormatHighlight.
func (tx Text) FormatHighlight() string {
	if tx.FormatHighlightOverride != "" {
		return tx.FormatHighlightOverride
	}
	return defaultFormatHighlight()
}

// FormatInlineCode returns the label for FormatInlineCode, falling back to i18n.FormatInlineCode.
func (tx Text) FormatInlineCode() string {
	if tx.FormatInlineCodeOverride != "" {
		return tx.FormatInlineCodeOverride
	}
	return defaultFormatInlineCode()
}

// FormatItalic returns the label for FormatItalic, falling back to i18n.FormatItalic.
func (tx Text) FormatItalic() string {
	if tx.FormatItalicOverride != "" {
		return tx.FormatItalicOverride
	}
	return defaultFormatItalic()
}

// FormatLink returns the label for FormatLink, falling back to i18n.FormatLink.
func (tx Text) FormatLink() string {
	if tx.FormatLinkOverride != "" {
		return tx.FormatLinkOverride
	}
	return defaultFormatLink()
}

// FormatStrike returns the label for FormatStrike, falling back to i18n.FormatStrike.
func (tx Text) FormatStrike() string {
	if tx.FormatStrikeOverride != "" {
		return tx.FormatStrikeOverride
	}
	return defaultFormatStrike()
}

// FormatUnderline returns the label for FormatUnderline, falling back to i18n.FormatUnderline.
func (tx Text) FormatUnderline() string {
	if tx.FormatUnderlineOverride != "" {
		return tx.FormatUnderlineOverride
	}
	return defaultFormatUnderline()
}

// ImagePreviewTitle returns the label for ImagePreviewTitle, falling back to i18n.ImagePreviewTitle.
func (tx Text) ImagePreviewTitle() string {
	if tx.ImagePreviewTitleOverride != "" {
		return tx.ImagePreviewTitleOverride
	}
	return defaultImagePreviewTitle()
}

// ImageTooLarge returns the label for ImageTooLarge, falling back to i18n.ImageTooLarge.
func (tx Text) ImageTooLarge() string {
	if tx.ImageTooLargeOverride != "" {
		return tx.ImageTooLargeOverride
	}
	return defaultImageTooLarge()
}

// ParagraphBody returns the label for ParagraphBody, falling back to i18n.ParagraphBody.
func (tx Text) ParagraphBody() string {
	if tx.ParagraphBodyOverride != "" {
		return tx.ParagraphBodyOverride
	}
	return defaultParagraphBody()
}

// ParagraphCodeBlock returns the label for ParagraphCodeBlock, falling back to i18n.ParagraphCodeBlock.
func (tx Text) ParagraphCodeBlock() string {
	if tx.ParagraphCodeBlockOverride != "" {
		return tx.ParagraphCodeBlockOverride
	}
	return defaultParagraphCodeBlock()
}

// ParagraphHeading1 returns the label for ParagraphHeading1, falling back to i18n.ParagraphHeading1.
func (tx Text) ParagraphHeading1() string {
	if tx.ParagraphHeading1Override != "" {
		return tx.ParagraphHeading1Override
	}
	return defaultParagraphHeading1()
}

// ParagraphHeading2 returns the label for ParagraphHeading2, falling back to i18n.ParagraphHeading2.
func (tx Text) ParagraphHeading2() string {
	if tx.ParagraphHeading2Override != "" {
		return tx.ParagraphHeading2Override
	}
	return defaultParagraphHeading2()
}

// ParagraphHeading3 returns the label for ParagraphHeading3, falling back to i18n.ParagraphHeading3.
func (tx Text) ParagraphHeading3() string {
	if tx.ParagraphHeading3Override != "" {
		return tx.ParagraphHeading3Override
	}
	return defaultParagraphHeading3()
}

// ParagraphHeading4 returns the label for ParagraphHeading4, falling back to i18n.ParagraphHeading4.
func (tx Text) ParagraphHeading4() string {
	if tx.ParagraphHeading4Override != "" {
		return tx.ParagraphHeading4Override
	}
	return defaultParagraphHeading4()
}

// ParagraphHeading5 returns the label for ParagraphHeading5, falling back to i18n.ParagraphHeading5.
func (tx Text) ParagraphHeading5() string {
	if tx.ParagraphHeading5Override != "" {
		return tx.ParagraphHeading5Override
	}
	return defaultParagraphHeading5()
}

// ParagraphHeading6 returns the label for ParagraphHeading6, falling back to i18n.ParagraphHeading6.
func (tx Text) ParagraphHeading6() string {
	if tx.ParagraphHeading6Override != "" {
		return tx.ParagraphHeading6Override
	}
	return defaultParagraphHeading6()
}

// ParagraphMathBlock returns the label for ParagraphMathBlock, falling back to i18n.ParagraphMathBlock.
func (tx Text) ParagraphMathBlock() string {
	if tx.ParagraphMathBlockOverride != "" {
		return tx.ParagraphMathBlockOverride
	}
	return defaultParagraphMathBlock()
}

// ParagraphOrderedList returns the label for ParagraphOrderedList, falling back to i18n.ParagraphOrderedList.
func (tx Text) ParagraphOrderedList() string {
	if tx.ParagraphOrderedListOverride != "" {
		return tx.ParagraphOrderedListOverride
	}
	return defaultParagraphOrderedList()
}

// ParagraphQuote returns the label for ParagraphQuote, falling back to i18n.ParagraphQuote.
func (tx Text) ParagraphQuote() string {
	if tx.ParagraphQuoteOverride != "" {
		return tx.ParagraphQuoteOverride
	}
	return defaultParagraphQuote()
}

// ParagraphRule returns the label for ParagraphRule, falling back to i18n.ParagraphRule.
func (tx Text) ParagraphRule() string {
	if tx.ParagraphRuleOverride != "" {
		return tx.ParagraphRuleOverride
	}
	return defaultParagraphRule()
}

// ParagraphTable returns the label for ParagraphTable, falling back to i18n.ParagraphTable.
func (tx Text) ParagraphTable() string {
	if tx.ParagraphTableOverride != "" {
		return tx.ParagraphTableOverride
	}
	return defaultParagraphTable()
}

// ParagraphTaskList returns the label for ParagraphTaskList, falling back to i18n.ParagraphTaskList.
func (tx Text) ParagraphTaskList() string {
	if tx.ParagraphTaskListOverride != "" {
		return tx.ParagraphTaskListOverride
	}
	return defaultParagraphTaskList()
}

// ParagraphUnorderedList returns the label for ParagraphUnorderedList, falling back to i18n.ParagraphUnorderedList.
func (tx Text) ParagraphUnorderedList() string {
	if tx.ParagraphUnorderedListOverride != "" {
		return tx.ParagraphUnorderedListOverride
	}
	return defaultParagraphUnorderedList()
}
