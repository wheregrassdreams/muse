package viewer

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/viewport"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/controlrow"
)

// Render draws the full-window preview and emits typed actions for gestures,
// commands and selection. It keeps no state: the transform, the press and the
// selection are read from m and written back by the caller applying actions.
//
// v1 replaced the immediate InputEvent switch with the element's own handlers:
// keys, the wheel, pinches, and the pointer's press, move and release. The
// local gesture values they share are captured when the view is made, as the
// per-frame build shared them before, and the window size is a binding so a
// retained host re-lays the overlay out when the window resizes.
// windowTheme is the theme the view is made in. The viewer styles its card
// and its controls from it as it builds: a theme switch rebuilds the host,
// which asks again, so the read is once on purpose here.
func windowTheme() *ui.Theme {
	return ui.Untrack(func() *ui.Theme { return ui.Current().Theme() })
}

func Render(m Model, dispatch func(Action)) {
	c := ui.Current()
	if c == nil || !m.Open {
		return
	}
	emit := func(action Action) {
		if dispatch != nil {
			dispatch(action)
		}
	}
	policy := m.policy()
	key := m.key()
	scrim := m.scrim()
	layer := m.textLayer()
	size := c.Size()

	ui.Dynamic(func() {
		winW, winH := size.Get().Width, size.Get().Height
		if winW <= 0 || winH <= 0 {
			winW, winH = 1200, 800
		}
		frame := m.Frame(winW, winH)

		// The local gesture mirrors the caller's state so a release in the same
		// frame as its press still sees where it began.
		gesture := viewport.Transform{Dragging: m.Dragging, DragX: m.DragX, DragY: m.DragY}
		pressX, pressY, pressOnContent := m.PressX, m.PressY, m.PressOnContent
		selecting := m.Selection.Dragging
		// selection mirrors the caller's, which the actions change after the
		// view is made: the menu copied what the caller had at build time
		// before, which made a drag and then Copy lose the drag.
		selection := m.Selection

		ui.Overlay(func() {
			root := ui.Box().Key(key).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(scrim)).Focusable().AutoFocus().
				ContextMenu(func(menu *ui.Menu) {
					menu.Item(i18n.CommonCopyAction()).OnClick(func() {
						if layer != nil && layer.Copy(selection) {
							return
						}
						emit(Action{Kind: Copy, Source: m.Source})
					})
				}).
				OnKey(func(ev ui.KeyEvent) bool {
					if ev.Key == ui.KeyEscape {
						emit(Action{Kind: Close})
						return true
					}
					if policy.Keyboard {
						switch ev.Key {
						case ui.KeyEqual:
							emit(Action{Kind: ZoomBy, Scale: controlrow.ZoomStep})
						case ui.KeyMinus:
							emit(Action{Kind: ZoomBy, Scale: 1 / controlrow.ZoomStep})
						case ui.Key0:
							emit(Action{Kind: ResetView})
						case ui.KeyLeft:
							emit(Action{Kind: PanBy, DX: -40})
						case ui.KeyRight:
							emit(Action{Kind: PanBy, DX: 40})
						case ui.KeyUp:
							emit(Action{Kind: PanBy, DY: -40})
						case ui.KeyDown:
							emit(Action{Kind: PanBy, DY: 40})
						}
					}
					return true
				}).
				OnKeyUp(func(ev ui.KeyEvent) bool { return true }).
				OnScroll(func(ev ui.ScrollEvent) bool {
					if policy.Wheel == WheelModifierZooms {
						if ev.Mods&(ui.Ctrl|ui.Super) != 0 && ev.DY != 0 {
							emit(Action{Kind: ZoomBy, Scale: viewport.ScrollZoom(ev.DY), PointerX: ev.X, PointerY: ev.Y, AtPointer: true})
						} else if ev.DX != 0 || ev.DY != 0 {
							emit(Action{Kind: PanBy, DX: -ev.DX, DY: -ev.DY})
						}
						return true
					}
					if ev.Precise {
						emit(Action{Kind: PanBy, DX: -ev.DX, DY: -ev.DY})
					} else if ev.DY != 0 {
						emit(Action{Kind: ZoomBy, Scale: viewport.ScrollZoom(ev.DY), PointerX: ev.X, PointerY: ev.Y, AtPointer: true})
					}
					return true
				}).
				OnPinch(func(ev ui.Pinch) {
					if ev.Scale > 0 {
						emit(Action{Kind: ZoomBy, Scale: ev.Scale, PointerX: ev.X, PointerY: ev.Y, AtPointer: true})
					}
				}).
				OnPointer(func(ev ui.PointerEvent) {
					switch ev.Kind {
					case ui.PointerPress:
						if ev.Button != 0 {
							return
						}
						if m.ChromeHit(ev.X, ev.Y, winW) {
							return
						}
						if policy.DoubleClickReset && ev.Clicks >= 2 {
							emit(Action{Kind: ResetView})
							return
						}
						inContent := m.HitRect(winW, winH).Contains(ui.Point{X: ev.X, Y: ev.Y})
						if inContent && layer != nil && len(layer.Runs) > 0 {
							cx, cy := frame.ContentPoint(ev.X, ev.Y)
							caret := layer.CaretAt(cx, cy)
							selecting = true
							pressX, pressY, pressOnContent = ev.X, ev.Y, true
							act := Action{
								Kind: SelectBegin, PointerX: ev.X, PointerY: ev.Y,
								Caret: caret, HasCaret: true,
							}
							selection.Apply(act)
							emit(act)
							return
						}
						emit(Action{Kind: BeginDrag, PointerX: ev.X, PointerY: ev.Y, OnContent: inContent})
						gesture.BeginDrag(ev.X, ev.Y)
						pressX, pressY, pressOnContent = ev.X, ev.Y, inContent
					case ui.PointerMove:
						if ev.Button != 0 {
							return
						}
						if selecting {
							if layer != nil {
								cx, cy := frame.ContentPoint(ev.X, ev.Y)
								act := Action{Kind: SelectTo, Caret: layer.CaretAt(cx, cy), HasCaret: true}
								selection.Apply(act)
								emit(act)
							}
							return
						}
						if dx, dy, ok := gesture.DragTo(ev.X, ev.Y); ok {
							emit(Action{Kind: PanBy, DX: dx, DY: dy})
							emit(Action{Kind: BeginDrag, PointerX: ev.X, PointerY: ev.Y})
						}
					case ui.PointerRelease:
						if selecting {
							selecting = false
							selection.Apply(Action{Kind: SelectEnd})
							emit(Action{Kind: SelectEnd})
							return
						}
						if gesture.Dragging {
							emit(Action{Kind: EndDrag})
							gesture.EndDrag()
							if !policy.KeepOpenOnBackdrop &&
								!m.ChromeHit(ev.X, ev.Y, winW) &&
								DismissesOnClick(ev, pressX, pressY, pressOnContent, policy.Band, policy.DismissSlop) {
								emit(Action{Kind: Close})
							}
						}
					case ui.PointerCancel:
						// A press the system took ends the gesture without
						// dismissing the preview, as the old Canceled did.
						if selecting {
							selecting = false
							selection.Apply(Action{Kind: SelectEnd})
							emit(Action{Kind: SelectEnd})
						} else if gesture.Dragging {
							emit(Action{Kind: EndDrag})
							gesture.EndDrag()
						}
					}
				})
			root.Children(func() {
				renderCanvas(m, selection, key, frame, emit)
				renderToolbar(m, key, winW, emit)
			})
		})
	})
}

// renderCanvas draws, bottom to top: the opaque plate, the content, the text
// selection, and the overflow fades. The chrome is drawn after them.
func renderCanvas(m Model, selection Selection, key string, frame Frame, emit func(Action)) {
	canvasBox := func() ui.Element {
		return ui.Box().Style(s.Position(s.Absolute), s.Left(frame.Canvas.X), s.Top(frame.Canvas.Y), s.Width(frame.Canvas.W), s.Height(frame.Canvas.H)).IgnoreInput(true)
	}

	if m.Content != nil && !m.policy().NoFit && frame.Rect.W > 0 && frame.Rect.H > 0 {
		if base := m.BaseScale(frame.Canvas.W, frame.Canvas.H); base > 0 && m.BaseZoom != base {
			emit(Action{Kind: SetBaseZoom, Scale: base})
		}
	}

	if rect, plate, ok := m.PlateRect(frame.Canvas.W, frame.Canvas.H); ok {
		radius := plate.Radius
		if radius <= 0 {
			radius = theme.CardRadius
		}
		clip := canvasBox().Key(key + "-plate-clip").Style(s.Overflow(s.Clip))
		clip.Children(func() {
			el := ui.Box().Key(key+"-plate").Style(s.Position(s.Absolute), s.Left(rect.X), s.Top(rect.Y), s.Width(rect.W), s.Height(rect.H), s.Radius(radius)).IgnoreInput(true)
			theme.DressCard(el, windowTheme().Dark)
		})
	}

	if m.Content != nil {
		canvasBox().Key(key + "-content").Draw(func(p *ui.Painter, r ui.Rect) {
			drawn := frame
			drawn.Painter = p
			drawn.Theme = p.Theme()
			p.Clip(frame.Canvas, 0, func() {
				m.Content.Draw(drawn)
			})
		})
	} else {
		status := m.Status
		if status == "" && m.Loading {
			status = i18n.ImageLoading()
		}
		if status != "" {
			ui.Text(status).Key(key+"-status").Style(s.Position(s.Absolute), s.Left(frame.Canvas.X), s.Width(frame.Canvas.W), s.Top(frame.Canvas.Y+frame.Canvas.H/2-12), s.TextColor(s.RGB(255, 255, 255)), s.TextAlign(s.Center))
		}
	}

	if layer := m.textLayer(); layer != nil && !selection.Empty() {
		canvasBox().Key(key + "-selection").Draw(func(p *ui.Painter, r ui.Rect) {
			sel := s.Palette.Selection
			if sel == s.Transparent {
				sel = s.RGBA(0, 0, 0, 0.22)
			}
			p.Clip(frame.Canvas, 0, func() {
				for _, highlight := range layer.HighlightRects(selection) {
					p.Fill(frame.WindowRect(highlight), sel, 2)
				}
			})
		})
	}

	if m.policy().Fades && m.Content != nil && frame.Rect.W > 0 && frame.Rect.H > 0 {
		if edges := frame.OverflowEdges(); edges != (edgefade.Edges{}) {
			canvasBox().Key(key + "-fade").Children(func() {
				edgefade.Show(ui.Rect{}, edgefade.Fade{
					Edges: edges,
					Reach: 26,
					Tint:  m.scrim(),
				})
			})
		}
	}
}

// renderToolbar draws the title at the top-left and the command cluster at the
// top-right, on the viewer's chrome band. width is the window's, so the title
// can stop short of the controls instead of running under them.
func renderToolbar(m Model, key string, width float32, emit func(Action)) {
	if m.Title != "" {
		titleWidth := m.TitleWidth(width)
		ui.Column().Key(key+"-title").Style(s.Position(s.Absolute), s.Top(theme.ChromeInset), s.Left(theme.ChromeInset), s.Width(titleWidth), s.Gap(1)).Children(func() {
			ui.Text(m.Title).Style(s.SingleLine(true), s.Ellipsis("…"), s.FontSize(13.5), s.FontWeight(500), s.TextColor(s.RGB(255, 255, 255))).Label(m.Title).Tooltip(m.TitleTooltip)
			if m.Subtitle != "" && titleWidth >= folderRoom {
				ui.Text(m.Subtitle).Key(key+"-folder").Style(s.SingleLine(true), s.Ellipsis("…"), s.FontSize(11), s.TextColor(theme.SectionLabel(true)))
			}
		})
	}

	// The backdrop is near-black in every appearance, so the row is built under
	// the dark theme even when the window is light.
	controls := *windowTheme()
	controls.Dark = true
	ui.Themed(&controls).Style(s.Background(s.Transparent), s.Position(s.Absolute), s.Top(controlTop), s.Right(theme.ChromeInset), s.Width(m.ControlWidth()), s.Height(controlrow.Size)).
		Children(func() {
			row := func() {
				controlrow.Render(controlrow.Model{
					Key:     key + "-controls",
					Zoom:    m.Zoom,
					Base:    m.BaseZoom,
					MinZoom: m.Policy.MinZoom, MaxZoom: m.Policy.MaxZoom,
					Trailing: &controlrow.Trailing{
						Key: key + "-close", Label: m.closeLabel(), Icon: icons.CloseMark(),
						Run: func() { emit(Action{Kind: Close}) },
					},
					OnZoom:  func(scale float32) { emit(Action{Kind: ZoomBy, Scale: scale}) },
					OnReset: func() { emit(Action{Kind: ResetView}) },
				})
			}
			if m.Secondary == nil {
				row()
				return
			}
			ui.Row().Style(s.Height(controlrow.Size), s.Gap(controlrow.Gap), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(controlrow.Width(true)), s.Height(controlrow.Size)).Children(row)
				controlrow.Button(controlrow.ButtonModel{
					Key: m.Secondary.Key, Label: m.Secondary.Label, Icon: m.Secondary.Icon,
					Enabled: true, Run: m.Secondary.Run,
				})
			})
		})
}

const folderRoom float32 = 120

// textLayer is the content's selectable runs, if any.
func (m Model) textLayer() *TextLayer {
	if m.Content == nil {
		return nil
	}
	return m.Content.Selectable()
}

func (m Model) closeLabel() string {
	if m.CloseLabel != "" {
		return m.CloseLabel
	}
	return i18n.ImageClosePreview()
}
