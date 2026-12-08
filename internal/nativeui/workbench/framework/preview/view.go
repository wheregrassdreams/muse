package preview

import (
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/controlrow"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/viewport"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/overflowfade"
	"github.com/wheregrassdreams/tarn/internal/theme"
)

// Render draws the full-window preview and emits typed actions for gestures,
// commands and selection. It keeps no state: the transform, the press and the
// selection are read from m and written back by the caller applying actions.
func Render(c *ui.Context, m Model, dispatch func(Action)) {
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

	winW, winH := c.Size()
	if winW <= 0 || winH <= 0 {
		winW, winH = 1200, 800
	}
	frame := m.Frame(winW, winH)

	// The local gesture mirrors the caller's state so a release in the same
	// frame as its press still sees where it began.
	gesture := viewport.Transform{Dragging: m.Dragging, DragX: m.DragX, DragY: m.DragY}
	pressX, pressY, pressOnContent := m.PressX, m.PressY, m.PressOnContent
	selecting := m.Selection.Dragging

	ui.Overlay(c, func() {
		root := ui.Box(c).Key(key).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Background(scrim).Focusable().Focus().
			ContextMenu(func(menu *ui.Menu) {
				if menu.Item(i18n.CommonCopyAction()).Chosen() {
					if layer != nil && layer.Copy(c, m.Selection) {
						return
					}
					emit(Action{Kind: Copy, Source: m.Source})
				}
			}).HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputKeyDown:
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
			case ui.InputKeyUp, ui.InputText, ui.InputCompose, ui.InputCommand:
				return true
			case ui.InputScroll:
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
			case ui.InputZoom:
				if ev.Scale > 0 {
					emit(Action{Kind: ZoomBy, Scale: ev.Scale, PointerX: ev.X, PointerY: ev.Y, AtPointer: true})
				}
				return true
			case ui.InputPointerDown:
				if ev.Button != 0 {
					return false
				}
				if m.ChromeHit(ev.X, ev.Y, winW) {
					return false
				}
				if policy.DoubleClickReset && ev.Clicks >= 2 {
					emit(Action{Kind: ResetView})
					return true
				}
				inContent := m.HitRect(winW, winH).Contains(ev.X, ev.Y)
				if inContent && layer != nil && len(layer.Runs) > 0 {
					cx, cy := frame.ContentPoint(ev.X, ev.Y)
					caret := layer.CaretAt(cx, cy)
					selecting = true
					pressX, pressY, pressOnContent = ev.X, ev.Y, true
					emit(Action{
						Kind: SelectBegin, PointerX: ev.X, PointerY: ev.Y,
						Caret: caret, HasCaret: true,
					})
					return true
				}
				emit(Action{Kind: BeginDrag, PointerX: ev.X, PointerY: ev.Y, OnContent: inContent})
				gesture.BeginDrag(ev.X, ev.Y)
				pressX, pressY, pressOnContent = ev.X, ev.Y, inContent
				return true
			case ui.InputPointerMove:
				if ev.Button != 0 {
					return false
				}
				if selecting {
					if layer != nil {
						cx, cy := frame.ContentPoint(ev.X, ev.Y)
						emit(Action{Kind: SelectTo, Caret: layer.CaretAt(cx, cy), HasCaret: true})
					}
					return true
				}
				if dx, dy, ok := gesture.DragTo(ev.X, ev.Y); ok {
					emit(Action{Kind: PanBy, DX: dx, DY: dy})
					emit(Action{Kind: BeginDrag, PointerX: ev.X, PointerY: ev.Y})
					return true
				}
				return false
			case ui.InputPointerUp:
				if selecting {
					selecting = false
					emit(Action{Kind: SelectEnd})
					return true
				}
				if gesture.Dragging {
					emit(Action{Kind: EndDrag})
					gesture.EndDrag()
					if !policy.KeepOpenOnBackdrop &&
						!m.ChromeHit(ev.X, ev.Y, winW) &&
						DismissesOnClick(ev, pressX, pressY, pressOnContent, policy.Band, policy.DismissSlop) {
						emit(Action{Kind: Close})
					}
					return true
				}
				return false
			default:
				return false
			}
		})
		root.Children(func() {
			renderCanvas(c, m, key, frame, emit)
			renderToolbar(c, m, key, winW, emit)
		})
	})
}

// renderCanvas draws, bottom to top: the opaque plate, the content, the text
// selection, and the overflow fades. The chrome is drawn after them.
func renderCanvas(c *ui.Context, m Model, key string, frame Frame, emit func(Action)) {
	canvasBox := func() ui.Element {
		return ui.Box(c).Absolute().Left(frame.Canvas.X).Top(frame.Canvas.Y).
			Width(frame.Canvas.W).Height(frame.Canvas.H).IgnoreInput(true)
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
		clip := canvasBox().Key(key + "-plate-clip").Clip()
		clip.Children(func() {
			el := ui.Box(c).Key(key + "-plate").Absolute().
				Left(rect.X).Top(rect.Y).Width(rect.W).Height(rect.H).
				Radius(radius).IgnoreInput(true)
			theme.DressCard(el, c.Theme().Dark)
		})
	}

	if m.Content != nil {
		canvasBox().Key(key + "-content").Draw(func(p *ui.Painter, r ui.Rect) {
			drawn := frame
			drawn.Painter = p
			drawn.Theme = p.Theme()
			p.Clip(frame.Canvas, 0, func() {
				m.Content.Draw(c, drawn)
			})
		})
	} else {
		status := m.Status
		if status == "" && m.Loading {
			status = i18n.ImageLoading()
		}
		if status != "" {
			ui.Text(c, status).Key(key + "-status").Absolute().
				Left(frame.Canvas.X).Width(frame.Canvas.W).
				Top(frame.Canvas.Y + frame.Canvas.H/2 - 12).
				TextColor(ui.RGB(255, 255, 255)).TextAlign(ui.Center)
		}
	}

	if layer := m.textLayer(); layer != nil && !m.Selection.Empty() {
		canvasBox().Key(key + "-selection").Draw(func(p *ui.Painter, r ui.Rect) {
			sel := c.Theme().Selection
			if sel == ui.Transparent {
				sel = ui.RGBA(0, 0, 0, 0.22)
			}
			p.Clip(frame.Canvas, 0, func() {
				for _, highlight := range layer.HighlightRects(m.Selection) {
					p.Fill(frame.WindowRect(highlight), sel, 2)
				}
			})
		})
	}

	if m.policy().Fades && m.Content != nil && frame.Rect.W > 0 && frame.Rect.H > 0 {
		if edges := frame.OverflowEdges(); edges != (overflowfade.Edges{}) {
			canvasBox().Key(key + "-fade").Children(func() {
				overflowfade.Show(c, ui.Rect{}, overflowfade.Fade{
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
func renderToolbar(c *ui.Context, m Model, key string, width float32, emit func(Action)) {
	if m.Title != "" {
		titleWidth := m.TitleWidth(width)
		ui.Column(c).Key(key + "-title").Absolute().Top(theme.ChromeInset).Left(theme.ChromeInset).
			Width(titleWidth).Gap(1).Children(func() {
			ui.Text(c, m.Title).SingleLine().Ellipsis("…").FontSize(13.5).FontWeight(500).
				TextColor(ui.RGB(255, 255, 255)).Label(m.Title).Tooltip(m.TitleTooltip)
			if m.Subtitle != "" && titleWidth >= folderRoom {
				ui.Text(c, m.Subtitle).Key(key + "-folder").SingleLine().Ellipsis("…").
					FontSize(11).TextColor(theme.Eyebrow(true))
			}
		})
	}

	// The backdrop is near-black in every appearance, so the row is built under
	// the dark theme even when the window is light.
	controls := *c.Theme()
	controls.Dark = true
	ui.Themed(c, &controls).Background(ui.Transparent).Absolute().
		Top(controlTop).Right(theme.ChromeInset).Width(m.ControlWidth()).Height(controlrow.Size).
		Children(func() {
			row := func() {
				controlrow.Render(c, controlrow.Model{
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
			ui.Row(c).Height(controlrow.Size).Gap(controlrow.Gap).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(controlrow.Width(true)).Height(controlrow.Size).Children(row)
				controlrow.Button(c, controlrow.ButtonModel{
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
