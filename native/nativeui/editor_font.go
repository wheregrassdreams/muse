package nativeui

import "runtime"

// editorFontFamily is the face the document is set in. Each platform gets the
// family its system draws Chinese in well; the comma list is a fallback chain,
// so a machine without the first family still lands on something sane.
//
// The system default on Windows is Segoe UI, whose Chinese falls through to
// Microsoft YaHei with Latin metrics that read heavy next to it. Noto Sans SC
// (思源黑体) keeps the Latin and Han shapes on one skeleton and ships in the
// weights the heading scale asks for.
func editorFontFamily() string {
	switch runtime.GOOS {
	case "darwin":
		return "PingFang SC, Noto Sans SC, Helvetica Neue, sans-serif"
	case "windows":
		return "OPPO Sans, Noto Sans SC, Microsoft YaHei UI, Segoe UI, sans-serif"
	default:
		return "Noto Sans CJK SC, Source Han Sans SC, Noto Sans SC, sans-serif"
	}
}

// editorMonoFamily is the face for code, inline code and tables' monospaced
// cells. The platform lists are the terminals developers already have open.
func editorMonoFamily() string {
	switch runtime.GOOS {
	case "darwin":
		return "SF Mono, Menlo, JetBrains Mono, monospace"
	case "windows":
		return "Cascadia Mono, JetBrains Mono, Consolas, monospace"
	default:
		return "JetBrains Mono, Cascadia Mono, DejaVu Sans Mono, monospace"
	}
}
