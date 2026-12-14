package provider

import (
	"image/color"
	"testing"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

func TestZeroTextMatchesI18nCatalog(t *testing.T) {
	tx := Text{}
	checks := []struct {
		name string
		got  string
		want string
	}{
		{"CommonCollapse", tx.CommonCollapse(), i18n.CommonCollapse()},
		{"CommonCopiedCode", tx.CommonCopiedCode(), i18n.CommonCopiedCode()},
		{"CommonCopiedImage", tx.CommonCopiedImage(), i18n.CommonCopiedImage()},
		{"CommonCopiedTable", tx.CommonCopiedTable(), i18n.CommonCopiedTable()},
		{"CommonCopiedText", tx.CommonCopiedText(), i18n.CommonCopiedText()},
		{"CommonCopyAction", tx.CommonCopyAction(), i18n.CommonCopyAction()},
		{"CommonCopyAsMarkdown", tx.CommonCopyAsMarkdown(), i18n.CommonCopyAsMarkdown()},
		{"CommonCopyAsPlainText", tx.CommonCopyAsPlainText(), i18n.CommonCopyAsPlainText()},
		{"CommonCopyLinkAddress", tx.CommonCopyLinkAddress(), i18n.CommonCopyLinkAddress()},
		{"CommonCutAction", tx.CommonCutAction(), i18n.CommonCutAction()},
		{"CommonOpenLinkAction", tx.CommonOpenLinkAction(), i18n.CommonOpenLinkAction()},
		{"CommonPasteAction", tx.CommonPasteAction(), i18n.CommonPasteAction()},
		{"CommonPastePlainText", tx.CommonPastePlainText(), i18n.CommonPastePlainText()},
		{"CommonSelectAllAction", tx.CommonSelectAllAction(), i18n.CommonSelectAllAction()},
		{"DocumentLabel", tx.DocumentLabel(), i18n.DocumentLabel()},
		{"DocumentMissingImage", tx.DocumentMissingImage(), i18n.DocumentMissingImage()},
		{"DocumentMissingImageNamed", tx.DocumentMissingImageNamed("sample"), i18n.DocumentMissingImageNamed("sample")},
		{"EditorAddColumnRight", tx.EditorAddColumnRight(), i18n.EditorAddColumnRight()},
		{"EditorAddRowBelow", tx.EditorAddRowBelow(), i18n.EditorAddRowBelow()},
		{"EditorAlignCenter", tx.EditorAlignCenter(), i18n.EditorAlignCenter()},
		{"EditorAlignCenterColumn", tx.EditorAlignCenterColumn(), i18n.EditorAlignCenterColumn()},
		{"EditorAlignLeft", tx.EditorAlignLeft(), i18n.EditorAlignLeft()},
		{"EditorAlignLeftColumn", tx.EditorAlignLeftColumn(), i18n.EditorAlignLeftColumn()},
		{"EditorAlignRight", tx.EditorAlignRight(), i18n.EditorAlignRight()},
		{"EditorAlignRightColumn", tx.EditorAlignRightColumn(), i18n.EditorAlignRightColumn()},
		{"EditorChartAction", tx.EditorChartAction(), i18n.EditorChartAction()},
		{"EditorCircularEmbedBlocked", tx.EditorCircularEmbedBlocked("sample"), i18n.EditorCircularEmbedBlocked("sample")},
		{"EditorCopyAsMarkdown", tx.EditorCopyAsMarkdown(), i18n.EditorCopyAsMarkdown()},
		{"EditorCopyAsPlainText", tx.EditorCopyAsPlainText(), i18n.EditorCopyAsPlainText()},
		{"EditorCopyBlockAction", tx.EditorCopyBlockAction(), i18n.EditorCopyBlockAction()},
		{"EditorDeleteColumn", tx.EditorDeleteColumn(), i18n.EditorDeleteColumn()},
		{"EditorDeleteRow", tx.EditorDeleteRow(), i18n.EditorDeleteRow()},
		{"EditorDeleteTable", tx.EditorDeleteTable(), i18n.EditorDeleteTable()},
		{"EditorDiagramPreviewAction", tx.EditorDiagramPreviewAction(), i18n.EditorDiagramPreviewAction()},
		{"EditorDragBlock", tx.EditorDragBlock(), i18n.EditorDragBlock()},
		{"EditorFormatMenu", tx.EditorFormatMenu(), i18n.EditorFormatMenu()},
		{"EditorHeadingLevelLabel", tx.EditorHeadingLevelLabel(2, "sample"), i18n.EditorHeadingLevelLabel(2, "sample")},
		{"EditorHeadingNavigation", tx.EditorHeadingNavigation(), i18n.EditorHeadingNavigation()},
		{"EditorImageLoading", tx.EditorImageLoading(), i18n.EditorImageLoading()},
		{"EditorInsertColumnLeft", tx.EditorInsertColumnLeft(), i18n.EditorInsertColumnLeft()},
		{"EditorInsertColumnRight", tx.EditorInsertColumnRight(), i18n.EditorInsertColumnRight()},
		{"EditorInsertRowAbove", tx.EditorInsertRowAbove(), i18n.EditorInsertRowAbove()},
		{"EditorInsertRowBelow", tx.EditorInsertRowBelow(), i18n.EditorInsertRowBelow()},
		{"EditorLinkSuggestionClose", tx.EditorLinkSuggestionClose(), i18n.EditorLinkSuggestionClose()},
		{"EditorLinkSuggestionCreate", tx.EditorLinkSuggestionCreate("sample"), i18n.EditorLinkSuggestionCreate("sample")},
		{"EditorLinkSuggestionInsert", tx.EditorLinkSuggestionInsert(), i18n.EditorLinkSuggestionInsert()},
		{"EditorLinkSuggestionLabel", tx.EditorLinkSuggestionLabel("sample"), i18n.EditorLinkSuggestionLabel("sample")},
		{"EditorLinkSuggestionMove", tx.EditorLinkSuggestionMove(), i18n.EditorLinkSuggestionMove()},
		{"EditorMathRenderError", tx.EditorMathRenderError(), i18n.EditorMathRenderError()},
		{"EditorParagraphMenu", tx.EditorParagraphMenu(), i18n.EditorParagraphMenu()},
		{"EditorRailOpenSidebar", tx.EditorRailOpenSidebar(), i18n.EditorRailOpenSidebar()},
		{"EditorRailOutlineShown", tx.EditorRailOutlineShown(), i18n.EditorRailOutlineShown()},
		{"EditorSelectColumn", tx.EditorSelectColumn(2), i18n.EditorSelectColumn(2)},
		{"EditorSelectRow", tx.EditorSelectRow(2), i18n.EditorSelectRow(2)},
		{"EditorSourceAction", tx.EditorSourceAction(), i18n.EditorSourceAction()},
		{"EditorTableCellAlignment", tx.EditorTableCellAlignment(2, 2), i18n.EditorTableCellAlignment(2, 2)},
		{"EditorTableClearCells", tx.EditorTableClearCells(), i18n.EditorTableClearCells()},
		{"EditorTableColumnAlignment", tx.EditorTableColumnAlignment(), i18n.EditorTableColumnAlignment()},
		{"EditorTableInsertHorizontal", tx.EditorTableInsertHorizontal(), i18n.EditorTableInsertHorizontal()},
		{"EditorTableInsertVertical", tx.EditorTableInsertVertical(), i18n.EditorTableInsertVertical()},
		{"EditorTableMenu", tx.EditorTableMenu(), i18n.EditorTableMenu()},
		{"EditorTablePreviewAction", tx.EditorTablePreviewAction(), i18n.EditorTablePreviewAction()},
		{"EditorVimSearch", tx.EditorVimSearch(), i18n.EditorVimSearch()},
		{"EditorWikiLinkSuggestions", tx.EditorWikiLinkSuggestions(), i18n.EditorWikiLinkSuggestions()},
		{"FormatBold", tx.FormatBold(), i18n.FormatBold()},
		{"FormatHighlight", tx.FormatHighlight(), i18n.FormatHighlight()},
		{"FormatInlineCode", tx.FormatInlineCode(), i18n.FormatInlineCode()},
		{"FormatItalic", tx.FormatItalic(), i18n.FormatItalic()},
		{"FormatLink", tx.FormatLink(), i18n.FormatLink()},
		{"FormatStrike", tx.FormatStrike(), i18n.FormatStrike()},
		{"FormatUnderline", tx.FormatUnderline(), i18n.FormatUnderline()},
		{"ImagePreviewTitle", tx.ImagePreviewTitle(), i18n.ImagePreviewTitle()},
		{"ImageTooLarge", tx.ImageTooLarge(), i18n.ImageTooLarge()},
		{"ParagraphBody", tx.ParagraphBody(), i18n.ParagraphBody()},
		{"ParagraphCodeBlock", tx.ParagraphCodeBlock(), i18n.ParagraphCodeBlock()},
		{"ParagraphHeading1", tx.ParagraphHeading1(), i18n.ParagraphHeading1()},
		{"ParagraphHeading2", tx.ParagraphHeading2(), i18n.ParagraphHeading2()},
		{"ParagraphHeading3", tx.ParagraphHeading3(), i18n.ParagraphHeading3()},
		{"ParagraphHeading4", tx.ParagraphHeading4(), i18n.ParagraphHeading4()},
		{"ParagraphHeading5", tx.ParagraphHeading5(), i18n.ParagraphHeading5()},
		{"ParagraphHeading6", tx.ParagraphHeading6(), i18n.ParagraphHeading6()},
		{"ParagraphMathBlock", tx.ParagraphMathBlock(), i18n.ParagraphMathBlock()},
		{"ParagraphOrderedList", tx.ParagraphOrderedList(), i18n.ParagraphOrderedList()},
		{"ParagraphQuote", tx.ParagraphQuote(), i18n.ParagraphQuote()},
		{"ParagraphRule", tx.ParagraphRule(), i18n.ParagraphRule()},
		{"ParagraphTable", tx.ParagraphTable(), i18n.ParagraphTable()},
		{"ParagraphTaskList", tx.ParagraphTaskList(), i18n.ParagraphTaskList()},
		{"ParagraphUnorderedList", tx.ParagraphUnorderedList(), i18n.ParagraphUnorderedList()},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("zero Text.%s = %q, want i18n %q", c.name, c.got, c.want)
		}
	}
}

func TestTextOverridesAndFallsBackPerField(t *testing.T) {
	tx := Text{CopyOverride: "Copy it", SelectRowOverride: func(i int) string { return "row" }}
	if got := tx.CommonCopyAction(); got != "Copy it" {
		t.Fatalf("Copy override = %q", got)
	}
	if got := tx.CommonCutAction(); got != i18n.CommonCutAction() {
		t.Fatalf("untouched Cut = %q, want i18n default", got)
	}
	if got := tx.EditorSelectRow(3); got != "row" {
		t.Fatalf("SelectRow override = %q", got)
	}
}

func TestZeroThemeMatchesThemePackage(t *testing.T) {
	th := Theme{}
	for _, dark := range []bool{false, true} {
		same := []struct {
			name string
			got  any
			want any
		}{
			{"Paper", th.Paper(dark), theme.Paper(dark)},
			{"Slot", th.Slot(dark), theme.Slot(dark)},
			{"SidebarIcon", th.SidebarIcon(dark), theme.SidebarIcon(dark)},
			{"SidebarIconActive", th.SidebarIconActive(dark), theme.SidebarIconActive(dark)},
			{"SidebarIconQuiet", th.SidebarIconQuiet(dark), theme.SidebarIconQuiet(dark)},
			{"SidebarText", th.SidebarText(dark), theme.SidebarText(dark)},
			{"SidebarSelected", th.SidebarSelected(dark), theme.SidebarSelected(dark)},
			{"RowSelected", th.RowSelected(dark), theme.RowSelected(dark)},
			{"CardBorder", th.CardBorder(dark), theme.CardBorder(dark)},
			{"PaperBorder", th.PaperBorder(dark), theme.PaperBorder(dark)},
			{"Divider", th.Divider(dark), theme.Divider(dark)},
		}
		for _, c := range same {
			if c.got != c.want {
				t.Errorf("dark=%v %s zero = %v, want %v", dark, c.name, c.got, c.want)
			}
		}
		if got, want := th.MutedColor(dark), theme.EditorColors(dark).Muted; got != want {
			t.Errorf("dark=%v MutedColor = %v, want %v", dark, got, want)
		}
		if got, want := th.MarkdownColors(dark), theme.MarkdownColors(dark); got.Heading != want.Heading || got.Body != want.Body || got.InlineCodeBackground != want.InlineCodeBackground || got.TableRule != want.TableRule || got.TableControlBackground != want.TableControlBackground {
			t.Errorf("dark=%v MarkdownColors = %+v, want %+v", dark, got, want)
		}
		link, hover := th.LinkColors(theme.From(theme.Presets[0].Color, dark).Accent, dark)
		wantPal := theme.From(theme.From(theme.Presets[0].Color, dark).Accent, dark)
		if link != wantPal.Link || hover != wantPal.LinkHover {
			t.Errorf("dark=%v links = %v/%v, want %v/%v", dark, link, hover, wantPal.Link, wantPal.LinkHover)
		}
	}
	if th.CardRadiusValue() != theme.CardRadius || th.CardBorderWidthValue() != theme.CardBorderWidth {
		t.Fatalf("zero card metrics = %v/%v", th.CardRadiusValue(), th.CardBorderWidthValue())
	}
	if th.FloatPanelInset() != theme.FloatPanelInset {
		t.Fatalf("zero FloatPanelInset = %v", th.FloatPanelInset())
	}
	if th.WindowInset() != theme.FrameInsets().EdgeInset()+theme.CanvasInset {
		t.Fatalf("zero WindowInset = %v", th.WindowInset())
	}
}

func TestThemeOverridesColorsAndMetrics(t *testing.T) {
	green := color.RGBA{R: 0, G: 200, B: 0, A: 255}
	th := Theme{PaperOverride: green, CardRadius: 3, BorderWidth: 2}
	if got := th.Paper(false); got.R != 0 || got.G != 200 || got.B != 0 {
		t.Fatalf("Paper override = %+v", got)
	}
	if th.CardRadiusValue() != 3 || th.CardBorderWidthValue() != 2 {
		t.Fatalf("metric overrides = %v/%v", th.CardRadiusValue(), th.CardBorderWidthValue())
	}
}
