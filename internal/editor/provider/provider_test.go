package provider

import (
	"image/color"
	"testing"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

func TestZeroTextUsesSelfContainedDefaults(t *testing.T) {
	tx := Text{}
	checks := []struct {
		name string
		got  string
		want string
	}{
		{"CommonCollapse", tx.CommonCollapse(), "收起"},
		{"CommonCopiedCode", tx.CommonCopiedCode(), "已复制代码"},
		{"CommonCopiedImage", tx.CommonCopiedImage(), "已复制图片"},
		{"CommonCopiedTable", tx.CommonCopiedTable(), "已复制表格"},
		{"CommonCopiedText", tx.CommonCopiedText(), "已复制"},
		{"CommonCopyAction", tx.CommonCopyAction(), "复制"},
		{"CommonCopyAsMarkdown", tx.CommonCopyAsMarkdown(), "复制为 Markdown"},
		{"CommonCopyAsPlainText", tx.CommonCopyAsPlainText(), "复制为纯文本"},
		{"CommonCopyLinkAddress", tx.CommonCopyLinkAddress(), "复制链接地址"},
		{"CommonCutAction", tx.CommonCutAction(), "剪切"},
		{"CommonOpenLinkAction", tx.CommonOpenLinkAction(), "打开链接"},
		{"CommonPasteAction", tx.CommonPasteAction(), "粘贴"},
		{"CommonPastePlainText", tx.CommonPastePlainText(), "粘贴为纯文本"},
		{"CommonSelectAllAction", tx.CommonSelectAllAction(), "全选"},
		{"DocumentLabel", tx.DocumentLabel(), "文档"},
		{"DocumentMissingImage", tx.DocumentMissingImage(), "找不到图片。"},
		{"DocumentMissingImageNamed", tx.DocumentMissingImageNamed("sample"), "找不到“sample”。"},
		{"EditorCircularEmbedBlocked", tx.EditorCircularEmbedBlocked("sample"), "循环嵌入已阻止：sample"},
		{"EditorHeadingLevelLabel", tx.EditorHeadingLevelLabel(2, "Title"), "H2 · Title"},
		{"EditorLinkSuggestionCreate", tx.EditorLinkSuggestionCreate("Title"), "新建“Title”"},
		{"EditorLinkSuggestionLabel", tx.EditorLinkSuggestionLabel("Title"), "链接建议：Title"},
		{"EditorParagraphMenu", tx.EditorParagraphMenu(), "段落"},
		{"EditorSelectColumn", tx.EditorSelectColumn(2), "选择第 2 列"},
		{"EditorSelectRow", tx.EditorSelectRow(2), "选择第 2 行"},
		{"EditorSourceAction", tx.EditorSourceAction(), "源码"},
		{"EditorTableCellAlignment", tx.EditorTableCellAlignment(2, 3), "第 2 行第 3 列对齐"},
		{"EditorWikiLinkSuggestions", tx.EditorWikiLinkSuggestions(), "笔记链接建议"},
		{"FormatBold", tx.FormatBold(), "加粗"},
		{"ImagePreviewTitle", tx.ImagePreviewTitle(), "图片预览"},
		{"ParagraphBody", tx.ParagraphBody(), "正文"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("zero Text.%s = %q, want %q", c.name, c.got, c.want)
		}
	}
}

func TestTextOverridesAndFallsBackPerField(t *testing.T) {
	tx := Text{CopyOverride: "Copy it", SelectRowOverride: func(i int) string { return "row" }}
	if got := tx.CommonCopyAction(); got != "Copy it" {
		t.Fatalf("Copy override = %q", got)
	}
	if got := tx.CommonCutAction(); got != "剪切" {
		t.Fatalf("untouched Cut = %q, want built-in default", got)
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
