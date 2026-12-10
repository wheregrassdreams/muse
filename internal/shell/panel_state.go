package shell

import (
	"github.com/egoist/mygo/ui"

	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	edgefade "github.com/wheregrassdreams/tarn/internal/ui/edgefade"
)

// panelState is the context panel and page-layout state: which surface the
// sidebar shows, how wide it slides, and the pane and page the last frame
// laid out. Grouping it keeps the App's panel bookkeeping in one place.
type panelState struct {
	// flat 是"Anytype 那种扁平"：编辑器不再是一张浮起的卡片，没有描边、
	// 没有圆角、没有投影，和窗口同色，页面直接铺满。关掉就是现在的卡片。
	flat       bool
	flatForced bool
	// tabsInside keeps the tab strip on the editor surface. When false the
	// strip is a separate chrome bar above the editor.
	tabsInside bool
	tabsForced bool

	// headerFade 让扁平风格下的头部浮在文档上：页面滚到它下面时模糊、
	// 淡出，而不是被头部的边缘切断（见 edgefade/blur.go）。关掉就
	// 退回一块不透明的头部底色。
	// The component cache retains its shader resources for this window lifetime.
	headerFadeCache edgefade.FadeCache
	themeApplied    int

	// context panel
	panel      shellui.Surface
	panelOpen  bool
	panelWidth float32
	// panelW is the animated width the last frame drew, 0 when collapsed.
	// The canvas reads it instead of panelOpen so it moves with the slide
	// instead of jumping at the ends.
	panelW float32
	// paneRect is the content pane the last first-window frame laid its canvas
	// out in. The shell measures it; nothing derives a canvas from the window.
	paneRect ui.Rect
	// drawnPage is the page surface the canvas actually drew in the last
	// frame: the value the shell handed down, not a second decision. Layout
	// tests read it to prove the chrome and the content saw one value.
	drawnPage shellui.PageSurface
	// overlayPane is the same pane as the overlay pass saw it. A floating
	// preview anchored to a note that has just been replaced by the overview
	// is placed against it, not against the editor's old insets.
	overlayPane ui.Rect
	// panelFitted records that the sidebar took its opening width from the
	// window's first frame; a later resize leaves the user's width alone.
	panelFitted bool
	// treeRevealedFor is the vault-relative note the sidebar tree last opened
	// its folders for.
	treeRevealedFor string
	// panelPrevTarget 是上一帧的宽度目标，用来识别「开着切换模块」。
	panelPrevTarget float32
	// panelDrag 累计一次边缘拖动，拖动期间面板宽度逐帧跟手；
	// panelNarrow 记录这次拖动已经越过了收起的阈值。
	// After edge-triggered opening, resize waits for the held pointer to
	// catch the final handle position rather than following its initial delta.
	panelDrag   float32
	panelNarrow bool
}
