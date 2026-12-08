// Package naviconpicker renders the custom navigation icon picker. Search,
// persistence and application state remain with its caller through typed
// actions and a narrow view model.
package naviconpicker

import (
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	scrollui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/scroll"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/wheelscope"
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

type Action struct {
	Kind   ActionKind
	Query  string
	Scroll ui.ScrollState
	ID     string
}

func Render(c *ui.Context, model ViewModel, dispatch func(Action)) {
	t := c.Theme()
	scroll := model.Scroll
	if scroll == nil {
		scroll = &ui.ScrollState{}
	}
	var scroller ui.Element
	root := ui.Column(c).Key("nav-icon-picker").Width(336).Height(pickerHeight).Gap(8).Padding(14).Radius(14).
		Background(t.Background).Border(1, t.Border).
		Shadow(0, 14, 34, -4, ui.RGBA(0, 0, 0, 0.22))
	root.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, i18n.IconPickerTitle()).FontSize(14).FontWeight(650)
			ui.Spacer(c)
			ui.Text(c, editedName(model)).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			if ui.Button(c, i18n.CommonClose()).Clicked() {
				dispatchAction(dispatch, Action{Kind: Close})
			}
		})
		before := model.Query
		query := before
		ui.TextInput(c, &query).Placeholder(i18n.IconPickerSearchPlaceholder()).Label(i18n.IconPickerSearch()).AutoFocus()
		if query != before {
			dispatchAction(dispatch, Action{Kind: QueryChanged, Query: query})
		}
		countLabel := i18n.IconPickerAllIcons()
		if query != "" {
			countLabel = i18n.IconPickerResults()
		}
		ui.Text(c, i18n.IconPickerResultCount(countLabel, len(model.Results))).FontSize(10).TextColor(t.TextMuted)
		rows := (len(model.Results) + columns - 1) / columns
		firstRow := max(int(scroll.Y/rowHeight)-1, 0)
		lastRow := min(firstRow+visibleRows+2, rows)
		// The picker is a transient surface: its bar follows the wheel, not
		// the pointer. Without an indicator there is no bar, never the
		// toolkit's hover one.
		if model.ScrollIndicator != nil {
			scroller = scrollui.QuietScroll(c, scroll, model.ScrollIndicator)
		} else {
			scroller = ui.Scroll(c).TrackScroll(scroll).Scrollbars(false)
		}
		scroller.FillWidth().Height(312).Children(func() {
			ui.Column(c).FillWidth().Height(float32(rows) * rowHeight).Shrink(0).Children(func() {
				if firstRow > 0 {
					ui.Box(c).FillWidth().Height(float32(firstRow) * rowHeight).Shrink(0)
				}
				for row := firstRow; row < lastRow; row++ {
					start := row * columns
					end := min(start+columns, len(model.Results))
					ui.Row(c).Height(rowHeight).Shrink(0).AlignItems(ui.Center).Gap(4).Children(func() {
						for _, option := range model.Results[start:end] {
							option := option
							button := ui.ButtonBase(c).Size(56, 54).Radius(8).Padding(3).
								Justify(ui.Center).AlignItems(ui.Center).Label(option.Label).Tooltip(option.Label)
							if button.Hovered() {
								button.Background(t.SurfaceHover)
							}
							button.OnClick(func() { dispatchAction(dispatch, Action{Kind: Choose, ID: option.ID}) }).Children(func() {
								ui.Column(c).Gap(2).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, option.Icon).Size(19, 19).TextColor(t.Text)
									ui.Text(c, option.Label).FontSize(8).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
								})
							})
						}
					})
				}
				if lastRow < rows {
					ui.Box(c).FillWidth().Height(float32(rows-lastRow) * rowHeight).Shrink(0)
				}
			})
		})
		if model.Loading {
			ui.Text(c, i18n.IconPickerLoading()).FontSize(10).TextColor(t.TextMuted)
		} else if len(model.Results) == 0 {
			ui.Text(c, i18n.IconPickerNoMatch()).FontSize(10).TextColor(t.TextMuted)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, i18n.CommonRestoreDefaultIcon()).Clicked() {
				dispatchAction(dispatch, Action{Kind: RestoreDefault})
			}
			if ui.Button(c, i18n.CommonCancel()).Clicked() {
				dispatchAction(dispatch, Action{Kind: Close})
			}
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
func renderPopover(c *ui.Context, anchor ui.Element, state *state, dispatch func(Action)) {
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
	ui.Popover(c, anchor, &open, func() {
		Render(c, model, func(action Action) {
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
