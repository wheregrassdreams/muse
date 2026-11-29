package theme

import "github.com/egoist/mygo/ui"

// Chrome surfaces for the redesigned shell. Feature packages use these
// semantic colors instead of hard-coded hex values so light and dark mode
// stay in step. The neutral greys deliberately avoid the warm/beige cast the
// first pass picked up from the prototype's wallpaper.
func Canvas(dark bool) ui.Color {
	if dark {
		// The window's base reads as a dark room, not a black one: at #181818
		// the card's edge had almost nothing to stand against.
		return ui.Hex("#232323")
	}
	return ui.Hex("#e5e5e5")
}

// Chrome is the separate tab-strip surface used above a flush editor. It is
// deliberately distinct from Canvas so the strip reads as a bar, not as the
// window's base background left exposed.
func Chrome(dark bool) ui.Color {
	if dark {
		return ui.Hex("#1c1c1c")
	}
	return ui.Hex("#d9d9d9")
}

func Paper(dark bool) ui.Color {
	if dark {
		// Paper keeps a step above Canvas, so the editor's card still reads as
		// raised on the brighter base.
		return ui.Hex("#292929")
	}
	return ui.Hex("#fbfbfb")
}

// CardBorder is the outline of a floating card. It is quieter than PaperBorder:
// a card sits on a shadow, and a strong hairline draws the box the shadow is
// there to soften.
func CardBorder(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.05)
	}
	return ui.RGBA(0, 0, 0, 0.05)
}

func PaperBorder(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.09)
	}
	return ui.RGBA(0, 0, 0, 0.07)
}

func SidebarSelected(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.10)
	}
	return ui.RGBA(0, 0, 0, 0.075)
}

func SidebarIcon(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.60)
	}
	return ui.RGBA(0, 0, 0, 0.42)
}

func SidebarText(dark bool) ui.Color {
	if dark {
		return ui.Hex("#ededed")
	}
	return ui.Hex("#262626")
}

func Eyebrow(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.50)
	}
	return ui.RGBA(0, 0, 0, 0.42)
}

func Divider(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.09)
	}
	return ui.RGBA(0, 0, 0, 0.09)
}
