package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/config"
	workspaceui "github.com/wheregrassdreams/tarn/internal/shell/panes/workspace"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/workspace"
	"runtime"
)

// pageSurface decides the page area once per frame. The shell reads it to
// dress the page and hands the same value to the canvas, which switches on it;
// no other code may choose a card from home.visible, root or the image
// document. The overview is the only cardless kind, and it needs a vault to
// land on. An image document is content, not an overview: while one is showing
// the page stays an editor page even when a collection click has just set
// home.visible, which is the state that used to leave the viewer full-bleed on
// the home canvas.
func (a *App) pageSurface(session *windowSession) shellui.PageSurface {
	if a == nil {
		return shellui.PageSurface{}
	}
	page := shellui.PageSurface{Flat: a.panelState.flat}
	if session == nil && a.root != "" && a.home.visible && !a.imageDocumentOpen() {
		page.Kind = shellui.PageHome
	}
	return page
}

// renderWorkspace projects the workspace into a window. The first window
// follows the shared session (focus and split gestures included); a second
// window renders the tab its session shows and keeps pane clicks to itself, so
// it never moves the source window's focus.
func (a *App) renderWorkspace(session *windowSession) {
	if a.workspaceRev == nil {
		a.renderWorkspaceNow(session)
		return
	}
	ui.Dynamic(func() {
		a.workspaceRev.Get()
		if a.workspace.host == nil || a.workspace.session == nil {
			return
		}
		// The revision is the only thing this scope follows. What the panes
		// read while they build -- the editor's scroll offset, a block's
		// animated value, a pane's measured size -- must not remake the
		// workspace: the retained pane paints and lays itself out again, and
		// a scroll that remade every pane would drop frames under the hand.
		ui.Untrack(func() struct{} {
			a.renderWorkspaceNow(session)
			return struct{}{}
		})
	})
}

func (a *App) renderWorkspaceNow(session *windowSession) {
	if session == nil {
		a.workspace.host.RenderSession(a.workspace.session, a.workspace.state,
			func(pane workspace.PaneID) { a.workspace.activePane = pane },
			func(state workspace.State) { a.workspace.state = state; a.invalidate() },
		)
		return
	}
	state := a.workspace.state
	if session.Tab != "" {
		state.ActiveTab = session.Tab
	}
	a.workspace.host.Render(state, func(action workspaceui.Action) {
		switch action.Kind {
		case workspaceui.FocusPane:
			session.Pane = action.PaneID
		case workspaceui.SplitRatioChanged:
			if a.workspace.session != nil {
				if err := a.workspace.session.SetSplitRatio(action.TabID, action.SplitPath, action.Ratio); err == nil {
					a.workspace.state = a.workspace.session.Snapshot()
				}
			}
		}
	})
}

// renderEditorCanvas draws the canvas content of the window being drawn. pane is
// the content pane the shell laid the canvas out in; the home grid takes its
// width from it so it never has to guess a width of its own.
func (a *App) renderEditorCanvas(pane ui.Rect, page shellui.PageSurface, session *windowSession) {
	a.panelState.drawnPage = page
	// The page value is the only answer to "overview or editor?" on this
	// frame. The overview is drawn when that value says home; it is not
	// re-decided here from home.visible and root, which is how the chrome and
	// the content drifted apart before.
	if page.Kind == shellui.PageHome {
		a.renderCollectionHome(pane)
		return
	}
	// An image tab draws the viewer itself, header included, in whichever
	// window shows it. The focused-pane viewer belongs to the first window
	// only, which imageDocumentOpen already accounts for.
	if a.imageDocumentOpen() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(editorHeaderH), s.NoShrink(true)).Children(func() {
				a.renderEditorHeader(page.Flat)
			})
			a.renderWorkspace(session)
		})
		return
	}
	a.configureEditorTopInset()
	if !page.Flat {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(editorHeaderH), s.NoShrink(true)).Children(func() {
				a.renderEditorHeader(false)
			})
			a.renderWorkspace(session)
		})
		return
	}
	// Flat mode keeps the same page header as the card: the strip is tabs
	// only, and the header floats over the page in both layouts.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(editorHeaderH), s.NoShrink(true)).Children(func() {
			a.renderEditorHeader(true)
		})
		a.renderWorkspace(session)
	})
}

// editorEdge blurs the page's top where it is cut: the material keeps its own
// pixels and only loses its focus, which is what the paper under the floating
// header asks for. The band is the eye-tuned graded blur, not a mask, so the
// page's scrollbar is kept by what the strip leaves out rather than by a
// unioned keep-out mask.
func (a *App) editorEdge(page ui.Rect, scrollY float32) {
	if _, ok := a.editorScrollEdge(scrollY); !ok {
		a.panelState.editorEdgeValid = false
		return
	}
	a.panelState.editorEdgePage, a.panelState.editorEdgeScroll, a.panelState.editorEdgeValid = page, scrollY, true
}

// editorScrollEdge is the page's cut-edge treatment, or false when the setting
// keeps it off. It is split out so a render of the page's edge and the editor
// use one config, not two.
func (a *App) editorScrollEdge(scrollY float32) (edgefade.ScrollEdge, bool) {
	if a == nil || !a.headerFadeEnabled() {
		return edgefade.ScrollEdge{}, false
	}
	return edgefade.ScrollEdge{
		Edges:     edgefade.Edges{Top: true},
		Treatment: edgefade.Blur,
		Reach:     edgefade.FadeReach,
		Header:    editorHeaderH,
		ScrollY:   scrollY,
		// The page paints its own scrollbar inside the strip's box, so the
		// strip stops short of the bar's right-edge band.
		KeepOut: edgefade.BarKeepOut,
		Cache:   &a.panelState.headerFadeCache,
		// The page's edge is the outermost layer of the document, so it is
		// painted in the overlay stack above the blocks' chrome; its clip
		// keeps the card's rounded top corners at the page's own radius.
		Radius: appearance.ConcentricRadius(appearance.CardRadius, appearance.CardBorderWidth),
	}, true
}

func (a *App) headerFadeEnabled() bool {
	if a == nil || a.features.settings == nil {
		return false
	}
	return a.features.settings.Runtime().Appearance.HeaderFade
}

func (a *App) editorSurfaceTint() s.Color {
	// The flat editor surface is its own layer above the window material. Its
	// treatment stays fixed; WindowOpacity belongs to the window backdrop.
	c := ui.Current()
	return shellui.WindowBackground(c.Theme().Dark)
}

// editorFontFamily is the face the document is set in. The user's choice, when
// one is saved, leads the list because the app can register that family
// itself; the platform chain behind it still catches the glyphs the chosen
// face lacks. Each platform gets the family its system draws Chinese in well;
// the comma list is a fallback chain, so a machine without the first family
// still lands on something sane.
//
// The system default on Windows is Segoe UI, whose Chinese falls through to
// Microsoft YaHei with Latin metrics that read heavy next to it. Noto Sans SC
// (思源黑体) keeps the Latin and Han shapes on one skeleton and ships in the
// weights the heading scale asks for.
func editorFontFamily(font config.Font) string {
	if family := font.Document.Family; family != "" {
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
// cells. The user's choice leads when one is saved; the platform lists are the
// terminals developers already have open.
func editorMonoFamily(font config.Font) string {
	if family := font.Code.Family; family != "" {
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

// canvasLeft follows the card as the context panel opens and closes, while
// reserving the traffic-light inset when the panel is folded.
func (a *App) canvasLeft() float32 {
	c := ui.Current()
	if a == nil || a.panelState.flat {
		return 0
	}
	left := float32(canvasPadding)
	if c == nil {
		return left
	}
	state := a.sidebarState(nil)
	openness := state.Reveal / max(state.Width, 1)
	if openness > 1 {
		openness = 1
	}
	if openness < 0 {
		openness = 0
	}
	if extra := c.TitleBar().Get().Left - 56; extra > 0 {
		left += extra * (1 - openness)
	}
	return left
}
