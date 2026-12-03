package nativeui

import (
	"runtime"

	"muse/fontlab"
)

// editorFontFamily is the face the document is set in. The lab's choice, when
// one is running, leads the list because the app registered that family itself;
// the platform chain behind it still catches the glyphs the chosen face lacks.
// Each platform gets the family its system draws Chinese in well; the comma list
// is a fallback chain, so a machine without the first family still lands on
// something sane.
//
// The system default on Windows is Segoe UI, whose Chinese falls through to
// Microsoft YaHei with Latin metrics that read heavy next to it. Noto Sans SC
// (思源黑体) keeps the Latin and Han shapes on one skeleton and ships in the
// weights the heading scale asks for.
func editorFontFamily() string {
	if family := fontlab.DocumentFamily(); family != "" {
		return family + ", " + platformEditorFontFamily()
	}
	return platformEditorFontFamily()
}

func platformEditorFontFamily() string {
	switch runtime.GOOS {
	case "darwin":
		return "HarmonyOS Sans SC, PingFang SC, Noto Sans SC, Helvetica Neue, sans-serif"
	case "windows":
		return "HarmonyOS Sans SC, Noto Sans SC, Microsoft YaHei UI, Segoe UI, sans-serif"
	default:
		return "HarmonyOS Sans SC, Noto Sans CJK SC, Source Han Sans SC, sans-serif"
	}
}

// editorMonoFamily is the face for code, inline code and tables' monospaced
// cells. The lab's choice leads when it has one; the platform lists are the
// terminals developers already have open.
func editorMonoFamily() string {
	if family := fontlab.CodeFamily(); family != "" {
		return family + ", " + platformEditorMonoFamily()
	}
	return platformEditorMonoFamily()
}

func platformEditorMonoFamily() string {
	switch runtime.GOOS {
	case "darwin":
		return "SF Mono, Menlo, JetBrains Mono, monospace"
	case "windows":
		return "Cascadia Mono, JetBrains Mono, Consolas, monospace"
	default:
		return "JetBrains Mono, Cascadia Mono, DejaVu Sans Mono, monospace"
	}
}
