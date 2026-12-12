// Package naviconpicker renders the custom navigation icon picker. Search,
// persistence and application state remain with its caller through typed
// actions and a narrow view model.
package naviconpicker

import (
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	scrollui "github.com/wheregrassdreams/tarn/internal/ui/scroll"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/wheelscope"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

const (
	columns      = 5
	rowHeight    = float32(58)
	visibleRows  = 6
	pickerHeight = float32(444)
)

type Option struct {
	ID, Label string
	Icon      *ui.SVG
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type ViewModel struct {
	// Path is the store key being edited; Title names it when the key is not
	// a path, as a type's display entry is.
	Path   string
	Title  string
	Query  string
	Scroll *ui.ScrollState
	// ScrollIndicator keeps the bar's short window after a real move. A host
	// that leaves it nil draws no bar at all, never a hover one.
	ScrollIndicator *scrollbar.Indicator
	Results         []Option
	Loading         bool
}

type ActionKind uint8

const (
	QueryChanged ActionKind = iota + 1
	ScrollChanged
	Choose
	Close
	RestoreDefault
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type Action struct {
	Kind   ActionKind
	Query  string
	Scroll ui.ScrollState
	ID     string
}

func Render(model ViewModel, dispatch func(Action)) {
	scroll := model.Scroll
	if scroll == nil {
		// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
		scroll = &ui.ScrollState{}
	}
	var scroller ui.Element
	root := ui.Column().Key("nav-icon-picker").Style(s.Width(336), s.Height(pickerHeight), s.Gap(8), s.Padding(14), s.Radius(14), s.Background(s.Palette.
		Background), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Shadow(s.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: -4, Color: s.RGBA(0, 0, 0, 0.22)}))
	root.Children(func() {
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			ui.Text(i18n.IconPickerTitle()).Style(s.FontSize(14), s.FontWeight(650))
			ui.Spacer()
			ui.Text(editedName(model)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
			ui.Button(i18n.CommonClose()).OnClick(func() {
				dispatchAction(dispatch, Action{Kind: Close})
			})
		})
		before := model.Query
		query := before
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep query in a *ui.Signal and pass it
		ui.TextInput(&query).Placeholder(i18n.IconPickerSearchPlaceholder()).Label(i18n.IconPickerSearch()).AutoFocus()
		if query != before {
			dispatchAction(dispatch, Action{Kind: QueryChanged, Query: query})
		}
		countLabel := i18n.IconPickerAllIcons()
		if query != "" {
			countLabel = i18n.IconPickerResults()
		}
		ui.Text(i18n.IconPickerResultCount(countLabel, len(model.Results))).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		rows := (len(model.Results) + columns - 1) / columns
		firstRow := max(int(scroll.Y/rowHeight)-1, 0)
		lastRow := min(firstRow+visibleRows+2, rows)
		// The picker is a transient surface: its bar follows the wheel, not
		// the pointer. Without an indicator there is no bar, never the
		// toolkit's hover one.
		if model.ScrollIndicator != nil {
			scroller = scrollui.MutedScroll(scroll, model.ScrollIndicator)
		} else {
			scroller = ui.ScrollView().TrackScroll(scroll).Scrollbars(false)
		}
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
		scroller.FillWidth().Height(312).Children(func() {
			// TODO(mygo 1.0): .Height(float32(rows) * rowHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Height(float32(rows)*rowHeight), s.NoShrink(true)).Children(func() {
				if firstRow > 0 {
					// TODO(mygo 1.0): .Height(float32(firstRow) * rowHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(s.Fill), s.Height(float32(firstRow)*rowHeight), s.NoShrink(true))
				}
				for row := firstRow; row < lastRow; row++ {
					start := row * columns
					end := min(start+columns, len(model.Results))
					ui.Row().Style(s.Height(rowHeight), s.NoShrink(true), s.Align(s.Center), s.Gap(4)).Children(func() {
						for _, option := range model.Results[start:end] {
							option := option
							button := ui.ButtonBase().Style(s.Width(56), s.Height(54), s.Radius(8), s.Padding(3), s.Justify(s.Center), s.Align(s.Center)).Label(option.Label).Tooltip(option.Label)
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							if button.Hovered() {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								button.Background(s.Palette.SurfaceHover)
							}
							button.OnClick(func() { dispatchAction(dispatch, Action{Kind: Choose, ID: option.ID}) }).Children(func() {
								ui.Column().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
									ui.Icon(option.Icon).Style(s.Width(19), s.Height(19), s.TextColor(s.Palette.Text))
									ui.Text(option.Label).Style(s.FontSize(8), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
								})
							})
						}
					})
				}
				if lastRow < rows {
					// TODO(mygo 1.0): .Height(float32(rows-lastRow) * rowHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(s.Fill), s.Height(float32(rows-lastRow)*rowHeight), s.NoShrink(true))
				}
			})
		})
		if model.Loading {
			ui.Text(i18n.IconPickerLoading()).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		} else if len(model.Results) == 0 {
			ui.Text(i18n.IconPickerNoMatch()).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button(i18n.CommonRestoreDefaultIcon()).OnClick(func() {
				dispatchAction(dispatch, Action{Kind: RestoreDefault})
			})
			ui.Button(i18n.CommonCancel()).OnClick(func() {
				dispatchAction(dispatch, Action{Kind: Close})
			})
		})
	})
	// The picker floats over the page: the grid is the surface's own scroll,
	// and a wheel the grid cannot take stops at the panel's edge rather than
	// moving the page behind it.
	wheelscope.Claim(root, scroller, scroll)
}

// editedName is what the picker's header names: a display title when the host
// supplies one, otherwise the path's own file name.
func editedName(model ViewModel) string {
	if model.Title != "" {
		return model.Title
	}
	return filepath.Base(model.Path)
}

// renderPopover keeps the toolkit's open pointer private to the feature host.
func renderPopover(anchor ui.Element, state *state, dispatch func(Action)) {
	if state == nil {
		return
	}
	state.mu.Lock()
	open := state.open
	model := ViewModel{
		Path: state.path, Title: state.title, Query: state.query, Scroll: &state.scroll,
		Results: append([]Option(nil), state.results...), Loading: state.loading,
	}
	state.mu.Unlock()
	// TODO(mygo 1.0): ui.Popover takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	ui.Popover(anchor, &open, func() {
		Render(model, func(action Action) {
			if action.Kind == Close || action.Kind == Choose || action.Kind == RestoreDefault {
				open = false
				state.Close()
			}
			if dispatch != nil {
				dispatch(action)
			}
		})
	})
	state.mu.Lock()
	if state.open && !open {
		state.request++
		state.loading = false
	}
	state.open = open
	state.mu.Unlock()
}

func dispatchAction(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}
